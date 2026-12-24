package server

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/tickets"
)

const (
	wakingPath = ticketsPath + "waking"
	// assigningPath is Let agents assign tickets to each other.
	assigningPath = ticketsPath + "assigning"
	// wakeCheck is how often the terminals with a wake that waits are looked at.
	wakeCheck = time.Second
)

// settingRequest is a ticket setting, for every device.
type settingRequest struct {
	On *bool `json:"on"`
}

// settingChange is the only way to change such a setting. Every open page hears
// of it on the Home connection.
func (s *Server) settingChange(set func(tickets.Person, bool) error) http.HandlerFunc {
	return personChange(s, func(body settingRequest) bool { return body.On != nil }, func(writer http.ResponseWriter, request *http.Request, body settingRequest) error {
		return withCommitAuthority(request, func() error {
			writeOutcome(writer, set(s.tickets.Person(), *body.On))
			return nil
		})
	})
}

// canWake reports a watcher that a change wakes, at once or when its agent's
// status allows it, by the Home the page has now. A Herdr app terminal without
// its agent now is woken once the same kind is back.
func (s *Server) canWake(watcher shares.Source) bool {
	reply := s.shownReply(tickets.Who{Kind: tickets.Terminal, Terminal: &watcher})
	if reply.Form != tickets.Nothing {
		return true
	}
	switch reply.Why {
	case tickets.UnsentBlocked, tickets.UnsentError, tickets.UnsentUnknown:
		return true
	case tickets.UnsentNoAgent, tickets.UnsentOtherAgent:
		return tickets.Reconnects(watcher)
	}
	return false
}

// RunWakes wakes the watchers of tickets that changed, until ctx ends.
func (s *Server) RunWakes(ctx context.Context) {
	if s.tickets == nil || s.ticketTyper == nil {
		return
	}
	var busy sync.Map // the terminals being read or typed into, by handle
	ticker := time.NewTicker(wakeCheck)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return
		}
		for _, to := range s.tickets.DueWakes() {
			if _, already := busy.LoadOrStore(tickets.Handle(to), true); already {
				continue
			}
			go func() {
				defer busy.Delete(tickets.Handle(to))
				s.wake(ctx, s.coreProjector.Current(), to)
			}()
		}
	}
}

// waitsToWake reports a watcher whose wake waits for its agent, or for the minute
// since the last one. One that is about to be typed into a working agent doesn't.
func (s *Server) waitsToWake(ticket tickets.Ticket, watcher shares.Source) bool {
	if !ticket.Waking(watcher) {
		return false
	}
	state := s.coreProjector.Current()
	return !live(state) || shownStatus(state, watcher) != herdr.StatusWorking || !s.canWake(watcher) || !s.tickets.WakesSoon(ticket, watcher)
}

// wake types the notice if the watcher's agent is idle or done, or working and the
// ticket is Open or Started and assigned to it. It ends the wake of one that Herdr
// Core is too old for, and leaves any other to wait, also while the terminal or its
// agent is down or another is there: the watch ends once Herdr removed the
// terminal. state is Herdr Core's Home.
func (s *Server) wake(ctx context.Context, state herdr.State, to shares.Source) {
	if coreTooOld(state) {
		s.tickets.DropWake(to, tickets.UnsentOldCore)
		return
	}
	evenWorking := s.tickets.WakesWorking(to)
	if !worthReading(state, to, evenWorking) {
		return
	}
	readCtx, cancel := context.WithTimeout(ctx, terminalCheckTime)
	reply, status := s.freshReply(readCtx, tickets.Who{Kind: tickets.Terminal, Terminal: &to})
	cancel()
	if reply.Form == tickets.Nothing {
		return
	}
	onlyIf := herdr.Status(status)
	switch onlyIf {
	case herdr.StatusIdle:
	case herdr.StatusWorking:
		if !evenWorking {
			return
		}
	case herdr.StatusDone:
		onlyIf = "" // Core has no condition for done
	default:
		return
	}
	waker := s.tickets.StartWake(to, onlyIf == herdr.StatusWorking)
	if waker == nil {
		return
	}
	typeCtx, cancel := context.WithTimeout(waker.Context, ticketSendTime)
	defer cancel()
	defer context.AfterFunc(ctx, cancel)()
	what, why := s.typeNow(typeCtx, to, waker.Line, onlyIf)
	s.tickets.EndWake(waker, what, why)
}

func live(state herdr.State) bool {
	return state.Connection == herdr.ConnectionLive && !state.LastKnown
}

// shownStatus is the status of the terminal's agent in this Home, or empty without
// one.
func shownStatus(state herdr.State, terminal shares.Source) herdr.Status {
	for _, agent := range state.Snapshot.Agents {
		if agent.PaneID == terminal.PaneID && agent.TerminalID == terminal.TerminalID {
			return agent.AgentStatus
		}
	}
	return ""
}

// worthReading reports a terminal in a live Home with the watcher's kind of agent,
// at a status to wake it at. Otherwise, or when Herdr can't be reached, its wake
// only waits.
func worthReading(state herdr.State, to shares.Source, evenWorking bool) bool {
	if !live(state) {
		return false
	}
	if terminal, found := shareTerminal(state.Home, to.PaneID, true); !found || terminal.TerminalID != to.TerminalID || terminal.Agent != to.Agent {
		return false
	}
	switch shownStatus(state, to) {
	case herdr.StatusIdle, herdr.StatusDone:
		return true
	case herdr.StatusWorking:
		return evenWorking
	}
	return false
}
