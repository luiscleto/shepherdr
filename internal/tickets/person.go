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
// for changes always leaves it Open and needs a note.
func (p Person) Answer(number, revision int, answer Answer) (Ticket, error) {
	note, err := personText("the note", answer.Note)
	if err != nil {
		return Ticket{}, err
	}
	answer.Note, answer.At = note, now()
	return p.store.change(number, func(t *Ticket) error {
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
		case t.Kind == Review && answer.Kind == Approved && answer.Option == "":
		case t.Kind == Review && answer.Kind == Changes && answer.Option == "":
			if note == "" {
				return refuse(Invalid, "asking for changes needs a note")
			}
		default:
			return refuse(Invalid, "that isn't an answer to #%d", number)
		}
		t.Answer = &answer
		to := Finished
		if t.Assignee != nil || answer.Kind == Changes {
			to = Open
		}
		t.move(to, Entry{Who: person, What: Answered, Answer: &answer})
		return nil
	})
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
	t.Removed = slices.DeleteFunc(t.Removed, func(r shares.Source) bool { return r.Key() == source.Key() })
}

// AddWatcher adds a terminal picked from the live list, checked with
// shares.Herdrs.AgentTerminal.
func (p Person) AddWatcher(number int, source shares.Source) (Ticket, error) {
	return p.store.change(number, func(t *Ticket) error {
		t.allow(source)
		return t.watch(source, WhyPerson, person)
	})
}

// RemoveWatcher removes the watcher with this shares.Source handle. It can't
// add itself again.
func (p Person) RemoveWatcher(number int, handle string) (Ticket, error) {
	return p.store.change(number, func(t *Ticket) error {
		index := slices.IndexFunc(t.Watchers, func(w Watcher) bool { return w.Terminal.Handle() == handle })
		if index < 0 {
			return refuse(NotFound, "that terminal isn't watching #%d", number)
		}
		source := t.Watchers[index].Terminal
		t.unwatch(source, person, WatcherRemoved)
		t.Removed = append(t.Removed, source)
		return nil
	})
}

// Comment adds the person's words to the trail.
func (p Person) Comment(number int, text string) (Ticket, error) {
	add, err := comment(person, text)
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
	s.tidySpaces()
	s.announce()
	return shares.SyncDirectory(s.root, ".")
}
