package tickets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/luiscleto/shepherdr/internal/shares"
)

// restarted is the terminal as it is after Herdr restarted: the same terminal ID,
// a new process, and this kind of agent, or none.
func restarted(id, agent string) *shares.Source {
	back := terminal(id)
	back.PID, back.Start, back.Agent = 4242, 99, agent
	return back
}

func TestWhichRecordsAreTheSameTerminal(t *testing.T) {
	tui := func(start uint64) shares.Source {
		return shares.Source{Herdr: "tui", PaneID: "w1:p1", TerminalID: "tui-1", PID: 100, Start: start, Agent: "claude-code"}
	}
	shell := *terminal("art")
	shell.Agent = ""
	otherCore := *restarted("art", "claude-code")
	otherCore.TerminalID = "d:art"
	for _, test := range []struct {
		name string
		a, b shares.Source
		same bool
	}{
		{"the same process", *terminal("art"), *terminal("art"), true},
		{"the same process, now with another agent", *terminal("art"), *restarted("art", "codex"), false},
		{"the same agent after a restart", *terminal("art"), *restarted("art", "claude-code"), true},
		{"another kind of agent after a restart", *terminal("art"), *restarted("art", "codex"), false},
		{"a plain shell after a restart", *terminal("art"), *restarted("art", ""), false},
		{"a record without an agent never reconnects", shell, *restarted("art", ""), false},
		{"a record without an agent, then an agent in another process", shell, *restarted("art", "claude-code"), false},
		{"another terminal", *terminal("art"), *terminal("engine"), false},
		{"another Herdr Core with the same short address", *terminal("art"), otherCore, false},
		{"a Herdr TUI pane in its process", tui(7), tui(7), true},
		{"a Herdr TUI pane with another process", tui(7), tui(8), false},
	} {
		if got := SameTerminal(test.a, test.b); got != test.same {
			t.Errorf("%s: same = %v", test.name, got)
		}
		if got := SameTerminal(test.b, test.a); got != test.same {
			t.Errorf("%s, the other way: same = %v", test.name, got)
		}
		if test.same != (Handle(test.a) == Handle(test.b)) && test.a.Key() != test.b.Key() {
			t.Errorf("%s: handles %s %s", test.name, Handle(test.a), Handle(test.b))
		}
	}
	// One process with two kinds of agent is one terminal, as before.
	before := *terminal("art")
	now := before
	now.Agent = "codex"
	if !SameTerminal(before, now) {
		t.Error("another agent in the same process isn't the same terminal")
	}
	// A record that doesn't reconnect keeps Shared files' handle.
	if Handle(shell) != shell.Handle() || Handle(tui(7)) != tui(7).Handle() {
		t.Error("a record that doesn't reconnect has another handle")
	}
	// An agent names itself, so its name can't pass for the rest of a key.
	tricky := *terminal("art")
	tricky.Agent = `x" | "d:art`
	if Handle(tricky) == Handle(otherCore) || terminalKey(tricky) == terminalKey(otherCore) {
		t.Error("an agent's name changes which terminal a key names")
	}
}

// After Herdr restarted, the same kind of agent in the terminal is woken, gets its
// answer, asks again and starts, pauses and finishes its tasks.
func TestATerminalKeepsItsTicketsThroughARestart(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tickets")
	store := openStore(t, dir)
	before := store.Agent(terminal("art"))
	engine := store.Agent(terminal("engine"))
	must(t)(before.Ask(Question{Title: text("The harbour"), Review: true}))
	must(t)(engine.New(task("Draw"), ForNobody))
	must(t)(before.Take(2))
	must(t)(before.Start(2))
	must(t)(before.New(task("Paint"), ForNobody))
	must(t)(engine.Ask(decision("Sails?")))
	must(t)(before.Watch(4))
	store.Close()

	store = openStore(t, dir)
	art := store.Agent(restarted("art", "claude-code"))
	watched, err := art.Watching()
	if err != nil || len(watched) != 4 {
		t.Fatalf("watching %d tickets, %v", len(watched), err)
	}
	// Watching again by hand adds nothing.
	if again := must(t)(art.Watch(4)); len(again.Watchers) != 2 || strings.Count(whats(again), "watched") != 2 {
		t.Fatalf("watching again = %s", whats(again))
	}
	// The person's answer goes to it, by the handle the page has.
	changes := Answer{Kind: Changes, Note: "Bigger"}
	answered, of, err := store.Person().AnswerAndSend(1, 1, changes, "", Reply{Source: Handle(*terminal("art")), Text: AnswerText(1, changes), Now: Whole})
	if err != nil || of == 0 || !answered.AnswersTo().is(terminalWho(*restarted("art", "claude-code"))) {
		t.Fatalf("answered %d %v", of, err)
	}
	must(t)(art.AskAgain(1, Question{Title: text("The bigger harbour")}))
	must(t)(art.Pause(2))
	must(t)(art.Start(2))
	must(t)(art.Finish(2))
	must(t)(art.Edit(3, Question{Title: text("Paint it")}))
	must(t)(art.Drop(3))

	// Another kind of agent, or a plain shell, there isn't the same terminal.
	store.Close()
	store = openStore(t, dir)
	for _, other := range []*shares.Source{restarted("art", "codex"), restarted("art", "")} {
		agent := store.Agent(other)
		refused(t, NotAllowed)(agent.AskAgain(1, Question{Title: text("Mine")}))
		refused(t, NotAllowed)(agent.Drop(1))
		if watched, _ := agent.Watching(); len(watched) != 0 && other.Agent != "" {
			t.Errorf("%q watches %d tickets", other.Agent, len(watched))
		}
	}
	codex := store.Agent(restarted("art", "codex"))
	if watching := must(t)(codex.Watch(4)); len(watching.Watchers) != 3 {
		t.Fatalf("watchers = %d", len(watching.Watchers))
	}
}

// What one terminal may have counts across its processes.
func TestATerminalsLimitsCountThroughARestart(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	for range maxUnanswered {
		must(t)(store.Agent(terminal("art")).Ask(decision("Which?")))
	}
	refused(t, Full)(store.Agent(restarted("art", "claude-code")).Ask(decision("Which?")))
	must(t)(store.Agent(restarted("art", "codex")).Ask(decision("Which?")))
}

func TestARemovedWatcherStaysRemovedThroughARestart(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	must(t)(store.Agent(terminal("engine")).Ask(decision("Which?")))
	must(t)(store.Agent(terminal("art")).Watch(1))
	must(t)(store.Person().RemoveWatcher(1, Handle(*terminal("art"))))
	refused(t, NotAllowed)(store.Agent(restarted("art", "claude-code")).Watch(1))
	// Only the person adds it back, also in its new process.
	if added := must(t)(store.Person().AddWatcher(1, *restarted("art", "claude-code"))); len(added.Removed) != 0 || len(added.Watchers) != 2 {
		t.Fatalf("added = %+v", added)
	}
}

// A watch ends only once its terminal is gone for good, which for a Herdr app
// terminal with an agent is once Herdr Core removed it; Shepherdr says how to
// tell.
func TestOnlyARemovedTerminalStopsWatching(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	must(t)(store.Agent(terminal("art")).Ask(decision("Which?")))
	must(t)(store.Agent(terminal("engine")).Watch(1))
	must(t)(store.Person().Comment(1, "Hm", ""))
	store.dropClosed(func(shares.Source) bool { return false })
	if ticket, _ := store.Get(1); len(ticket.Watchers) != 2 || waiting(store, 1) != "art engine" {
		t.Fatalf("watchers = %d, waiting %s", len(ticket.Watchers), waiting(store, 1))
	}
	store.dropClosed(func(source shares.Source) bool { return source.PaneID == "engine" })
	ticket, _ := store.Get(1)
	if len(ticket.Watchers) != 1 || waiting(store, 1) != "art" || !strings.HasSuffix(whats(ticket), "not_woken watcher_closed") {
		t.Fatalf("trail = %s, waiting %s", whats(ticket), waiting(store, 1))
	}
	// Its creator may then free a task that was assigned to it.
	must(t)(store.Agent(terminal("art")).New(task("Draw"), ForNobody))
	must(t)(store.Agent(terminal("engine")).Take(2))
	must(t)(store.Agent(terminal("engine")).Start(2))
	store.gone = func(shares.Source) bool { return false }
	refused(t, NotAllowed)(store.Agent(terminal("art")).GiveUp(2))
	store.gone = func(source shares.Source) bool { return source.PaneID == "engine" }
	if freed := must(t)(store.Agent(terminal("art")).GiveUp(2)); freed.Assignee != nil {
		t.Fatalf("freed = %+v", freed.Assignee)
	}
}

// A terminal that had no agent is never woken: it can never have the same one.
func TestATerminalWithoutAnAgentIsntWoken(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	shell := terminal("shell")
	shell.Agent = ""
	must(t)(store.Agent(terminal("art")).Ask(decision("Which?")))
	must(t)(store.Agent(shell).Watch(1))
	must(t)(store.Person().Comment(1, "Hm", ""))
	if got := waiting(store, 1); got != "art" {
		t.Fatalf("waiting %q", got)
	}
}

// A ticket kept by v0.10.1 reconnects, and a watch that ended before stays ended.
func TestTicketsFromBeforeReconnect(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tickets")
	openStore(t, dir).Close()
	const art = `{"herdr":"core","pane_id":"art","terminal_id":"c:art","pid":100,"start":7,"place":"lantern","tab":"art","agent":"claude-code"}`
	const engine = `{"herdr":"core","pane_id":"engine","terminal_id":"c:engine","pid":100,"start":7,"place":"lantern","tab":"engine","agent":"claude-code"}`
	saved := `{"version":1,"number":1,"kind":"decision","title":"Which?","state":"for_you",
"asked_by":{"kind":"terminal","terminal":` + art + `},
"watchers":[{"terminal":` + art + `,"why":"asked","since":"2026-12-22T10:00:00Z"}],
"options":["A. Day","B. Night"],"revision":1,
"trail":[{"at":"2026-12-22T10:00:00Z","who":{"kind":"terminal","terminal":` + art + `},"what":"asked","to":"for_you"},
{"at":"2026-12-22T10:00:00Z","who":{"kind":"shepherdr"},"what":"watched","whom":{"kind":"terminal","terminal":` + art + `},"text":"asked"},
{"at":"2026-12-22T10:00:01Z","who":{"kind":"terminal","terminal":` + engine + `},"what":"watched","whom":{"kind":"terminal","terminal":` + engine + `},"text":"itself"},
{"at":"2026-12-22T10:05:00Z","who":{"kind":"shepherdr"},"what":"watcher_closed","whom":{"kind":"terminal","terminal":` + engine + `}}]}`
	if err := os.WriteFile(filepath.Join(dir, "1.json"), []byte(saved), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "last.json"), []byte(`{"version":1,"last":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	store := openStore(t, dir)
	back := store.Agent(restarted("art", "claude-code"))
	if watched, err := back.Watching(); err != nil || len(watched) != 1 {
		t.Fatalf("watching %d, %v", len(watched), err)
	}
	must(t)(back.AskAgain(1, Question{Title: text("Which one?")}))
	if watched, _ := store.Agent(restarted("engine", "claude-code")).Watching(); len(watched) != 0 {
		t.Fatal("a watch that ended came back")
	}
}
