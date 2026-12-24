package tickets

import (
	"context"
	"slices"
	"strings"

	"github.com/luiscleto/shepherdr/internal/shares"
)

// An answer or a line about a new task is typed only after the person tapped to
// send it, once, and only as the text their page showed.

// Unsent is why nothing is typed into a terminal, or why a text that was typed
// may not have reached its agent.
type Unsent string

const (
	// UnsentOutside is an asker Outside Herdr, and UnsentTUI one in the Herdr
	// TUI. Neither is ever typed to.
	UnsentOutside Unsent = "outside"
	UnsentTUI     Unsent = "tui"
	// UnsentClosed is a terminal that closed, also when another has its place.
	UnsentClosed     Unsent = "closed"
	UnsentNoAgent    Unsent = "no_agent"
	UnsentOtherAgent Unsent = "other_agent"
	UnsentBlocked    Unsent = "blocked"
	UnsentError      Unsent = "error"
	UnsentUnknown    Unsent = "unknown"
	// UnsentChanged is a status that changed just before the text was typed.
	UnsentChanged Unsent = "changed"
	// UnsentUnreachable is a Herdr that couldn't be read, and UnsentUnsupported
	// one that can't type.
	UnsentUnreachable Unsent = "unreachable"
	UnsentUnsupported Unsent = "unsupported"
	// UnsentOldCore is a Herdr Core that herdr.CoreCanSend refuses.
	UnsentOldCore Unsent = "old_core"
	// UnsentSignedOut is a device that was signed out or removed right after.
	UnsentSignedOut Unsent = "signed_out"
	// UnsentStopped is a text Herdr was still holding back when Shepherdr stopped
	// waiting. It is never kept: what is kept says why Shepherdr stopped.
	UnsentStopped Unsent = "stopped"
	// These are only for the line about a new task: while Herdr held it back, the
	// ticket was dropped, or assigned to somebody else or nobody.
	UnsentDropped    Unsent = "dropped"
	UnsentReassigned Unsent = "reassigned"
	// These are only for wakes: the terminal stopped watching or was removed, the
	// person turned waking off, or the ticket had too many. UnsentRestarted is
	// only in trails from before a wake waited through a restart.
	UnsentUnwatched Unsent = "unwatched"
	UnsentOff       Unsent = "off"
	UnsentTooMany   Unsent = "too_many"
	UnsentRestarted Unsent = "restarted"
)

// words are the reason, after "because".
func (u Unsent) words() string {
	switch u {
	case UnsentOutside:
		return "it was asked from outside Herdr"
	case UnsentTUI:
		return "Shepherdr doesn't type into Herdr TUI terminals"
	case UnsentClosed:
		return "its terminal had closed"
	case UnsentNoAgent:
		return "its agent had ended"
	case UnsentOtherAgent:
		return "a different agent was there"
	case UnsentBlocked:
		return "its agent was blocked"
	case UnsentError:
		return "its agent was in error"
	case UnsentUnknown:
		return "its agent's status was unknown"
	case UnsentChanged:
		return "its agent's status changed just before"
	case UnsentUnsupported:
		return "this Herdr can't do that"
	case UnsentOldCore:
		return "its Herdr Core was older than 0.1.20"
	case UnsentSignedOut:
		return "the person's device was signed out just then"
	case UnsentDropped:
		return "the ticket was dropped"
	case UnsentReassigned:
		return "the ticket was no longer assigned to it"
	case UnsentUnwatched:
		return "it no longer watches this ticket"
	case UnsentOff:
		return "waking was turned off"
	case UnsentTooMany:
		return "waking stopped after too many wakes"
	case UnsentRestarted:
		return "Shepherdr restarted"
	case UnsentAssigningOff:
		return "assigning tickets to other agents was turned off"
	}
	return "Shepherdr couldn't reach its Herdr"
}

// Form is what may be typed into a terminal with an answer.
type Form string

const (
	// Whole is AnswerText. Herdr Core types it only while the agent's status is
	// still idle or working.
	Whole Form = "whole"
	// Notice is AnsweredLine. Core has no such condition for an agent that is
	// done, so it could end first and leave the text to its shell.
	Notice Form = "notice"
	// Nothing means the answer is only saved.
	Nothing Form = "nothing"
)

// FormFor is what may be typed for an agent with this status, in Herdr Core's
// own word, or why nothing may.
func FormFor(status string) (Form, Unsent) {
	switch status {
	case "idle", "working":
		return Whole, ""
	case "done":
		return Notice, ""
	case "blocked":
		return Nothing, UnsentBlocked
	case "error":
		return Nothing, UnsentError
	}
	return Nothing, UnsentUnknown
}

// AnswersTo is the one function that says who gets the ticket's answer: the
// terminal that asked the question or, for a task, the one that asked for its
// review. That is never the task's creator as such, and nobody before anyone asked.
func (t Ticket) AnswersTo() Who {
	switch {
	case t.Kind != Task:
		return t.AskedBy
	case t.Review != nil:
		return t.Review.By
	}
	return Who{Kind: Outside}
}

// AnswerText is an answer as it is typed into the terminal that asked. The
// option and the note are fenced as shepherdr ticket show prints them, so none
// of their lines can pass for Shepherdr's. The page builds the same text;
// testdata/sent.json holds both to it.
func AnswerText(number int, answer Answer) string {
	var text strings.Builder
	text.WriteString("[Shepherdr] Ticket #" + itoa(number) + " was answered.\n")
	if answer.Kind == Changes {
		text.WriteString("Changes asked\n")
		answer.Kind = ""
	}
	printAnswer(&text, answer, "")
	text.WriteString("Details: shepherdr ticket show " + itoa(number))
	return text.String()
}

// AnsweredLine is the fixed line for an agent that is done. If the agent ends
// first, its shell only says it doesn't know the command.
func AnsweredLine(number int) string {
	return "Shepherdr: ticket " + itoa(number) + " was answered. Read it with: shepherdr ticket show " + itoa(number)
}

// AssignedLine is the fixed line about a new task, as safe in a shell.
func AssignedLine(number int) string { return assignedLine(itoa(number)) }

// AssignedPreview is that line as the page shows it before the task has its
// number.
var AssignedPreview = assignedLine("N")

func assignedLine(number string) string {
	return "Shepherdr: ticket " + number + " is assigned to you. Read it with: shepherdr ticket show " + number
}

// Reply is what the person's page showed when they tapped to send their answer.
type Reply struct {
	// Source is the Handle of the terminal.
	Source string
	Text   string
	// Now is what may be typed there as of a fresh read.
	Now Form
}

// Form is which text the page showed, or an empty one for neither.
func (r Reply) Form(number int, answer Answer) Form {
	switch r.Text {
	case AnswerText(number, answer):
		return Whole
	case AnsweredLine(number):
		return Notice
	}
	return ""
}

// check refuses a reply to another terminal, or with a text other than the one
// that would be typed now. When nothing may be typed now, the answer is kept all
// the same, and the trail says why it wasn't sent.
func (r Reply) check(t *Ticket, answer Answer) error {
	shown := r.Form(t.Number, answer)
	asker := t.AnswersTo().Terminal
	if asker == nil || Handle(*asker) != r.Source || shown == "" || r.Now != Nothing && r.Now != shown {
		return refuse(Differs, "what will be sent has changed; look at it again")
	}
	return nil
}

// Saved is what the person's page showed when they tapped to save their answer
// without sending it. Whether Send was there is Shepherdr's own fresh read, Now.
// The page's word only stops a save that would do something they weren't shown.
type Saved struct {
	// SendOffered says the page offered Send too, so the tap was Save only.
	SendOffered bool
	// Now is what may be typed into the terminal that gets the answer.
	Now Form
}

// wakes reports an answer that can't be sent, which wakes the watchers. It
// refuses a save whose page showed Send when it isn't there, or no Send when it
// is.
func (s Saved) wakes() (bool, error) {
	switch {
	case s.SendOffered && s.Now == Nothing:
		return false, refuse(Differs, "Send isn't available now; look at it again")
	case !s.SendOffered && s.Now != Nothing:
		return false, refuse(Differs, "Send is available now; look at it again")
	}
	return !s.SendOffered, nil
}

// Sending is one text of a ticket on its way to a terminal.
type Sending struct {
	// Context also ends when the ticket is deleted and, for the line about a new
	// task, when it is dropped or assigned to somebody else. The text then must not
	// be typed any more.
	Context    context.Context
	number, of int
	stop       context.CancelFunc
	// ended is why the text must not be typed any more, if the trail can say so.
	ended Unsent
}

// endsSend is why the text of the entry at of must not be typed any more after
// these later entries, or empty. An answer stays true whatever happens to the
// ticket; the line about a new task says whose it is.
func (t *Ticket) endsSend(of int, later []Entry) Unsent {
	if t.Trail[of].What != Assigned {
		return ""
	}
	for _, entry := range later {
		switch entry.What {
		case DroppedIt:
			return UnsentDropped
		case Assigned: // to the same terminal again adds no entry
			return UnsentReassigned
		}
	}
	return ""
}

// stopSends stops the texts that the new entries of a ticket end.
func (s *Store) stopSends(t *Ticket, added []Entry) {
	for send := range s.sends {
		if send.number != t.Number || send.ended != "" {
			continue
		}
		if send.ended = t.endsSend(send.of, added); send.ended != "" {
			send.stop()
		}
	}
}

// StartSend is called before the text of the entry at of is typed. It is nil when
// the text must not be typed any more: the ticket is deleted, or the trail now
// says why. The caller must end it with EndSend.
func (s *Store) StartSend(ctx context.Context, number, of int) *Sending {
	s.mu.Lock()
	defer s.mu.Unlock()
	ticket, err := s.get(number)
	if err != nil {
		return nil
	}
	if why := ticket.endsSend(of, ticket.Trail[of+1:]); why != "" {
		// The store logs a failed save.
		_, _ = s.changeLocked(number, 0, func(t *Ticket) error {
			t.sendResult(of, NotSent, why)
			return nil
		})
		return nil
	}
	ctx, stop := context.WithCancel(ctx)
	send := &Sending{Context: ctx, number: number, of: of, stop: stop}
	s.sends[send] = true
	return send
}

// EndSend adds how typing the text went to the trail. what is Sent, NotSent or
// Unconfirmed.
func (s *Store) EndSend(send *Sending, what What, why Unsent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	send.stop()
	delete(s.sends, send)
	if what == NotSent && send.ended != "" {
		why = send.ended
	} else if why == UnsentStopped {
		// Somebody was typing there for too long, or the sign-in ended.
		what, why = Unconfirmed, ""
	}
	// The store logs a failed save. A ticket deleted meanwhile needs none.
	_, _ = s.changeLocked(send.number, 0, func(t *Ticket) error {
		t.sendResult(send.of, what, why)
		return nil
	})
}

// SendResult adds how sending the entry at of went to the trail, once.
func (s *Store) SendResult(number, of int, what What, why Unsent) error {
	_, err := s.change(number, func(t *Ticket) error {
		t.sendResult(of, what, why)
		return nil
	})
	return err
}

func (t *Ticket) sendResult(of int, what What, why Unsent) {
	if of < 1 || of >= len(t.Trail) || !t.Trail[of].Send || t.resultOf(of) != nil {
		return
	}
	t.add(Entry{Who: Who{Kind: Shepherdr}, What: what, Whom: t.sentTo(of), Text: string(why), Of: of})
}

func (t *Ticket) resultOf(of int) *Entry {
	if index := slices.IndexFunc(t.Trail, func(entry Entry) bool { return entry.Of == of }); index >= 0 {
		return &t.Trail[index]
	}
	return nil
}

// sentTo is the terminal the entry at of is sent to. The trail says who asked for
// the review that an answer is to, also after somebody else asked for another one.
func (t *Ticket) sentTo(of int) *Who {
	if whom := t.Trail[of].Whom; whom != nil {
		return whom
	}
	if t.Kind == Task {
		for _, entry := range slices.Backward(t.Trail[:of]) {
			if entry.What == ReviewAsked {
				return &entry.Who
			}
		}
		return &Who{Kind: Outside}
	}
	asked := t.AskedBy
	return &asked
}

// Delivery is how sending the current answer, or a new task, is going.
type Delivery struct {
	// Result is Sent, NotSent or Unconfirmed, or empty while it is on its way.
	Result What
	// To is nil when the terminal the person picked was gone already.
	To *shares.Source
	// Why is empty for Unconfirmed when Herdr didn't say how it went.
	Why Unsent
}

// Delivery is nil when there was nothing to send, or the ticket has moved on
// since: it was asked again, or somebody else has the task.
func (t Ticket) Delivery() *Delivery {
	if t.Answer == nil && (t.Kind != Task || t.State != Open) {
		return nil
	}
	for of, entry := range slices.Backward(t.Trail) {
		switch {
		case entry.What == NotSent && entry.Of == 0:
			if t.Assignee != nil {
				return nil
			}
			return &Delivery{Result: NotSent, Why: Unsent(entry.Text)}
		case entry.What == Answered && (t.Answer == nil || !entry.Send):
			return nil
		case entry.Send:
			to := t.sentTo(of).Terminal
			if entry.What == Assigned && !t.assignedTo(*to) {
				return nil
			}
			delivery := &Delivery{To: to}
			if result := t.resultOf(of); result != nil {
				delivery.Result, delivery.Why = result.What, Unsent(result.Text)
			}
			return delivery
		}
	}
	return nil
}

// ToldToSend reports a ticket the person created with a tap that also sent it.
func (t Ticket) ToldToSend() bool {
	return slices.ContainsFunc(t.Trail, func(entry Entry) bool {
		return entry.What == Assigned && entry.Send || entry.What == NotSent && entry.Of == 0
	})
}

// endSends closes the sends a Shepherdr that stopped left without a result. They
// may have been typed, so they are never tried again.
func (s *Store) endSends() {
	for number, ticket := range s.tickets {
		if !slices.ContainsFunc(ticket.Trail, func(entry Entry) bool { return entry.Send }) {
			continue
		}
		// A failed save is logged, and tried again at the next start.
		_, _ = s.changeLocked(number, 0, func(t *Ticket) error {
			for of := range len(t.Trail) {
				t.sendResult(of, Unconfirmed, "")
			}
			return nil
		})
	}
}
