package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/luiscleto/shepherdr/internal/access"
	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/tickets"
)

// ticketSendTime is how long one send may take. Herdr Core waits while somebody
// has unsent text in the terminal, and after 60 seconds types anyway and submits
// both, so Shepherdr closes the connection long before that.
const ticketSendTime = 15 * time.Second

// TicketTyper types text into one Herdr Core terminal and presses Enter, as
// herdr.CoreClient.Send does.
type TicketTyper interface {
	Send(ctx context.Context, address, text string, onlyIf herdr.Status) (herdr.Status, error)
}

// SetTicketTyper lets a tap send an answer, or the line about a new task.
// Without it they are only saved.
func (s *Server) SetTicketTyper(typer TicketTyper) { s.ticketTyper = typer }

// ticketSend is what the page showed when the person tapped to send.
type ticketSend struct {
	// Source is the handle of the terminal that asked. A new task has its
	// terminal as the picked one.
	Source string `json:"source"`
	Text   string `json:"text"`
}

// delivery is one text on its way to one terminal.
type delivery struct {
	number, of int
	to         shares.Source
	text       string
	form       tickets.Form
}

// ticketReply is what may be typed now into the terminal that asked, or why
// nothing may.
type ticketReply struct {
	Form tickets.Form   `json:"form"`
	Why  tickets.Unsent `json:"why,omitempty"`
}

func noReply(why tickets.Unsent) ticketReply { return ticketReply{Form: tickets.Nothing, Why: why} }

// replyTo is what may be typed to asker, whose terminal has this agent and
// status now.
func replyTo(asker shares.Source, agent, status string) ticketReply {
	switch agent {
	case "":
		return noReply(tickets.UnsentNoAgent)
	case asker.Agent:
		form, why := tickets.FormFor(status)
		return ticketReply{form, why}
	}
	return noReply(tickets.UnsentOtherAgent)
}

// neverTyped is why this asker is never typed to, wherever its terminal is.
func (s *Server) neverTyped(asker tickets.Who) tickets.Unsent {
	switch {
	case asker.Terminal == nil:
		return tickets.UnsentOutside
	case asker.Terminal.Herdr != string(herdr.BackendCore):
		return tickets.UnsentTUI
	case s.ticketTyper == nil:
		return tickets.UnsentUnsupported
	case coreTooOld(s.coreProjector.Current()):
		return tickets.UnsentOldCore
	}
	return ""
}

// coreTooOld reports a live Herdr Core that Shepherdr doesn't type with. Send
// checks again, as Core can be replaced.
func coreTooOld(state herdr.State) bool {
	return state.Connection == herdr.ConnectionLive && !state.LastKnown && !herdr.CoreCanSend(state.HerdrVersion)
}

// shownReply is the reply by the Home the page has now.
func (s *Server) shownReply(asker tickets.Who) *ticketReply {
	reply := ticketReply{}
	if why := s.neverTyped(asker); why != "" {
		reply = noReply(why)
	} else if !live(s.coreProjector.Current()) {
		// Its terminal may well be there.
		reply = noReply(tickets.UnsentUnreachable)
	} else if _, ok := s.ticketTarget(*asker.Terminal); !ok {
		reply = noReply(tickets.UnsentClosed)
	} else {
		state := s.coreProjector.Current()
		terminal, _ := shareTerminal(state.Home, asker.Terminal.PaneID, true)
		status := ""
		for _, agent := range state.Snapshot.Agents {
			if agent.PaneID == asker.Terminal.PaneID {
				status = string(agent.AgentStatus)
			}
		}
		reply = replyTo(*asker.Terminal, terminal.Agent, status)
	}
	return &reply
}

// freshReply is the reply by one fresh read of that terminal's Herdr.
func (s *Server) freshReply(ctx context.Context, asker tickets.Who) (ticketReply, string) {
	if why := s.neverTyped(asker); why != "" {
		return noReply(why), ""
	}
	live, err := s.agentTerminals(ctx, asker.Terminal.Herdr, asker.Terminal.PaneID)
	switch {
	case err != nil:
		return noReply(goneReason(err)), ""
	case tickets.SameTerminal(live.Source, *asker.Terminal):
		return replyTo(*asker.Terminal, live.Source.Agent, live.Status), live.Status
	case tickets.Reconnects(*asker.Terminal) && live.Source.TerminalID == asker.Terminal.TerminalID:
		// Its terminal is there, after a restart, with another kind of agent.
		return noReply(tickets.UnsentOtherAgent), ""
	}
	return noReply(tickets.UnsentClosed), ""
}

// goneReason is why a terminal read fresh has no agent to type to.
func goneReason(err error) tickets.Unsent {
	switch {
	case errors.Is(err, shares.ErrNoTerminal):
		return tickets.UnsentClosed
	case errors.Is(err, shares.ErrNoAgent):
		return tickets.UnsentNoAgent
	}
	return tickets.UnsentUnreachable
}

// answerTicket saves an answer, and with Send also starts to send it. Saved
// without Send, it wakes the watchers when Send isn't available by a fresh read.
func (s *Server) answerTicket(r ticketRequest) (tickets.Ticket, error) {
	answer := tickets.Answer{Kind: r.Answer, Option: r.Option, Note: r.Text}
	switch {
	case r.Send == nil && r.SendOffered == nil:
		// A page from an older Shepherdr said that saving wakes nobody.
		return s.tickets.Person().Answer(r.Number, r.Revision, answer, r.Key)
	case r.Send == nil:
		return s.tickets.Person().AnswerAndSave(r.Number, r.Revision, answer, r.Key, tickets.Saved{SendOffered: *r.SendOffered, Now: r.now})
	}
	reply := tickets.Reply{Source: r.Send.Source, Text: r.Send.Text, Now: r.now}
	ticket, of, err := s.tickets.Person().AnswerAndSend(r.Number, r.Revision, answer, r.Key, reply)
	if of > 0 {
		s.startSend(r, delivery{number: ticket.Number, of: of, to: *ticket.AnswersTo().Terminal, text: r.Send.Text, form: reply.Form(ticket.Number, *ticket.Answer)})
	}
	return ticket, err
}

// createTicket creates a task, and with Send also starts to tell its agent.
func (s *Server) createTicket(r ticketRequest) (tickets.Ticket, error) {
	task := tickets.NewTask{Title: r.Title, Body: r.Text, Terminal: r.terminal, In: r.in, Mine: r.To == "person", Space: r.Space, Project: r.Project, Key: r.Key}
	if r.Send == nil {
		return s.tickets.Person().New(task)
	}
	if r.Send.Text != tickets.AssignedPreview {
		return tickets.Ticket{}, &tickets.Refusal{Reason: tickets.Differs, Text: "what will be sent has changed; look at it again"}
	}
	ticket, of, err := s.tickets.Person().NewAndSend(task, r.unsent)
	if of > 0 {
		s.startSend(r, delivery{number: ticket.Number, of: of, to: *r.terminal, text: tickets.AssignedLine(ticket.Number), form: tickets.Notice})
	}
	return ticket, err
}

// startSend sends in the background, as it can take up to ticketSendTime. The
// trail says how it went. It doesn't end with the request, but with the sign-in
// that asked for it or as tickets.Sending says, and then types nothing more.
func (s *Server) startSend(r ticketRequest, d delivery) {
	go func() {
		ctx := context.Background()
		if r.session != nil {
			// Here and not in the request, which still holds the sign-in's lock.
			lease, ok := s.access.Bind(*r.session)
			if !ok {
				_ = s.tickets.SendResult(d.number, d.of, tickets.NotSent, tickets.UnsentSignedOut)
				return
			}
			defer lease.Close()
			ctx = lease.Context()
		}
		send := s.tickets.StartSend(ctx, d.number, d.of)
		if send == nil {
			return
		}
		ctx, cancel := context.WithTimeout(send.Context, ticketSendTime)
		defer cancel()
		what, why := s.typeOnce(ctx, d)
		s.tickets.EndSend(send, what, why)
	}()
}

// typeOnce reads the terminal once more and types the text into it, if that is
// still the same agent at a status that allows it. It never tries again. When ctx
// ends while Herdr holds the text back, the reason is UnsentStopped.
func (s *Server) typeOnce(ctx context.Context, d delivery) (tickets.What, tickets.Unsent) {
	reply, status := s.freshReply(ctx, tickets.Who{Kind: tickets.Terminal, Terminal: &d.to})
	if reply.Form == tickets.Nothing {
		return tickets.NotSent, reply.Why
	}
	// The fixed line may go wherever the whole answer may.
	if d.form == tickets.Whole && reply.Form != tickets.Whole {
		return tickets.NotSent, tickets.UnsentChanged
	}
	onlyIf := herdr.Status(status)
	if reply.Form == tickets.Notice {
		onlyIf = "" // Core has no condition for done
	}
	return s.typeNow(ctx, d.to, d.text, onlyIf)
}

// typeNow types one text into a terminal that was just read. When ctx ends while
// Herdr holds the text back, the reason is UnsentStopped.
func (s *Server) typeNow(ctx context.Context, to shares.Source, text string, onlyIf herdr.Status) (tickets.What, tickets.Unsent) {
	typedAt, err := s.ticketTyper.Send(ctx, to.PaneID, text, onlyIf)
	var refused *herdr.APIError
	switch {
	case err == nil:
		return s.typedInto(ctx, to, typedAt)
	case herdr.MutationMayHaveRun(err):
		return tickets.Unconfirmed, ""
	case errors.Is(err, herdr.ErrSendUnsupported):
		return tickets.NotSent, tickets.UnsentUnsupported
	case errors.Is(err, herdr.ErrSendTooOld):
		return tickets.NotSent, tickets.UnsentOldCore
	case errors.As(err, &refused):
		switch refused.Code {
		case herdr.SendCancelled:
			return tickets.NotSent, tickets.UnsentStopped
		case "blocked":
			return tickets.NotSent, tickets.UnsentBlocked
		case "not_found", "finished":
			return tickets.NotSent, tickets.UnsentClosed
		case "status_mismatch":
			return tickets.NotSent, tickets.UnsentChanged
		}
		return tickets.NotSent, tickets.UnsentUnsupported
	}
	return tickets.NotSent, tickets.UnsentUnreachable
}

// typedInto says whether the agent was there for a text that was typed at this
// status. A done agent can end or go into error while Core waits, and Core then
// types all the same. Core also needs a moment to notice that an agent ended, so
// this looks once more.
func (s *Server) typedInto(ctx context.Context, to shares.Source, typedAt herdr.Status) (tickets.What, tickets.Unsent) {
	if typedAt == "" {
		return tickets.Unconfirmed, tickets.UnsentNoAgent
	}
	if form, why := tickets.FormFor(string(typedAt)); form == tickets.Nothing {
		return tickets.Unconfirmed, why
	}
	reply, _ := s.freshReply(ctx, tickets.Who{Kind: tickets.Terminal, Terminal: &to})
	switch reply.Why {
	case tickets.UnsentClosed, tickets.UnsentNoAgent, tickets.UnsentOtherAgent:
		return tickets.Unconfirmed, reply.Why
	}
	return tickets.Sent, ""
}

// sessionOf is the sign-in a request came with, nil while sign-in is off.
func sessionOf(request *http.Request) *access.SessionIdentity {
	if session, ok := sessionFromRequest(request); ok {
		return &session
	}
	return nil
}

// ticketDelivery is how sending the answer or the new task is going.
type ticketDelivery struct {
	// Result is sent, not_sent or unconfirmed, or sending until it is known.
	Result string         `json:"result"`
	To     *sharedFrom    `json:"to,omitempty"`
	Why    tickets.Unsent `json:"why,omitempty"`
}

func (v ticketViews) delivery(ticket tickets.Ticket) *ticketDelivery {
	delivery := ticket.Delivery()
	if delivery == nil {
		return nil
	}
	view := &ticketDelivery{Result: "sending", Why: delivery.Why}
	if delivery.Result != "" {
		view.Result = string(delivery.Result)
	}
	if delivery.To != nil {
		to := v.from(*delivery.To)
		view.To = &to
	}
	return view
}
