package tickets

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"slices"
	"time"

	"github.com/luiscleto/shepherdr/internal/shares"
)

// Waking types one fixed line into a watcher's terminal after its ticket
// changed, unless the person turned Wake watching agents off. What waits is kept on
// the ticket, so the change and the wait are saved together and a restart can
// say what was lost.

const (
	wakingName = "waking.json"
	// gatherTime is how long changes are gathered before a terminal is woken, and
	// wakeEvery how often it is woken at most.
	gatherTime = 10 * time.Second
	wakeEvery  = time.Minute
	// maxWakes is how many wakes one ticket gets since the person last answered or
	// commented. Two agents answering each other would go on forever. A loop needs
	// the agents' changes, so wakes for the person's own don't count.
	maxWakes = 10
)

// Wake is a watcher to wake because the ticket changed.
type Wake struct {
	Terminal shares.Source `json:"terminal"`
	// Since is the first change it is for.
	Since time.Time `json:"since"`
	// Tried is set right before the line is typed. It is never typed again, unless
	// Herdr says that it typed nothing because Shepherdr stopped it for another
	// ticket.
	Tried bool `json:"tried,omitempty"`
	// ByPerson says the person's own change is one it is for. Such a wake comes
	// even when the ticket stopped waking agents.
	ByPerson bool `json:"by_person,omitempty"`
	// WasStarted says one of the changes ended a ticket assigned to the terminal
	// that was Open or Started, such as dropping it.
	WasStarted bool `json:"was_started,omitempty"`
	// ByAssigning says it is only for another agent assigning the ticket. It waits
	// while the agent works, and ends when the person turns assigning off.
	ByAssigning bool `json:"by_assigning,omitempty"`
}

func (w Wake) waitsFor(source shares.Source) bool {
	return !w.Tried && sameAgent(w.Terminal, source)
}

// gathered reports a wake that waits and whose changes were gathered long enough.
func (w Wake) gathered() bool { return !w.Tried && now().Sub(w.Since) >= gatherTime }

// WakeLine is the notice. Only the numbers in it change, and a shell does
// nothing with it but fail.
func WakeLine(numbers []int) string {
	list := ""
	for _, number := range numbers {
		list += " " + itoa(number)
	}
	what, read := "ticket"+list, "it"
	switch len(numbers) {
	case 1:
	case 2:
		what, read = "tickets "+itoa(numbers[0])+" and "+itoa(numbers[1]), "them"
	default:
		what, read = itoa(len(numbers))+" tickets", "them"
	}
	return "Shepherdr: automatic notice, " + what + " changed. Read " + read + " with: shepherdr ticket show" + list
}

// wakes reports whether the change wakes source, a watcher. The terminal that
// made it is never woken, and a change from Outside Herdr wakes nobody, as it
// may be a watcher's own.
func (e Entry) wakes(t *Ticket, source shares.Source) bool {
	watcher := terminalWho(source)
	if e.What == NotSent {
		return e.answerNotSent(t) && e.Whom.is(watcher)
	}
	if e.Who.Kind != Terminal && e.Who.Kind != ThePerson || e.Who.is(watcher) {
		return false
	}
	switch e.What {
	case Answered:
		// The terminal that asked gets the answer itself, or a wake once Send typed
		// nothing. Save only types nothing anywhere, but an answer that couldn't be
		// sent wakes every watcher.
		return e.Wakes || e.Send && !t.AnswersTo().is(watcher)
	case Assigned, TerminalMoved:
		return e.Whom != nil && e.Whom.is(watcher)
	case Commented, QuestionChanged, AskedAgain, ReviewAsked, ReviewWithdrawn, TaskChanged, StartedIt, PausedIt, FinishedIt, DroppedIt:
		return true
	case Unblocked:
		return t.assignedTo(source)
	}
	return false
}

// answerNotSent reports the result of a tapped Send that typed nothing: Herdr
// refused it or was never asked. It wakes the terminal that asked, as an answer
// that couldn't be sent does. The answer itself is never sent again. After
// Unconfirmed nothing more goes there, as the answer may be there already.
func (e Entry) answerNotSent(t *Ticket) bool {
	return e.What == NotSent && e.Who.Kind == Shepherdr && e.Of > 0 && e.Of < len(t.Trail) && t.Trail[e.Of].What == Answered && e.Whom != nil
}

// byPerson reports a change the person made, or the result of their Send.
func (e Entry) byPerson(t *Ticket) bool { return e.Who.Kind == ThePerson || e.answerNotSent(t) }

// aboutWaking reports an entry that says how a wake went. It isn't a change to
// the ticket.
func (e Entry) aboutWaking() bool {
	return e.What == Woke || e.What == NotWoken || e.What == WakeUnconfirmed
}

// queueWakes makes the watchers that the new entries wake wait for it. Herdr TUI
// terminals are never woken, nor is a terminal that had no agent: it never has the
// same one.
func (t *Ticket) queueWakes(added []Entry) {
	for _, watcher := range t.Watchers {
		source := watcher.Terminal
		if source.Herdr != "core" || source.Agent == "" {
			continue
		}
		byAgent, byPerson, wasStarted, byAssigning := false, false, false, true
		for _, entry := range added {
			if entry.wakes(t, source) {
				byPerson = byPerson || entry.byPerson(t)
				byAgent = byAgent || !entry.byPerson(t)
				// Assigning a Started ticket makes it Open, which doesn't end it.
				wasStarted = wasStarted || entry.From.wakesWorking() && entry.What != Assigned && t.assignedTo(source)
				byAssigning = byAssigning && entry.What == Assigned && entry.Who.Kind == Terminal
			}
		}
		if index := slices.IndexFunc(t.Wakes, func(w Wake) bool { return w.waitsFor(source) }); index >= 0 {
			t.Wakes[index].ByPerson = t.Wakes[index].ByPerson || byPerson
			t.Wakes[index].WasStarted = t.Wakes[index].WasStarted || wasStarted
			t.Wakes[index].ByAssigning = t.Wakes[index].ByAssigning && byAssigning
		} else if byPerson || byAgent && !t.saidTooMany(source) {
			t.Wakes = append(t.Wakes, Wake{Terminal: source, Since: now(), ByPerson: byPerson, WasStarted: wasStarted, ByAssigning: byAssigning})
		}
	}
}

// wakesWorking reports a state in which a change wakes the assignee while it
// works too.
func (s State) wakesWorking() bool { return s == Open || s == Started }

// evenWorking reports a wake that is typed while its agent works too: the ticket
// is Open or Started and assigned to it, or was until one of the changes. Agents
// read such a line at their next step. Another agent assigning it to this one isn't
// enough to interrupt it.
func (t *Ticket) evenWorking(w Wake) bool {
	return !w.ByAssigning && t.assignedTo(w.Terminal) && (t.State.wakesWorking() || w.WasStarted)
}

// Waking reports a watcher with a wake that waits or is being typed.
func (t Ticket) Waking(source shares.Source) bool {
	return slices.ContainsFunc(t.Wakes, func(w Wake) bool { return sameAgent(w.Terminal, source) })
}

// sinceThePerson is the trail since the person last answered or commented. Nothing
// else they do, such as dropping a ticket, starts waking again.
func (t *Ticket) sinceThePerson() []Entry {
	for index, entry := range slices.Backward(t.Trail) {
		if entry.Who.Kind == ThePerson && (entry.What == Answered || entry.What == Commented) {
			return t.Trail[index+1:]
		}
	}
	return t.Trail
}

// tooMany reports a ticket that woke agents as often as it may, until the person
// answers or comments. A wake that couldn't be confirmed counts, and one for the
// person's own change doesn't.
func (t *Ticket) tooMany() bool {
	count := 0
	for _, entry := range t.sinceThePerson() {
		if (entry.What == Woke || entry.What == WakeUnconfirmed) && !entry.ByPerson {
			count++
		}
	}
	for _, wake := range t.Wakes {
		if wake.Tried && !wake.ByPerson {
			count++
		}
	}
	return count >= maxWakes
}

func isTooMany(entry Entry) bool {
	return entry.What == NotWoken && entry.Text == string(UnsentTooMany)
}

// saidTooMany keeps the trail to one such line for each watcher.
func (t *Ticket) saidTooMany(source shares.Source) bool {
	return slices.ContainsFunc(t.sinceThePerson(), func(entry Entry) bool {
		return isTooMany(entry) && entry.Whom.is(terminalWho(source))
	})
}

// WakingStopped reports a ticket that wakes nobody until the person answers or
// comments.
func (t Ticket) WakingStopped() bool { return slices.ContainsFunc(t.sinceThePerson(), isTooMany) }

// StoppedWaking reports the change with which a ticket stopped waking agents.
func (c Change) StoppedWaking() bool {
	before := c.Ticket
	before.Trail = before.Trail[:len(before.Trail)-len(c.Added)]
	return c.Ticket.WakingStopped() && !before.WakingStopped()
}

// wakeResult ends the wakes of one terminal, waiting or tried, with how it went.
func (t *Ticket) wakeResult(source shares.Source, tried bool, what What, why Unsent) {
	index := slices.IndexFunc(t.Wakes, func(w Wake) bool { return w.Tried == tried && sameAgent(w.Terminal, source) })
	if index < 0 {
		return
	}
	byPerson := t.Wakes[index].ByPerson
	t.Wakes = slices.Delete(t.Wakes, index, index+1)
	whom := terminalWho(source)
	t.add(Entry{Who: Who{Kind: Shepherdr}, What: what, Whom: &whom, Text: string(why), ByPerson: byPerson})
}

// wakingSetting is Wake watching agents, for every device.
type wakingSetting struct {
	Version int  `json:"version"`
	On      bool `json:"on"`
}

// loadWaking reads the setting. It is on until the person turns it off, and off
// when anything but a setting Shepherdr saved is there, as they may have.
func (s *Store) loadWaking() {
	// A link to nothing is there too, but opening it says that it isn't.
	if _, err := s.root.Lstat(wakingName); errors.Is(err, os.ErrNotExist) {
		s.startWaking()
		return
	}
	on, err := s.readWaking()
	if err != nil {
		s.logger.Error("Wake watching agents can't be read, so it is off", "error", err)
	}
	if on {
		s.startWaking()
	}
}

// readWaking takes only what SetWaking writes, however it is spaced. Decoding it
// would let more pass, such as a setting given twice.
func (s *Store) readWaking() (bool, error) {
	data, err := s.readData(wakingName)
	if err != nil {
		return false, err
	}
	var saved bytes.Buffer
	if err := json.Compact(&saved, data); err != nil {
		return false, err
	}
	for _, on := range []bool{true, false} {
		setting, err := json.Marshal(wakingSetting{Version: version, On: on})
		if err != nil {
			return false, err
		}
		if bytes.Equal(saved.Bytes(), setting) {
			return on, nil
		}
	}
	return false, errors.New("the file isn't a setting this Shepherdr can read")
}

func (s *Store) startWaking() { s.waking, s.stopWaking = context.WithCancel(context.Background()) }

// endWakes closes the wakes that a Shepherdr that stopped was typing: they are
// never typed again. Those that waited go on waiting.
func (s *Store) endWakes() {
	s.eachWaking(func(t *Ticket) {
		for _, wake := range slices.Clone(t.Wakes) {
			if wake.Tried {
				t.wakeResult(wake.Terminal, true, WakeUnconfirmed, "")
			}
		}
	})
}

// eachWaking changes every ticket with a wake, lowest number first.
func (s *Store) eachWaking(apply func(*Ticket)) {
	for _, number := range slices.Sorted(maps.Keys(s.tickets)) {
		if len(s.tickets[number].Wakes) == 0 {
			continue
		}
		// A failed save is logged, and what waits stays.
		_, _ = s.changeLocked(number, 0, func(t *Ticket) error {
			apply(t)
			return nil
		})
	}
}

// Waking reports whether Wake watching agents is on.
func (s *Store) Waking() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.waking != nil
}

// SetWaking turns Wake watching agents on or off for every device. Off drops
// every wake that waits, and stops one that Herdr is holding back.
func (p Person) SetWaking(on bool) error {
	s := p.store
	s.mu.Lock()
	defer s.mu.Unlock()
	if on == (s.waking != nil) {
		return nil
	}
	if err := s.write(wakingName, wakingSetting{Version: version, On: on}); err != nil {
		s.logger.Error("Wake watching agents couldn't be saved", "error", err)
		return errors.New("Shepherdr couldn't save this, so nothing changed")
	}
	if on {
		s.startWaking()
	} else {
		for _, waker := range s.wakers {
			for _, number := range waker.numbers {
				waker.end(number, UnsentOff)
			}
		}
		s.stopWaking()
		s.waking = nil
		s.eachWaking(func(t *Ticket) {
			for _, wake := range slices.Clone(t.Wakes) {
				if !wake.Tried {
					t.wakeResult(wake.Terminal, false, NotWoken, UnsentOff)
				}
			}
		})
	}
	s.announce()
	return nil
}

// DueWakes are the terminals whose changes were gathered long enough and that
// weren't woken in the last minute, one for each kind of agent that waits there.
// It drops the wakes of tickets that had too many.
func (s *Store) DueWakes() []shares.Source {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.waking == nil {
		return nil
	}
	s.eachWaking(func(t *Ticket) {
		for _, wake := range slices.Clone(t.Wakes) {
			switch {
			// Kept by an earlier Shepherdr after its terminal stopped watching.
			case !wake.Tried && !t.watching(wake.Terminal):
				t.wakeResult(wake.Terminal, false, NotWoken, UnsentUnwatched)
			case t.tooMany() && wake.gathered() && !wake.ByPerson:
				t.wakeResult(wake.Terminal, false, NotWoken, UnsentTooMany)
			}
		}
	})
	maps.DeleteFunc(s.woken, func(_ string, at time.Time) bool { return now().Sub(at) >= wakeEvery })
	var due []shares.Source
	for _, number := range slices.Sorted(maps.Keys(s.tickets)) {
		for _, wake := range s.tickets[number].Wakes {
			_, recent := s.woken[place(wake.Terminal)]
			if wake.gathered() && !recent && !slices.ContainsFunc(due, wake.waitsFor) {
				due = append(due, wake.Terminal)
			}
		}
	}
	return due
}

// WakesWorking reports a terminal that DueWakes named and that may be woken while
// its agent works.
func (s *Store) WakesWorking(to shares.Source) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ticket := range s.tickets {
		if slices.ContainsFunc(ticket.Wakes, func(w Wake) bool { return w.waitsFor(to) && w.gathered() && ticket.evenWorking(w) }) {
			return true
		}
	}
	return false
}

// WakesSoon reports a wake of this ticket that is typed as soon as its changes are
// gathered, or is being typed, if the agent works. One that comes less than a
// minute after the last one isn't.
func (s *Store) WakesSoon(ticket Ticket, to shares.Source) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.woken[place(to)].Add(wakeEvery)
	return slices.ContainsFunc(ticket.Wakes, func(w Wake) bool {
		return sameAgent(w.Terminal, to) && ticket.evenWorking(w) && !next.After(w.Since.Add(gatherTime))
	})
}

// Waker is one try to wake a terminal, for every ticket that changed.
type Waker struct {
	// Context ends when the person turns waking off or deletes one of the tickets,
	// or when To stops watching one, was its assignee until now, or pauses it or
	// asks for its review. The line then must not be typed any more.
	Context context.Context
	To      shares.Source
	Line    string
	numbers []int
	stop    context.CancelFunc
	// ended is why the line must not be typed any more, by ticket.
	ended map[int]Unsent
	// later says the line was stopped because one of the tickets isn't Started any
	// more, so that they all wait again.
	later bool
}

func (w *Waker) end(number int, why Unsent) {
	if _, already := w.ended[number]; !already {
		w.ended[number] = why
	}
	w.stop()
}

// stopWakes stops the tries to wake the terminals that stopped watching this
// ticket, and the one that was its assignee, which the new entries say. One whose
// agent just paused it or asked for its review isn't woken while it works any more,
// so that try waits again. before is the ticket without them.
func (s *Store) stopWakes(before Ticket, added []Entry) {
	for _, entry := range added {
		whom, why := entry.Whom, UnsentUnwatched
		switch entry.What {
		case Unwatched, WatcherRemoved:
		case WatcherClosed:
			why = UnsentClosed
		case Assigned: // to the same terminal again adds no entry
			if before.Assignee == nil || before.Assignee.Who.Kind != Terminal {
				continue
			}
			whom, why = &before.Assignee.Who, UnsentReassigned
		case PausedIt, ReviewAsked:
			if waker := s.wakerFor(*entry.Who.Terminal); waker != nil && slices.Contains(waker.numbers, before.Number) {
				waker.later = true
				waker.stop()
			}
			continue
		default:
			continue
		}
		waker := s.wakerFor(*whom.Terminal)
		if entry.What != Assigned {
			// A watch ends for every agent of that terminal.
			if waker = s.wakers[place(*whom.Terminal)]; waker != nil && !SameTerminal(waker.To, *whom.Terminal) {
				waker = nil
			}
		}
		if waker != nil && slices.Contains(waker.numbers, before.Number) {
			waker.end(before.Number, why)
		}
	}
}

// StartWake is called right before the line is typed, or nil when nothing waits
// for to any more, or another line is being typed into its terminal or was in the
// last minute. While its agent is working, only the tickets that may interrupt
// it are in the line, and the others go on waiting. The caller must end it with
// EndWake.
func (s *Store) StartWake(to shares.Source, working bool) *Waker {
	s.mu.Lock()
	defer s.mu.Unlock()
	if at, woken := s.woken[place(to)]; s.waking == nil || s.wakers[place(to)] != nil || woken && now().Sub(at) < wakeEvery {
		return nil
	}
	waker := Waker{To: to, ended: map[int]Unsent{}}
	for _, number := range slices.Sorted(maps.Keys(s.tickets)) {
		ticket := s.tickets[number]
		// More than one show can print wait for the next wake.
		index := slices.IndexFunc(ticket.Wakes, func(w Wake) bool { return w.waitsFor(to) })
		if index < 0 || !ticket.watching(ticket.Wakes[index].Terminal) || working && !ticket.evenWorking(ticket.Wakes[index]) || ticket.tooMany() && !ticket.Wakes[index].ByPerson || len(waker.numbers) == maxShow {
			continue
		}
		next := ticket.clone()
		next.Wakes[index].Tried = true
		// Unless it is on disk, a Shepherdr that stops now would say it wasn't
		// typed.
		if err := s.write(fileName(number), next); err != nil {
			_ = s.couldntSave(number, err)
			continue
		}
		s.tickets[number] = next
		waker.numbers = append(waker.numbers, number)
	}
	if len(waker.numbers) == 0 {
		return nil
	}
	waker.Line = WakeLine(waker.numbers)
	waker.Context, waker.stop = context.WithCancel(s.waking)
	s.wakers[place(to)] = &waker
	return &waker
}

// wakerFor is the try to wake this terminal's agent now, if there is one.
func (s *Store) wakerFor(to shares.Source) *Waker {
	if waker := s.wakers[place(to)]; waker != nil && sameAgent(waker.To, to) {
		return waker
	}
	return nil
}

// EndWake adds how typing the line went to the trail of each of its tickets.
// what is Sent, NotSent or Unconfirmed.
func (s *Store) EndWake(waker *Waker, what What, why Unsent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	waker.stop()
	delete(s.wakers, place(waker.To))
	// Nothing was typed, because the line was stopped. Its other tickets wait again.
	stopped := what == NotSent && (len(waker.ended) > 0 || waker.later)
	if why == UnsentStopped && !stopped {
		// Somebody was typing there for too long.
		what, why = Unconfirmed, ""
	}
	if what != NotSent {
		s.woken[place(waker.To)] = now()
	}
	what = map[What]What{Sent: Woke, NotSent: NotWoken, Unconfirmed: WakeUnconfirmed}[what]
	for _, number := range waker.numbers {
		if stopped {
			var ended bool
			if why, ended = waker.ended[number]; !ended {
				s.waitAgain(number, waker.To)
				continue
			}
		}
		// The store logs a failed save. A ticket deleted meanwhile needs none.
		_, _ = s.changeLocked(number, 0, func(t *Ticket) error {
			t.wakeResult(waker.To, true, what, why)
			return nil
		})
	}
}

// waitAgain undoes StartWake for one ticket, as nothing was typed.
func (s *Store) waitAgain(number int, to shares.Source) {
	ticket, found := s.tickets[number]
	if !found {
		return
	}
	next := ticket.clone()
	// A change meanwhile may wait already.
	later := Wake{ByAssigning: true}
	if index := slices.IndexFunc(next.Wakes, func(w Wake) bool { return w.waitsFor(to) }); index >= 0 {
		later = next.Wakes[index]
	}
	next.Wakes = slices.DeleteFunc(next.Wakes, func(w Wake) bool { return w.waitsFor(to) })
	for index := range next.Wakes {
		if wake := &next.Wakes[index]; sameAgent(wake.Terminal, to) {
			wake.Tried, wake.ByPerson, wake.WasStarted = false, wake.ByPerson || later.ByPerson, wake.WasStarted || later.WasStarted
			wake.ByAssigning = wake.ByAssigning && later.ByAssigning
		}
	}
	if err := s.write(fileName(number), next); err != nil {
		_ = s.couldntSave(number, err)
		return
	}
	s.tickets[number] = next
}

// DropWake ends what waits for a terminal that can't be woken any more.
func (s *Store) DropWake(to shares.Source, why Unsent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.eachWaking(func(t *Ticket) { t.wakeResult(to, false, NotWoken, why) })
}
