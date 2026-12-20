package tickets

import (
	"slices"
	"strings"
	"time"
)

// watchingOver is how long list --watching still has a ticket that is over, so
// an agent that isn't woken sees the answer that finished it.
const watchingOver = 24 * time.Hour

// Filter is which tickets one list is for.
type Filter struct {
	// States are as the command has them, such as for-you. Any of them fits.
	States []string `json:"states,omitempty"`
	// Assignee is me, you, none or a terminal's ID.
	Assignee string `json:"assignee,omitempty"`
	Kind     Kind   `json:"kind,omitempty"`
	// Ready lists only Open tickets that wait on nothing unfinished.
	Ready bool `json:"ready,omitempty"`
	// All lists Finished and Dropped tickets too.
	All bool `json:"all,omitempty"`
}

var listedStates = []string{"open", "started", "paused", "for-you", "finished", "dropped"}

// stateWord is a state as list --state has it.
func stateWord(state State) string { return strings.ReplaceAll(string(state), "_", "-") }

func (f Filter) empty() bool {
	return len(f.States) == 0 && f.Assignee == "" && f.Kind == "" && !f.Ready
}

// Check is why the filter can't be used, if it can't.
func (f Filter) Check() error {
	for _, state := range f.States {
		if !slices.Contains(listedStates, state) {
			return refuse(Invalid, "%s isn't a state; use %s", quoted(plainLine(state)), strings.Join(listedStates, ", "))
		}
	}
	if f.Kind != "" && f.Kind != Task && f.Kind != Decision && f.Kind != Review {
		return refuse(Invalid, "%s isn't a kind; use task, decision or review", quoted(plainLine(string(f.Kind))))
	}
	if strings.ContainsAny(f.Assignee, " \t\r\n") {
		return refuse(Invalid, "--assignee takes me, you, none or a terminal's ID, not a name; shepherdr ticket agents lists the IDs")
	}
	return nil
}

// List is the tickets a request asks for, and how many it leaves out only
// because they are over.
func (a Agent) List(request Request) (list []Ticket, hidden int, err error) {
	filter := request.Filter
	if err := filter.Check(); err != nil {
		return nil, 0, err
	}
	if filter.Assignee == "me" {
		if _, err := a.itself("nothing is assigned to it"); err != nil {
			return nil, 0, err
		}
	}
	list = a.store.List()
	if request.Watching {
		if list, err = a.Watching(); err != nil {
			return nil, 0, err
		}
	}
	if list, err = a.Listed(list, request.Project, request.Space); err != nil {
		return nil, 0, err
	}
	links := a.store.Links()
	list = slices.DeleteFunc(list, func(t Ticket) bool {
		return !a.assigned(t, filter.Assignee) ||
			filter.Kind != "" && t.Kind != filter.Kind ||
			filter.Ready && !links.Ready(t) ||
			len(filter.States) > 0 && !slices.Contains(filter.States, stateWord(t.State))
	})
	if filter.All || len(filter.States) > 0 {
		return list, 0, nil
	}
	found := len(list)
	list = slices.DeleteFunc(list, func(t Ticket) bool {
		return t.State.Over() && !(request.Watching && now().Sub(t.overAt()) < watchingOver)
	})
	return list, found - len(list), nil
}

// assigned reports whether the ticket is assigned as --assignee says. A
// terminal's ID is Herdr's own, so also an earlier terminal that had it fits.
func (a Agent) assigned(t Ticket, to string) bool {
	switch to {
	case "":
		return true
	case "none":
		return t.Assignee == nil
	case "me":
		return a.assignee(&t)
	case "you":
		return t.Assignee != nil && t.Assignee.Who.Kind == ThePerson
	}
	return t.Assignee != nil && t.Assignee.Who.Terminal != nil && t.Assignee.Who.Terminal.PaneID == to
}

// overAt is when the ticket was finished or dropped.
func (t Ticket) overAt() time.Time {
	for _, entry := range slices.Backward(t.Trail) {
		if entry.To.Over() {
			return entry.At
		}
	}
	return time.Time{}
}
