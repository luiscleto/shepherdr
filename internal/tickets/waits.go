package tickets

import (
	"maps"
	"slices"
)

// A task can wait on other tickets. Only the task keeps the link, and it is
// information: nothing is locked, and no state changes by itself.

// cantLink is why a caller Outside Herdr can't change what a task waits on.
const cantLink = "it can't change what a task waits on"

// Links are which tickets wait on which, at one moment.
type Links struct {
	tickets  map[int]Ticket
	unblocks map[int][]int
}

func (s *Store) Links() Links {
	s.mu.Lock()
	defer s.mu.Unlock()
	links := Links{tickets: maps.Clone(s.tickets), unblocks: map[int][]int{}}
	for _, number := range slices.Sorted(maps.Keys(links.tickets)) {
		for _, on := range links.tickets[number].WaitsOn {
			links.unblocks[on] = append(links.unblocks[on], number)
		}
	}
	return links
}

// WaitsOn are the tickets t waits on, also those that are over. A deleted one
// isn't there.
func (l Links) WaitsOn(t Ticket) []int {
	return slices.DeleteFunc(append([]int{}, t.WaitsOn...), func(number int) bool {
		_, found := l.tickets[number]
		return !found
	})
}

// Ready reports an Open ticket that waits on nothing unfinished.
func (l Links) Ready(t Ticket) bool { return t.State == Open && !waits(l.tickets, t) }

// waits reports a ticket that waits on one that isn't over.
func waits(tickets map[int]Ticket, t Ticket) bool {
	return slices.ContainsFunc(t.WaitsOn, func(number int) bool {
		on, found := tickets[number]
		return found && !on.State.Over()
	})
}

// waitOn has t wait on more tickets, or changes nothing. Those deleted since
// make room.
func (s *Store) waitOn(t *Ticket, on []int, by Who) error {
	if len(on) == 0 {
		return nil
	}
	if err := canWait(t); err != nil {
		return err
	}
	waitsOn := slices.DeleteFunc(slices.Clone(t.WaitsOn), func(number int) bool {
		_, found := s.tickets[number]
		return !found && !s.unreadable[number]
	})
	for _, number := range on {
		if slices.Contains(waitsOn, number) {
			continue
		}
		if number == t.Number {
			return refuse(Invalid, "#%d can't wait on itself", number)
		}
		if _, err := s.get(number); err != nil {
			return err
		}
		if s.leadsTo(number, t.Number) {
			return refuse(Invalid, "#%d can't wait on #%d, because #%d already waits on #%d, directly or through other tickets", t.Number, number, number, t.Number)
		}
		if len(waitsOn) >= maxWaits {
			return refuse(Full, "a task can wait on at most %d tickets", maxWaits)
		}
		waitsOn = append(waitsOn, number)
		t.add(Entry{Who: by, What: WaitsOn, Ticket: number})
	}
	slices.Sort(waitsOn)
	t.WaitsOn = waitsOn
	return nil
}

// leadsTo reports whether from waits on to, directly or through others.
func (s *Store) leadsTo(from, to int) bool {
	seen, next := map[int]bool{}, []int{from}
	for len(next) > 0 {
		number := next[len(next)-1]
		next = next[:len(next)-1]
		if seen[number] {
			continue
		}
		seen[number] = true
		on := s.tickets[number].WaitsOn
		if slices.Contains(on, to) {
			return true
		}
		next = append(next, on...)
	}
	return false
}

func stopWaiting(t *Ticket, on []int, by Who) error {
	if err := canWait(t); err != nil {
		return err
	}
	for _, number := range on {
		if index := slices.Index(t.WaitsOn, number); index >= 0 {
			t.WaitsOn = slices.Delete(t.WaitsOn, index, index+1)
			t.add(Entry{Who: by, What: WaitsOnRemoved, Ticket: number})
		}
	}
	return nil
}

func canWait(t *Ticket) error {
	if t.Kind != Task {
		return refuse(WrongState, "#%d is a question; only a task can wait on other tickets", t.Number)
	}
	return unfinished(t)
}

// unblock tells the tasks that waited only on ended any more, and through the
// trail wakes their assignees. added are the entries that ended it. If Shepherdr
// stops before this, only the line and the wake are lost.
func (s *Store) unblock(ended Ticket, added []Entry) {
	index := slices.IndexFunc(added, func(entry Entry) bool { return entry.To == ended.State })
	if index < 0 {
		return
	}
	entry := Entry{Who: added[index].Who, What: Unblocked, Ticket: ended.Number, Text: string(ended.State)}
	for _, number := range slices.Sorted(maps.Keys(s.tickets)) {
		ticket := s.tickets[number]
		if !slices.Contains(ticket.WaitsOn, ended.Number) || ticket.State.Over() || waits(s.tickets, ticket) {
			continue
		}
		// A failed save is logged, and the list is right without the line.
		_, _ = s.changeLocked(number, 0, func(t *Ticket) error {
			t.add(entry)
			return nil
		})
	}
}

// WaitOn has a task wait on other tickets.
func (a Agent) WaitOn(number int, on []int) (Ticket, error) {
	return a.links(number, func(t *Ticket) error { return a.store.waitOn(t, on, a.who) })
}

// StopWaiting takes links away again.
func (a Agent) StopWaiting(number int, on []int) (Ticket, error) {
	return a.links(number, func(t *Ticket) error { return stopWaiting(t, on, a.who) })
}

// links changes a task's links for its creator or assignee.
func (a Agent) links(number int, apply func(*Ticket) error) (Ticket, error) {
	if _, err := a.itself(cantLink); err != nil {
		return Ticket{}, err
	}
	return a.addTo(number, func(t *Ticket) error {
		if t.Kind == Task && !t.AskedBy.is(a.who) && !a.assignee(t) {
			return refuse(NotAllowed, "only the terminal that created #%d, or the one it is assigned to, can change what it waits on", number)
		}
		return apply(t)
	})
}

// WaitOn has any task wait on another ticket.
func (p Person) WaitOn(number, on int) (Ticket, error) {
	return p.store.change(number, func(t *Ticket) error { return p.store.waitOn(t, []int{on}, person) })
}

// StopWaiting takes such a link away again.
func (p Person) StopWaiting(number, on int) (Ticket, error) {
	return p.store.change(number, func(t *Ticket) error { return stopWaiting(t, []int{on}, person) })
}

// LinkView is another ticket, as agents see it beside the one it is linked to.
type LinkView struct {
	Number int   `json:"number"`
	State  State `json:"state"`
	// Title is only there when the whole ticket is shown.
	Title string `json:"title,omitempty"`
}

// views are what t waits on and what waits on it.
func (l Links) views(t Ticket, full bool) (waitsOn, unblocks []LinkView) {
	views := func(numbers []int) []LinkView {
		list := make([]LinkView, 0, len(numbers))
		for _, number := range numbers {
			other := l.tickets[number]
			view := LinkView{Number: number, State: other.State}
			if full {
				view.Title = other.Title
			}
			list = append(list, view)
		}
		return list
	}
	return views(l.WaitsOn(t)), views(l.unblocks[t.Number])
}

// heldBy are the numbers of the unfinished tickets this one waits on, such as
// "#14 and #16", or nothing.
func (t TicketView) heldBy() string {
	var numbers []int
	for _, link := range t.WaitsOn {
		if !link.State.Over() {
			numbers = append(numbers, link.Number)
		}
	}
	return numberList(numbers)
}

func numberList(numbers []int) string {
	text := ""
	for index, number := range numbers {
		switch {
		case index == 0:
		case index == len(numbers)-1:
			text += " and "
		default:
			text += ", "
		}
		text += "#" + itoa(number)
	}
	return text
}
