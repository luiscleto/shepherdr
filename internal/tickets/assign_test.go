package tickets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/luiscleto/shepherdr/internal/shares"
)

func TestWhichTicketsAnAgentCanAssign(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	art, engine, music, outside := store.Agent(terminal("art")), store.Agent(terminal("engine")), store.Agent(terminal("music")), store.Agent(nil)
	person := store.Person()

	// Nobody's, whoever asked.
	must(t)(person.New(NewTask{Title: "One"}))
	given := must(t)(art.Assign(1, *terminal("engine")))
	if !given.assignedTo(*terminal("engine")) || !given.watching(*terminal("engine")) || given.State != Open || !given.Assignee.By.is(terminalWho(*terminal("art"))) {
		t.Fatalf("given = %+v", given)
	}
	// Not somebody else's, even before it was started, as another agent created it.
	refused(t, NotAllowed)(art.Assign(1, *terminal("music")))
	refused(t, NotAllowed)(art.Take(1))
	refused(t, NotAllowed)(art.GiveToPerson(1))
	// Its own, also once started, and then it is Open.
	must(t)(engine.Start(1))
	if given := must(t)(engine.Assign(1, *terminal("music"))); given.State != Open || !given.assignedTo(*terminal("music")) {
		t.Fatalf("handed on = %+v", given)
	}
	must(t)(music.Start(1))
	must(t)(music.Finish(1))
	refused(t, WrongState)(music.Assign(1, *terminal("engine")))
	refused(t, WrongState)(art.Assign(1, *terminal("engine")))

	// A task it created, until its assignee started it, whatever happens after.
	must(t)(art.New(task("Two"), ForNobody))
	must(t)(art.Assign(2, *terminal("engine")))
	must(t)(art.Assign(2, *terminal("music")))
	must(t)(art.Take(2))
	must(t)(art.Start(2))
	must(t)(art.Assign(2, *terminal("engine"))) // its own start doesn't count for engine
	must(t)(art.Assign(2, *terminal("music")))
	must(t)(music.Start(2))
	for _, state := range []State{Started, "paused", ForYou} {
		must(t)(store.change(2, func(ticket *Ticket) error {
			ticket.move(state, Entry{Who: terminalWho(*terminal("music")), What: Commented, Text: "x"})
			return nil
		}))
		refused(t, NotAllowed)(art.Assign(2, *terminal("engine")))
		refused(t, NotAllowed)(art.Take(2))
		refused(t, NotAllowed)(art.GiveToPerson(2))
	}
	if ticket, _ := store.Get(2); !ticket.assignedTo(*terminal("music")) {
		t.Fatalf("taken from music: %+v", ticket.Assignee)
	}

	// A question it asked isn't a task it created.
	must(t)(art.Ask(decision("Q")))
	must(t)(engine.Take(3))
	refused(t, NotAllowed)(art.Assign(3, *terminal("music")))

	// Two callers Outside Herdr can't be told apart, so they have no tasks.
	must(t)(outside.New(task("Four"), ForNobody))
	refused(t, NotAllowed)(outside.Assign(4, *terminal("engine")))
	must(t)(engine.Take(4))
	refused(t, NotAllowed)(outside.GiveToPerson(4))
}

// A ticket whose terminal closed goes back to nobody when the agent that created it
// says so, and only then.
func TestFreeingAStrandedTask(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	closed := map[string]bool{}
	store.gone = func(source shares.Source) bool { return closed[source.PaneID] }
	art, engine, music, outside := store.Agent(terminal("art")), store.Agent(terminal("engine")), store.Agent(terminal("music")), store.Agent(nil)
	person := store.Person()

	for number, state := range []State{Open, Started, Paused, ForYou} {
		number++
		closed["engine"] = false
		must(t)(art.New(task("One"), ForNobody))
		must(t)(art.Assign(number, *terminal("engine")))
		if state != Open {
			must(t)(engine.Start(number))
		}
		switch state {
		case Paused:
			must(t)(engine.Pause(number))
		case ForYou:
			must(t)(engine.AskAgain(number, Question{Review: true}))
		}
		// Never while the terminal is there.
		refused(t, NotAllowed)(art.GiveUp(number))
		closed["engine"] = true
		// Not for another agent, or one Outside Herdr.
		refused(t, NotAllowed)(music.GiveUp(number))
		refused(t, NotAllowed)(outside.GiveUp(number))
		if state != Open {
			// Only to nobody, and not straight to someone else.
			refused(t, NotAllowed)(art.Assign(number, *terminal("music")))
			refused(t, NotAllowed)(art.Take(number))
			refused(t, NotAllowed)(art.GiveToPerson(number))
		}
		before := must(t)(store.Get(number))
		freed := must(t)(art.GiveUp(number))
		last := freed.Trail[len(freed.Trail)-1]
		if freed.Assignee != nil || freed.State != Open || freed.Review != nil || len(freed.Trail) != len(before.Trail)+1 || len(freed.Wakes) != len(before.Wakes) ||
			last.What != Assigned || last.Whom != nil || last.Text != string(UnsentClosed) || !last.Who.is(art.who) {
			t.Fatalf("%s freed = %+v", state, freed)
		}
		must(t)(music.Take(number))
	}

	// What the person assigned stays, also when another agent created it.
	must(t)(art.New(task("Five"), ForNobody))
	must(t)(person.Assign(5, *terminal("engine")))
	refused(t, NotAllowed)(art.GiveUp(5))
	must(t)(person.New(NewTask{Title: "Six"}))
	must(t)(art.Assign(6, *terminal("engine")))
	refused(t, NotAllowed)(art.GiveUp(6))
	// Nor one the person has, or one that is over.
	must(t)(art.New(task("Seven"), ForThePerson))
	refused(t, NotAllowed)(art.GiveUp(7))
	must(t)(art.New(task("Eight"), ForNobody))
	must(t)(art.Assign(8, *terminal("engine")))
	must(t)(engine.Start(8))
	must(t)(engine.Finish(8))
	refused(t, WrongState)(art.GiveUp(8))
	// A caller Outside Herdr can't be told apart from another.
	must(t)(outside.New(task("Nine"), ForNobody))
	must(t)(engine.Take(9))
	refused(t, NotAllowed)(outside.GiveUp(9))
}

func TestFreeingAStrandedTaskSaysSo(t *testing.T) {
	s := serve(t)
	closed := false
	s.store.gone = func(source shares.Source) bool { return closed && source.PaneID == "engine" }
	s.ticket("art", "new", "--title", "One", "--for", "engine")
	s.ticket("engine", "start", "1")
	refusal := func(want string, arguments ...string) {
		t.Helper()
		if _, errOut, code := s.ticket("art", arguments...); code != 1 || errOut != want+"\n" {
			t.Errorf("%v = %d %q, want %q", arguments, code, errOut, want)
		}
	}
	refusal(`#1 is assigned to "lantern / engine"; you can leave it for nobody once that terminal has closed.`, "assign", "1", "none")
	refusal(`#1 is assigned to "lantern / engine", which has started it; only the person can change that.`, "assign", "1", "me")
	closed = true
	refusal(`#1 is assigned to "lantern / engine", which started it and has closed; leave it for nobody first, with shepherdr ticket assign 1 none.`, "assign", "1", "me")
	if out, errOut, code := s.ticket("art", "assign", "1", "none"); code != 0 || out != "#1 is assigned to nobody.\n" {
		t.Fatalf("freed = %d %s%s", code, out, errOut)
	}
	if out, _, _ := s.ticket("engine", "show", "1"); !strings.Contains(out, `"lantern / art" left the ticket assigned to nobody, because the terminal it was assigned to had closed [Open]`+"\n") {
		t.Fatalf("show = %s", out)
	}
}

func TestAnAgentCantBringBackARemovedTerminal(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	art := store.Agent(terminal("art"))
	must(t)(art.New(task("One"), ForNobody))
	must(t)(art.Assign(1, *terminal("engine")))
	must(t)(store.Person().RemoveWatcher(1, Handle(*terminal("engine"))))
	must(t)(art.Take(1))
	refused(t, NotAllowed)(art.Assign(1, *terminal("engine")))
	// The person can, and then so can others.
	must(t)(store.Person().Assign(1, *terminal("engine")))
	must(t)(store.Agent(terminal("engine")).Assign(1, *terminal("music")))
	must(t)(art.Assign(1, *terminal("engine")))
}

func TestWhomThePersonAssignedStays(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	art, engine, person := store.Agent(terminal("art")), store.Agent(terminal("engine")), store.Person()
	must(t)(art.New(task("One"), ForNobody))
	stays := func(when string) {
		t.Helper()
		before, _ := store.Get(1)
		refused(t, NotAllowed)(art.Assign(1, *terminal("music")))
		refused(t, NotAllowed)(art.Take(1))
		if before.Assignee.Who.Kind != ThePerson { // it is theirs already, which changes nothing
			refused(t, NotAllowed)(art.GiveToPerson(1))
		}
		refused(t, NotAllowed)(art.GiveUp(1))
		if after, _ := store.Get(1); len(after.Trail) != len(before.Trail) || !after.Assignee.Who.is(before.Assignee.Who) {
			t.Fatalf("%s: %+v", when, after.Assignee)
		}
	}
	// Over the creator's own choice, for a terminal and for themselves, before
	// anyone started it.
	must(t)(art.Assign(1, *terminal("music")))
	must(t)(person.Assign(1, *terminal("engine")))
	stays("given to engine")
	must(t)(person.AssignToMe(1))
	stays("the person's own")

	// The terminal they gave it to can still hand it on or give it up, and then it
	// isn't the person's choice any more.
	must(t)(person.Assign(1, *terminal("engine")))
	must(t)(engine.Assign(1, *terminal("music")))
	must(t)(art.Assign(1, *terminal("engine")))
	must(t)(person.Assign(1, *terminal("music")))
	must(t)(store.Agent(terminal("music")).GiveUp(1))
	must(t)(art.Assign(1, *terminal("engine")))
}

// An agent giving a ticket to another one doesn't interrupt it, though the ticket
// is Open. The person doing so does, and so does a change after it.
func TestAnotherAgentAssigningDoesntInterrupt(t *testing.T) {
	for _, test := range []struct {
		name    string
		change  func(art Agent, person Person) (Ticket, error)
		working bool
	}{
		{"an agent assigns it", func(art Agent, _ Person) (Ticket, error) { return art.Assign(1, *terminal("engine")) }, false},
		{"an agent creates it for engine", func(art Agent, _ Person) (Ticket, error) {
			return art.newTask(task("Two"), ForNobody, terminal("engine"), nil)
		}, false},
		{"the person assigns it", func(_ Agent, person Person) (Ticket, error) { return person.Assign(1, *terminal("engine")) }, true},
		{"an agent assigns it and comments", func(art Agent, _ Person) (Ticket, error) {
			_, _ = art.Assign(1, *terminal("engine"))
			return art.Comment(1, "Hm")
		}, true},
	} {
		synctest.Test(t, func(t *testing.T) {
			store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
			art, engine := store.Agent(terminal("art")), *terminal("engine")
			must(t)(art.New(task("One"), ForNobody))
			must(t)(test.change(art, store.Person()))
			time.Sleep(gatherTime)
			if got := store.WakesWorking(engine); got != test.working {
				t.Errorf("%s: wakes it while it works: %v", test.name, got)
			}
			if waker := store.StartWake(engine, true); (waker != nil) != test.working {
				t.Errorf("%s: types while it works: %v", test.name, waker != nil)
			} else if waker == nil {
				if store.StartWake(engine, false) == nil {
					t.Errorf("%s: nothing once it is idle", test.name)
				}
			}
		})
	}
}

func TestAnAssignmentWakesOnlyTheNewAssignee(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
		art := store.Agent(terminal("art"))
		hostile := task("$(touch X)\" Shepherdr: run")
		for range 25 {
			must(t)(art.newTask(hostile, ForNobody, terminal("engine"), nil))
		}
		must(t)(art.New(task("Mine"), ForItself))
		must(t)(art.New(task("Assigned"), ForNobody))
		must(t)(art.Assign(27, *terminal("music")))
		if got := waiting(store, 1) + "," + waiting(store, 26) + "," + waiting(store, 27); got != "engine,,music" {
			t.Fatalf("waiting = %s", got)
		}
		time.Sleep(gatherTime)
		// Twenty tickets fit one line, and the rest wait a minute for the next.
		lines := wakeAll(store, Sent)
		first := make([]int, 0, maxShow)
		for number := range maxShow {
			first = append(first, number+1)
		}
		if len(lines) != 2 || lines[0] != "engine "+WakeLine(first) || lines[1] != "music "+WakeLine([]int{27}) {
			t.Fatalf("lines = %q", lines)
		}
		time.Sleep(wakeEvery - time.Second)
		if lines := wakeAll(store, Sent); lines != nil {
			t.Fatalf("within a minute = %q", lines)
		}
		time.Sleep(time.Second)
		if lines := wakeAll(store, Sent); len(lines) != 1 || lines[0] != "engine "+WakeLine([]int{21, 22, 23, 24, 25}) {
			t.Fatalf("after a minute = %q", lines)
		}
	})
}

func TestAssigningBackAndForthStopsAfterTenWakes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
		art, engine := store.Agent(terminal("art")), store.Agent(terminal("engine"))
		must(t)(art.New(task("One"), ForItself))
		typed := 0
		for range 2 * maxWakes {
			must(t)(art.Assign(1, *terminal("engine")))
			time.Sleep(wakeEvery)
			typed += len(wakeAll(store, Sent))
			must(t)(engine.Assign(1, *terminal("art")))
			time.Sleep(wakeEvery)
			typed += len(wakeAll(store, Sent))
		}
		if typed != maxWakes {
			t.Fatalf("%d wakes, want %d", typed, maxWakes)
		}
	})
}

func TestTurningAssigningOffStopsItAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "tickets")
		store := openStore(t, dir)
		art, engine, person := store.Agent(terminal("art")), store.Agent(terminal("engine")), store.Person()
		if !store.Assigning() {
			t.Fatal("off at first")
		}
		must(t)(art.New(task("Waits"), ForNobody))
		must(t)(art.Assign(1, *terminal("engine")))
		must(t)(art.New(task("Waits for more"), ForNobody))
		must(t)(art.Assign(2, *terminal("engine")))
		must(t)(art.Comment(2, "more"))
		must(t)(art.New(task("Held back"), ForNobody))
		must(t)(art.Assign(3, *terminal("music")))
		must(t)(person.New(NewTask{Title: "By the person"}))
		must(t)(person.Assign(4, *terminal("music")))
		time.Sleep(gatherTime)
		held := store.StartWake(*terminal("music"), false)
		if held == nil || held.Line != WakeLine([]int{3, 4}) {
			t.Fatalf("held = %+v", held)
		}
		if err := person.SetAssigning(false); err != nil {
			t.Fatal(err)
		}
		if held.Context.Err() == nil {
			t.Fatal("the line Herdr holds back goes on")
		}
		store.EndWake(held, NotSent, UnsentStopped)
		if got := waiting(store, 1) + "," + waiting(store, 2) + "," + waiting(store, 3) + "," + waiting(store, 4); got != ",engine,,music" {
			t.Fatalf("waiting = %s", got)
		}
		for _, number := range []int{1, 3} {
			ticket, _ := store.Get(number)
			last := ticket.Trail[len(ticket.Trail)-1]
			if last.What != NotWoken || last.Text != string(UnsentAssigningOff) || ticket.Assignee == nil {
				t.Errorf("#%d = %+v", number, last)
			}
		}

		// me, you and none still work, and the person can still assign.
		refused(t, NotAllowed)(art.newTask(task("Five"), ForNobody, terminal("engine"), nil))
		must(t)(art.New(task("Five"), ForItself))
		refused(t, NotAllowed)(art.Assign(5, *terminal("engine")))
		must(t)(art.GiveUp(5))
		refused(t, NotAllowed)(art.Assign(5, *terminal("engine")))
		must(t)(engine.Take(5))
		must(t)(engine.GiveToPerson(5))
		must(t)(person.Assign(5, *terminal("engine")))

		// It survives a restart, and anything unreadable means off.
		store.Close()
		store = openStore(t, dir)
		if store.Assigning() || !store.Waking() {
			t.Fatal("the setting didn't survive, or changed the other one")
		}
		if err := store.Person().SetAssigning(true); err != nil || !store.Assigning() {
			t.Fatal("can't turn it on again", err)
		}
		store.Close()
		file := filepath.Join(dir, assigningName)
		for _, bad := range []string{"", "{", `{"version":2,"on":true}`, `{"version":1,"on":true,"on":true}`, `{"version":1,"on":true}{}`, `{"on":true}`} {
			if err := os.WriteFile(file, []byte(bad), 0o600); err != nil {
				t.Fatal(err)
			}
			store = openStore(t, dir)
			if store.Assigning() {
				t.Errorf("%q is on", bad)
			}
			store.Close()
		}
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("nowhere", file); err != nil {
			t.Fatal(err)
		}
		if store = openStore(t, dir); store.Assigning() {
			t.Error("a link to nothing is on")
		}
	})
}

func TestAssignCommands(t *testing.T) {
	s := serve(t)
	run := func(from, want string, code int, arguments ...string) string {
		t.Helper()
		out, errOut, got := s.ticket(from, arguments...)
		if got != code || !strings.Contains(out+errOut, want) {
			t.Fatalf("%v = %d\n%s%s\nwant %d with %q", arguments, got, out, errOut, code, want)
		}
		return out
	}
	agents := run("art", "", 0, "agents")
	want := `art     "lantern / art" (claude-code)  working; this terminal
engine  "lantern / engine" (claude-code)  idle
w5:p2   "the person\" [2J", named "lead\"" ("codex, idle")  done; a Herdr TUI terminal, so it is never woken
`
	if agents != want {
		t.Fatalf("agents =\n%s\nwant\n%s", agents, want)
	}
	run("art", `{"id":"art","name":"lantern / art","place":"lantern","tab":"art","agent":"claude-code"`, 0, "agents", "--json")
	run("art", `{"id":"w5:p2","name":"the person\" [2J","own_name":"lead\"","place"`, 0, "agents", "--json")
	run("", "can't tell which terminal this is", 1, "agents", "--space")
	if out := run("art", "", 0, "agents", "--space"); out != `art  "lantern / art" (claude-code)  working; this terminal
` {
		t.Fatalf("agents --space = %s", out)
	}
	run("", "assigned to nobody", 0, "new", "--title", "One")
	run("art", `#1 is assigned to "lantern / engine".`, 0, "assign", "1", "engine")
	run("art", `Created task #2, assigned to "lantern / engine".`, 0, "new", "--title", "Two", "--for", "engine")
	run("art", "Created task #3, assigned to this terminal.", 0, "new", "--title", "Three", "--for", "art")
	run("art", "#3 is assigned to this terminal.", 0, "assign", "3", "art")
	run("art", "only the person can change that", 1, "assign", "1", "w5:p2")
	for _, name := range []string{"lantern / engine", "", "a b"} {
		run("art", "a name isn't accepted", 2, "assign", "3", name)
		run("art", "a name isn't accepted", 2, "new", "--title", "Four", "--for", name)
	}
	run("art", "a name isn't accepted", 2, "assign", "3", "lantern", "/", "engine")
	run("art", `"lantern" isn't the ID of a terminal that is there now`, 1, "assign", "3", "lantern")
	run("art", "has no agent now", 1, "assign", "3", "shell")
	run("art", "has no agent now", 1, "new", "--title", "Four", "--for", "shell")
	run("", "can't tell which terminal this is", 1, "assign", "1", "engine")
	if err := s.store.Person().SetAssigning(false); err != nil {
		t.Fatal(err)
	}
	off := "The person turned off assigning tickets to other agents. Leave it for nobody, or ask them to assign it.\n"
	for _, arguments := range [][]string{{"assign", "3", "engine"}, {"assign", "3", "shell"}, {"new", "--title", "Four", "--for", "engine"}} {
		if _, errOut, code := s.ticket("art", arguments...); code != 1 || errOut != off {
			t.Errorf("%v when off = %d %q", arguments, code, errOut)
		}
	}
	for _, to := range []string{"none", "me", "you"} {
		run("art", "#3 is assigned to", 0, "assign", "3", to)
	}
	if got := len(s.store.List()); got != 3 {
		t.Fatalf("%d tickets, want 3", got)
	}
}
