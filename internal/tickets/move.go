package tickets

import (
	"slices"

	"github.com/luiscleto/shepherdr/internal/shares"
)

// The person can give the unfinished tickets of a terminal that closed for good
// to a live terminal they pick (docs/move-tickets-proposal.md). Only the roles
// the closed terminal held move; everything else on the ticket stays. Nothing on
// the share socket reaches this.

// Skip is why a ticket the person was shown didn't move.
type Skip string

const (
	SkipFinished Skip = "finished"
	SkipDropped  Skip = "dropped"
	SkipDeleted  Skip = "deleted"
	// SkipChanged is a ticket in which the closed terminal holds no role any more.
	SkipChanged Skip = "changed"
)

// Skipped is a ticket that didn't move, and why.
type Skipped struct {
	Number int
	Why    Skip
}

// TerminalMove is what the person saw when they tapped to move: the closed
// terminal by its Handle, the terminal they picked, read fresh with an agent in
// it, and the tickets that were listed. Key is the page's own; sent again with
// it, nothing moves twice.
type TerminalMove struct {
	Gone    string
	To      shares.Source
	Numbers []int
	Key     string
}

// MoveResult says which tickets moved and which didn't. Already says none moved
// because another move of these tickets came first: nothing is left, even if
// some of the others finished meanwhile.
type MoveResult struct {
	Moved   []int
	Skipped []Skipped
	Already bool
}

// roles are the places on a ticket where a terminal can hold it.
func (t *Ticket) roles() []*Who {
	roles := []*Who{&t.AskedBy}
	if t.Review != nil {
		roles = append(roles, &t.Review.By)
	}
	if t.Assignee != nil {
		roles = append(roles, &t.Assignee.Who)
	}
	return roles
}

// holds is the first record of the terminal with this Handle among the roles of
// an unfinished ticket.
func (t *Ticket) holds(handle string) (shares.Source, bool) {
	if t.State.Over() {
		return shares.Source{}, false
	}
	for _, role := range t.roles() {
		if role.Terminal != nil && Handle(*role.Terminal) == handle {
			return *role.Terminal, true
		}
	}
	return shares.Source{}, false
}

// Holders are the terminals that hold a role in an unfinished ticket, each once.
func (s *Store) Holders() []shares.Source {
	s.mu.Lock()
	defer s.mu.Unlock()
	var list []shares.Source
	seen := map[string]bool{}
	for _, ticket := range s.tickets {
		if ticket.State.Over() {
			continue
		}
		for _, role := range ticket.roles() {
			if role.Terminal != nil && !seen[Handle(*role.Terminal)] {
				seen[Handle(*role.Terminal)] = true
				list = append(list, *role.Terminal)
			}
		}
	}
	return list
}

// Holder is a record of the terminal with this Handle in one of these tickets,
// while it holds a role in one that is unfinished.
func (p Person) Holder(handle string, numbers []int) (shares.Source, bool) {
	s := p.store
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, number := range numbers {
		if ticket, found := s.tickets[number]; found {
			if source, holds := ticket.holds(handle); holds {
				return source, true
			}
		}
	}
	return shares.Source{}, false
}

// MoveTerminal gives the picked terminal every role the closed one holds in each
// listed ticket. The caller has checked that the closed terminal is gone. The
// state, trail, files, waits, project, Assigned by and the other roles stay. The
// picked terminal watches each ticket it gets, also one the person removed it from,
// as Assign does. The limit on watchers binds agents, not the person. Each ticket
// is saved by itself, so a stop halfway leaves the rest to move.
func (p Person) MoveTerminal(move TerminalMove) (MoveResult, error) {
	s := p.store
	s.mu.Lock()
	defer s.mu.Unlock()
	var result MoveResult
	before := 0
	for _, number := range move.Numbers {
		current, found := s.tickets[number]
		switch {
		case !found:
			result.Skipped = append(result.Skipped, Skipped{number, SkipDeleted})
			continue
		case current.made(move.Key):
			// The same tap again: it moved then.
			result.Moved = append(result.Moved, number)
			continue
		case current.State == Finished:
			result.Skipped = append(result.Skipped, Skipped{number, SkipFinished})
			continue
		case current.State == Dropped:
			result.Skipped = append(result.Skipped, Skipped{number, SkipDropped})
			continue
		}
		// Without a terminal to give them to, as when the caller found none of them
		// held, nothing moves.
		if _, holds := current.holds(move.Gone); !holds || move.To.Herdr == "" {
			result.Skipped = append(result.Skipped, Skipped{number, SkipChanged})
			if current.movedFrom(move.Gone) {
				before++
			}
			continue
		}
		if _, err := s.changeLocked(number, 0, func(t *Ticket) error {
			t.takeRoles(move)
			return nil
		}); err != nil {
			return result, err
		}
		result.Moved = append(result.Moved, number)
	}
	result.Already = len(result.Moved) == 0 && before > 0
	return result, nil
}

// movedFrom reports a ticket that the person moved from this terminal before.
func (t *Ticket) movedFrom(handle string) bool {
	return slices.ContainsFunc(t.Trail, func(entry Entry) bool {
		return entry.What == TerminalMoved && entry.Was != nil && entry.Was.Terminal != nil && Handle(*entry.Was.Terminal) == handle
	})
}

func (t *Ticket) takeRoles(move TerminalMove) {
	// The ticket as it was is the store's, and stays as it is.
	if t.Review != nil {
		review := *t.Review
		t.Review = &review
	}
	if t.Assignee != nil {
		assignee := *t.Assignee
		t.Assignee = &assignee
	}
	to := terminalWho(move.To)
	var was Who
	why := WhyAsked
	for _, role := range t.roles() {
		if role.Terminal == nil || Handle(*role.Terminal) != move.Gone {
			continue
		}
		if was.Terminal == nil {
			was = *role
		}
		if t.Assignee != nil && role == &t.Assignee.Who {
			why = WhyAssigned
		}
		*role = to
	}
	t.add(Entry{Who: person, What: TerminalMoved, Whom: &to, Was: &was, Key: move.Key})
	t.allow(move.To)
	if !t.watching(move.To) {
		t.Watchers = append(t.Watchers, Watcher{Terminal: move.To, Why: why, Since: now()})
		t.add(Entry{Who: Who{Kind: Shepherdr}, What: Watched, Whom: &to, Text: string(why)})
	}
}
