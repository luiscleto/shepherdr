package notifications

import (
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/tickets"
)

// TicketKind is one of the ticket choices in Settings.
type TicketKind string

const (
	TicketForYou    TicketKind = "for_you"
	TicketAssigned  TicketKind = "assigned"
	TicketCommented TicketKind = "commented"
	TicketCreated   TicketKind = "created"
	TicketOpen      TicketKind = "open"
	TicketStarted   TicketKind = "started"
	TicketPaused    TicketKind = "paused"
	TicketFinished  TicketKind = "finished"
	TicketDropped   TicketKind = "dropped"
	// TicketStopped is a ticket that stopped waking agents, after too many wakes.
	TicketStopped TicketKind = "stopped"
)

// ticketChange is a changed ticket's number and the choices the change
// matches, the first of them first.
type ticketChange struct {
	number int
	kinds  []TicketKind
}

func (s EventSettings) ticket(kind TicketKind) bool {
	switch kind {
	case TicketForYou:
		return s.TicketForYou
	case TicketAssigned:
		return s.TicketAssigned
	case TicketCommented:
		return s.TicketCommented
	case TicketCreated:
		return s.TicketCreated
	case TicketOpen:
		return s.TicketOpen
	case TicketStarted:
		return s.TicketStarted
	case TicketPaused:
		return s.TicketPaused
	case TicketFinished:
		return s.TicketFinished
	case TicketDropped:
		return s.TicketDropped
	case TicketStopped:
		return s.TicketStopped
	}
	return false
}

// ticketKind is the choice a browser with these settings is told about, or
// empty for none of them.
func (e Event) ticketKind(settings EventSettings) TicketKind {
	if index := slices.IndexFunc(e.ticket.kinds, settings.ticket); index >= 0 {
		return e.ticket.kinds[index]
	}
	return ""
}

// ticketKinds are the choices one change matches, in the order that decides
// which of them a notice is for.
func ticketKinds(added []tickets.Entry) []TicketKind {
	has := func(match func(tickets.Entry) bool) bool { return slices.ContainsFunc(added, match) }
	became := func(state tickets.State) func(tickets.Entry) bool {
		return func(e tickets.Entry) bool { return e.To == state }
	}
	did := func(what tickets.What) func(tickets.Entry) bool {
		return func(e tickets.Entry) bool { return e.What == what }
	}
	var kinds []TicketKind
	for _, rule := range []struct {
		kind  TicketKind
		match func(tickets.Entry) bool
	}{
		{TicketForYou, became(tickets.ForYou)},
		{TicketAssigned, func(e tickets.Entry) bool {
			return e.What == tickets.Assigned && e.Whom != nil && e.Whom.Kind == tickets.ThePerson
		}},
		{TicketCommented, did(tickets.Commented)},
		{TicketCreated, func(e tickets.Entry) bool { return e.What == tickets.Asked || e.What == tickets.Created }},
		// A new task starts Open, which Created is for.
		{TicketOpen, func(e tickets.Entry) bool { return e.To == tickets.Open && e.What != tickets.Created }},
		{TicketStarted, became(tickets.Started)},
		{TicketPaused, became(tickets.Paused)},
		{TicketFinished, became(tickets.Finished)},
		{TicketDropped, became(tickets.Dropped)},
	} {
		if has(rule.match) {
			kinds = append(kinds, rule.kind)
		}
	}
	return kinds
}

// ticketEvent is the notice for one change an agent made, if it matches any
// choice, or for a ticket that stopped waking agents. It names the ticket's number
// and the terminal that made the change, never anything written in the ticket.
func ticketEvent(change tickets.Change, snapshot func(herdr.Backend) herdr.Snapshot) (Event, bool) {
	var kinds []TicketKind
	var source *shares.Source
	if change.StoppedWaking() {
		// Shepherdr did that because of what an agent did last.
		kinds = []TicketKind{TicketStopped}
		for _, entry := range change.Ticket.Trail {
			if entry.Who.Terminal != nil {
				source = entry.Who.Terminal
			}
		}
	} else {
		by := slices.IndexFunc(change.Added, func(e tickets.Entry) bool { return e.Who.Kind != tickets.Shepherdr })
		if by < 0 || change.Added[by].Who.Kind == tickets.ThePerson {
			return Event{}, false
		}
		kinds, source = ticketKinds(change.Added), change.Added[by].Who.Terminal
	}
	event := Event{Kind: EventTicket, ticket: &ticketChange{change.Ticket.Number, kinds},
		Destination: "/#ticket=" + strconv.Itoa(change.Ticket.Number)}
	if source != nil {
		event.Herdr, event.PaneID, event.TerminalID = herdr.Backend(source.Herdr), source.PaneID, source.TerminalID
		event.nameTerminal(snapshot(event.Herdr))
		if event.WorkspaceName == "" {
			event.WorkspaceName = notificationWorkspaceName(source.Place)
		}
	}
	return event, len(event.ticket.kinds) > 0
}

const ticketHoldTime = time.Minute

type heldTicket struct {
	endpoint string
	ticket   int
}

// ticketHold limits each browser to one notice a minute for a ticket's
// comments and state changes. The others pass.
type ticketHold struct {
	mu   sync.Mutex
	sent map[heldTicket]time.Time
}

// take reports whether event, narrowed to the one choice it is for, may go to
// endpoint now. release undoes that when it wasn't delivered.
func (h *ticketHold) take(event Event, endpoint string, at time.Time) (release func(), allowed bool) {
	if event.Kind != EventTicket || slices.Contains([]TicketKind{TicketForYou, TicketAssigned, TicketCreated, TicketStopped}, event.ticket.kinds[0]) {
		return func() {}, true
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for key, sent := range h.sent {
		if at.Sub(sent) >= ticketHoldTime {
			delete(h.sent, key)
		}
	}
	key := heldTicket{endpoint, event.ticket.number}
	if _, recent := h.sent[key]; recent {
		return nil, false
	}
	if h.sent == nil {
		h.sent = map[heldTicket]time.Time{}
	}
	h.sent[key] = at
	return func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.sent, key)
	}, true
}
