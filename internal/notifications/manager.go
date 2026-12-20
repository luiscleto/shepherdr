package notifications

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/tickets"
)

const (
	deliveryWorkers = 2
	deliveryQueue   = 32
	endpointTimeout = 4 * time.Second
)

type Manager struct {
	store     *Store
	validator *endpointValidator
	sender    deliverySender
	logger    *slog.Logger
	events    chan Event
	authority TrustAuthority
	held      ticketHold

	pending sync.WaitGroup
}

type TrustAuthority interface {
	WithActiveTrustRead(string, func() error) error
}

func NewManager(store *Store, logger *slog.Logger) *Manager {
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	validator := newEndpointValidator(nil)
	return &Manager{
		store:     store,
		validator: validator,
		sender:    newWebPushSender(validator),
		logger:    logger,
		events:    make(chan Event, deliveryQueue),
	}
}

func (m *Manager) Start(ctx context.Context) {
	for index := 0; index < deliveryWorkers; index++ {
		go m.deliver(ctx)
	}
}

// Observer follows one Herdr's reads. Each observer compares a read only with
// the previous read from the same Herdr, and its notices name that Herdr.
func (m *Manager) Observer(backend herdr.Backend) herdr.SnapshotObserver {
	return &herdrObserver{manager: m, evaluator: snapshotEvaluator{herdr: backend}}
}

type herdrObserver struct {
	manager   *Manager
	mu        sync.Mutex
	evaluator snapshotEvaluator
}

func (o *herdrObserver) ObserveSnapshot(snapshot herdr.Snapshot, baseline bool) {
	o.mu.Lock()
	events := o.evaluator.Observe(snapshot, baseline)
	o.mu.Unlock()
	for _, event := range events {
		event.Herdr = o.evaluator.herdr
		o.manager.logger.Debug("Notification candidate observed", notificationLogFields(event)...)
		o.manager.enqueue(event)
	}
}

func (m *Manager) Config() (contact, publicKey string, configured bool, err error) {
	return m.store.Config()
}

func (m *Manager) EnableProtected(authority TrustAuthority, activeTrustIDs map[string]struct{}) error {
	if authority == nil {
		return errNotConfigured
	}
	m.authority = authority
	if err := m.store.EnableProtected(activeTrustIDs); err != nil {
		return err
	}
	return nil
}

func (m *Manager) Lookup(endpoint string) (EventSettings, bool, error) {
	if _, err := validateEndpointURL(endpoint); err != nil {
		return EventSettings{}, false, err
	}
	return m.store.Lookup(endpoint)
}

func (m *Manager) LookupOwned(endpoint, trustID string) (EventSettings, bool, error) {
	if _, err := validateEndpointURL(endpoint); err != nil {
		return EventSettings{}, false, err
	}
	return m.store.LookupOwned(endpoint, trustID)
}

func (m *Manager) Save(ctx context.Context, browser BrowserSubscription, events EventSettings) error {
	_, _, configured, err := m.store.Config()
	if err != nil {
		return err
	}
	if !configured {
		return errNotConfigured
	}
	subscription := Subscription{
		Endpoint:       browser.Endpoint,
		ExpirationTime: browser.ExpirationTime,
		Keys:           browser.Keys,
		Events:         events,
	}
	if err := validateSubscriptionShape(subscription); err != nil {
		return err
	}
	validationCtx, cancel := context.WithTimeout(ctx, endpointTimeout)
	defer cancel()
	if err := m.validator.validate(validationCtx, subscription.Endpoint); err != nil {
		return err
	}
	return m.store.Upsert(subscription)
}

func (m *Manager) Prepare(ctx context.Context, browser BrowserSubscription, events EventSettings) (Subscription, error) {
	_, _, configured, err := m.store.Config()
	if err != nil {
		return Subscription{}, err
	}
	if !configured {
		return Subscription{}, errNotConfigured
	}
	subscription := Subscription{
		Endpoint: browser.Endpoint, ExpirationTime: browser.ExpirationTime, Keys: browser.Keys, Events: events,
	}
	if err := validateSubscriptionShape(subscription); err != nil {
		return Subscription{}, err
	}
	validationCtx, cancel := context.WithTimeout(ctx, endpointTimeout)
	defer cancel()
	if err := m.validator.validate(validationCtx, subscription.Endpoint); err != nil {
		return Subscription{}, err
	}
	return subscription, nil
}

func (m *Manager) CommitOwned(subscription Subscription, trustID string) error {
	return m.store.UpsertOwned(subscription, trustID)
}

func (m *Manager) RemoveOwned(endpoint, trustID string) (bool, error) {
	if _, err := validateEndpointURL(endpoint); err != nil {
		return false, err
	}
	return m.store.RemoveOwned(endpoint, trustID)
}

func (m *Manager) TrustedSignInAdded(label string) {
	label = notificationTrustLabel(label)
	event := Event{Kind: EventTrustedSignInAdded, Destination: "/", TrustLabel: label}
	m.logger.Info("Trusted sign-in added", notificationLogFields(event)...)
	m.enqueue(event)
}

// FileShared notifies once for the files one shepherdr share command
// stored, from the terminal paneID and terminalID name in snapshot's Herdr,
// or, with an empty backend, from outside Herdr.
func (m *Manager) FileShared(backend herdr.Backend, snapshot herdr.Snapshot, paneID, terminalID, source string) {
	event := fileSharedEvent(backend, snapshot, paneID, terminalID, source)
	m.logger.Info("Files shared", notificationLogFields(event)...)
	m.enqueue(event)
}

// TicketChanged notifies about one change to a ticket, unless the person or
// Shepherdr itself made it. snapshot is what a Herdr shows now.
func (m *Manager) TicketChanged(change tickets.Change, snapshot func(herdr.Backend) herdr.Snapshot) {
	event, notify := ticketEvent(change, snapshot)
	if !notify {
		return
	}
	m.logger.Debug("Ticket changed", notificationLogFields(event)...)
	m.enqueue(event)
}

func (m *Manager) RemoveTrustSubscriptions(trustID, label string) error {
	label = notificationTrustLabel(label)
	event := Event{Kind: EventTrustedSignInRemoved, Destination: "/", TrustLabel: label}
	if err := m.store.RemoveTrustSubscriptions(trustID); err != nil {
		m.logger.Error("Trusted sign-in removed, but notification cleanup failed", notificationLogFields(event)...)
		return err
	}
	m.logger.Info("Trusted sign-in removed", notificationLogFields(event)...)
	m.enqueue(event)
	return nil
}

func (m *Manager) ResetProtectedSubscriptions() error {
	return m.store.ResetProtectedSubscriptions()
}

func (m *Manager) Remove(endpoint string) (bool, error) {
	if _, err := validateEndpointURL(endpoint); err != nil {
		return false, err
	}
	return m.store.Remove(endpoint)
}

func (m *Manager) deliver(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case event := <-m.events:
			m.deliverEvent(ctx, event)
			if event.pending != nil {
				event.pending.Done()
			}
		}
	}
}

func (m *Manager) enqueue(event Event) {
	m.pending.Add(1)
	event.pending = &m.pending
	select {
	case m.events <- event:
		m.logger.Debug("Notification candidate enqueued", notificationLogFields(event)...)
	default:
		m.pending.Done()
		m.logger.Info("Notification candidate dropped", notificationLogFields(event)...)
	}
}

func (m *Manager) WaitPending() {
	m.pending.Wait()
}

func (m *Manager) deliverEvent(ctx context.Context, event Event) {
	contact, publicKey, privateKey, subscriptions, configured := m.store.deliveryState()
	if !configured {
		return
	}
	changed := event
	for _, subscription := range subscriptions {
		if !changed.selected(subscription.Events) {
			continue
		}
		event := changed
		if event.Kind == EventTicket {
			event.ticket = &ticketChange{changed.ticket.number, []TicketKind{changed.ticketKind(subscription.Events)}}
		}
		release, allowed := m.held.take(event, subscription.Endpoint, time.Now())
		if !allowed {
			continue
		}
		outcome := sendFailed
		if m.authority != nil {
			if subscription.TrustID == "" {
				release()
				continue
			}
			if err := m.authority.WithActiveTrustRead(subscription.TrustID, func() error {
				outcome = m.sender.Send(ctx, event, subscription, contact, publicKey, privateKey)
				return nil
			}); err != nil {
				release()
				continue
			}
		} else {
			outcome = m.sender.Send(ctx, event, subscription, contact, publicKey, privateKey)
		}
		if outcome != sendAccepted {
			release()
		}
		switch outcome {
		case sendAccepted:
			m.logger.Debug("Push service accepted notification", notificationLogFields(event)...)
		case sendFailed:
			m.logger.Info("Notification push failed", notificationLogFields(event)...)
		case sendGone:
			m.logger.Info("Push service reports subscription gone", notificationLogFields(event)...)
			if _, err := m.store.Remove(subscription.Endpoint); err != nil {
				m.logger.Warn("Could not remove an expired notification subscription", notificationLogFields(event)...)
			}
		}
	}
}

func notificationLogFields(event Event) []any {
	fields := []any{"event_kind", string(event.Kind)}
	if event.Herdr != "" {
		fields = append(fields, "herdr", string(event.Herdr))
	}
	switch event.Kind {
	case EventStatus:
		fields = append(fields,
			"workspace_name", event.WorkspaceName,
			"herdr_status", string(event.Status),
		)
		if event.OtherTerminals {
			fields = append(fields, "other_terminals", true)
		}
		return fields
	case EventTicket:
		return append(fields, "ticket", event.ticket.number, "ticket_changes", event.ticket.kinds, "workspace_name", event.WorkspaceName)
	case EventWorkspaceOpened, EventWorkspaceClosed, EventFileShared:
		return append(fields, "workspace_name", event.WorkspaceName)
	case EventTrustedSignInAdded, EventTrustedSignInRemoved:
		return append(fields, "trusted_sign_in_label", displayTrustLabel(event.TrustLabel))
	default:
		return fields
	}
}

func notificationTrustLabel(label string) string {
	label = cleanNotificationText(label)
	if label == "" || utf8.RuneCountInString(label) > 160 {
		return ""
	}
	return label
}

func displayTrustLabel(label string) string {
	if label == "" {
		return "Trusted sign-in"
	}
	return label
}

type managerError string

func (e managerError) Error() string { return string(e) }

const errNotConfigured managerError = "notifications are not configured"
