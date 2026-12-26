package herdr

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"sync"
	"time"
)

type Connection string

const projectorRetryDelay = time.Second

const (
	ConnectionReconnecting Connection = "reconnecting"
	ConnectionLive         Connection = "live"
	ConnectionNotRunning   Connection = "not_running"
	ConnectionIncompatible Connection = "incompatible"
)

// Backend names one of the two Herdrs Shepherdr follows: the Herdr TUI or
// herdr-core, the runtime behind the Herdr app.
type Backend string

const (
	BackendTUI  Backend = "tui"
	BackendCore Backend = "core"
)

type State struct {
	Connection   Connection `json:"connection"`
	Detail       string     `json:"detail,omitempty"`
	Gap          uint64     `json:"gap"`
	HasHome      bool       `json:"has_home"`
	HerdrVersion string     `json:"herdr_version"`
	Home         Home       `json:"home"`
	LastKnown    bool       `json:"last_known"`
	Snapshot     Snapshot   `json:"-"`
}

type SnapshotObserver interface {
	ObserveSnapshot(Snapshot, bool)
}

type PublishedSnapshotObserver interface {
	ObservePublishedSnapshot(Snapshot, bool)
}

type Projector struct {
	client     *Client
	core       *CoreClient
	app        AppWindow
	homeFolder string
	refresh    chan struct{}
	// repositories serves Herdr Core's New space suggestions.
	repositories *repositoryFolders

	mu        sync.RWMutex
	state     State
	listeners map[chan State]struct{}
	observer  SnapshotObserver
	published PublishedSnapshotObserver
}

func (p *Projector) SetSnapshotObserver(observer SnapshotObserver) {
	p.mu.Lock()
	p.observer = observer
	p.mu.Unlock()
}

func (p *Projector) SetPublishedSnapshotObserver(observer PublishedSnapshotObserver) {
	p.mu.Lock()
	p.published = observer
	p.mu.Unlock()
}

func NewProjector(client *Client) *Projector {
	return newProjector(client, nil, "", ConnectionReconnecting)
}

// NewCoreProjector serves Home from herdr-core. homeFolder is shown as "~",
// as the Herdr app does.
func NewCoreProjector(core *CoreClient, homeFolder string) *Projector {
	projector := newProjector(nil, core, homeFolder, ConnectionReconnecting)
	projector.repositories = newRepositoryFolders(repositoryFolder)
	return projector
}

// NewNotFollowedProjector stands for a Herdr that Shepherdr does not follow:
// it is not running, never has a Home, and Run returns at once.
func NewNotFollowedProjector() *Projector {
	return newProjector(nil, nil, "", ConnectionNotRunning)
}

func newProjector(client *Client, core *CoreClient, homeFolder string, connection Connection) *Projector {
	return &Projector{
		client:     client,
		core:       core,
		homeFolder: homeFolder,
		refresh:    make(chan struct{}, 1),
		state: State{
			Connection: connection,
			Home:       Home{Workspaces: []Workspace{}},
		},
		listeners: make(map[chan State]struct{}),
	}
}

func (p *Projector) RequestRefresh() {
	latchDirty(p.refresh)
}

func latchDirty(dirty chan<- struct{}) {
	select {
	case dirty <- struct{}{}:
	default:
	}
}

func (p *Projector) Current() State {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.state
}

func (p *Projector) Subscribe() (<-chan State, func()) {
	updates := make(chan State, 1)
	p.mu.Lock()
	p.listeners[updates] = struct{}{}
	updates <- p.state
	p.mu.Unlock()
	return updates, func() {
		p.mu.Lock()
		delete(p.listeners, updates)
		close(updates)
		p.mu.Unlock()
	}
}

func (p *Projector) Run(ctx context.Context) {
	if p.client == nil && p.core == nil {
		return
	}
	if p.core != nil {
		p.runCore(ctx)
		return
	}
	retry := time.NewTimer(0)
	defer retry.Stop()
	var subscriptionBasis Snapshot
	haveSubscriptionBasis := false
	baseline := true

	for {
		if !haveSubscriptionBasis {
			select {
			case <-ctx.Done():
				return
			case <-retry.C:
			}

			setup, err := p.client.Snapshot(ctx)
			if err != nil {
				p.publishError(err)
				resetTimer(retry, projectorRetryDelay)
				continue
			}
			subscriptionBasis = setup
		}

		subscription, err := p.client.Subscribe(ctx, subscriptionBasis)
		if err != nil {
			p.publishError(err)
			haveSubscriptionBasis = false
			resetTimer(retry, projectorRetryDelay)
			continue
		}

		result := p.followSubscription(ctx, subscription, subscriptionBasis, baseline)
		_ = subscription.Close()
		if result.resubscribe {
			subscriptionBasis = result.snapshot
			haveSubscriptionBasis = true
			baseline = true
			continue
		}
		haveSubscriptionBasis = false
		baseline = true
		if result.err != nil && ctx.Err() == nil {
			if result.snapshotFailed {
				p.publishError(result.err)
			} else {
				p.markGap()
			}
			resetTimer(retry, projectorRetryDelay)
		}
	}
}

type subscriptionResult struct {
	err            error
	resubscribe    bool
	snapshot       Snapshot
	snapshotFailed bool
}

func (p *Projector) followSubscription(ctx context.Context, subscription *Subscription, basis Snapshot, baseline bool) subscriptionResult {
	changed := make(chan struct{}, 1)
	lost := make(chan error, 1)
	go func() {
		for {
			event, err := subscription.Next()
			if err == nil && !semanticEvent(event.Event) {
				err = errors.New("Herdr subscription returned an unexpected event")
			}
			if err != nil {
				lost <- err
				return
			}
			latchDirty(changed)
		}
	}()

	readNow := true
	for {
		if !readNow {
			select {
			case <-ctx.Done():
				return subscriptionResult{err: ctx.Err()}
			case err := <-lost:
				return subscriptionResult{err: err}
			case <-changed:
			case <-p.refresh:
			}
		}
		takeRefreshSignals(changed, p.refresh)

		candidate, err := p.client.Snapshot(ctx)
		if err != nil {
			return subscriptionResult{err: err, snapshotFailed: true}
		}
		select {
		case err := <-lost:
			return subscriptionResult{err: err}
		default:
		}
		if !subscriptionCoversSnapshot(basis, candidate) {
			p.observeSnapshot(candidate, baseline)
			return subscriptionResult{resubscribe: true, snapshot: candidate}
		}
		if p.publishLiveObserved(candidate, baseline) {
			baseline = false
		} else {
			baseline = true
		}
		readNow = takeRefreshSignals(changed, p.refresh)
	}
}

func takeRefreshSignals(changed, requested <-chan struct{}) bool {
	dirty := false
	select {
	case <-changed:
		dirty = true
	default:
	}
	select {
	case <-requested:
		dirty = true
	default:
	}
	return dirty
}

func subscriptionCoversSnapshot(subscribed, candidate Snapshot) bool {
	covered := make(map[string]struct{}, len(subscribed.Panes))
	for _, pane := range subscribed.Panes {
		covered[pane.PaneID] = struct{}{}
	}
	for _, pane := range candidate.Panes {
		if _, ok := covered[pane.PaneID]; !ok {
			return false
		}
	}
	return true
}

func semanticEvent(event string) bool {
	switch event {
	case "workspace_created", "workspace_updated", "workspace_metadata_updated", "workspace_renamed", "workspace_moved", "workspace_reordered", "workspace_closed", "workspace_focused",
		"worktree_created", "worktree_opened", "worktree_removed",
		"tab_created", "tab_closed", "tab_renamed", "tab_moved", "tab_focused",
		"pane_created", "pane_closed", "pane_updated", "pane_moved", "pane_exited", "pane_agent_detected", "pane_focused", "pane.agent_status_changed",
		"layout_updated":
		return true
	default:
		return false
	}
}

func (p *Projector) markGap() {
	p.mu.Lock()
	state := p.state
	state.Connection = ConnectionReconnecting
	state.Detail = ""
	state.Gap++
	state.LastKnown = state.HasHome
	p.publishLocked(state)
	p.mu.Unlock()
}

func (p *Projector) publishError(err error) {
	p.mu.Lock()
	state := p.state
	if state.Connection == ConnectionLive {
		state.Gap++
	}
	state.LastKnown = state.HasHome
	var compatibility *CompatibilityError
	var coreCompatibility *CoreCompatibilityError
	switch {
	case IsNotRunning(err):
		state.Connection = ConnectionNotRunning
		state.Detail = ""
	case errors.As(err, &coreCompatibility):
		state.Connection = ConnectionIncompatible
		state.Detail = coreCompatibility.Error()
	case errors.As(err, &compatibility):
		state.Connection = ConnectionIncompatible
		state.Detail = compatibility.Error()
	default:
		state.Connection = ConnectionIncompatible
		state.Detail = err.Error()
	}
	p.publishLocked(state)
	p.mu.Unlock()
}

func (p *Projector) publishLive(snapshot Snapshot) {
	p.publishLiveObserved(snapshot, false)
}

func (p *Projector) publishLiveObserved(snapshot Snapshot, baseline bool) bool {
	home, err := Project(snapshot)
	if err != nil {
		p.publishError(err)
		return false
	}
	p.publishHome(snapshot, home, baseline)
	return true
}

func (p *Projector) publishHome(snapshot Snapshot, home Home, baseline bool) {
	p.observeSnapshot(snapshot, baseline)
	p.mu.Lock()
	state := p.state
	state.Connection = ConnectionLive
	state.Detail = ""
	state.HasHome = true
	state.HerdrVersion = snapshot.Version
	state.Home = home
	state.LastKnown = false
	state.Snapshot = snapshot
	p.publishLocked(state)
	p.mu.Unlock()
	p.observePublishedSnapshot(snapshot, baseline)
}

func (p *Projector) observeSnapshot(snapshot Snapshot, baseline bool) {
	p.mu.RLock()
	observer := p.observer
	p.mu.RUnlock()
	if observer != nil {
		observer.ObserveSnapshot(snapshot, baseline)
	}
}

func (p *Projector) observePublishedSnapshot(snapshot Snapshot, baseline bool) {
	p.mu.RLock()
	observer := p.published
	p.mu.RUnlock()
	if observer != nil {
		observer.ObservePublishedSnapshot(snapshot, baseline)
	}
}

func (p *Projector) publishLocked(state State) {
	previous := p.state
	p.state = state
	if samePublishedState(previous, state) {
		return
	}
	for listener := range p.listeners {
		select {
		case listener <- state:
		default:
			select {
			case <-listener:
			default:
			}
			listener <- state
		}
	}
}

func samePublishedState(left, right State) bool {
	return left.Connection == right.Connection &&
		left.Detail == right.Detail &&
		left.Gap == right.Gap &&
		left.HasHome == right.HasHome &&
		left.HerdrVersion == right.HerdrVersion &&
		left.LastKnown == right.LastKnown &&
		reflect.DeepEqual(left.Home, right.Home) &&
		slices.EqualFunc(left.Snapshot.Agents, right.Snapshot.Agents, sameOwnStatus)
}

// sameOwnStatus compares what Herdr itself says of an agent. Home shows an
// unseen agent as done whether Herdr says done or idle, but what a ticket's
// answer types goes by Herdr's word.
func sameOwnStatus(left, right AgentInfo) bool {
	return left.PaneID == right.PaneID && left.AgentStatus == right.AgentStatus
}

func resetTimer(timer *time.Timer, duration time.Duration) {
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
	timer.Reset(duration)
}
