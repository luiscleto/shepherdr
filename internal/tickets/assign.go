package tickets

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"

	"github.com/luiscleto/shepherdr/internal/shares"
)

// An agent can assign a ticket to another agent's terminal, unless the person
// turned Let agents assign tickets to each other off. It only names the terminal:
// what is typed there is the notice every watcher gets.

const assigningName = "assigning.json"

// UnsentAssigningOff is a wake that was only for another agent assigning the
// ticket, when the person turned that off.
const UnsentAssigningOff Unsent = "assigning_off"

// loadAssigning reads the setting. Like waking, it is on until the person turns
// it off, and off when anything else is there.
func (s *Store) loadAssigning() {
	if _, err := s.root.Lstat(assigningName); errors.Is(err, os.ErrNotExist) {
		s.assigning = true
		return
	}
	on, err := s.readSwitch(assigningName)
	if err != nil {
		s.logger.Error("Let agents assign tickets to each other can't be read, so it is off", "error", err)
	}
	s.assigning = on
}

// readSwitch takes only what is written for on or off, however it is spaced, as
// readWaking does.
func (s *Store) readSwitch(name string) (bool, error) {
	data, err := s.readData(name)
	if err != nil {
		return false, err
	}
	var saved bytes.Buffer
	if err := json.Compact(&saved, data); err != nil {
		return false, err
	}
	for _, on := range []bool{true, false} {
		if setting, err := json.Marshal(wakingSetting{Version: version, On: on}); err == nil && bytes.Equal(saved.Bytes(), setting) {
			return on, nil
		}
	}
	return false, errors.New("the file isn't a setting this Shepherdr can read")
}

// Assigning reports whether agents may assign tickets to each other.
func (s *Store) Assigning() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.assigning
}

// SetAssigning turns Let agents assign tickets to each other on or off for every
// device. Off keeps every assignment, and ends each wake that is only for one,
// also a line that Herdr is holding back.
func (p Person) SetAssigning(on bool) error {
	s := p.store
	s.mu.Lock()
	defer s.mu.Unlock()
	if on == s.assigning {
		return nil
	}
	if err := s.write(assigningName, wakingSetting{Version: version, On: on}); err != nil {
		s.logger.Error("Let agents assign tickets to each other couldn't be saved", "error", err)
		return errors.New("Shepherdr couldn't save this, so nothing changed")
	}
	s.assigning = on
	if !on {
		for _, waker := range s.wakers {
			for _, number := range waker.numbers {
				if slices.ContainsFunc(s.tickets[number].Wakes, func(w Wake) bool {
					return w.Tried && w.ByAssigning && w.Terminal.Key() == waker.To.Key()
				}) {
					waker.end(number, UnsentAssigningOff)
				}
			}
		}
		s.eachWaking(func(t *Ticket) {
			for _, wake := range slices.Clone(t.Wakes) {
				if !wake.Tried && wake.ByAssigning {
					t.wakeResult(wake.Terminal, false, NotWoken, UnsentAssigningOff)
				}
			}
		})
	}
	s.announce()
	return nil
}

// mayAssignOthers refuses a caller that can't assign another terminal.
func (a Agent) mayAssignOthers() error {
	if _, err := a.itself("it can't assign a ticket to another terminal"); err != nil {
		return err
	}
	if !a.store.assigning {
		return refuse(NotAllowed, "the person turned off assigning tickets to other agents. Leave it for nobody, or ask them to assign it")
	}
	return nil
}

// mayAssign refuses a ticket the caller can't give to anyone. It can when nobody
// has the ticket, when it is the caller's own, or when the caller created it as a
// task, until its assignee has started it. Whom the person gave it to stays, unless
// that terminal itself hands it on.
func (a Agent) mayAssign(t *Ticket) error {
	if err := unfinished(t); err != nil {
		return err
	}
	created := t.Kind == Task && a.created(t)
	if t.Assignee == nil || a.assignee(t) {
		return nil
	}
	byPerson := t.Assignee.By.Kind == ThePerson
	if created && !byPerson && !t.startedByAssignee() {
		return nil
	}
	who := t.Assignee.Who
	why := "; only the person can change that"
	switch {
	case byPerson:
		why = ", as the person decided; only they can change that"
	case created && who.Terminal != nil && a.store.gone(*who.Terminal):
		why = ", which started it and has closed; leave it for nobody first, with shepherdr ticket assign " + itoa(t.Number) + " none"
	case created:
		why = ", which has started it; only the person can change that"
	}
	return &Refusal{Reason: NotAllowed, Text: "#" + itoa(t.Number) + " is assigned to " + who.Name() + why, names: &who}
}

// created reports a ticket the caller's terminal created or asked. Two callers
// Outside Herdr can't be told apart, so none of them did.
func (a Agent) created(t *Ticket) bool { return a.who.Terminal != nil && t.AskedBy.is(a.who) }

// free leaves a ticket the caller created for nobody, whatever its state, once the
// terminal it is assigned to has closed. One the person assigned stays.
func (a Agent) free(t *Ticket) error {
	if err := unfinished(t); err != nil {
		return err
	}
	who, why := t.Assignee.Who, ""
	switch {
	case who.Terminal == nil:
		why = "; only they can change that"
	case t.Assignee.By.Kind == ThePerson:
		why = ", as the person decided; only they can change that"
	case !a.store.gone(*who.Terminal):
		why = "; you can leave it for nobody once that terminal has closed"
	default:
		t.assignWith(nil, Entry{Who: a.who, Text: string(UnsentClosed)})
		return nil
	}
	return &Refusal{Reason: NotAllowed, Text: "#" + itoa(t.Number) + " is assigned to " + who.Name() + why, names: &who}
}

// startedByAssignee reports work that began since the ticket was last assigned,
// whatever its state is now.
func (t *Ticket) startedByAssignee() bool {
	for _, entry := range slices.Backward(t.Trail) {
		switch entry.What {
		case StartedIt:
			return true
		case Assigned:
			return false
		}
	}
	return false
}

// handTo assigns the ticket to another terminal, which watches it from then on.
func (t *Ticket) handTo(to shares.Source, by Who) error {
	who := terminalWho(to)
	t.assign(&who, by)
	return t.watch(to, WhyAssigned, Who{Kind: Shepherdr})
}

// Assign gives the ticket to another terminal, checked with
// shares.Herdrs.AgentByID.
func (a Agent) Assign(number int, to shares.Source) (Ticket, error) {
	if a.who.is(terminalWho(to)) {
		return a.Take(number)
	}
	return a.addTo(number, func(t *Ticket) error {
		if err := a.mayAssignOthers(); err != nil {
			return err
		}
		if err := a.mayAssign(t); err != nil {
			return err
		}
		if t.assignedTo(to) {
			return nil
		}
		if t.removed(to) {
			return refuse(NotAllowed, "the person removed that terminal from #%d's watchers, so only they can assign it there", number)
		}
		return t.handTo(to, a.who)
	})
}

// target is the terminal with this ID, read fresh, if an agent is in it now and
// the caller can assign others at all.
func (svc Service) target(ctx context.Context, agent Agent, id string) (*shares.Source, error) {
	svc.Store.mu.Lock()
	err := agent.mayAssignOthers()
	svc.Store.mu.Unlock()
	if err != nil {
		return nil, err
	}
	live, err := svc.Terminal(ctx, id)
	shownID := quoted(plainLine(id))
	switch {
	case errors.Is(err, shares.ErrNoTerminal):
		return nil, refuse(NotFound, "%s isn't the ID of a terminal that is there now. A name isn't accepted; shepherdr ticket agents lists the IDs", shownID)
	case errors.Is(err, shares.ErrNoAgent):
		return nil, refuse(NotFound, "the terminal %s has no agent now; shepherdr ticket agents lists those that have", shownID)
	case err != nil:
		return nil, refuse(NotFound, "Shepherdr couldn't read that terminal from Herdr, so nothing changed; try again")
	}
	return &live.Source, nil
}

func (svc Service) assign(ctx context.Context, agent Agent, number int, id string) (Ticket, error) {
	to, err := svc.target(ctx, agent, id)
	if err != nil {
		return Ticket{}, err
	}
	return agent.Assign(number, *to)
}

// newTask creates a task for me, you, nobody or a terminal's ID.
func (svc Service) newTask(ctx context.Context, agent Agent, request Request) (Ticket, error) {
	switch to := For(request.To); to {
	case ForNobody, ForItself, ForThePerson:
		return agent.newTask(request.Question, to, nil, request.Numbers)
	}
	to, err := svc.target(ctx, agent, request.To)
	if err != nil {
		return Ticket{}, err
	}
	if agent.who.is(terminalWho(*to)) {
		return agent.newTask(request.Question, ForItself, nil, request.Numbers)
	}
	return agent.newTask(request.Question, ForNobody, to, request.Numbers)
}

// AgentView is a terminal with an agent in it now.
type AgentView struct {
	// ID is what assign, new --for and list --assignee take.
	ID string `json:"id"`
	// Name is its place and tab.
	Name string `json:"name"`
	// OwnName is the terminal's own name in its Herdr, if it has one.
	OwnName string `json:"own_name,omitempty"`
	Place   string `json:"place,omitempty"`
	Tab     string `json:"tab,omitempty"`
	Agent   string `json:"agent"`
	Status  string `json:"status"`
	// TUI is a Herdr TUI terminal, which is never woken.
	TUI bool `json:"tui,omitempty"`
	// Me is the terminal that ran the command.
	Me bool `json:"me,omitempty"`
}

// agents are the terminals with an agent, or only those in the caller's space, or
// why they can't be listed.
func (svc Service) agents(caller Agent, ownSpace bool) ([]AgentView, error) {
	if ownSpace {
		if _, err := caller.itself("it isn't in a space; use shepherdr ticket agents"); err != nil {
			return nil, err
		}
		if caller.space == nil {
			return nil, refuse(NotAllowed, "this terminal isn't in a space; use shepherdr ticket agents")
		}
	}
	live, reached := svc.Terminals()
	if !reached {
		return nil, refuse(NotFound, "Shepherdr can't reach Herdr now, so it can't list its terminals")
	}
	list := make([]AgentView, 0, len(live))
	for _, agent := range live {
		if ownSpace && (agent.Space == nil || agent.Space.Herdr != caller.space.Herdr || agent.Space.ID != caller.space.ID) {
			continue
		}
		source := agent.Source
		view := WhoView{Place: plainLine(source.Place), Tab: plainLine(source.Tab)}
		own := caller.who.Terminal
		list = append(list, AgentView{ID: plainLine(source.PaneID), Name: view.place(), OwnName: plainLine(agent.Name), Place: view.Place, Tab: view.Tab,
			Agent: plainLine(source.Agent), Status: agent.Status, TUI: source.Herdr == tui,
			Me: own != nil && own.Herdr == source.Herdr && own.PaneID == source.PaneID && own.TerminalID == source.TerminalID})
	}
	return list, nil
}
