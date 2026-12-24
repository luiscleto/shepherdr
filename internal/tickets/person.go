package tickets

import (
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/luiscleto/shepherdr/internal/shares"
)

// Person is what the person may do, in the browser only. Nothing on the share
// socket reaches it.
type Person struct{ store *Store }

func (s *Store) Person() Person { return Person{store: s} }

var person = Who{Kind: ThePerson}

// Answer records the person's answer to the question as they saw it, at
// revision. The first answer stands. With nobody assigned, a choice or an
// approval finishes the ticket; otherwise it is Open for its assignee. Asking
// for changes always leaves it Open and needs a note. For the review of a task,
// approval finishes it, and asking for changes makes it Started again. Sent again
// with its key, an answer already made changes nothing. It wakes nobody, as the
// page of an older Shepherdr says.
func (p Person) Answer(number, revision int, answer Answer, key string) (Ticket, error) {
	ticket, _, err := p.answer(number, revision, answer, key, nil, nil)
	return ticket, err
}

// AnswerAndSave is Answer from a page that said what saving does: Save only types
// nothing anywhere, and an answer that can't be sent wakes the watchers.
func (p Person) AnswerAndSave(number, revision int, answer Answer, key string, saved Saved) (Ticket, error) {
	ticket, _, err := p.answer(number, revision, answer, key, nil, &saved)
	return ticket, err
}

// AnswerAndSend is Answer when the person also tapped to send it to the terminal
// that gets it, as AnswersTo says. of is the place in the trail that StartSend
// needs, or 0 when there is nothing to send, also because this answer was made
// before.
func (p Person) AnswerAndSend(number, revision int, answer Answer, key string, reply Reply) (ticket Ticket, of int, err error) {
	return p.answer(number, revision, answer, key, &reply, nil)
}

func (p Person) answer(number, revision int, answer Answer, key string, reply *Reply, saved *Saved) (ticket Ticket, of int, err error) {
	note, err := personText("the note", answer.Note)
	if err != nil {
		return Ticket{}, 0, err
	}
	answer.Note, answer.At = note, now()
	ticket, err = p.store.change(number, func(t *Ticket) error {
		if t.made(key) {
			return nil
		}
		if t.State != ForYou {
			if t.Answer != nil {
				return refuse(AlreadyAnswered, "#%d is already answered", number)
			}
			return refuse(WrongState, "#%d is %s", number, t.State.Label())
		}
		if t.Revision != revision {
			return refuse(Stale, "#%d has changed", number)
		}
		switch {
		case t.Kind == Decision && answer.Kind == Choice && slices.Contains(t.Options, answer.Option):
		case t.Kind != Decision && answer.Kind == Approved && answer.Option == "":
		case t.Kind != Decision && answer.Kind == Changes && answer.Option == "":
			if note == "" {
				return refuse(Invalid, "asking for changes needs a note")
			}
		default:
			return refuse(Invalid, "that isn't an answer to #%d", number)
		}
		if reply != nil {
			if err := reply.check(t, answer); err != nil {
				return err
			}
			of = len(t.Trail)
		}
		wakes := false
		if saved != nil {
			var err error
			if wakes, err = saved.wakes(); err != nil {
				return err
			}
		}
		t.Answer = &answer
		to := Finished
		switch {
		case t.Kind == Task && answer.Kind == Changes:
			to = Started
		case t.Kind != Task && (t.Assignee != nil || answer.Kind == Changes):
			to = Open
		}
		t.move(to, Entry{Who: person, What: Answered, Answer: &answer, Key: key, Send: reply != nil, Wakes: wakes})
		return nil
	})
	if err != nil {
		of = 0
	}
	return ticket, of, err
}

// NewTask is a task the person creates.
type NewTask struct {
	Title, Body string
	// Terminal is who it is for, picked from the live list and checked with
	// shares.Herdrs.AgentTerminal, and In the space it is in. Without one the
	// task is for the person, with Mine, or for nobody.
	Terminal *shares.Source
	In       *shares.Space
	Mine     bool
	// Space is the key of the space whose menu was used, or empty. The space of
	// its terminal comes first.
	Space string
	// Project is the ID of the one to put it in, or empty to follow its space.
	Project string
	// Key is the page's own, or empty. Sent again with it, the task already
	// created is the one returned.
	Key string
}

// Created is the ticket the person created with this key, if there is one.
func (p Person) Created(key string) (Ticket, bool) {
	p.store.mu.Lock()
	defer p.store.mu.Unlock()
	return p.store.created(key)
}

func (s *Store) created(key string) (Ticket, bool) {
	for _, ticket := range s.tickets {
		if key != "" && ticket.Trail[0].Key == key {
			return ticket, true
		}
	}
	return Ticket{}, false
}

// New creates a task.
func (p Person) New(task NewTask) (Ticket, error) {
	ticket, _, err := p.create(task, false, "")
	return ticket, err
}

// NewAndSend is New when the person also tapped to send AssignedLine to its
// terminal. of is as AnswerAndSend's. Without a terminal, unsent is why the one
// they picked is gone.
func (p Person) NewAndSend(task NewTask, unsent Unsent) (ticket Ticket, of int, err error) {
	return p.create(task, true, unsent)
}

func (p Person) create(task NewTask, send bool, unsent Unsent) (ticket Ticket, of int, err error) {
	title, err := checkLine("the title", task.Title, maxTitle)
	if err != nil {
		return Ticket{}, 0, err
	}
	body, err := personText("the details", task.Body)
	if err != nil {
		return Ticket{}, 0, err
	}
	s := p.store
	s.mu.Lock()
	defer s.mu.Unlock()
	if made, found := s.created(task.Key); found {
		return made, 0, nil
	}
	ticket = Ticket{AskedBy: person, Kind: Task, Title: title, Body: body, State: Open, Revision: 1}
	if task.Project != "" {
		if err := s.changeable(); err != nil {
			return Ticket{}, 0, err
		}
		if _, found := s.groups().Put(Ticket{Project: task.Project}); !found {
			return Ticket{}, 0, refuse(NotFound, "that project was deleted; pick another one")
		}
		ticket.Project = task.Project
	}
	space := s.adopt(task.In)
	if space == nil && task.Space != "" {
		if space = s.space(func(space *Space) bool { return space.Key == task.Space }); space == nil {
			return Ticket{}, 0, refuse(NotFound, "where you opened this has closed; try again")
		}
	}
	ticket.add(Entry{Who: person, What: Created, To: Open, Key: task.Key})
	if task.Terminal != nil {
		who := terminalWho(*task.Terminal)
		ticket.assign(&who, person)
		if send {
			of = len(ticket.Trail) - 1
			ticket.Trail[of].Send = true
		}
		if err := ticket.watch(*task.Terminal, WhyAssigned, Who{Kind: Shepherdr}); err != nil {
			return Ticket{}, 0, err
		}
	} else if task.Mine {
		ticket.assign(&person, person)
	}
	if unsent != "" {
		ticket.add(Entry{Who: Who{Kind: Shepherdr}, What: NotSent, Text: string(unsent)})
	}
	if ticket, err = s.create(ticket, space); err != nil {
		return Ticket{}, 0, err
	}
	return ticket, of, nil
}

// AssignToMe assigns the ticket to the person.
func (p Person) AssignToMe(number int) (Ticket, error) { return p.assign(number, &person) }

// AssignNobody leaves the ticket without an assignee.
func (p Person) AssignNobody(number int) (Ticket, error) { return p.assign(number, nil) }

// Assign assigns the ticket to a terminal picked from the live list, checked
// with shares.Herdrs.AgentTerminal. It watches from then on, even if the
// person removed it before.
func (p Person) Assign(number int, source shares.Source) (Ticket, error) {
	who := terminalWho(source)
	return p.assign(number, &who)
}

func (p Person) assign(number int, to *Who) (Ticket, error) {
	return p.store.change(number, func(t *Ticket) error {
		if err := unfinished(t); err != nil {
			return err
		}
		if to == nil && t.Assignee == nil || to != nil && t.Assignee != nil && t.Assignee.Who.is(*to) {
			return nil
		}
		t.assign(to, person)
		if to == nil || to.Terminal == nil {
			return nil
		}
		t.allow(*to.Terminal)
		return t.watch(*to.Terminal, WhyAssigned, Who{Kind: Shepherdr})
	})
}

// allow lets a terminal the person removed watch again.
func (t *Ticket) allow(source shares.Source) {
	t.Removed = slices.DeleteFunc(t.Removed, func(r shares.Source) bool { return SameTerminal(r, source) })
}

// AddWatcher adds a terminal picked from the live list, checked with
// shares.Herdrs.AgentTerminal.
func (p Person) AddWatcher(number int, source shares.Source) (Ticket, error) {
	return p.store.change(number, func(t *Ticket) error {
		// Another kind of agent in the same shell is that terminal too.
		if t.watching(source) {
			return refuse(Invalid, "That terminal already watches #%d.", number)
		}
		t.allow(source)
		return t.watch(source, WhyPerson, person)
	})
}

// RemoveWatcher removes the watcher with this Handle. It can't
// add itself again.
func (p Person) RemoveWatcher(number int, handle string) (Ticket, error) {
	return p.store.change(number, func(t *Ticket) error {
		index := slices.IndexFunc(t.Watchers, func(w Watcher) bool { return Handle(w.Terminal) == handle })
		if index < 0 {
			return refuse(NotFound, "that terminal isn't watching #%d", number)
		}
		source := t.Watchers[index].Terminal
		t.unwatch(source, person, WatcherRemoved)
		t.Removed = append(t.Removed, source)
		return nil
	})
}

// Comment adds the person's words to the trail, once for each key.
func (p Person) Comment(number int, text, key string) (Ticket, error) {
	add, err := comment(person, text, key)
	if err != nil {
		return Ticket{}, err
	}
	return p.store.change(number, add)
}

// Finish completes a ticket. One that waits for the person's answer is
// answered or dropped instead, so a finished question always has its answer.
func (p Person) Finish(number int) (Ticket, error) {
	return p.store.change(number, func(t *Ticket) error {
		if err := unfinished(t); err != nil {
			return err
		}
		if t.State == ForYou {
			return refuse(WrongState, "#%d needs an answer; answer it or drop it", number)
		}
		t.move(Finished, Entry{Who: person, What: FinishedIt})
		return nil
	})
}

// Drop says the ticket won't be done.
func (p Person) Drop(number int) (Ticket, error) {
	return p.store.change(number, func(t *Ticket) error {
		if err := unfinished(t); err != nil {
			return err
		}
		t.move(Dropped, Entry{Who: person, What: DroppedIt})
		return nil
	})
}

// Delete removes a ticket with its trail. Its number is never used again, and
// its shared files stay.
func (p Person) Delete(number int) error {
	s := p.store
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.get(number); err != nil {
		return err
	}
	if err := s.root.Remove(fileName(number)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("delete ticket #%d: %w", number, err)
	}
	delete(s.tickets, number)
	for _, waker := range s.wakers {
		if slices.Contains(waker.numbers, number) {
			waker.end(number, "") // no trail is left to say why
		}
	}
	for send := range s.sends {
		if send.number == number {
			send.stop()
		}
	}
	s.tidySpaces()
	s.announce()
	return shares.SyncDirectory(s.root, ".")
}
