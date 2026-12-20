package tickets

import (
	"slices"
	"strings"

	"github.com/luiscleto/shepherdr/internal/shares"
)

// Agent is what one caller on the share socket may do. It acts only as its own
// checked terminal, and it can't answer.
type Agent struct {
	store *Store
	who   Who
	space *shares.Space
}

// Agent is the caller from a checked terminal, or with nil Outside Herdr.
func (s *Store) Agent(source *shares.Source) Agent {
	return Agent{store: s, who: sourceWho(source)}
}

// In is the same caller in the space its terminal is in, nil for none.
func (a Agent) In(space *shares.Space) Agent {
	if a.who.Terminal != nil {
		a.space = space
	}
	return a
}

// unanswered refuses another question from a caller with too many waiting.
func (a Agent) unanswered() error {
	count := 0
	for _, ticket := range a.store.tickets {
		if ticket.State == ForYou && ticket.AnswersTo().is(a.who) {
			count++
		}
	}
	if count < maxUnanswered {
		return nil
	}
	return refuse(Full, "%d questions from %s are waiting for the person, the most there can be; wait for answers or drop one", count, a.place())
}

// Ask opens a ticket with a question for the person.
func (a Agent) Ask(question Question) (Ticket, error) {
	question, err := question.Check()
	if err != nil {
		return Ticket{}, err
	}
	if question.Title == nil {
		return Ticket{}, refuse(Invalid, "a question needs a title")
	}
	if !question.Review && question.Options == nil {
		return Ticket{}, refuse(Invalid, "give %d to %d options, or ask for a review", minOptions, maxOptions)
	}
	ticket := Ticket{AskedBy: a.who, Kind: Review, Title: *question.Title, Options: question.Options, Revision: 1}
	if !question.Review {
		ticket.Kind = Decision
	}
	if question.Body != nil {
		ticket.Body = *question.Body
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	if err := a.unanswered(); err != nil {
		return Ticket{}, err
	}
	if question.Project != nil {
		project, err := a.choose(*question.Project)
		if err != nil {
			return Ticket{}, err
		}
		ticket.Project = project.ID
	}
	ticket.State = ForYou
	ticket.add(Entry{Who: a.who, What: Asked, To: ForYou})
	if a.who.Terminal != nil {
		if err := ticket.watch(*a.who.Terminal, WhyAsked, Who{Kind: Shepherdr}); err != nil {
			return Ticket{}, err
		}
	}
	return a.store.create(ticket, a.store.adopt(a.space))
}

// For is who an agent assigns its new task to.
type For string

const (
	ForNobody    For = ""
	ForItself    For = "me"
	ForThePerson For = "you"
)

// New creates a task, for the caller's own terminal, the person or nobody.
func (a Agent) New(task Question, to For) (Ticket, error) { return a.newTask(task, to, nil, nil) }

// newTask is New, also for another terminal, checked with
// shares.Herdrs.AgentByID, and waiting on other tickets.
func (a Agent) newTask(task Question, to For, terminal *shares.Source, waitsOn []int) (Ticket, error) {
	task, err := task.Check()
	if err != nil {
		return Ticket{}, err
	}
	switch {
	case task.Title == nil:
		return Ticket{}, refuse(Invalid, "a task needs a title")
	case task.Review || task.Options != nil:
		return Ticket{}, refuse(Invalid, "a task has no options and no review; use shepherdr ticket ask")
	case to != ForNobody && to != ForItself && to != ForThePerson:
		return Ticket{}, refuse(NotAllowed, "a new task can be for me, you or a terminal's ID")
	}
	if len(waitsOn) > 0 {
		if _, err := a.itself(cantLink); err != nil {
			return Ticket{}, err
		}
	}
	if to == ForItself {
		if _, err := a.itself("the task can't be for it; leave out --for, or use --for you"); err != nil {
			return Ticket{}, err
		}
	}
	ticket := Ticket{AskedBy: a.who, Kind: Task, Title: *task.Title, State: Open, Revision: 1}
	if task.Body != nil {
		ticket.Body = *task.Body
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	if terminal != nil {
		if err := a.mayAssignOthers(); err != nil {
			return Ticket{}, err
		}
	}
	if err := a.unfinishedTasks(); err != nil {
		return Ticket{}, err
	}
	if task.Project != nil {
		project, err := a.choose(*task.Project)
		if err != nil {
			return Ticket{}, err
		}
		ticket.Project = project.ID
	}
	ticket.add(Entry{Who: a.who, What: Created, To: Open})
	if a.who.Terminal != nil {
		if err := ticket.watch(*a.who.Terminal, WhyAsked, Who{Kind: Shepherdr}); err != nil {
			return Ticket{}, err
		}
	}
	switch to {
	case ForItself:
		ticket.assign(&a.who, a.who)
	case ForThePerson:
		ticket.assign(&person, a.who)
	}
	if terminal != nil {
		if err := ticket.handTo(*terminal, a.who); err != nil {
			return Ticket{}, err
		}
	}
	if err := a.store.waitOn(&ticket, waitsOn, a.who); err != nil {
		return Ticket{}, err
	}
	if a.store.waking != nil {
		ticket.queueWakes(ticket.Trail)
	}
	return a.store.create(ticket, a.store.adopt(a.space))
}

// unfinishedTasks refuses another task from a caller with too many of them.
func (a Agent) unfinishedTasks() error {
	count := 0
	for _, ticket := range a.store.tickets {
		if ticket.Kind == Task && !ticket.State.Over() && ticket.AskedBy.is(a.who) {
			count++
		}
	}
	if count < maxUnfinished {
		return nil
	}
	return refuse(Full, "%d tasks created from %s aren't finished, the most there can be; finish or drop one first", count, a.place())
}

func (a Agent) place() string {
	if a.who.Kind == Outside {
		return "outside Herdr"
	}
	return "this terminal"
}

// mine refuses a change to a question somebody else asked, or one that is
// settled.
func (a Agent) mine(t *Ticket, action string) error {
	if !t.AskedBy.is(a.who) {
		return refuse(NotAllowed, "only the terminal that asked #%d can %s it", t.Number, action)
	}
	if t.State.Over() {
		return refuse(WrongState, "#%d is %s; open a new ticket", t.Number, t.State.Label())
	}
	if !t.undecided() {
		return refuse(WrongState, "the person already answered #%d; open a new ticket", t.Number)
	}
	return nil
}

// addTo is a change the caller could repeat without end, so it is refused once
// the ticket is as large as agents may make it. Starting, finishing, giving
// up, withdrawing, no longer watching and linking one of its few files still
// work, so a full ticket can be settled.
func (a Agent) addTo(number int, apply func(*Ticket) error) (Ticket, error) {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	return a.store.changeLocked(number, maxSize, apply)
}

// AskAgain changes a question still waiting for the person, or asks again
// once the person asked for changes. Fields left nil stay as they are. For a
// task it asks for a review.
func (a Agent) AskAgain(number int, question Question) (Ticket, error) {
	question, err := question.Check()
	if err != nil {
		return Ticket{}, err
	}
	if question.Project != nil {
		return Ticket{}, refuse(NotAllowed, "only the person can move a ticket to another project; leave out --project")
	}
	return a.addTo(number, func(t *Ticket) error {
		if t.Kind == Task {
			return a.askReview(t, question)
		}
		if err := a.mine(t, "change"); err != nil {
			return err
		}
		var parts []string
		set := func(part string, field *string, value *string) {
			if value != nil && *value != *field {
				*field = *value
				parts = append(parts, part)
			}
		}
		set("title", &t.Title, question.Title)
		set("body", &t.Body, question.Body)
		if question.Review && t.Kind != Review {
			t.Kind, t.Options = Review, nil
			parts = append(parts, "options")
		}
		if question.Options != nil && !slices.Equal(question.Options, t.Options) {
			t.Kind, t.Options = Decision, question.Options
			parts = append(parts, "options")
		}
		changed := strings.Join(parts, ", ")
		if t.State == ForYou {
			if changed == "" {
				return refuse(Invalid, "#%d is already waiting for the person, and nothing in it changed", number)
			}
			t.Revision++
			t.add(Entry{Who: a.who, What: QuestionChanged, Text: changed})
			return nil
		}
		if err := a.unanswered(); err != nil {
			return err
		}
		t.Answer = nil
		t.Revision++
		t.move(ForYou, Entry{Who: a.who, What: AskedAgain, Text: changed})
		return nil
	})
}

// Drop withdraws the caller's own question, or its own task until somebody else
// has started it.
func (a Agent) Drop(number int) (Ticket, error) {
	return a.store.change(number, func(t *Ticket) error {
		if t.Kind == Task {
			if err := a.canDropTask(t); err != nil {
				return err
			}
		} else if err := a.mine(t, "withdraw"); err != nil {
			return err
		}
		t.move(Dropped, Entry{Who: a.who, What: DroppedIt})
		return nil
	})
}

func (a Agent) canDropTask(t *Ticket) error {
	if !t.AskedBy.is(a.who) {
		return refuse(NotAllowed, "only the terminal that created #%d, or the person, can drop it", t.Number)
	}
	if slices.ContainsFunc(t.Trail, func(entry Entry) bool { return entry.What == StartedIt && !entry.Who.is(a.who) }) {
		return refuse(NotAllowed, "somebody else has started #%d, so only the person can drop it", t.Number)
	}
	return unfinished(t)
}

// Comment adds the caller's words to the trail.
func (a Agent) Comment(number int, text string) (Ticket, error) {
	add, err := comment(a.who, text, "")
	if err != nil {
		return Ticket{}, err
	}
	return a.addTo(number, add)
}

// comment is the change that adds who's words to a trail, once for each key.
func comment(who Who, text, key string) (func(*Ticket) error, error) {
	clean := cleanText
	if who.Kind == ThePerson {
		clean = personText
	}
	text, err := clean("the comment", text)
	if err != nil {
		return nil, err
	}
	if text == "" {
		return nil, refuse(Invalid, "the comment is empty")
	}
	return func(t *Ticket) error {
		if !t.made(key) {
			t.add(Entry{Who: who, What: Commented, Text: text, Key: key})
		}
		return nil
	}, nil
}

// itself is the caller's checked terminal, or a refusal without one.
func (a Agent) itself(so string) (shares.Source, error) {
	if a.who.Terminal == nil {
		return shares.Source{}, refuse(NotAllowed, "Shepherdr can't tell which terminal this is, so %s", so)
	}
	return *a.who.Terminal, nil
}

// Watch adds the caller's own terminal to the watchers.
func (a Agent) Watch(number int) (Ticket, error) {
	source, err := a.itself("it can't watch; use shepherdr ticket wait " + itoa(number) + " --change instead")
	if err != nil {
		return Ticket{}, err
	}
	return a.addTo(number, func(t *Ticket) error {
		if t.removed(source) {
			return refuse(NotAllowed, "the person removed this terminal from #%d's watchers, and only they can add it back", number)
		}
		return t.watch(source, WhyItself, a.who)
	})
}

// Unwatch ends the caller's own watch.
func (a Agent) Unwatch(number int) (Ticket, error) {
	source, err := a.itself("it isn't watching")
	if err != nil {
		return Ticket{}, err
	}
	return a.store.change(number, func(t *Ticket) error {
		if t.watching(source) {
			t.unwatch(source, a.who, Unwatched)
		}
		return nil
	})
}

// Watching is every ticket the caller's terminal watches.
func (a Agent) Watching() ([]Ticket, error) {
	source, err := a.itself("it isn't watching anything; use shepherdr ticket list")
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(a.store.List(), func(t Ticket) bool { return !t.watching(source) }), nil
}

// assignee reports whether the ticket is the caller's.
func (a Agent) assignee(t *Ticket) bool { return t.Assignee != nil && t.Assignee.Who.is(a.who) }

// Take assigns the caller's own terminal a ticket it may assign.
func (a Agent) Take(number int) (Ticket, error) {
	source, err := a.itself("the ticket can't be assigned to it")
	if err != nil {
		return Ticket{}, err
	}
	return a.addTo(number, func(t *Ticket) error {
		if a.assignee(t) {
			return nil
		}
		if err := a.mayAssign(t); err != nil {
			return err
		}
		t.assign(&a.who, a.who)
		if t.removed(source) {
			return nil
		}
		return t.watch(source, WhyAssigned, Who{Kind: Shepherdr})
	})
}

// GiveToPerson assigns the person a ticket the caller may assign.
func (a Agent) GiveToPerson(number int) (Ticket, error) {
	return a.store.change(number, func(t *Ticket) error {
		if t.Assignee != nil && t.Assignee.Who.Kind == ThePerson {
			return nil
		}
		if err := a.mayAssign(t); err != nil {
			return err
		}
		t.assign(&Who{Kind: ThePerson}, a.who)
		return nil
	})
}

// GiveUp leaves the caller's own ticket assigned to nobody, or one the caller
// created whose terminal closed.
func (a Agent) GiveUp(number int) (Ticket, error) {
	return a.store.change(number, func(t *Ticket) error {
		if t.Assignee != nil && !a.assignee(t) && a.created(t) {
			return a.free(t)
		}
		if err := a.own(t, "give it up"); err != nil {
			return err
		}
		t.assign(nil, a.who)
		return nil
	})
}

func unfinished(t *Ticket) error {
	if t.State.Over() {
		return refuse(WrongState, "#%d is %s", t.Number, t.State.Label())
	}
	return nil
}

func (a Agent) own(t *Ticket, action string) error {
	if !a.assignee(t) {
		return refuse(NotAllowed, "#%d isn't assigned to this terminal, and only its assignee can %s", t.Number, action)
	}
	return unfinished(t)
}

// Start says the caller is on its ticket, again if it was paused. It takes back a
// review the caller waits for.
func (a Agent) Start(number int) (Ticket, error) {
	return a.store.change(number, func(t *Ticket) error {
		if err := a.own(t, "start it"); err != nil {
			return err
		}
		switch {
		case t.State == ForYou && t.Kind == Task:
			t.move(Started, Entry{Who: a.who, What: ReviewWithdrawn})
		case t.State == ForYou:
			return refuse(WrongState, "#%d is waiting for the person's answer", number)
		case t.State != Started:
			t.move(Started, Entry{Who: a.who, What: StartedIt})
		}
		return nil
	})
}

// Finish completes the caller's ticket, never while it waits for the person.
func (a Agent) Finish(number int) (Ticket, error) {
	return a.store.change(number, func(t *Ticket) error {
		if err := a.own(t, "finish it"); err != nil {
			return err
		}
		if t.State == ForYou {
			return refuse(WrongState, "#%d is waiting for the person's answer", number)
		}
		t.move(Finished, Entry{Who: a.who, What: FinishedIt})
		return nil
	})
}

// canLink refuses a file before its bytes are stored.
func (a Agent) canLink(t *Ticket) error {
	if len(t.Files) >= maxFiles {
		return refuse(Full, "#%d already has %d files, the most a ticket can have", t.Number, maxFiles)
	}
	return nil
}

// LinkFile adds a file the caller just shared.
func (a Agent) LinkFile(number int, record shares.Record) (Ticket, error) {
	return a.store.change(number, func(t *Ticket) error {
		if err := a.canLink(t); err != nil {
			return err
		}
		t.link(record, a.who)
		return nil
	})
}
