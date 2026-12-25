// Package tickets keeps the questions agents ask the person with `shepherdr
// ticket`, and the tasks both create: one owner-only file per ticket, holding
// the ticket and its trail.
// Agent holds what a caller on the share socket may do and Person what the
// person may do in the browser, so an agent has no way to answer.
package tickets

import (
	"slices"
	"time"

	"github.com/luiscleto/shepherdr/internal/shares"
)

// State is where a ticket stands. These are never Herdr's status words.
type State string

const (
	Open    State = "open"
	Started State = "started"
	// Paused is a task its assignee keeps but isn't working on.
	Paused   State = "paused"
	ForYou   State = "for_you"
	Finished State = "finished"
	Dropped  State = "dropped"
)

// Label is the state as Shepherdr shows it.
func (s State) Label() string {
	switch s {
	case Open:
		return "Open"
	case Started:
		return "Started"
	case Paused:
		return "Paused"
	case ForYou:
		return "For you"
	case Finished:
		return "Finished"
	case Dropped:
		return "Dropped"
	}
	return ""
}

// Over reports a state nothing follows.
func (s State) Over() bool { return s == Finished || s == Dropped }

// Kind is what the ticket asks for.
type Kind string

const (
	Decision Kind = "decision"
	Review   Kind = "review"
	// Task is something to do, without options. It is For you only while its
	// assignee waits for a review of it.
	Task Kind = "task"
)

type WhoKind string

const (
	Terminal WhoKind = "terminal"
	// Outside is Outside Herdr: a caller without a checked terminal. Two of
	// them can't be told apart.
	Outside WhoKind = "outside"
	// ThePerson is whoever uses the browser, shown there as You.
	ThePerson WhoKind = "person"
	// Shepherdr is what it does by itself, such as ending the watch of a
	// terminal that closed.
	Shepherdr WhoKind = "shepherdr"
)

// Who did something, or is assigned.
type Who struct {
	Kind WhoKind `json:"kind"`
	// Terminal is the checked terminal, with its labels from that moment.
	Terminal *shares.Source `json:"terminal,omitempty"`
}

func terminalWho(source shares.Source) Who { return Who{Kind: Terminal, Terminal: &source} }

// sourceWho is a checked terminal, or with nil Outside Herdr.
func sourceWho(source *shares.Source) Who {
	if source == nil {
		return Who{Kind: Outside}
	}
	return terminalWho(*source)
}

// is reports the same terminal, or the same kind of caller.
func (w Who) is(other Who) bool {
	if w.Kind != other.Kind {
		return false
	}
	return w.Kind != Terminal || SameTerminal(*w.Terminal, *other.Terminal)
}

// Name is w as --json and refusals have it, which names shortens for the text
// agents read: the person, Outside Herdr, Shepherdr, or for a terminal, terminal
// "lantern / art · claude-code". An agent can choose
// its space, folder and tab names, so only a terminal has the first word and
// the quotes, and no name can close them. It is one line.
func (w Who) Name() string {
	switch w.Kind {
	case Terminal:
		name := w.Terminal.Place
		if w.Terminal.Tab != "" {
			name += " / " + w.Terminal.Tab
		}
		if w.Terminal.Agent != "" {
			name += " · " + w.Terminal.Agent
		}
		return "terminal " + quoted(plainLine(name))
	case ThePerson:
		return "the person"
	case Shepherdr:
		return "Shepherdr"
	}
	return "Outside Herdr"
}

type Assignee struct {
	Who Who       `json:"who"`
	By  Who       `json:"by"`
	At  time.Time `json:"at"`
}

// Why a terminal watches.
type Why string

const (
	WhyAsked    Why = "asked"
	WhyAssigned Why = "assigned"
	WhyItself   Why = "itself"
	WhyPerson   Why = "person"
	// WhyMoved is a watch that came with a move: the terminal holds the roles of
	// one that closed, and wrote nothing itself.
	WhyMoved Why = "moved"
)

type Watcher struct {
	Terminal shares.Source `json:"terminal"`
	Why      Why           `json:"why"`
	Since    time.Time     `json:"since"`
}

type AnswerKind string

const (
	Choice   AnswerKind = "choice"
	Approved AnswerKind = "approved"
	Changes  AnswerKind = "changes"
)

// Answer is the person's answer. Option is the chosen label of a decision.
type Answer struct {
	Kind   AnswerKind `json:"kind"`
	Option string     `json:"option,omitempty"`
	Note   string     `json:"note,omitempty"`
	At     time.Time  `json:"at"`
}

// Asking is a task's assignee asking the person to review it.
type Asking struct {
	// By is the exact terminal that asked, and the only one that gets the answer.
	By Who       `json:"by"`
	At time.Time `json:"at"`
	// Text says what to look at.
	Text string `json:"text,omitempty"`
}

// File is a linked shared file. Its name, size and kind stay when the shared
// file is deleted.
type File struct {
	ShareID string      `json:"share_id"`
	Name    string      `json:"name"`
	Size    int64       `json:"size"`
	Kind    shares.Kind `json:"kind"`
	By      Who         `json:"by"`
}

// What a trail entry says happened.
type What string

const (
	// Created starts a task's trail, as Asked starts a question's.
	Created         What = "created"
	Asked           What = "asked"
	QuestionChanged What = "question_changed"
	AskedAgain      What = "asked_again"
	Answered        What = "answered"
	// ReviewAsked and ReviewWithdrawn are for the review of a task.
	ReviewAsked     What = "review_asked"
	ReviewWithdrawn What = "review_withdrawn"
	TaskChanged     What = "task_changed"
	Commented       What = "commented"
	FileLinked      What = "file_linked"
	Assigned        What = "assigned" // Whom is nil for nobody
	StartedIt       What = "started"  // again, when From is Paused
	PausedIt        What = "paused"
	FinishedIt      What = "finished"
	DroppedIt       What = "dropped"
	Watched         What = "watched"
	Unwatched       What = "unwatched"
	WatcherRemoved  What = "watcher_removed"
	WatcherClosed   What = "watcher_closed"
	// Moved is the person putting the ticket in a project, named by Text, or
	// without Text letting it follow its space again.
	Moved What = "moved"
	// TerminalMoved is the person giving Whom every role on the ticket that Was, a
	// terminal that closed, held.
	TerminalMoved What = "terminal_moved"
	// Sent, NotSent and Unconfirmed say how typing an answer, or the line about
	// a new task, into Whom's terminal went. Text is why it wasn't typed.
	Sent        What = "sent"
	NotSent     What = "not_sent"
	Unconfirmed What = "unconfirmed"
	// Woke, NotWoken and WakeUnconfirmed say how waking Whom, a watcher, went.
	// Text is why not.
	Woke            What = "woke"
	NotWoken        What = "not_woken"
	WakeUnconfirmed What = "wake_unconfirmed"
	// WaitsOn and WaitsOnRemoved are a task's link to another ticket, named by
	// Entry.Ticket.
	WaitsOn        What = "waits_on"
	WaitsOnRemoved What = "waits_on_removed"
	// Unblocked says Who finished or dropped Entry.Ticket, the last ticket this
	// one waited on. Text is that ticket's state.
	Unblocked What = "unblocked"
)

// Entry is one line of the trail. Entries are only ever added.
type Entry struct {
	At   time.Time `json:"at"`
	Who  Who       `json:"who"`
	What What      `json:"what"`
	// From and To are the states, when the entry changed it.
	From State `json:"from,omitempty"`
	To   State `json:"to,omitempty"`
	// Whom is the assignee or watcher the entry is about.
	Whom *Who `json:"whom,omitempty"`
	// Was is the terminal that closed, whose roles a TerminalMoved gave to Whom.
	// Shepherdr v0.10.1 doesn't read a ticket with it and leaves its file alone.
	Was *Who `json:"was,omitempty"`
	// Text is the comment, the linked file's name, the parts of a question or
	// task that changed, why a terminal started to watch, why nothing was typed, or
	// UnsentClosed when the ticket was left to nobody because its terminal closed.
	Text   string  `json:"text,omitempty"`
	Answer *Answer `json:"answer,omitempty"`
	// Ticket is the other ticket a link is about.
	Ticket int `json:"ticket,omitempty"`
	// Key is the page's own for what the person created, answered or commented.
	// Sent again with the same key, because no reply came, it isn't made twice.
	Key string `json:"key,omitempty"`
	// Send says the person also chose to send this, an answer or the assignment
	// of a new task. A later entry says how that went, with Of.
	Send bool `json:"send,omitempty"`
	// Of is the place in the trail of the entry with Send that this one is about.
	Of int `json:"of,omitempty"`
	// Wakes says an answer that is only saved wakes the watchers, because it
	// couldn't be sent. Only the change that adds it reads it, so it isn't kept.
	Wakes bool `json:"-"`
	// ByPerson says a wake was for the person's own change. It doesn't count as
	// one of maxWakes.
	ByPerson bool `json:"by_person,omitempty"`
}

// Ticket is one ticket with its trail. The store replaces a ticket as a whole
// and never changes one it handed out; treat it as read-only.
type Ticket struct {
	Version int `json:"version"`
	Number  int `json:"number"`
	// Space is the key of the space it belongs to, or empty. It never changes.
	Space string `json:"space,omitempty"`
	// Project is the ID of the one project it was put in. Without one, or once
	// that project is deleted, it follows its space.
	Project string `json:"project,omitempty"`
	Kind    Kind   `json:"kind"`
	Title   string `json:"title"`
	Body    string `json:"body,omitempty"`
	State   State  `json:"state"`
	// AskedBy is who asked the question or created the task.
	AskedBy  Who             `json:"asked_by"`
	Assignee *Assignee       `json:"assignee,omitempty"`
	Watchers []Watcher       `json:"watchers,omitempty"`
	Removed  []shares.Source `json:"removed,omitempty"`
	// Wakes are the watchers to wake, once their agents' status allows it.
	Wakes   []Wake   `json:"wakes,omitempty"`
	Options []string `json:"options,omitempty"`
	// Review is the review of a task that its assignee asked for last. It stays
	// with its answer, and ends without one when it is taken back, or the task is
	// dropped or assigned to somebody else.
	Review *Asking `json:"review,omitempty"`
	// Answer is the answer to the question, or to Review, as it stands now. Asking
	// again clears it; the trail keeps every answer.
	Answer *Answer `json:"answer,omitempty"`
	Files  []File  `json:"files,omitempty"`
	// WaitsOn are the numbers of the tickets a task waits on, lowest first. One of
	// them may be over or deleted; Links says which still matter.
	WaitsOn []int `json:"waits_on,omitempty"`
	// Revision goes up whenever the question or task, its options or files change,
	// and when a review is asked for.
	Revision int     `json:"revision"`
	Trail    []Entry `json:"trail"`
}

// Full reports a ticket agents may not have room to ask on again: less is left
// than a question of the largest size can take.
func (t Ticket) Full() bool {
	data, err := encode(t)
	return err != nil || len(data)+2*maxText > maxSize
}

// Rounds says in which round each of the ticket's files was linked. A round ends
// whenever the person answers or comments. A file is linked only once, with one
// line in the trail, so the lines match the files by their order, never by name,
// which every version of a picture may share. If they don't line up, all files
// are in one round.
func (t Ticket) Rounds() []int {
	round, rounds := 0, make([]int, 0, len(t.Files))
	for _, entry := range t.Trail {
		if entry.What == FileLinked {
			rounds = append(rounds, round)
		} else if entry.Who.Kind == ThePerson && (entry.What == Answered || entry.What == Commented) {
			round++
		}
	}
	if len(rounds) != len(t.Files) {
		return make([]int, len(t.Files))
	}
	return rounds
}

func (t Ticket) clone() Ticket {
	t.Watchers = slices.Clone(t.Watchers)
	t.Removed = slices.Clone(t.Removed)
	t.Wakes = slices.Clone(t.Wakes)
	t.Options = slices.Clone(t.Options)
	t.Files = slices.Clone(t.Files)
	t.WaitsOn = slices.Clone(t.WaitsOn)
	t.Trail = slices.Clone(t.Trail)
	return t
}

// changed is when the ticket last changed. Waking a watcher doesn't count.
func (t Ticket) changed() time.Time {
	for _, entry := range slices.Backward(t.Trail) {
		if !entry.aboutWaking() {
			return entry.At
		}
	}
	return t.Trail[0].At
}

// made reports a change with this key that the trail already has.
func (t *Ticket) made(key string) bool {
	return key != "" && slices.ContainsFunc(t.Trail, func(entry Entry) bool { return entry.Key == key })
}

func (t *Ticket) add(entry Entry) {
	entry.At = now()
	t.Trail = append(t.Trail, entry)
}

// move adds entry with the change to state, if it is one.
func (t *Ticket) move(to State, entry Entry) {
	if t.State == ForYou && to != ForYou && entry.What != Answered {
		t.Review = nil
	}
	if t.State != to {
		entry.From, entry.To = t.State, to
		t.State = to
	}
	t.add(entry)
}

// undecided reports a question its asker may still change or withdraw: one
// the person hasn't answered, or answered by asking for changes.
func (t *Ticket) undecided() bool {
	return t.State == ForYou || !t.State.Over() && t.Answer != nil && t.Answer.Kind == Changes
}

func (t *Ticket) watching(source shares.Source) bool {
	return slices.ContainsFunc(t.Watchers, func(w Watcher) bool { return SameTerminal(w.Terminal, source) })
}

func (t *Ticket) removed(source shares.Source) bool {
	return slices.ContainsFunc(t.Removed, func(r shares.Source) bool { return SameTerminal(r, source) })
}

func (t *Ticket) assignedTo(source shares.Source) bool {
	return t.Assignee != nil && t.Assignee.Who.is(terminalWho(source))
}

// watch adds a watcher. The assignee always fits; the limit is for the rest.
// A former assignee keeps watching, so reassigning a full ticket can leave it
// over the limit, and then nobody else can join.
func (t *Ticket) watch(source shares.Source, why Why, by Who) error {
	if t.watching(source) {
		return nil
	}
	if !t.assignedTo(source) {
		others := 0
		for _, watcher := range t.Watchers {
			if !t.assignedTo(watcher.Terminal) {
				others++
			}
		}
		if others >= maxWatchers {
			return refuse(Full, "#%d already has %d watchers besides its assignee, the most a ticket can have", t.Number, others)
		}
	}
	t.Watchers = append(t.Watchers, Watcher{Terminal: source, Why: why, Since: now()})
	whom := terminalWho(source)
	t.add(Entry{Who: by, What: Watched, Whom: &whom, Text: string(why)})
	return nil
}

// unwatch ends a watch, and with it every wake that waits for that terminal,
// also one for another kind of agent in the same process.
func (t *Ticket) unwatch(source shares.Source, by Who, what What) {
	for _, wake := range slices.Clone(t.Wakes) {
		if !wake.Tried && SameTerminal(wake.Terminal, source) && what == WatcherClosed {
			t.wakeResult(wake.Terminal, false, NotWoken, UnsentClosed)
		}
	}
	t.Wakes = slices.DeleteFunc(t.Wakes, func(w Wake) bool { return !w.Tried && SameTerminal(w.Terminal, source) })
	t.Watchers = slices.DeleteFunc(t.Watchers, func(w Watcher) bool { return SameTerminal(w.Terminal, source) })
	whom := terminalWho(source)
	t.add(Entry{Who: by, What: what, Whom: &whom})
}

// assign sets or, with nil, clears the assignee. A started or paused ticket, or a
// task that waits for a review, goes back to Open: the new assignee hasn't started.
func (t *Ticket) assign(to *Who, by Who) { t.assignWith(to, Entry{Who: by}) }

func (t *Ticket) assignWith(to *Who, entry Entry) {
	t.Assignee = nil
	if to != nil {
		t.Assignee = &Assignee{Who: *to, By: entry.Who, At: now()}
	}
	state := t.State
	if state == Started || state == Paused || t.Kind == Task && state == ForYou {
		state = Open
	}
	entry.What, entry.Whom = Assigned, to
	t.move(state, entry)
}

func now() time.Time { return time.Now().UTC().Truncate(time.Millisecond) }
