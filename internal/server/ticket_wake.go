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
	// wakeCheck is how often the terminals with a wake that waits are looked at.
	wakeCheck = time.Second
)

// wakingRequest is Wake watching agents, for every device.
type wakingRequest struct {
	On *bool `json:"on"`
}

// wakingChange is the only way to change the setting. Every open page hears of it
// on the Home connection.
func (s *Server) wakingChange() http.HandlerFunc {
	return personChange(s, func(body wakingRequest) bool { return body.On != nil }, func(writer http.ResponseWriter, request *http.Request, body wakingRequest) error {
		return withCommitAuthority(request, func() error {
			writeOutcome(writer, s.tickets.Person().SetWaking(*body.On))
			return nil
		})
	})
}

// canWake reports a watcher that a change wakes, at once or when its agent is
// idle or done, by the Home the page has now.
func (s *Server) canWake(watcher shares.Source) bool {
	reply := s.shownReply(tickets.Who{Kind: tickets.Terminal, Terminal: &watcher})
	if reply.Form != tickets.Nothing {
		return true
	}
	return reply.Why == tickets.UnsentBlocked || reply.Why == tickets.UnsentError || reply.Why == tickets.UnsentUnknown
}

// RunWakes wakes the watchers of tickets that changed, until ctx ends.
func (s *Server) RunWakes(ctx context.Context) {
	if s.tickets == nil || s.ticketTyper == nil {
		return
	}
	var busy sync.Map // the terminals being read or typed into, by key
	ticker := time.NewTicker(wakeCheck)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return
		}
		for _, to := range s.tickets.DueWakes() {
			if _, already := busy.LoadOrStore(to.Key(), true); already {
				continue
			}
			go func() {
				defer busy.Delete(to.Key())
				s.wake(ctx, s.coreProjector.Current(), to)
			}()
		}
	}
}

// wake types the notice if the watcher's agent is idle or done. It ends the wake
// of one that is gone or that Herdr Core is too old for, and leaves any other to wait. state is Herdr Core's Home.
func (s *Server) wake(ctx context.Context, state herdr.State, to shares.Source) {
	if coreTooOld(state) {
		s.tickets.DropWake(to, tickets.UnsentOldCore)
		return
	}
	if !worthReading(state, to) {
		return
	}
	readCtx, cancel := context.WithTimeout(ctx, terminalCheckTime)
	reply, status := s.freshReply(readCtx, tickets.Who{Kind: tickets.Terminal, Terminal: &to})
	cancel()
	switch reply.Why {
	case tickets.UnsentClosed, tickets.UnsentNoAgent, tickets.UnsentOtherAgent:
		s.tickets.DropWake(to, reply.Why)
		return
	}
	onlyIf := herdr.Status(status)
	switch onlyIf {
	case herdr.StatusIdle:
	case herdr.StatusDone:
		onlyIf = "" // Core has no condition for done
	default:
		return
	}
	waker := s.tickets.StartWake(to)
	if waker == nil {
		return
	}
	typeCtx, cancel := context.WithTimeout(waker.Context, ticketSendTime)
	defer cancel()
	defer context.AfterFunc(ctx, cancel)()
	what, why := s.typeNow(typeCtx, to, waker.Line, onlyIf)
	s.tickets.EndWake(waker, what, why)
}

// worthReading reports a terminal in a live Home whose agent seems idle, done or
// gone. While an agent works, or Herdr can't be reached, its wake only waits.
func worthReading(state herdr.State, to shares.Source) bool {
	if state.Connection != herdr.ConnectionLive || state.LastKnown {
		return false
	}
	for _, agent := range state.Snapshot.Agents {
		if agent.PaneID == to.PaneID && agent.TerminalID == to.TerminalID {
			return agent.AgentStatus == herdr.StatusIdle || agent.AgentStatus == herdr.StatusDone
		}
	}
	return true
}
