package tickets

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/luiscleto/shepherdr/internal/shares"
)

func TestTheWakeLineChangesOnlyItsNumbers(t *testing.T) {
	for want, numbers := range map[string][]int{
		"Shepherdr: automatic notice, ticket 14 changed. Read it with: shepherdr ticket show 14":              {14},
		"Shepherdr: automatic notice, tickets 12 and 14 changed. Read them with: shepherdr ticket show 12 14": {12, 14},
		"Shepherdr: automatic notice, 3 tickets changed. Read them with: shepherdr ticket show 12 14 17":      {12, 14, 17},
		"Shepherdr: automatic notice, 4 tickets changed. Read them with: shepherdr ticket show 12 14 17 20":   {12, 14, 17, 20},
	} {
		if got := WakeLine(numbers); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

// wakingStore is a store with waking on, as at first, and ticket 1, asked by art and watched by
// art, music and engine.
func wakingStore(t *testing.T) *Store {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	must(t)(store.Agent(terminal("art")).Ask(decision("Which?")))
	must(t)(store.Agent(terminal("music")).Watch(1))
	must(t)(store.Person().AddWatcher(1, *terminal("engine")))
	if waits := waiting(store, 1); waits != "" {
		t.Fatalf("asking and watching wake %q", waits)
	}
	return store
}

func waiting(store *Store, number int) string {
	ticket, _ := store.Get(number)
	var names []string
	for _, wake := range ticket.Wakes {
		if !wake.Tried {
			names = append(names, wake.Terminal.Tab)
		}
	}
	slices.Sort(names)
	return strings.Join(names, " ")
}

// wakeAll types to every terminal that is due, and returns what.
func wakeAll(store *Store, what What) []string {
	var lines []string
	for _, to := range store.DueWakes() {
		if waker := store.StartWake(to, false); waker != nil {
			lines = append(lines, to.Tab+" "+waker.Line)
			store.EndWake(waker, what, "")
		}
	}
	return lines
}

func TestWhoAChangeWakes(t *testing.T) {
	day := Answer{Kind: Choice, Option: "A. Day"}
	art := func(s *Store) Agent { return s.Agent(terminal("art")) }
	music := func(s *Store) Agent { return s.Agent(terminal("music")) }
	assigned := func(s *Store) { _, _ = s.Person().Assign(1, *terminal("music")) }
	for _, test := range []struct {
		name   string
		before func(*Store)
		change func(*Store) (Ticket, error)
		wakes  string
	}{
		{"an answer that is sent", nil, func(s *Store) (Ticket, error) {
			ticket, _, err := s.Person().AnswerAndSend(1, 1, day, "", Reply{Source: Handle(*terminal("art")), Text: AnswerText(1, day), Now: Whole})
			return ticket, err
		}, "engine music"},
		{"an answer that is only saved", nil, func(s *Store) (Ticket, error) { return s.Person().Answer(1, 1, day, "") }, ""},
		{"Save only", nil, func(s *Store) (Ticket, error) {
			return s.Person().AnswerAndSave(1, 1, day, "", Saved{SendOffered: true, Now: Whole})
		}, ""},
		{"Save only to an agent that is done", nil, func(s *Store) (Ticket, error) {
			return s.Person().AnswerAndSave(1, 1, day, "", Saved{SendOffered: true, Now: Notice})
		}, ""},
		{"an answer that can't be sent", nil, func(s *Store) (Ticket, error) {
			return s.Person().AnswerAndSave(1, 1, day, "", Saved{Now: Nothing})
		}, "art engine music"},
		{"a Send tapped once it can't be sent", nil, func(s *Store) (Ticket, error) {
			ticket, _, err := s.Person().AnswerAndSend(1, 1, day, "", Reply{Source: Handle(*terminal("art")), Text: AnswerText(1, day), Now: Nothing})
			return ticket, err
		}, "engine music"},
		{"the person's comment", nil, func(s *Store) (Ticket, error) { return s.Person().Comment(1, "Hm", "") }, "art engine music"},
		{"a watcher's comment", nil, func(s *Store) (Ticket, error) { return music(s).Comment(1, "Hm") }, "art engine"},
		{"somebody else's comment", nil, func(s *Store) (Ticket, error) { return s.Agent(terminal("other")).Comment(1, "Hm") }, "art engine music"},
		{"a comment from Outside Herdr", nil, func(s *Store) (Ticket, error) { return s.Agent(nil).Comment(1, "Hm") }, ""},
		{"a changed question", nil, func(s *Store) (Ticket, error) { return art(s).AskAgain(1, Question{Title: text("What?")}) }, "engine music"},
		{"a dropped question", nil, func(s *Store) (Ticket, error) { return art(s).Drop(1) }, "engine music"},
		{"the person drops it", nil, func(s *Store) (Ticket, error) { return s.Person().Drop(1) }, "art engine music"},
		{"the person assigns it", nil, func(s *Store) (Ticket, error) { return s.Person().Assign(1, *terminal("new")) }, "new"},
		{"the person assigns it to themselves", nil, func(s *Store) (Ticket, error) { return s.Person().AssignToMe(1) }, ""},
		{"an agent takes it", nil, func(s *Store) (Ticket, error) { return music(s).Take(1) }, ""},
		{"a file", nil, func(s *Store) (Ticket, error) { return art(s).LinkFile(1, shares.Record{ID: "x", Name: "a.png"}) }, ""},
		{"a new watcher", nil, func(s *Store) (Ticket, error) { return s.Agent(terminal("new")).Watch(1) }, ""},
		{"a watcher that stops", nil, func(s *Store) (Ticket, error) { return music(s).Unwatch(1) }, ""},
		{"started", func(s *Store) {
			assigned(s)
			_, _ = s.Person().Answer(1, 1, day, "")
			s.DropWake(*terminal("music"), UnsentClosed)
		},
			func(s *Store) (Ticket, error) { return music(s).Start(1) }, "art engine"},
	} {
		store := wakingStore(t)
		if test.before != nil {
			test.before(store)
		}
		must(t)(test.change(store))
		if got := waiting(store, 1); got != test.wakes {
			t.Errorf("%s wakes %q, want %q", test.name, got, test.wakes)
		}
	}

	// A new task wakes nobody: its agent may be told of it by the person's tap.
	store := wakingStore(t)
	task := must(t)(store.Person().New(NewTask{Title: "Fix", Terminal: terminal("music")}))
	if got := waiting(store, task.Number); got != "" {
		t.Errorf("a new task wakes %q", got)
	}
	// A Herdr TUI watcher is never woken.
	tui := *terminal("tui")
	tui.Herdr = "tui"
	must(t)(store.Person().AddWatcher(1, tui))
	must(t)(store.Person().Comment(1, "Hm", ""))
	if got := waiting(store, 1); got != "art engine music" {
		t.Errorf("with a Herdr TUI watcher, a comment wakes %q", got)
	}
	// One that the person removes isn't woken any more, and can't come back.
	must(t)(store.Person().RemoveWatcher(1, Handle(*terminal("engine"))))
	must(t)(store.Agent(terminal("music")).Unwatch(1))
	if got := waiting(store, 1); got != "art" {
		t.Errorf("after two left, %q waits", got)
	}
	refused(t, NotAllowed)(store.Agent(terminal("engine")).Watch(1))
}

func TestWakesAreGatheredAndComeOnceAMinute(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := wakingStore(t)
		must(t)(store.Agent(terminal("music")).Ask(decision("Second")))
		must(t)(store.Agent(terminal("art")).Comment(1, "One"))
		time.Sleep(9 * time.Second)
		must(t)(store.Agent(terminal("art")).Comment(1, "Two"))
		must(t)(store.Agent(terminal("art")).Comment(2, "Three"))
		if due := store.DueWakes(); len(due) != 0 {
			t.Fatalf("due after 9 seconds: %v", due)
		}
		time.Sleep(time.Second)
		want := []string{"music " + WakeLine([]int{1, 2}), "engine " + WakeLine([]int{1})}
		if got := wakeAll(store, Sent); !slices.Equal(got, want) {
			t.Fatalf("woke %q, want %q", got, want)
		}
		must(t)(store.Agent(terminal("art")).Comment(1, "Four"))
		time.Sleep(59 * time.Second)
		if got := wakeAll(store, Sent); len(got) != 0 {
			t.Fatalf("woke again within the minute: %q", got)
		}
		time.Sleep(time.Second)
		if got := wakeAll(store, Sent); len(got) != 2 {
			t.Fatalf("woke %q a minute later", got)
		}
		ticket, _ := store.Get(1)
		if got := whats(ticket); !strings.HasSuffix(got, "commented commented woke woke commented woke woke") || len(ticket.Wakes) != 0 {
			t.Fatalf("trail = %s, %v", got, ticket.Wakes)
		}
	})
}

// While its agent works, a terminal is woken only for the Open and Started tickets
// that are assigned to it. Its other tickets wait until it is idle or done.
func TestOnlyOpenAndStartedTicketsWakeTheirWorkingAssignee(t *testing.T) {
	music := func(s *Store) Agent { return s.Agent(terminal("music")) }
	open := func(s *Store) { _, _ = music(s).Take(1) }
	started := func(s *Store) { open(s); _, _ = music(s).Start(1) }
	comment := func(s *Store) (Ticket, error) { return s.Person().Comment(1, "Hm", "") }
	for _, test := range []struct {
		name   string
		before func(*Store)
		change func(*Store) (Ticket, error)
		wakes  bool
	}{
		{"a comment", started, comment, true},
		{"another agent's comment", started, func(s *Store) (Ticket, error) { return s.Agent(terminal("art")).Comment(1, "Hm") }, true},
		{"the person finishes it", started, func(s *Store) (Ticket, error) { return s.Person().Finish(1) }, true},
		{"the person drops it", started, func(s *Store) (Ticket, error) { return s.Person().Drop(1) }, true},
		{"its own comment", started, func(s *Store) (Ticket, error) { return music(s).Comment(1, "Hm") }, false},
		{"it finishes it", started, func(s *Store) (Ticket, error) { return music(s).Finish(1) }, false},
		{"a comment after it finished", func(s *Store) { started(s); _, _ = music(s).Finish(1) }, comment, false},
		{"a comment while it is Open", open, comment, true},
		{"the person finishes it while it is Open", open, func(s *Store) (Ticket, error) { return s.Person().Finish(1) }, true},
		{"the person drops it while it is Open", open, func(s *Store) (Ticket, error) { return s.Person().Drop(1) }, true},
		{"its own comment while it is Open", open, func(s *Store) (Ticket, error) { return music(s).Comment(1, "Hm") }, false},
		{"a comment while nobody has it", func(*Store) {}, comment, false},
		{"a comment, then it starts", func(s *Store) { open(s); _, _ = comment(s) }, func(s *Store) (Ticket, error) { return music(s).Start(1) }, true},
		{"a comment on somebody else's", func(s *Store) { _, _ = s.Agent(terminal("art")).Take(1); _, _ = s.Agent(terminal("art")).Start(1) }, comment, false},
		{"a comment, then somebody else has it", func(s *Store) { started(s); _, _ = comment(s) }, func(s *Store) (Ticket, error) { return s.Person().Assign(1, *terminal("art")) }, false},
		{"a Started ticket assigned to it", func(s *Store) { _, _ = s.Agent(terminal("art")).Take(1); _, _ = s.Agent(terminal("art")).Start(1) }, func(s *Store) (Ticket, error) { return s.Person().Assign(1, *terminal("music")) }, true},
		{"a Started ticket assigned to it, then it finished", func(s *Store) {
			_, _ = s.Agent(terminal("art")).Take(1)
			_, _ = s.Agent(terminal("art")).Start(1)
			_, _ = s.Person().Assign(1, *terminal("music"))
		}, func(s *Store) (Ticket, error) { return music(s).Finish(1) }, false},
	} {
		synctest.Test(t, func(t *testing.T) {
			store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
			must(t)(store.Person().New(NewTask{Title: "Fix"}))
			must(t)(store.Agent(terminal("art")).Watch(1))
			must(t)(music(store).Watch(1))
			test.before(store)
			must(t)(test.change(store))
			if store.WakesWorking(*terminal("music")) {
				t.Errorf("%s: it isn't gathered yet", test.name)
			}
			time.Sleep(gatherTime)
			waker := store.StartWake(*terminal("music"), true)
			if got := waker != nil; got != test.wakes || store.WakesWorking(*terminal("music")) {
				t.Errorf("%s wakes it while it works: %v, want %v", test.name, got, test.wakes)
			}
		})
	}

	synctest.Test(t, func(t *testing.T) {
		store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
		must(t)(store.Person().New(NewTask{Title: "One"}))
		must(t)(music(store).Watch(1))
		must(t)(store.Person().New(NewTask{Title: "Two", Terminal: terminal("music")}))
		must(t)(store.Person().Comment(1, "Hm", ""))
		time.Sleep(gatherTime)
		// Only ticket 1 is gathered, and it doesn't interrupt.
		must(t)(store.Person().Comment(2, "Hm", ""))
		if store.WakesWorking(*terminal("music")) {
			t.Fatal("ticket 2 is gathered for ticket 1")
		}
		soon := func() bool { ticket, _ := store.Get(2); return store.WakesSoon(ticket, *terminal("music")) }
		if !soon() {
			t.Fatal("ticket 2 doesn't say that it comes soon")
		}
		time.Sleep(gatherTime)
		waker := store.StartWake(*terminal("music"), true)
		if waker == nil || waker.Line != WakeLine([]int{2}) || !soon() {
			t.Fatalf("typed %+v", waker)
		}
		store.EndWake(waker, Sent, "")
		must(t)(store.Person().Comment(2, "Hm", ""))
		time.Sleep(gatherTime)
		if waiting(store, 1) != "music" || soon() || len(store.DueWakes()) != 0 {
			t.Fatal("the rest doesn't wait for the minute after the last wake")
		}
		time.Sleep(wakeEvery)
		if got := wakeAll(store, Sent); !slices.Equal(got, []string{"music " + WakeLine([]int{1, 2})}) {
			t.Fatalf("once idle, typed %q", got)
		}
	})
}

// A change while the line is being typed needs another wake.
func TestAChangeDuringAWakeWaits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := wakingStore(t)
		must(t)(store.Agent(terminal("art")).Comment(1, "One"))
		time.Sleep(gatherTime)
		waker := store.StartWake(*terminal("music"), false)
		if store.StartWake(*terminal("music"), false) != nil {
			t.Fatal("the same wake started twice")
		}
		must(t)(store.Agent(terminal("art")).Comment(1, "Two"))
		store.EndWake(waker, Unconfirmed, "")
		if got := waiting(store, 1); got != "engine music" {
			t.Fatalf("%q waits", got)
		}
	})
}

func TestTwoAgentsThatAnswerEachOtherStopAfterTenWakes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
		stopped := 0
		store.Observe(func(change Change) {
			if change.StoppedWaking() {
				stopped++
			}
		})
		must(t)(store.Agent(terminal("art")).Ask(decision("Which?")))
		must(t)(store.Agent(terminal("music")).Watch(1))
		loop := func() (woken int) {
			for range 300 {
				time.Sleep(10 * time.Second)
				for _, line := range wakeAll(store, Sent) {
					woken++
					name, _, _ := strings.Cut(line, " ")
					must(t)(store.Agent(terminal(name)).Comment(1, "Thanks!"))
				}
			}
			return woken
		}
		must(t)(store.Agent(terminal("art")).Comment(1, "Hello"))
		if woken := loop(); woken != 10 || stopped != 1 {
			t.Fatalf("woke %d times, and stopped %d times", woken, stopped)
		}
		// Comments of agents, a move and a restart don't start it again.
		must(t)(store.Agent(terminal("art")).Comment(1, "Anyone?"))
		must(t)(store.Person().Move(1, ""))
		if woken := loop(); woken != 0 || stopped != 1 {
			t.Fatalf("woke %d times more, and stopped %d times", woken, stopped)
		}
		ticket, _ := store.Get(1)
		if !ticket.WakingStopped() || strings.Count(whats(ticket), "not_woken") > 2 {
			t.Fatalf("trail = %s", whats(ticket))
		}
		must(t)(store.Person().Comment(1, "Go on", ""))
		if ticket, _ := store.Get(1); ticket.WakingStopped() {
			t.Fatal("the person's comment didn't start it again")
		}
		// Their comment wakes both agents, and that doesn't count.
		if woken := loop(); woken != 12 || stopped != 2 {
			t.Fatalf("woke %d times after the person's comment, and stopped %d times", woken, stopped)
		}
	})
}

// Once a ticket stopped waking agents, only an answer or a comment of the person's
// starts it again.
func TestWhatStartsWakingAgain(t *testing.T) {
	for _, test := range []struct {
		name   string
		task   bool
		change func(*Store) (Ticket, error)
		again  bool
		// wakes is how many the change itself wakes, which doesn't count.
		wakes int
	}{
		{"their comment", true, func(s *Store) (Ticket, error) { return s.Person().Comment(1, "Go on", "") }, true, 2},
		{"their answer", false, func(s *Store) (Ticket, error) {
			return s.Person().Answer(1, 1, Answer{Kind: Choice, Option: "A. Day"}, "")
		}, true, 0},
		{"their assignment to an agent", true, func(s *Store) (Ticket, error) { return s.Person().Assign(1, *terminal("music")) }, false, 1},
		{"their assignment to themselves", true, func(s *Store) (Ticket, error) { return s.Person().AssignToMe(1) }, false, 0},
		{"finishing it", true, func(s *Store) (Ticket, error) { return s.Person().Finish(1) }, false, 2},
		{"dropping it", true, func(s *Store) (Ticket, error) { return s.Person().Drop(1) }, false, 2},
		{"dropping the question", false, func(s *Store) (Ticket, error) { return s.Person().Drop(1) }, false, 2},
		{"an agent's comment", true, func(s *Store) (Ticket, error) { return s.Agent(terminal("engine")).Comment(1, "Hm") }, false, 0},
	} {
		synctest.Test(t, func(t *testing.T) {
			store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
			if test.task {
				must(t)(store.Person().New(NewTask{Title: "Fix"}))
				must(t)(store.Agent(terminal("art")).Watch(1))
			} else {
				must(t)(store.Agent(terminal("art")).Ask(decision("Which?")))
			}
			must(t)(store.Agent(terminal("music")).Watch(1))
			loop := func() (woken int) {
				for range 100 {
					time.Sleep(10 * time.Second)
					for _, line := range wakeAll(store, Sent) {
						woken++
						name, _, _ := strings.Cut(line, " ")
						must(t)(store.Agent(terminal(name)).Comment(1, "Thanks!"))
					}
				}
				return woken
			}
			must(t)(store.Agent(terminal("art")).Comment(1, "Hello"))
			loop()
			if ticket, _ := store.Get(1); !ticket.WakingStopped() {
				t.Fatalf("%s: it didn't stop", test.name)
			}
			ticket := must(t)(test.change(store))
			if ticket.WakingStopped() == test.again {
				t.Errorf("%s: it still says stopped: %v", test.name, !test.again)
			}
			must(t)(store.Agent(terminal("art")).Comment(1, "And now?"))
			want := test.wakes
			if test.again {
				want += 10
			}
			if woken := loop(); woken != want {
				t.Errorf("%s: woke %d times more, want %d", test.name, woken, want)
			}
		})
	}
}

// The person's own changes wake everyone the page names, however many watch, and
// count for nothing.
func TestThePersonsChangesNeverStopWaking(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
		stopped := 0
		store.Observe(func(change Change) {
			if change.StoppedWaking() {
				stopped++
			}
		})
		must(t)(store.Agent(terminal("art")).Ask(Question{Title: text("Good?"), Review: true}))
		for number := range 12 {
			must(t)(store.Agent(terminal("w" + itoa(number))).Watch(1))
		}
		// woken are the terminals that a change wakes within two minutes.
		woken := func(change Ticket, err error) (count int) {
			must(t)(change, err)
			for range 12 {
				time.Sleep(10 * time.Second)
				count += len(wakeAll(store, Sent))
			}
			return count
		}
		person := store.Person()
		is := func(what string, got, want, stops int) {
			t.Helper()
			if got != want || stopped != stops {
				t.Fatalf("%s woke %d, want %d, and it stopped %d times, want %d", what, got, want, stopped, stops)
			}
		}
		is("a comment", woken(person.Comment(1, "Hm", "")), 13, 0)
		is("another comment", woken(person.Comment(1, "Hm", "")), 13, 0)
		answer := Answer{Kind: Changes, Note: "Brighter"}
		ticket, _, err := person.AnswerAndSend(1, 1, answer, "", Reply{Source: Handle(*terminal("art")), Text: AnswerText(1, answer), Now: Whole})
		// The agent that asked gets the answer itself.
		is("an answer", woken(ticket, err), 12, 0)
		ticket, err = store.Agent(terminal("art")).AskAgain(1, Question{})
		is("an agent that asks again", woken(ticket, err), 10, 1)
		is("a new assignee, once waking stopped", woken(person.Assign(1, *terminal("new"))), 1, 1)
		is("an agent's comment, once waking stopped", woken(store.Agent(terminal("w1")).Comment(1, "Hm")), 0, 1)
		is("a comment that starts it again", woken(person.Comment(1, "Hm", "")), 14, 1)
		// What an agent does while the person's change waits takes nothing away.
		must(t)(store.Agent(terminal("w1")).Comment(1, "Hm"))
		is("a comment right after an agent's", woken(person.Comment(1, "Hm", "")), 14, 1)
		is("dropping it", woken(person.Drop(1)), 14, 1)
		ticket, _ = store.Get(1)
		if ticket.WakingStopped() {
			t.Fatalf("trail = %s", whats(ticket))
		}
	})
}

func lastReasons(ticket Ticket) string {
	var list []string
	for _, entry := range ticket.Trail {
		if entry.aboutWaking() {
			list = append(list, entry.Whom.Terminal.Tab+" "+string(entry.What)+" "+entry.Text)
		}
	}
	slices.Sort(list)
	return strings.Join(list, ", ")
}

func TestTurningWakingOffDropsWhatWaits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
		must(t)(store.Agent(terminal("art")).Ask(decision("Which?")))
		must(t)(store.Agent(terminal("engine")).Watch(1))
		must(t)(store.Person().Comment(1, "Hm", ""))
		time.Sleep(gatherTime)
		waker := store.StartWake(*terminal("engine"), false)
		if err := store.Person().SetWaking(false); err != nil {
			t.Fatal(err)
		}
		if waker.Context.Err() == nil {
			t.Fatal("the line Herdr holds back isn't stopped")
		}
		store.EndWake(waker, NotSent, UnsentStopped)
		ticket, _ := store.Get(1)
		if got := lastReasons(ticket); got != "art not_woken off, engine not_woken off" || len(ticket.Wakes) != 0 {
			t.Fatalf("trail = %s", got)
		}
		must(t)(store.Person().Comment(1, "Hm", ""))
		if store.DueWakes() != nil || store.StartWake(*terminal("art"), false) != nil || waiting(store, 1) != "" {
			t.Fatal("it wakes while off")
		}
	})
}

// Waking is on until the person turns it off. What they chose is kept, and it is
// off when it can't be read.
func TestWakingIsOnAtFirstAndKeepsWhatThePersonChose(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tickets")
	store := openStore(t, dir)
	restart := func() {
		store.Close()
		store = openStore(t, dir)
	}
	must(t)(store.Agent(terminal("art")).Ask(decision("Which?")))
	must(t)(store.Agent(terminal("music")).Comment(1, "Hm"))
	if !store.Waking() || waiting(store, 1) != "art" {
		t.Fatal("waking isn't on at first")
	}
	// Tickets from before, without a setting.
	if restart(); !store.Waking() {
		t.Fatal("a restart without a choice turned it off")
	}
	for _, on := range []bool{false, true, false} {
		if err := store.Person().SetWaking(on); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if restart(); store.Waking() != on {
				t.Fatalf("a restart changed it from %v", on)
			}
		}
	}
	for _, broken := range []string{
		"", "{", "null", "true", `{"version":1}`, `{"on":true}`, `{"version":2,"on":true}`, `{"version":1,"on":"true"}`, `{"version":1,"on":true,"who":"me"}`,
		`{"version":1,"on":true}garbage`, `{"version":1,"on":true}{"version":1,"on":false}`, `{"version":1,"on":false,"on":true}`, `{"version":1,"ON":true}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, wakingName), []byte(broken), 0o600); err != nil {
			t.Fatal(err)
		}
		if restart(); store.Waking() {
			t.Fatalf("%q reads as on", broken)
		}
	}
	// So do links, to nothing or to a good file.
	path := filepath.Join(dir, wakingName)
	good := filepath.Join(t.TempDir(), "good")
	if err := os.WriteFile(good, []byte(`{"version":1,"on":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{filepath.Join(dir, "nothing"), "nothing", good} {
		if err := errors.Join(os.Remove(path), os.Symlink(target, path)); err != nil {
			t.Fatal(err)
		}
		if restart(); store.Waking() {
			t.Fatalf("a link to %s reads as on", target)
		}
	}
	// The person can turn it on again over a broken file.
	if err := store.Person().SetWaking(true); err != nil {
		t.Fatal(err)
	}
	if restart(); !store.Waking() {
		t.Fatal("turning it on over a broken file isn't kept")
	}
}

// Herdr holds the line back while somebody types. Once its terminal stops watching
// a ticket in it, it must not be typed. The other tickets in it then wait again.
func TestAWatcherThatLeavesStopsTheLineHerdrHoldsBack(t *testing.T) {
	for name, leave := range map[string]func(*Store){
		"removed":          func(s *Store) { _, _ = s.Person().RemoveWatcher(1, Handle(*terminal("music"))) },
		"stopped watching": func(s *Store) { _, _ = s.Agent(terminal("music")).Unwatch(1) },
		"removed and added again": func(s *Store) {
			_, _ = s.Person().RemoveWatcher(1, Handle(*terminal("music")))
			_, _ = s.Person().AddWatcher(1, *terminal("music"))
		},
	} {
		for _, typed := range []bool{false, true} {
			synctest.Test(t, func(t *testing.T) {
				store := wakingStore(t)
				must(t)(store.Agent(terminal("music")).Ask(decision("Second")))
				must(t)(store.Person().Comment(1, "Hm", ""))
				must(t)(store.Person().Comment(2, "Hm", ""))
				time.Sleep(gatherTime)
				waker := store.StartWake(*terminal("music"), false)
				// Another watcher that leaves doesn't stop it.
				must(t)(store.Agent(terminal("engine")).Unwatch(1))
				if waker.Line != WakeLine([]int{1, 2}) || waker.Context.Err() != nil {
					t.Fatalf("%s: %q, %v", name, waker.Line, waker.Context.Err())
				}
				leave(store)
				if waker.Context.Err() == nil {
					t.Fatalf("%s: the line Herdr holds back isn't stopped", name)
				}
				want := "music not_woken unwatched; ; music"
				if typed {
					// It was typed just before.
					store.EndWake(waker, Sent, "")
					want = "music woke ; music woke ; "
				} else {
					store.EndWake(waker, NotSent, UnsentStopped)
				}
				first, _ := store.Get(1)
				second, _ := store.Get(2)
				if got := lastReasons(first) + "; " + lastReasons(second) + "; " + waiting(store, 2); got != want {
					t.Fatalf("%s: %q, want %q", name, got, want)
				}
				if typed {
					return
				}
				// Nothing was typed, so it doesn't have to wait for a minute.
				if got := wakeAll(store, Sent); !slices.Contains(got, "music "+WakeLine([]int{2})) {
					t.Fatalf("%s: then woke %q", name, got)
				}
			})
		}
	}
}

// Nor may its former assignee get it once the ticket is somebody else's, or
// nobody's. The lines to its other watchers go on.
func TestReassigningATicketStopsTheLineHerdrHoldsBack(t *testing.T) {
	music := func(s *Store) Agent { return s.Agent(terminal("music")) }
	for name, reassign := range map[string]func(*Store) (Ticket, error){
		"to the person":    func(s *Store) (Ticket, error) { return s.Person().AssignToMe(1) },
		"to another agent": func(s *Store) (Ticket, error) { return s.Person().Assign(1, *terminal("art")) },
		"to nobody":        func(s *Store) (Ticket, error) { return s.Person().AssignNobody(1) },
		"given up by it":   func(s *Store) (Ticket, error) { return music(s).GiveUp(1) },
		"away and back": func(s *Store) (Ticket, error) {
			_, _ = s.Person().AssignToMe(1)
			return s.Person().Assign(1, *terminal("music"))
		},
		"given to a person": func(s *Store) (Ticket, error) { return music(s).GiveToPerson(1) },
	} {
		for _, typed := range []bool{false, true} {
			synctest.Test(t, func(t *testing.T) {
				store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
				for number := 1; number <= 2; number++ {
					must(t)(store.Person().New(NewTask{Title: "Fix", Terminal: terminal("music")}))
					must(t)(music(store).Start(number))
					must(t)(store.Person().AddWatcher(number, *terminal("engine")))
					must(t)(store.Person().Comment(number, "Hm", ""))
				}
				time.Sleep(gatherTime)
				waker, other := store.StartWake(*terminal("music"), true), store.StartWake(*terminal("engine"), false)
				if waker.Line != WakeLine([]int{1, 2}) || waker.Context.Err() != nil {
					t.Fatalf("%s: %q, %v", name, waker.Line, waker.Context.Err())
				}
				must(t)(reassign(store))
				if waker.Context.Err() == nil {
					t.Fatalf("%s: the line Herdr holds back isn't stopped", name)
				}
				if other.Context.Err() != nil {
					t.Fatalf("%s: another watcher's line is stopped", name)
				}
				want := "music not_woken reassigned; ; music"
				if typed {
					// It was typed just before.
					store.EndWake(waker, Sent, "")
					want = "music woke ; music woke ; "
				} else {
					store.EndWake(waker, NotSent, UnsentStopped)
				}
				first, _ := store.Get(1)
				second, _ := store.Get(2)
				if got := lastReasons(first) + "; " + lastReasons(second) + "; " + waiting(store, 2); got != want {
					t.Fatalf("%s: %q, want %q", name, got, want)
				}
			})
		}
	}
}

// Nor may it be typed once one of its tickets is deleted.
func TestDeletingATicketStopsTheLineHerdrHoldsBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := wakingStore(t)
		must(t)(store.Agent(terminal("music")).Ask(decision("Second")))
		must(t)(store.Agent(terminal("art")).Ask(decision("Third")))
		must(t)(store.Person().Comment(1, "Hm", ""))
		must(t)(store.Person().Comment(2, "Hm", ""))
		time.Sleep(gatherTime)
		music, engine := store.StartWake(*terminal("music"), false), store.StartWake(*terminal("engine"), false)
		if err := store.Person().Delete(3); err != nil {
			t.Fatal(err)
		}
		if music.Line != WakeLine([]int{1, 2}) || music.Context.Err() != nil || engine.Context.Err() != nil {
			t.Fatalf("deleting another ticket stopped %q", music.Line)
		}
		if err := store.Person().Delete(1); err != nil {
			t.Fatal(err)
		}
		if music.Context.Err() == nil || engine.Context.Err() == nil {
			t.Fatal("the lines Herdr holds back aren't stopped")
		}
		store.EndWake(music, NotSent, UnsentStopped)
		store.EndWake(engine, NotSent, UnsentStopped)
		if _, err := store.Get(1); err == nil {
			t.Fatal("the deleted ticket is back")
		}
		second, _ := store.Get(2)
		if got := lastReasons(second); got != "" || waiting(store, 2) != "music" {
			t.Fatalf("trail = %s, waiting %s", got, waiting(store, 2))
		}
		if got := wakeAll(store, Sent); !slices.Equal(got, []string{"music " + WakeLine([]int{2})}) {
			t.Fatalf("then woke %q", got)
		}
	})
}

// A wake that waited when Shepherdr stopped waits on, and one that was being typed
// is never typed again.
func TestARestartKeepsWhatWaits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := wakingStore(t)
		must(t)(store.Person().Comment(1, "Hm", ""))
		time.Sleep(gatherTime)
		// Shepherdr stops while the line to music may have been typed.
		store.StartWake(*terminal("music"), false)
		store.Close()
		for range 2 {
			store = openStore(t, store.dir)
			ticket, _ := store.Get(1)
			if got := lastReasons(ticket); got != "music wake_unconfirmed " || waiting(store, 1) != "art engine" {
				t.Fatalf("trail = %s, waiting %s", got, waiting(store, 1))
			}
			store.Close()
		}
		// The agents come back in new processes: each gets one line.
		store = openStore(t, store.dir)
		for _, name := range []string{"art", "engine"} {
			back := *terminal(name)
			back.PID, back.Start = 200, 9
			waker := store.StartWake(back, false)
			if waker == nil || waker.Line != WakeLine([]int{1}) {
				t.Fatalf("%s: waker = %+v", name, waker)
			}
			store.EndWake(waker, Sent, "")
		}
		if ticket, _ := store.Get(1); len(ticket.Wakes) != 0 || store.StartWake(*terminal("music"), false) != nil {
			t.Fatalf("wakes = %+v", ticket.Wakes)
		}
	})
}

func TestAClosedWatcherIsntWoken(t *testing.T) {
	store := wakingStore(t)
	must(t)(store.Person().Comment(1, "Hm", ""))
	store.dropClosed(func(source shares.Source) bool { return source.Tab == "music" })
	ticket, _ := store.Get(1)
	if got := whats(ticket); !strings.HasSuffix(got, "commented not_woken watcher_closed") || waiting(store, 1) != "art engine" {
		t.Fatalf("trail = %s, waiting %s", got, waiting(store, 1))
	}
	// Nor while Herdr holds the line back.
	waker := store.StartWake(*terminal("art"), false)
	store.dropClosed(func(source shares.Source) bool { return source.Tab == "art" })
	store.EndWake(waker, NotSent, UnsentStopped)
	ticket, _ = store.Get(1)
	if got := lastReasons(ticket); got != "art not_woken closed, music not_woken closed" || waker.Context.Err() == nil {
		t.Fatalf("trail = %s", got)
	}
}

// A watch ends for every agent in that terminal, also for another kind of agent
// in the same shell process, and so do the wakes that wait for it.
func TestAnEndedWatchEndsEveryWakeOfItsTerminal(t *testing.T) {
	claude := *terminal("music")
	codex := claude
	codex.Agent = "codex"
	for name, leave := range map[string]func(*Store){
		"unwatched from the same shell": func(s *Store) { must(t)(s.Agent(&codex).Unwatch(1)) },
		"removed by the person":         func(s *Store) { must(t)(s.Person().RemoveWatcher(1, Handle(claude))) },
		"terminal removed":              func(s *Store) { s.dropClosed(func(source shares.Source) bool { return source.Tab == "music" }) },
	} {
		synctest.Test(t, func(t *testing.T) {
			store := wakingStore(t)
			must(t)(store.Person().Comment(1, "Hm", ""))
			leave(store)
			if got := waiting(store, 1); got != "art engine" {
				t.Fatalf("%s: waiting %q", name, got)
			}
			time.Sleep(gatherTime)
			// The other watchers are still woken.
			if got := wakeAll(store, Sent); !slices.Equal(got, []string{"art " + WakeLine([]int{1}), "engine " + WakeLine([]int{1})}) {
				t.Fatalf("%s: woke %q", name, got)
			}
			if ticket, _ := store.Get(1); len(ticket.Wakes) != 0 {
				t.Fatalf("%s: wakes = %+v", name, ticket.Wakes)
			}
		})
	}
}

// Nor is the line Herdr holds back for it typed.
func TestUnwatchingFromTheSameShellStopsTheLineHerdrHoldsBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := wakingStore(t)
		codex := *terminal("music")
		codex.Agent = "codex"
		must(t)(store.Person().Comment(1, "Hm", ""))
		time.Sleep(gatherTime)
		waker := store.StartWake(*terminal("music"), false)
		must(t)(store.Agent(&codex).Unwatch(1))
		if waker.Context.Err() == nil {
			t.Fatal("the line Herdr holds back isn't stopped")
		}
		store.EndWake(waker, NotSent, UnsentStopped)
		if ticket, _ := store.Get(1); lastReasons(ticket) != "music not_woken unwatched" {
			t.Fatalf("trail = %s", lastReasons(ticket))
		}
	})
}

// A wake that an earlier Shepherdr kept after its terminal stopped watching is
// dropped rather than typed.
func TestAWakeForATerminalThatDoesntWatchIsDropped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := wakingStore(t)
		must(t)(store.Person().Comment(1, "Hm", ""))
		store.mu.Lock()
		ticket := store.tickets[1].clone()
		ticket.Watchers = slices.DeleteFunc(ticket.Watchers, func(w Watcher) bool { return w.Terminal.Tab == "music" })
		if err := store.write(fileName(1), ticket); err != nil {
			t.Fatal(err)
		}
		store.mu.Unlock()
		store.Close()
		store = openStore(t, store.dir)
		if got := waiting(store, 1); got != "art engine music" {
			t.Fatalf("waiting %q", got)
		}
		time.Sleep(gatherTime)
		if got := wakeAll(store, Sent); len(got) != 2 || slices.ContainsFunc(got, func(line string) bool { return strings.HasPrefix(line, "music") }) {
			t.Fatalf("woke %q", got)
		}
		if store.StartWake(*terminal("music"), false) != nil {
			t.Fatal("music can still be woken")
		}
		if ticket, _ := store.Get(1); lastReasons(ticket) != "art woke , engine woke , music not_woken unwatched" {
			t.Fatalf("trail = %s", lastReasons(ticket))
		}
	})
}

// Review repro: claude watched #1 in a shell and quit; codex runs in the same
// shell process and unwatches #1. claude's waiting wake mustn't be left behind.
func TestReviewUnwatchByOtherKindSameProcess(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := wakingStore(t)
		claude := terminal("music")
		codex := *claude
		codex.Agent = "codex"
		must(t)(store.Person().Comment(1, "Hm", ""))
		if w := waiting(store, 1); w != "art engine music" {
			t.Fatalf("waiting %q", w)
		}
		must(t)(store.Agent(&codex).Unwatch(1))
		time.Sleep(gatherTime)
		for _, l := range wakeAll(store, Sent) {
			if strings.HasPrefix(l, "music") {
				t.Errorf("music (claude) woken for #1 after its terminal unwatched it: %q", l)
			}
		}
	})
}

// wait --change is for changes to the ticket. Waking others isn't one.
func TestWakingOthersDoesntEndAWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := wakingStore(t)
		must(t)(store.Person().Comment(1, "Hm", ""))
		before, _ := store.Get(1)
		time.Sleep(gatherTime)
		done := false
		go func() {
			_, _, _ = store.Wait(t.Context(), 1, true)
			done = true
		}()
		synctest.Wait()
		if got := wakeAll(store, Sent); len(got) != 3 {
			t.Fatalf("woke %q", got)
		}
		synctest.Wait()
		after, _ := store.Get(1)
		if done || after.changed() != before.changed() {
			t.Fatal("a wake counts as a change")
		}
		must(t)(store.Person().Comment(1, "Now", ""))
		synctest.Wait()
		if !done {
			t.Fatal("a comment doesn't count as a change")
		}
	})
}

func TestSavingAnAnswerThatCantBeSent(t *testing.T) {
	day := Answer{Kind: Choice, Option: "A. Day"}
	cant := Saved{Now: Nothing}

	// What the page showed no longer holds: nothing is saved, and nobody woken.
	store := wakingStore(t)
	refused(t, Differs)(store.Person().AnswerAndSave(1, 1, day, "k1", Saved{Now: Whole}))
	refused(t, Differs)(store.Person().AnswerAndSave(1, 1, day, "k1", Saved{Now: Notice}))
	if ticket, _ := store.Get(1); ticket.Answer != nil || len(ticket.Wakes) != 0 {
		t.Fatalf("after refusals = %+v", ticket)
	}
	// Save only saves and wakes nobody, as the page said, also once Send went away.
	if saved := must(t)(wakingStore(t).Person().AnswerAndSave(1, 1, day, "k1", Saved{SendOffered: true})); saved.Answer == nil || len(saved.Wakes) != 0 {
		t.Fatalf("Save only = %+v", saved)
	}

	// The person's own change: it doesn't count as one of maxWakes, and comes even
	// after waking stopped.
	answered := must(t)(store.Person().AnswerAndSave(1, 1, day, "k1", cant))
	if answered.State != Finished || len(answered.Wakes) != 3 || slices.ContainsFunc(answered.Wakes, func(w Wake) bool { return !w.ByPerson }) {
		t.Fatalf("answered = %+v", answered)
	}
	// A second tap, also once Send is back, changes nothing and wakes nobody again.
	again := must(t)(store.Person().AnswerAndSave(1, 1, day, "k1", Saved{SendOffered: true, Now: Whole}))
	if len(again.Trail) != len(answered.Trail) || len(again.Wakes) != 3 {
		t.Fatalf("again = %+v", again)
	}
	if lines := wakeAll(store, Sent); len(lines) != 0 {
		t.Fatalf("woken before the changes were gathered: %q", lines)
	}
	store.mu.Lock()
	for index := range store.tickets[1].Wakes {
		store.tickets[1].Wakes[index].Since = now().Add(-gatherTime)
	}
	store.mu.Unlock()
	if lines := wakeAll(store, Sent); len(lines) != 3 || !strings.HasSuffix(lines[0], WakeLine([]int{1})) {
		t.Fatalf("woken = %q", lines)
	}
	ticket := must(t)(store.Get(1))
	if got := whats(ticket); got != "asked watched watched watched answered woke woke woke" {
		t.Fatalf("trail = %s", got)
	}

	// The file keeps the v0.10.1 form: nothing on the answer says it woke anybody.
	data, err := os.ReadFile(filepath.Join(store.dir, fileName(1)))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Trail []map[string]any `json:"trail"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	entry := file.Trail[4]
	keys := slices.Sorted(maps.Keys(entry))
	if entry["what"] != "answered" || !slices.Equal(keys, []string{"answer", "at", "from", "key", "to", "what", "who"}) {
		t.Fatalf("saved answer = %v", entry)
	}

	// With waking off, it wakes nobody.
	off := wakingStore(t)
	if err := off.Person().SetWaking(false); err != nil {
		t.Fatal(err)
	}
	if ticket := must(t)(off.Person().AnswerAndSave(1, 1, day, "", cant)); len(ticket.Wakes) != 0 {
		t.Fatalf("with waking off = %+v", ticket.Wakes)
	}

	// Nobody watches a question asked from outside Herdr.
	outside := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	must(t)(outside.Agent(nil).Ask(decision("Which?")))
	if ticket := must(t)(outside.Person().AnswerAndSave(1, 1, day, "", cant)); ticket.State != Finished || len(ticket.Wakes) != 0 {
		t.Fatalf("from outside = %+v", ticket)
	}

	// The terminal that asked is gone, and another agent still watches.
	gone := wakingStore(t)
	gone.dropClosed(func(source shares.Source) bool { return source.Tab == "art" })
	if ticket := must(t)(gone.Person().AnswerAndSave(1, 1, day, "", cant)); waiting(gone, 1) != "engine music" {
		t.Fatalf("with the asker gone = %+v", ticket.Wakes)
	}

	// A task's review wakes its creator and the agent that asked for it.
	task := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	art, _ := startedTask(t, task)
	must(t)(art.AskAgain(1, review("Look at the sail.")))
	// Asking for the review woke the creator already.
	task.DropWake(*terminal("engine"), UnsentClosed)
	approved := Answer{Kind: Approved}
	refused(t, Differs)(task.Person().AnswerAndSave(1, 2, approved, "", Saved{Now: Whole}))
	must(t)(task.Person().AnswerAndSave(1, 2, approved, "", cant))
	if got := waiting(task, 1); got != "art engine" {
		t.Fatalf("the review wakes %q", got)
	}
	// Save only of a review, or asking for changes, wakes nobody.
	quiet := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	art, _ = startedTask(t, quiet)
	must(t)(art.AskAgain(1, review("Look at the sail.")))
	quiet.DropWake(*terminal("engine"), UnsentClosed)
	must(t)(quiet.Person().AnswerAndSave(1, 2, Answer{Kind: Changes, Note: "Bigger"}, "", Saved{SendOffered: true, Now: Whole}))
	if got := waiting(quiet, 1); got != "" {
		t.Fatalf("Save only of a review wakes %q", got)
	}
}

// gather makes every wake of a ticket gathered long enough.
func gather(store *Store, number int) {
	store.mu.Lock()
	defer store.mu.Unlock()
	for index := range store.tickets[number].Wakes {
		store.tickets[number].Wakes[index].Since = now().Add(-gatherTime)
	}
}

// failedSends are a decision, a review and a task's review, each asked by art and
// answered with Send. Each returns its store, with ticket 1 and where the answer
// is in its trail. Before the result, the other watchers wait already.
var failedSends = map[string]func(*testing.T) (*Store, int){
	"a decision": func(t *testing.T) (*Store, int) {
		store := wakingStore(t)
		day := Answer{Kind: Choice, Option: "A. Day"}
		_, of, err := store.Person().AnswerAndSend(1, 1, day, "", Reply{Source: Handle(*terminal("art")), Text: AnswerText(1, day), Now: Whole})
		if err != nil || of == 0 || waiting(store, 1) != "engine music" {
			t.Fatalf("sent = %d %v, %q wait", of, err, waiting(store, 1))
		}
		return store, of
	},
	"a review": func(t *testing.T) (*Store, int) {
		store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
		must(t)(store.Agent(terminal("art")).Ask(Question{Title: text("The theme"), Review: true}))
		must(t)(store.Agent(terminal("music")).Watch(1))
		changes := Answer{Kind: Changes, Note: "Louder"}
		_, of, err := store.Person().AnswerAndSend(1, 1, changes, "", Reply{Source: Handle(*terminal("art")), Text: AnswerText(1, changes), Now: Whole})
		if err != nil || of == 0 || waiting(store, 1) != "music" {
			t.Fatalf("sent = %d %v, %q wait", of, err, waiting(store, 1))
		}
		return store, of
	},
	"a task's review": func(t *testing.T) (*Store, int) {
		store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
		art, _ := startedTask(t, store)
		must(t)(art.AskAgain(1, review("Look at the sail.")))
		// Asking for the review woke the creator already.
		store.DropWake(*terminal("engine"), UnsentClosed)
		approved := Answer{Kind: Approved}
		_, of, err := store.Person().AnswerAndSend(1, 2, approved, "", Reply{Source: Handle(*terminal("art")), Text: AnswerText(1, approved), Now: Whole})
		if err != nil || of == 0 || waiting(store, 1) != "engine" {
			t.Fatalf("sent = %d %v, %q wait", of, err, waiting(store, 1))
		}
		return store, of
	},
}

func TestAFailedSendWakesTheAgentThatAsked(t *testing.T) {
	notSent := []Unsent{UnsentBlocked, UnsentError, UnsentUnknown, UnsentClosed, UnsentNoAgent, UnsentOtherAgent, UnsentChanged,
		UnsentUnreachable, UnsentUnsupported, UnsentOldCore, UnsentSignedOut}
	for name, sent := range failedSends {
		first, _ := sent(t)
		others := waiting(first, 1)
		// Nothing was typed: the terminal that asked is woken too, for the person's
		// own change, so it doesn't count as one of maxWakes.
		for _, why := range notSent {
			store, of := sent(t)
			if err := store.SendResult(1, of, NotSent, why); err != nil {
				t.Fatal(err)
			}
			ticket := must(t)(store.Get(1))
			index := slices.IndexFunc(ticket.Wakes, func(w Wake) bool { return sameAgent(w.Terminal, *terminal("art")) })
			if index < 0 || !ticket.Wakes[index].ByPerson || ticket.Wakes[index].Tried || waiting(store, 1) != strings.TrimSpace("art "+others) {
				t.Errorf("%s, not sent because %s: %+v", name, why, ticket.Wakes)
			}
		}
		// The answer may be there, or it is.
		for _, result := range []struct {
			what What
			why  Unsent
		}{{Unconfirmed, ""}, {Unconfirmed, UnsentNoAgent}, {Unconfirmed, UnsentClosed}, {Sent, ""}} {
			store, of := sent(t)
			if err := store.SendResult(1, of, result.what, result.why); err != nil {
				t.Fatal(err)
			}
			if got := waiting(store, 1); got != others {
				t.Errorf("%s, %s %s wakes %q", name, result.what, result.why, got)
			}
		}
	}
}

// ticketFile is a ticket's file, as a store that opens it reads it.
func ticketFile(t *testing.T, store *Store, number int) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(store.dir, fileName(number)))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestAFailedSendWakesUnderTheUsualRules(t *testing.T) {
	for name, sent := range failedSends {
		// With waking off, nobody.
		store, of := sent(t)
		if err := store.Person().SetWaking(false); err != nil {
			t.Fatal(err)
		}
		if err := store.SendResult(1, of, NotSent, UnsentBlocked); err != nil {
			t.Fatal(err)
		}
		if got := waiting(store, 1); got != "" {
			t.Errorf("%s with waking off wakes %q", name, got)
		}

		// Only a terminal that still watches.
		store, of = sent(t)
		must(t)(store.Agent(terminal("art")).Unwatch(1))
		if err := store.SendResult(1, of, NotSent, UnsentBlocked); err != nil {
			t.Fatal(err)
		}
		if got := waiting(store, 1); strings.Contains(got, "art") {
			t.Errorf("%s wakes a terminal that stopped watching: %q", name, got)
		}

		// Only that terminal and its kind of agent: another kind there after a restart
		// watches as itself, and isn't woken.
		store, of = sent(t)
		codex := *terminal("art")
		codex.PID, codex.Agent = codex.PID+1, "codex"
		must(t)(store.Person().AddWatcher(1, codex))
		if err := store.SendResult(1, of, NotSent, UnsentOtherAgent); err != nil {
			t.Fatal(err)
		}
		ticket := must(t)(store.Get(1))
		if ticket.Waking(codex) || !ticket.Waking(*terminal("art")) {
			t.Errorf("%s wakes %+v", name, ticket.Wakes)
		}

		// A Herdr TUI terminal never.
		tuiStore := openStore(t, filepath.Join(t.TempDir(), "tickets"))
		tui := *terminal("art")
		tui.Herdr = "tui"
		must(t)(tuiStore.Agent(&tui).Ask(decision("Which?")))
		day := Answer{Kind: Choice, Option: "A. Day"}
		_, tuiOf, err := tuiStore.Person().AnswerAndSend(1, 1, day, "", Reply{Source: Handle(tui), Text: AnswerText(1, day), Now: Nothing})
		if err != nil {
			t.Fatal(err)
		}
		if err := tuiStore.SendResult(1, tuiOf, NotSent, UnsentTUI); err != nil {
			t.Fatal(err)
		}
		if got := waiting(tuiStore, 1); got != "" {
			t.Errorf("a Herdr TUI asker wakes %q", got)
		}
	}
}

// One notice, also after a second result and across restarts. The answer itself
// is never typed again.
func TestAFailedSendWakesOnce(t *testing.T) {
	for name, sent := range failedSends {
		store, of := sent(t)
		if err := store.SendResult(1, of, NotSent, UnsentBlocked); err != nil {
			t.Fatal(err)
		}
		// A restart keeps the wake that waits, as it is, and in v0.10.1's form.
		before := ticketFile(t, store, 1)
		store.Close()
		store = openStore(t, store.dir)
		if after := ticketFile(t, store, 1); string(after) != string(before) {
			t.Errorf("%s: a restart changed the file:\n%s\n%s", name, before, after)
		}
		if !strings.Contains(waiting(store, 1), "art") {
			t.Fatalf("%s: after a restart %q wait", name, waiting(store, 1))
		}
		// Not before the changes were gathered, then once.
		if lines := wakeAll(store, Sent); len(lines) != 0 {
			t.Fatalf("%s woke at once: %q", name, lines)
		}
		gather(store, 1)
		var art []string
		for _, line := range wakeAll(store, Sent) {
			if strings.HasPrefix(line, "art ") {
				art = append(art, line)
			}
		}
		if len(art) != 1 || art[0] != "art "+WakeLine([]int{1}) {
			t.Fatalf("%s woke art with %q", name, art)
		}
		// Nothing makes another one: a second result, a restart, an hour.
		if err := store.SendResult(1, of, NotSent, UnsentClosed); err != nil {
			t.Fatal(err)
		}
		store.Close()
		store = openStore(t, store.dir)
		gather(store, 1)
		ticket := must(t)(store.Get(1))
		if lines := wakeAll(store, Sent); len(lines) != 0 || len(ticket.Wakes) != 0 {
			t.Fatalf("%s woke again: %q %+v", name, lines, ticket.Wakes)
		}
		results, woke := 0, 0
		for _, entry := range ticket.Trail {
			switch {
			case entry.Of == of:
				results++
			case entry.What == Woke && entry.Whom.is(terminalWho(*terminal("art"))):
				woke++
			}
		}
		if results != 1 || woke != 1 || ticket.Delivery().Result != NotSent {
			t.Fatalf("%s: trail %s", name, whats(ticket))
		}

		// Stopped while the notice was being typed: it is never typed again.
		store, of = sent(t)
		if err := store.SendResult(1, of, NotSent, UnsentBlocked); err != nil {
			t.Fatal(err)
		}
		gather(store, 1)
		if waker := store.StartWake(*terminal("art"), false); waker == nil {
			t.Fatalf("%s: nothing to wake", name)
		}
		store.Close()
		store = openStore(t, store.dir)
		gather(store, 1)
		for _, line := range wakeAll(store, Sent) {
			if strings.HasPrefix(line, "art ") {
				t.Fatalf("%s woke art again after a restart: %q", name, line)
			}
		}
		if ticket := must(t)(store.Get(1)); !strings.Contains(whats(ticket), "wake_unconfirmed") {
			t.Fatalf("%s: trail %s", name, whats(ticket))
		}
	}
}

// Shepherdr stopped while the answer was on its way: it may be there, so nothing
// follows it.
func TestASendThatAShepherdrLeftWakesNobodyMore(t *testing.T) {
	for name, sent := range failedSends {
		store, _ := sent(t)
		others := waiting(store, 1)
		store.Close()
		store = openStore(t, store.dir)
		ticket := must(t)(store.Get(1))
		if ticket.Delivery().Result != Unconfirmed || waiting(store, 1) != others {
			t.Errorf("%s after a restart: %+v, %q wait", name, ticket.Delivery(), waiting(store, 1))
		}
	}
}

// The line about a new task that typed nothing wakes nobody: it isn't an answer.
func TestANewTaskThatWasntSentWakesNobody(t *testing.T) {
	store := wakingStore(t)
	task, of, err := store.Person().NewAndSend(NewTask{Title: "Fix it", Terminal: terminal("pb"), Key: "k"}, "")
	if err != nil || of == 0 {
		t.Fatal(err)
	}
	if err := store.SendResult(task.Number, of, NotSent, UnsentBlocked); err != nil {
		t.Fatal(err)
	}
	if got := waiting(store, task.Number); got != "" {
		t.Errorf("wakes %q", got)
	}
}
