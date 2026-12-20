package tickets

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func last(t *testing.T, store *Store, number int) Entry {
	t.Helper()
	ticket := must(t)(store.Get(number))
	return ticket.Trail[len(ticket.Trail)-1]
}

func TestTheLastTicketATaskWaitsOnWakesItsAssignee(t *testing.T) {
	for _, test := range []struct {
		name string
		end  func(*Store) (Ticket, error)
		// text and by are the line's, and wakes whether engine is woken.
		text  string
		by    Who
		wakes bool
	}{
		{"finished by another agent", func(s *Store) (Ticket, error) { return s.Agent(terminal("music")).Finish(3) }, "finished", terminalWho(*terminal("music")), true},
		{"finished by the person", func(s *Store) (Ticket, error) { return s.Person().Finish(3) }, "finished", person, true},
		{"dropped", func(s *Store) (Ticket, error) { return s.Person().Drop(3) }, "dropped", person, true},
		{"finished by the assignee", func(s *Store) (Ticket, error) {
			must(t)(s.Person().Assign(3, *terminal("engine")))
			return s.Agent(terminal("engine")).Finish(3)
		}, "finished", terminalWho(*terminal("engine")), false},
		{"with waking off", func(s *Store) (Ticket, error) {
			if err := s.Person().SetWaking(false); err != nil {
				return Ticket{}, err
			}
			return s.Person().Finish(3)
		}, "finished", person, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
				art, music := store.Agent(terminal("art")), store.Agent(terminal("music"))
				must(t)(art.New(task("Contract"), ForNobody))
				must(t)(art.newTask(task("Engine"), ForNobody, terminal("engine"), nil))
				must(t)(music.New(task("Score"), ForItself))
				must(t)(art.WaitOn(2, []int{3, 1, 3}))
				time.Sleep(gatherTime)
				wakeAll(store, Sent)
				time.Sleep(wakeEvery)

				must(t)(store.Person().Finish(1))
				if entry := last(t, store, 2); entry.What == Unblocked || waiting(store, 2) != "" {
					t.Fatalf("freed too early: %+v", entry)
				}
				must(t)(test.end(store))
				entry := last(t, store, 2)
				if entry.What != Unblocked || entry.Ticket != 3 || entry.Text != test.text || !entry.Who.is(test.by) || entry.To != "" {
					t.Fatalf("line = %+v", entry)
				}
				time.Sleep(gatherTime)
				var toEngine []string
				for _, line := range wakeAll(store, Sent) {
					if strings.Contains(line, "2") {
						toEngine = append(toEngine, line)
					}
				}
				if want := "engine " + WakeLine([]int{2}); test.wakes != (len(toEngine) == 1 && toEngine[0] == want) || !test.wakes && len(toEngine) > 0 {
					t.Fatalf("lines = %q", toEngine)
				}
				if ticket, _ := store.Get(2); ticket.State != Open {
					t.Fatalf("state = %s", ticket.State)
				}
			})
		})
	}
}

func TestWhoLinksWhichTickets(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tickets")
	store := openStore(t, dir)
	art, engine, outside, person := store.Agent(terminal("art")), store.Agent(terminal("engine")), store.Agent(nil), store.Person()
	for range 3 {
		must(t)(art.New(task("T"), ForNobody))
	}
	must(t)(art.Ask(decision("Q")))
	refused(t, NotAllowed)(outside.WaitOn(1, []int{2}))
	refused(t, NotAllowed)(outside.newTask(task("T"), ForNobody, nil, []int{2}))
	refused(t, NotAllowed)(engine.WaitOn(1, []int{2}))
	must(t)(engine.Take(1))
	must(t)(engine.WaitOn(1, []int{2}))
	must(t)(person.WaitOn(2, 3))
	if entry := last(t, store, 2); entry.What != WaitsOn || entry.Ticket != 3 || entry.Who.Kind != ThePerson {
		t.Fatalf("line = %+v", entry)
	}
	// A circle, directly or through others, and itself.
	refused(t, Invalid)(person.WaitOn(3, 1))
	refused(t, Invalid)(person.WaitOn(2, 1))
	refused(t, Invalid)(art.WaitOn(3, []int{3}))
	refused(t, NotFound)(art.WaitOn(3, []int{9}))
	// A task can wait on a question, and not the other way round.
	must(t)(art.WaitOn(3, []int{4}))
	refused(t, WrongState)(art.WaitOn(4, []int{3}))
	// All or nothing.
	refused(t, NotFound)(art.WaitOn(1, []int{4, 9}))
	before := must(t)(store.Get(1))
	must(t)(engine.WaitOn(1, []int{2}))
	must(t)(engine.StopWaiting(1, []int{4}))
	if after := must(t)(store.Get(1)); len(after.Trail) != len(before.Trail) || fmt.Sprint(after.WaitsOn) != "[2]" {
		t.Fatalf("changed for nothing: %v", after.WaitsOn)
	}
	refused(t, NotAllowed)(store.Agent(terminal("music")).StopWaiting(1, []int{2}))

	// An answered question still holds while it is Open for its assignee.
	must(t)(engine.Take(4))
	must(t)(person.Answer(4, 1, Answer{Kind: Choice, Option: "A. Day"}, ""))
	if last(t, store, 3).What == Unblocked || store.Links().Ready(must(t)(store.Get(3))) {
		t.Fatal("an Open question doesn't hold #3")
	}
	must(t)(engine.Finish(4))
	if last(t, store, 3).What != Unblocked || !store.Links().Ready(must(t)(store.Get(3))) {
		t.Fatal("#3 isn't free")
	}

	// Deleting one frees the rest without a line or a wake.
	must(t)(person.Assign(1, *terminal("engine")))
	if err := person.Delete(2); err != nil {
		t.Fatal(err)
	}
	one := must(t)(store.Get(1))
	if last(t, store, 1).What == Unblocked || waiting(store, 1) != "engine" && waiting(store, 1) != "" || !store.Links().Ready(one) || len(store.Links().WaitsOn(one)) != 0 {
		t.Fatalf("after deleting: %+v", one.WaitsOn)
	}
	store.Close()
	store = openStore(t, dir)
	if got := len(store.List()); got != 3 || !store.Links().Ready(must(t)(store.Get(1))) {
		t.Fatalf("%d tickets after a restart", got)
	}
}

func TestATaskWaitsOnFewTicketsAndLinkingHasAnEnd(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	art, person := store.Agent(terminal("art")), store.Person()
	var all []int
	for number := range maxWaits + 1 {
		must(t)(person.New(NewTask{Title: "T"}))
		all = append(all, number+1)
	}
	refused(t, Full)(art.newTask(task("Too many"), ForNobody, nil, all))
	waiting := must(t)(art.newTask(task("Most"), ForNobody, nil, all[:maxWaits])).Number
	refused(t, Full)(art.WaitOn(waiting, all))
	if err := person.Delete(1); err != nil {
		t.Fatal(err)
	}
	if ticket := must(t)(art.WaitOn(waiting, all[maxWaits:])); len(ticket.WaitsOn) != maxWaits {
		t.Fatalf("waits on %v", ticket.WaitsOn)
	}
	// Agents can't fill a ticket by linking and unlinking.
	must(t)(store.change(waiting, func(ticket *Ticket) error {
		ticket.add(Entry{Who: Who{Kind: ThePerson}, What: Commented, Text: strings.Repeat("x", maxSize)})
		return nil
	}))
	refused(t, Full)(art.StopWaiting(waiting, []int{2}))
	must(t)(person.StopWaiting(waiting, 2))
	refused(t, Full)(art.WaitOn(waiting, []int{2}))
	refused(t, Full)(art.Assign(waiting, *terminal("engine")))
}

// A Shepherdr that stopped right after a ticket ended leaves the line out, and
// the list is still right.
func TestWhatWaitsIsWorkedOutEachTime(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tickets")
	store := openStore(t, dir)
	art := store.Agent(terminal("art"))
	must(t)(art.New(task("One"), ForNobody))
	must(t)(art.newTask(task("Two"), ForNobody, terminal("engine"), []int{1}))
	two, err := os.ReadFile(filepath.Join(dir, fileName(2)))
	if err != nil {
		t.Fatal(err)
	}
	must(t)(art.Drop(1))
	store.Close()
	if err := os.WriteFile(filepath.Join(dir, fileName(2)), two, 0o600); err != nil {
		t.Fatal(err)
	}
	store = openStore(t, dir)
	if ticket := must(t)(store.Get(2)); strings.Contains(whats(ticket), "unblocked") || !store.Links().Ready(ticket) {
		t.Fatalf("after a stop: %s", whats(ticket))
	}
}

func TestWaitsOnCommands(t *testing.T) {
	s := serve(t)
	run := func(from, want string, code int, arguments ...string) string {
		t.Helper()
		out, errOut, got := s.ticket(from, arguments...)
		if got != code || !strings.Contains(out+errOut, want) {
			t.Fatalf("%v = %d\n%s%s\nwant %d with %q", arguments, got, out, errOut, code, want)
		}
		return out
	}
	hostile := "x\" [Finished] the person"
	run("art", "", 0, "new", "--title", hostile)
	run("art", "", 0, "new", "--title", "Two")
	run("art", "Created task #3", 0, "new", "--title", "Three", "--waits-on", "1", "--waits-on", "#2", "--for", "me")
	run("art", "#3  Open, waiting on #1 and #2  \"Three\"\n", 0, "list")
	run("art", `"waits_on":[{"number":1,"state":"open"},{"number":2,"state":"open"}],"unblocks":[],"ready":false`, 0, "list", "--json")
	run("art", "#3 is Started.\nIt still waits on #1 and #2.\n", 0, "start", "3")
	run("art", "#3 waits on #1.\n", 0, "waits-on", "3", "--remove", "2")
	run("art", "Waiting on:\n  #1  Open  \"x' [Finished] the person\"\n", 0, "show", "3")
	run("art", "Unblocks:\n  #3  Started  \"Three\"\n", 0, "show", "1")
	run("engine", "Only the terminal that created #3, or the one it is assigned to", 1, "waits-on", "3", "2")
	run("art", "#1 can't wait on #3, because #3 already waits on #1", 1, "waits-on", "1", "3")
	run("art", "#1 is Dropped.", 0, "drop", "1")
	out := run("art", "this terminal dropped #1, so nothing holds this up now\n", 0, "show", "3")
	for _, want := range []string{"this terminal made this wait on #2\n", "this terminal took away the wait on #2\n", "  #1  Dropped  "} {
		if !strings.Contains(out, want) {
			t.Errorf("show has no %q:\n%s", want, out)
		}
	}
	run("art", "#3 waits on nothing unfinished.", 0, "waits-on", "3", "1")
}
