package notifications

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/luiscleto/shepherdr/internal/herdr"
)

const (
	stateVersion       = 3
	legacyStateVersion = 1
	ownedStateVersion  = 2
	MaxSubscriptions   = 256
)

type EventSettings struct {
	Working              bool `json:"working"`
	Blocked              bool `json:"blocked"`
	Error                bool `json:"error"`
	Idle                 bool `json:"idle"`
	Done                 bool `json:"done"`
	Unknown              bool `json:"unknown"`
	WorkspaceOpened      bool `json:"workspace_opened"`
	WorkspaceClosed      bool `json:"workspace_closed"`
	TrustedSignInAdded   bool `json:"trusted_sign_in_added"`
	TrustedSignInRemoved bool `json:"trusted_sign_in_removed"`
	// FileShared is an agent sharing files with shepherdr share. It starts
	// off.
	FileShared bool `json:"file_shared"`
	// The ticket choices. A change that matches several is one notice, for the
	// first of them in this order.
	TicketForYou    bool `json:"ticket_for_you"`
	TicketAssigned  bool `json:"ticket_assigned"`
	TicketCommented bool `json:"ticket_commented"`
	TicketCreated   bool `json:"ticket_created"`
	TicketOpen      bool `json:"ticket_open"`
	TicketStarted   bool `json:"ticket_started"`
	TicketFinished  bool `json:"ticket_finished"`
	TicketDropped   bool `json:"ticket_dropped"`
	TicketStopped   bool `json:"ticket_stopped"`
	// TicketPaused comes right after TicketStarted in that order.
	TicketPaused bool `json:"ticket_paused"`
}

func DefaultEventSettings() EventSettings {
	return EventSettings{
		Blocked: true, Error: true, Done: true, TrustedSignInAdded: true, TrustedSignInRemoved: true,
		TicketForYou: true, TicketAssigned: true, TicketStopped: true,
	}
}

func (s *EventSettings) UnmarshalJSON(data []byte) error {
	var value struct {
		Working              bool  `json:"working"`
		Blocked              bool  `json:"blocked"`
		Error                *bool `json:"error"`
		Idle                 bool  `json:"idle"`
		Done                 bool  `json:"done"`
		Unknown              bool  `json:"unknown"`
		WorkspaceOpened      bool  `json:"workspace_opened"`
		WorkspaceClosed      bool  `json:"workspace_closed"`
		TrustedSignInAdded   *bool `json:"trusted_sign_in_added"`
		TrustedSignInRemoved *bool `json:"trusted_sign_in_removed"`
		FileShared           bool  `json:"file_shared"`
		TicketForYou         *bool `json:"ticket_for_you"`
		TicketAssigned       *bool `json:"ticket_assigned"`
		TicketCommented      bool  `json:"ticket_commented"`
		TicketCreated        bool  `json:"ticket_created"`
		TicketOpen           bool  `json:"ticket_open"`
		TicketStarted        bool  `json:"ticket_started"`
		TicketFinished       bool  `json:"ticket_finished"`
		TicketDropped        bool  `json:"ticket_dropped"`
		TicketStopped        *bool `json:"ticket_stopped"`
		TicketPaused         bool  `json:"ticket_paused"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("notification settings contain extra JSON")
	}
	*s = EventSettings{
		Working: value.Working, Blocked: value.Blocked, Idle: value.Idle, Done: value.Done,
		Unknown: value.Unknown, WorkspaceOpened: value.WorkspaceOpened, WorkspaceClosed: value.WorkspaceClosed,
		Error: true, TrustedSignInAdded: true, TrustedSignInRemoved: true, FileShared: value.FileShared,
		TicketForYou: true, TicketAssigned: true, TicketCommented: value.TicketCommented, TicketCreated: value.TicketCreated,
		TicketOpen: value.TicketOpen, TicketStarted: value.TicketStarted, TicketFinished: value.TicketFinished, TicketDropped: value.TicketDropped, TicketStopped: true,
		TicketPaused: value.TicketPaused,
	}
	// Settings saved before the Herdr app's error status or tickets existed, or
	// sent by a page from then, have these on.
	if value.TicketForYou != nil {
		s.TicketForYou = *value.TicketForYou
	}
	if value.TicketAssigned != nil {
		s.TicketAssigned = *value.TicketAssigned
	}
	if value.TicketStopped != nil {
		s.TicketStopped = *value.TicketStopped
	}
	if value.Error != nil {
		s.Error = *value.Error
	}
	if value.TrustedSignInAdded != nil {
		s.TrustedSignInAdded = *value.TrustedSignInAdded
	}
	if value.TrustedSignInRemoved != nil {
		s.TrustedSignInRemoved = *value.TrustedSignInRemoved
	}
	return nil
}

type SubscriptionKeys struct {
	Auth   string `json:"auth"`
	P256dh string `json:"p256dh"`
}

type Subscription struct {
	Endpoint       string           `json:"endpoint"`
	ExpirationTime *float64         `json:"expiration_time,omitempty"`
	Keys           SubscriptionKeys `json:"keys"`
	Events         EventSettings    `json:"events"`
	TrustID        string           `json:"trust_id,omitempty"`
}

type BrowserSubscription struct {
	Endpoint       string           `json:"endpoint"`
	ExpirationTime *float64         `json:"expirationTime"`
	Keys           SubscriptionKeys `json:"keys"`
}

type EventKind string

const (
	EventStatus               EventKind = "status"
	EventWorkspaceOpened      EventKind = "workspace_opened"
	EventWorkspaceClosed      EventKind = "workspace_closed"
	EventTrustedSignInAdded   EventKind = "trusted_sign_in_added"
	EventTrustedSignInRemoved EventKind = "trusted_sign_in_removed"
	EventFileShared           EventKind = "file_shared"
	EventTicket               EventKind = "ticket"
)

type Event struct {
	Kind          EventKind
	Herdr         herdr.Backend
	Status        herdr.Status
	WorkspaceName string
	// GivenName is the name the person gave the terminal or its tab, or
	// empty. It is display text only.
	GivenName string
	// OtherTerminals marks a status notice for a Herdr app terminal that is
	// in no space.
	OtherTerminals bool
	PaneID         string
	TerminalID     string
	Destination    string
	TrustLabel     string
	ticket         *ticketChange
	pending        *sync.WaitGroup
}

func (e Event) selected(settings EventSettings) bool {
	switch e.Kind {
	case EventTicket:
		return e.ticketKind(settings) != ""
	case EventWorkspaceOpened:
		return settings.WorkspaceOpened
	case EventWorkspaceClosed:
		return settings.WorkspaceClosed
	case EventTrustedSignInAdded:
		return settings.TrustedSignInAdded
	case EventTrustedSignInRemoved:
		return settings.TrustedSignInRemoved
	case EventFileShared:
		return settings.FileShared
	case EventStatus:
		switch e.Status {
		case herdr.StatusWorking:
			return settings.Working
		case herdr.StatusBlocked:
			return settings.Blocked
		case herdr.StatusError:
			return settings.Error
		case herdr.StatusIdle:
			return settings.Idle
		case herdr.StatusDone:
			return settings.Done
		case herdr.StatusUnknown:
			return settings.Unknown
		}
	}
	return false
}

type snapshotEvaluator struct {
	herdr    herdr.Backend
	previous *herdr.Snapshot
	// open are the workspaces known to be open: the previous snapshot's, and
	// those a snapshot without a layout left out since the last one with it.
	open []herdr.WorkspaceInfo
}

func (e *snapshotEvaluator) Observe(snapshot herdr.Snapshot, baseline bool) []Event {
	previous, open := e.previous, e.open
	copy := snapshot
	e.previous, e.open = &copy, snapshot.Workspaces
	if baseline || previous == nil {
		return nil
	}
	currentWorkspaces := make(map[string]herdr.WorkspaceInfo, len(snapshot.Workspaces))
	for _, workspace := range snapshot.Workspaces {
		currentWorkspaces[workspace.WorkspaceID] = workspace
	}
	currentTabs := make(map[string]herdr.TabInfo, len(snapshot.Tabs))
	for _, tab := range snapshot.Tabs {
		currentTabs[tab.TabID] = tab
	}
	currentPanes := make(map[string]herdr.PaneInfo, len(snapshot.Panes))
	for _, pane := range snapshot.Panes {
		currentPanes[pane.PaneID] = pane
	}

	previousAgents := make(map[string]herdr.AgentInfo, len(previous.Agents))
	for _, agent := range previous.Agents {
		previousAgents[terminalKey(agent.PaneID, agent.TerminalID)] = agent
	}
	events := make([]Event, 0)
	for _, agent := range snapshot.Agents {
		prior, ok := previousAgents[terminalKey(agent.PaneID, agent.TerminalID)]
		if !ok || prior.AgentStatus == agent.AgentStatus {
			continue
		}
		destination := "/#terminal=" + url.QueryEscape(agent.PaneID) + "&terminal_id=" + url.QueryEscape(agent.TerminalID) +
			"&herdr=" + url.QueryEscape(string(e.herdr))
		events = append(events, Event{
			Kind:           EventStatus,
			Status:         agent.AgentStatus,
			WorkspaceName:  notificationWorkspaceName(currentWorkspaces[agent.WorkspaceID].Label),
			GivenName:      notificationGivenName(givenName(e.herdr, currentPanes[agent.PaneID], currentTabs[agent.TabID])),
			OtherTerminals: e.herdr == herdr.BackendCore && agent.WorkspaceID == herdr.OtherTerminalsID,
			PaneID:         agent.PaneID,
			TerminalID:     agent.TerminalID,
			Destination:    destination,
		})
	}

	previousWorkspaces := make(map[string]herdr.WorkspaceInfo, len(open))
	for _, workspace := range open {
		previousWorkspaces[workspace.WorkspaceID] = workspace
	}
	opened := make([]herdr.WorkspaceInfo, 0)
	for _, workspace := range snapshot.Workspaces {
		if _, ok := previousWorkspaces[workspace.WorkspaceID]; !ok {
			opened = append(opened, workspace)
		}
	}
	closed := make([]herdr.WorkspaceInfo, 0)
	if snapshot.NoLayout {
		e.open = slices.Concat(open, opened)
	} else {
		for _, workspace := range open {
			if _, ok := currentWorkspaces[workspace.WorkspaceID]; !ok {
				closed = append(closed, workspace)
			}
		}
	}
	if len(opened) > 0 {
		events = append(events, Event{
			Kind: EventWorkspaceOpened, WorkspaceName: singleWorkspaceName(opened), Destination: "/",
		})
	}
	if len(closed) > 0 {
		events = append(events, Event{
			Kind: EventWorkspaceClosed, WorkspaceName: singleWorkspaceName(closed), Destination: "/",
		})
	}
	return events
}

// fileSharedEvent is one File shared notice for the files one command
// shared from paneID and terminalID, by the Herdr snapshot shows them. It
// names the workspace or space and the name the person gave the tab, never
// the files: file names are agent-written. Its destination is Shared files
// filtered to that terminal, by its opaque source. With no terminal the
// files came from outside Herdr, and it opens the whole list.
func fileSharedEvent(backend herdr.Backend, snapshot herdr.Snapshot, paneID, terminalID, source string) Event {
	if backend == "" || source == "" {
		return Event{Kind: EventFileShared, Destination: "/#shared"}
	}
	event := Event{
		Kind: EventFileShared, Herdr: backend, PaneID: paneID, TerminalID: terminalID,
		Destination: "/#shared&herdr=" + url.QueryEscape(string(backend)) + "&source=" + url.QueryEscape(source),
	}
	event.nameTerminal(snapshot)
	return event
}

// nameTerminal names the event's terminal as its Herdr's snapshot shows it.
func (e *Event) nameTerminal(snapshot herdr.Snapshot) {
	for _, pane := range snapshot.Panes {
		if pane.PaneID != e.PaneID || pane.TerminalID != e.TerminalID {
			continue
		}
		for _, workspace := range snapshot.Workspaces {
			if workspace.WorkspaceID == pane.WorkspaceID {
				e.WorkspaceName = notificationWorkspaceName(workspace.Label)
			}
		}
		for _, tab := range snapshot.Tabs {
			if tab.TabID == pane.TabID {
				e.GivenName = notificationGivenName(givenName(e.Herdr, pane, tab))
			}
		}
		e.OtherTerminals = e.Herdr == herdr.BackendCore && pane.WorkspaceID == herdr.OtherTerminalsID
	}
}

func singleWorkspaceName(workspaces []herdr.WorkspaceInfo) string {
	if len(workspaces) != 1 {
		return ""
	}
	return notificationWorkspaceName(workspaces[0].Label)
}

func notificationWorkspaceName(label string) string {
	name := cleanNotificationText(label)
	if utf8.RuneCountInString(name) > 160 {
		return ""
	}
	return name
}

// givenName is the only name a status notice may add: one the person gave.
// For the Herdr TUI that is the terminal's name from Rename terminal, else the
// tab's name. The Herdr TUI names an unnamed tab by its position and doesn't
// say whether a name was set, so a tab name of digits alone counts as unnamed.
// For Herdr Core it is the tab's name in the Herdr app, which the Core
// projection leaves empty when the person set none. Terminal titles, agent
// names and paths never count.
func givenName(backend herdr.Backend, pane herdr.PaneInfo, tab herdr.TabInfo) string {
	if backend == herdr.BackendCore {
		return tab.Label
	}
	if pane.Label != nil && strings.TrimSpace(*pane.Label) != "" {
		return *pane.Label
	}
	label := strings.TrimSpace(tab.Label)
	if strings.Trim(label, "0123456789") == "" {
		return ""
	}
	return label
}

const maxGivenNameRunes = 60

// notificationGivenName makes a given name safe for a notification title: it
// drops control and format characters, folds runs of spaces, and shortens a
// long name with an ellipsis.
func notificationGivenName(name string) string {
	cleaned := cleanNotificationText(name)
	if utf8.RuneCountInString(cleaned) > maxGivenNameRunes {
		runes := []rune(cleaned)
		cleaned = strings.TrimSpace(string(runes[:maxGivenNameRunes-1])) + "…"
	}
	return cleaned
}

// cleanNotificationText drops control and format characters, bidi controls
// among them, from untrusted notification text and folds runs of spaces, so
// a name can't reorder or break the text around it.
func cleanNotificationText(text string) string {
	cleaned := strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case unicode.IsControl(r), unicode.Is(unicode.Cf, r), r == utf8.RuneError:
			return -1
		}
		return r
	}, text)
	return strings.Join(strings.Fields(cleaned), " ")
}

func terminalKey(paneID, terminalID string) string {
	return fmt.Sprintf("%d:%s%d:%s", len(paneID), paneID, len(terminalID), terminalID)
}
