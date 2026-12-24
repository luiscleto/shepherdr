package tickets

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/luiscleto/shepherdr/internal/shares"
)

// moveTickets sets up the tickets of a closed terminal, engine: a decision it
// asked, a task it created for production, a Started task production created for
// it, and a task it asks the person to review.
func moveTickets(t *testing.T, store *Store) (engine, codex shares.Source) {
	t.Helper()
	engine, production := *terminal("engine"), *terminal("production")
	codex = *terminal("art")
	codex.Agent = "codex"
	must(t)(store.Agent(&engine).Ask(decision("Which?")))                                              // 1
	must(t)(store.Agent(&engine).newTask(Question{Title: text("Crane")}, ForNobody, &production, nil)) // 2
	must(t)(store.Agent(&production).newTask(Question{Title: text("Beam")}, ForNobody, &engine, nil))  // 3
	must(t)(store.Agent(&engine).Start(3))
	must(t)(store.Agent(&engine).New(Question{Title: text("Notes")}, ForItself)) // 4
	must(t)(store.Agent(&engine).Start(4))
	must(t)(store.Agent(&engine).AskAgain(4, Question{Review: true, Body: text("Look at the edges.")}))
	return engine, codex
}

// Only the roles the closed terminal held move. State, Assigned by, files, waits,
// project and the other roles stay, and the trail gains one line, and a watch.
func TestMovingAClosedTerminalsTickets(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tickets")
	store := openStore(t, dir)
	engine, codex := moveTickets(t, store)
	codex.Place = "harbor"
	production := *terminal("production")
	must(t)(store.Agent(&engine).WaitOn(4, []int{1}))
	// The person removed codex from #1's watchers before.
	must(t)(store.Person().AddWatcher(1, codex))
	must(t)(store.Person().RemoveWatcher(1, Handle(codex)))
	before := map[int]Ticket{}
	for _, ticket := range store.List() {
		before[ticket.Number] = ticket
	}
	result, err := store.Person().MoveTerminal(TerminalMove{Gone: Handle(engine), To: codex, Numbers: []int{1, 2, 3, 4}, Key: strings.Repeat("a", 32)})
	if err != nil || !slices.Equal(result.Moved, []int{1, 2, 3, 4}) || len(result.Skipped) != 0 || result.Already {
		t.Fatalf("result = %+v, %v", result, err)
	}
	moved := func(number int) Ticket { ticket, _ := store.Get(number); return ticket }
	to := terminalWho(codex)
	if got := moved(1); !got.AskedBy.is(to) || got.State != ForYou || !got.watching(codex) || got.removed(codex) {
		t.Errorf("#1 = %+v", got)
	}
	if got := moved(2); !got.AskedBy.is(to) || !got.Assignee.Who.is(terminalWho(production)) || !got.watching(codex) {
		t.Errorf("#2 = %+v", got)
	}
	if got := moved(3); !got.Assignee.Who.is(to) || !got.Assignee.By.is(terminalWho(production)) || !got.Assignee.At.Equal(before[3].Assignee.At) ||
		got.State != Started || !got.AskedBy.is(terminalWho(production)) {
		t.Errorf("#3 = %+v", got)
	}
	if got := moved(4); !got.AskedBy.is(to) || !got.Assignee.Who.is(to) || !got.Review.By.is(to) || got.Review.Text != "Look at the edges." ||
		got.State != ForYou || !slices.Equal(got.WaitsOn, []int{1}) || got.AnswersTo().is(terminalWho(engine)) {
		t.Errorf("#4 = %+v", got)
	}
	for number, was := range before {
		got := moved(number)
		added := got.Trail[len(was.Trail):]
		if len(added) != 2 || added[0].What != TerminalMoved || !added[0].Whom.is(to) || !added[0].Was.is(terminalWho(engine)) || added[0].Who.Kind != ThePerson ||
			added[1].What != Watched {
			t.Errorf("#%d added %s", number, whats(Ticket{Trail: added}))
		}
		if got.Revision != was.Revision || got.Title != was.Title || got.Space != was.Space || got.Project != was.Project || len(got.Files) != len(was.Files) {
			t.Errorf("#%d changed more than its roles", number)
		}
		// The store's ticket as it was stays as it was.
		if was.Assignee != nil && was.Assignee.Who.is(to) || was.Review != nil && was.Review.By.is(to) {
			t.Errorf("#%d: the ticket handed out before changed", number)
		}
	}
	// Who chose its project, and the space it was asked in, stay the writer's.
	if got := moved(1); !got.PutBy().is(terminalWho(engine)) || (Groups{Unreadable: true}).SpaceName(got) != "lantern" {
		t.Errorf("#1 put by %+v, in %q", got.PutBy(), Groups{Unreadable: true}.SpaceName(got))
	}
	// What agents read names who wrote each ticket, not the terminal that has it now.
	view := Service{Store: store, File: func(string) (shares.Record, bool) { return shares.Record{}, false }}.view(moved(4), to, store.Groups(), store.Links())
	view.Trail = trailView(moved(4), to)
	var out bytes.Buffer
	printTicket(&out, view, namesOf(view.everyone()))
	for _, want := range []string{`Task, written by "lantern / engine":`, `What to look at, written by "lantern / engine":`, `the person moved the ticket from "lantern / engine" to this terminal`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("show has no %q:\n%s", want, out.String())
		}
	}
	// v0.10.1 doesn't read a moved ticket's file, and leaves it alone.
	data, err := os.ReadFile(filepath.Join(dir, "1.json"))
	if err != nil || !bytes.Contains(data, []byte(`"was"`)) {
		t.Fatalf("1.json = %s, %v", data, err)
	}
}

// The picked terminal watches what it got as moved there, never as its asker or
// creator, through every move and after it asks again itself. A watch it already
// had keeps its reason, also as the real creator.
func TestAMovedWatchSaysItWasMoved(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	engine, codex := moveTickets(t, store)
	production, dock := *terminal("production"), *terminal("dock")
	must(t)(store.Agent(&codex).Watch(3))
	why := func(number int, source shares.Source) Why {
		ticket, _ := store.Get(number)
		for _, watcher := range ticket.Watchers {
			if SameTerminal(watcher.Terminal, source) {
				return watcher.Why
			}
		}
		return ""
	}
	moveAll := func(from, to shares.Source, key string) {
		t.Helper()
		store.dropClosed(func(source shares.Source) bool { return SameTerminal(source, from) })
		result, err := store.Person().MoveTerminal(TerminalMove{Gone: Handle(from), To: to, Numbers: []int{1, 2, 3, 4}, Key: strings.Repeat(key, 32)})
		if err != nil || len(result.Moved) != 4 {
			t.Fatalf("move to %s = %+v, %v", to.Tab, result, err)
		}
	}
	type watch struct {
		number int
		why    Why
	}
	check := func(source shares.Source, want ...watch) {
		t.Helper()
		for _, w := range want {
			if got := why(w.number, source); got != w.why {
				t.Errorf("%s watches #%d as %q, want %q", source.Tab, w.number, got, w.why)
			}
		}
	}
	moveAll(engine, codex, "a")
	check(codex, watch{1, WhyMoved}, watch{2, WhyMoved}, watch{3, WhyItself}, watch{4, WhyMoved})
	if ticket, _ := store.Get(1); ticket.Trail[len(ticket.Trail)-1].Text != string(WhyMoved) {
		t.Errorf("#1 trail ends %+v", ticket.Trail[len(ticket.Trail)-1])
	}
	// Production created #3 and is assigned #2, so it watches them already.
	moveAll(codex, production, "b")
	check(production, watch{1, WhyMoved}, watch{2, WhyAssigned}, watch{3, WhyAsked}, watch{4, WhyMoved})
	must(t)(store.Agent(&production).AskAgain(1, Question{Title: text("Which one?")}))
	check(production, watch{1, WhyMoved})
	moveAll(production, dock, "c")
	check(dock, watch{1, WhyMoved}, watch{2, WhyMoved}, watch{3, WhyMoved}, watch{4, WhyMoved})
	// What the agent reads says so too.
	ticket, _ := store.Get(1)
	view := Service{Store: store, File: func(string) (shares.Record, bool) { return shares.Record{}, false }}.view(ticket, terminalWho(dock), store.Groups(), store.Links())
	view.Trail = trailView(ticket, terminalWho(dock))
	var out bytes.Buffer
	printTicket(&out, view, namesOf(view.everyone()))
	if !strings.Contains(out.String(), "this terminal, moved here by the person\n") || strings.Contains(out.String(), "this terminal, asked the question") {
		t.Errorf("show:\n%s", out.String())
	}
}

// The same tap again moves nothing more, and another device finds nothing left.
// A ticket that finished, was dropped or deleted, or wasn't listed, stays.
func TestAMoveIsMadeOnce(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tickets")
	store := openStore(t, dir)
	engine, codex := moveTickets(t, store)
	unlisted, err := os.ReadFile(filepath.Join(dir, "4.json"))
	if err != nil {
		t.Fatal(err)
	}
	must(t)(store.Person().Drop(2))
	must(t)(store.Agent(&engine).Finish(3))
	must(t)(store.Agent(&engine).Ask(decision("Deleted?"))) // 5
	if err := store.Person().Delete(5); err != nil {
		t.Fatal(err)
	}
	move := TerminalMove{Gone: Handle(engine), To: codex, Numbers: []int{1, 2, 3, 5}, Key: strings.Repeat("b", 32)}
	want := []Skipped{{2, SkipDropped}, {3, SkipFinished}, {5, SkipDeleted}}
	for range 2 {
		result, err := store.Person().MoveTerminal(move)
		if err != nil || !slices.Equal(result.Moved, []int{1}) || !slices.Equal(result.Skipped, want) || result.Already {
			t.Fatalf("result = %+v, %v", result, err)
		}
	}
	if ticket, _ := store.Get(1); strings.Count(whats(ticket), string(TerminalMoved)) != 1 {
		t.Fatalf("#1 trail = %s", whats(ticket))
	}
	if again, _ := os.ReadFile(filepath.Join(dir, "4.json")); !bytes.Equal(again, unlisted) {
		t.Error("a ticket that wasn't listed changed")
	}
	// Another device finds nothing left, also when one it listed finished.
	other := move
	other.Key = strings.Repeat("c", 32)
	if result, err := store.Person().MoveTerminal(other); err != nil || len(result.Moved) != 0 || !result.Already {
		t.Fatalf("another device: %+v, %v", result, err)
	}
	// Without a terminal to give them to, nothing moves.
	none := TerminalMove{Gone: Handle(engine), Numbers: []int{4}, Key: strings.Repeat("d", 32)}
	if result, _ := store.Person().MoveTerminal(none); len(result.Moved) != 0 {
		t.Fatalf("moved to nobody: %+v", result)
	}
	if source, holds := store.Person().Holder(Handle(engine), []int{1, 4}); !holds || Handle(source) != Handle(engine) {
		t.Fatal("#4 is still the closed terminal's")
	}
	if _, holds := store.Person().Holder(Handle(engine), []int{1, 2, 3}); holds {
		t.Fatal("tickets that moved or are over hold it")
	}
}

// The picked agent is woken once for every ticket it got, for the person's change,
// and nobody else is. With waking off, nothing waits.
func TestAMoveWakesThePickedAgentOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
		engine, codex := moveTickets(t, store)
		must(t)(store.Agent(terminal("music")).Watch(1))
		time.Sleep(time.Minute)
		_ = wakeAll(store, Sent)
		if _, err := store.Person().MoveTerminal(TerminalMove{Gone: Handle(engine), To: codex, Numbers: []int{1, 2, 3, 4}, Key: strings.Repeat("a", 32)}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(gatherTime)
		want := []string{"art " + WakeLine([]int{1, 2, 3, 4})}
		if got := wakeAll(store, Sent); !slices.Equal(got, want) {
			t.Fatalf("woke %q, want %q", got, want)
		}
		for _, ticket := range store.List() {
			woke := ticket.Trail[len(ticket.Trail)-1]
			if woke.What != Woke || !woke.ByPerson {
				t.Errorf("#%d: %+v", ticket.Number, woke)
			}
		}
	})
	synctest.Test(t, func(t *testing.T) {
		store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
		engine, codex := moveTickets(t, store)
		if err := store.Person().SetWaking(false); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Person().MoveTerminal(TerminalMove{Gone: Handle(engine), To: codex, Numbers: []int{1}, Key: strings.Repeat("a", 32)}); err != nil {
			t.Fatal(err)
		}
		if got := waiting(store, 1); got != "" {
			t.Fatalf("%q waits with waking off", got)
		}
	})
}

// A moved ticket opens again after a restart, with its was.
func TestAMovedTicketOpensAgain(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tickets")
	store := openStore(t, dir)
	engine, codex := moveTickets(t, store)
	if _, err := store.Person().MoveTerminal(TerminalMove{Gone: Handle(engine), To: codex, Numbers: []int{1}, Key: strings.Repeat("a", 32)}); err != nil {
		t.Fatal(err)
	}
	store.Close()
	again := openStore(t, dir)
	ticket, err := again.Get(1)
	if err != nil || !ticket.AskedBy.is(terminalWho(codex)) {
		t.Fatalf("#1 = %+v, %v", ticket, err)
	}
	var raw map[string]any
	data, _ := os.ReadFile(filepath.Join(dir, "2.json"))
	if json.Unmarshal(data, &raw) != nil || bytes.Contains(data, []byte(`"was"`)) {
		t.Fatalf("2.json = %s", data)
	}
}

// No agent can move tickets: the share socket has no request for it, whatever
// it is called.
func TestNoAgentCanMoveTickets(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	engine, codex := moveTickets(t, store)
	service := Service{Store: store}
	for _, op := range []string{"move", "move-tickets", "terminal-move", "terminal_moved"} {
		request, _ := json.Marshal(map[string]any{"op": op, "number": 1, "numbers": []int{1}, "to": codex.PaneID})
		response := service.Answer(t.Context(), &codex, nil, request).(Response)
		if response.Error != "this Shepherdr doesn't have that ticket command" {
			t.Errorf("%s: %+v", op, response)
		}
	}
	if ticket, _ := store.Get(1); !ticket.AskedBy.is(terminalWho(engine)) {
		t.Fatal("#1 moved")
	}
}
