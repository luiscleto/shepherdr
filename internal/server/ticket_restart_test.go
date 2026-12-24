package server

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/tickets"
	"github.com/luiscleto/shepherdr/internal/uploads"
)

// A Herdr app terminal with an agent keeps its tickets until a live read of its
// own Herdr Core no longer has it. Any other record ends with its process.
func TestWhenATicketsTerminalIsGone(t *testing.T) {
	record := func(address, coreID, agent string) shares.Source {
		return shares.Source{Herdr: "core", PaneID: address, TerminalID: coreID + ":" + address, PID: 1 << 22, Start: 7, Place: "lantern", Agent: agent}
	}
	live := New(nil, herdr.NewProjector(nil), liveCore(t, "0.1.23", "idle"), nil)
	unreachable := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
	// Its process must be running, so it is this one.
	herdrs := shares.Herdrs{Core: func(context.Context, string) (shares.Terminal, bool, error) {
		return shares.Terminal{PID: os.Getpid(), PaneID: "t5", TerminalID: "core:t5", Place: "lantern", Agent: "claude-code"}, true, nil
	}}
	agent, err := herdrs.AgentTerminal(t.Context(), "core", "t5")
	if err != nil {
		t.Fatal(err)
	}
	running := agent.Source
	running.Agent = ""
	for _, test := range []struct {
		name   string
		server *Server
		source shares.Source
		gone   bool
		there  bool
	}{
		{"in Core, with its process gone", live, record("t5", "core", "claude-code"), false, true},
		{"removed from Core", live, record("t9", "core", "claude-code"), true, false},
		{"another Core with the same short address", live, record("t5", "other", "claude-code"), false, false},
		{"Core can't be reached", unreachable, record("t5", "core", "claude-code"), false, false},
		{"without an agent, its process gone", live, record("t5", "core", ""), true, false},
		{"without an agent, its process running", live, running, false, true},
		{"a Herdr TUI pane, its process gone", live, shares.Source{Herdr: "tui", PaneID: "w1:p1", TerminalID: "tui-1", PID: 1 << 22, Start: 7, Agent: "claude-code"}, true, false},
	} {
		if gone := test.server.ticketTerminalGone(test.source); gone != test.gone {
			t.Errorf("%s: gone = %v", test.name, gone)
		}
		if _, there := test.server.ticketTarget(test.source); there != test.there {
			t.Errorf("%s: there = %v", test.name, there)
		}
	}
	// Shared files still follow the process.
	if _, current := live.sharedCurrentTarget(record("t5", "core", "claude-code")); current {
		t.Error("a shared file's terminal is current with another process")
	}
	// The page says the terminal that asked isn't there only when Core said so.
	// While Core can't be reached, its terminal may well be there.
	for _, test := range []struct {
		server *Server
		source shares.Source
		why    tickets.Unsent
	}{
		{live, record("t9", "core", "claude-code"), tickets.UnsentClosed},
		{unreachable, record("t5", "core", "claude-code"), tickets.UnsentUnreachable},
		{unreachable, record("t9", "core", "claude-code"), tickets.UnsentUnreachable},
	} {
		test.server.SetTicketTyper(&testTyper{})
		if why := test.server.shownReply(tickets.Who{Kind: tickets.Terminal, Terminal: &test.source}).Why; why != test.why {
			t.Errorf("%s: why = %q, want %q", test.source.PaneID, why, test.why)
		}
	}
}

// While Herdr Core starts a terminal again it lists it without a process: it is
// there, without an agent, and no caller can be in it.
func TestATerminalCoreIsStartingAgain(t *testing.T) {
	socket := oneAgentCore(t, "0.1.23", "idle")
	core := herdr.NewCoreProjector(herdr.NewCoreClient(socket, nil), "/home/user")
	herdrs := shares.Herdrs{CoreSocket: socket, Core: CoreShareLookup(herdr.NewCoreClient(socket, nil), core, "/home/user")}
	if _, err := herdrs.AgentTerminal(t.Context(), "core", "t5"); !errors.Is(err, shares.ErrNoAgent) {
		t.Fatalf("error = %v", err)
	}
	claim := shares.Claim{Core: &shares.CoreClaim{Socket: socket, Terminal: "t5"}}
	if source, _ := herdrs.Attribute(t.Context(), os.Getpid(), claim); source != nil {
		t.Fatalf("attributed to %+v", source)
	}
}

// A file shared and then linked by the same agent says so after a restart too,
// also on a page from v0.10.1. Shared files keep naming the process that shared
// it.
func TestWhoSharedALinkedFileIsNamedAsTicketsNameIt(t *testing.T) {
	store, err := shares.Open(filepath.Join(t.TempDir(), "shared"), uploads.Limit{Unlimited: true}, uploads.Limit{Unlimited: true}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	before := shares.Source{Herdr: "core", PaneID: "t5", TerminalID: "core:t5", PID: 1 << 22, Start: 7, Place: "lantern", Agent: "claude-code"}
	after := before
	after.PID, after.Start = 1<<22+1, 9
	incoming, err := store.Begin("boat.png", 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := incoming.Copy(t.Context(), strings.NewReader("b")); err != nil {
		t.Fatal(err)
	}
	record, err := incoming.Commit(&before)
	if err != nil {
		t.Fatal(err)
	}
	ticketStore := openTickets(t)
	application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
	application.SetShares(store)
	application.SetTickets(ticketStore, nil)
	ticket, err := ticketStore.Agent(&after).Ask(tickets.Question{Title: new("Which?"), Options: []string{"A", "B"}})
	if err != nil {
		t.Fatal(err)
	}
	if ticket, err = ticketStore.Agent(&after).LinkFile(ticket.Number, record); err != nil {
		t.Fatal(err)
	}
	shared := application.sharedList().Files[0].From
	if shared.Handle != before.Handle() {
		t.Fatalf("Shared files names %q", shared.Handle)
	}
	if linked := application.ticketDetail(ticket).Files[0].By.From.Handle; linked != shared.Handle {
		t.Fatalf("linked by %q", linked)
	}
	// Another kind of agent there now didn't share it.
	other := after
	other.Agent = "codex"
	if ticket, err = ticketStore.Agent(&other).Ask(tickets.Question{Title: new("Which?"), Options: []string{"A", "B"}}); err != nil {
		t.Fatal(err)
	}
	if ticket, err = ticketStore.Agent(&other).LinkFile(ticket.Number, record); err != nil {
		t.Fatal(err)
	}
	if linked := application.ticketDetail(ticket).Files[0].By.From.Handle; linked != tickets.Handle(other) {
		t.Fatalf("codex linked it as %q", linked)
	}
}

// The page says that a change wakes a Herdr app watcher whose agent isn't back
// yet, or that another agent waits in front of: the wake waits for it.
func TestTheRowOfAWatcherWhoseAgentIsntBack(t *testing.T) {
	application := New(nil, herdr.NewProjector(nil), liveCore(t, "0.1.23", "idle"), nil)
	application.SetTicketTyper(&testTyper{})
	record := func(coreID, agent string) shares.Source {
		return shares.Source{Herdr: "core", PaneID: "t5", TerminalID: coreID + ":t5", PID: 1 << 22, Start: 7, Place: "lantern", Agent: agent}
	}
	for _, test := range []struct {
		name   string
		source shares.Source
		wakes  bool
	}{
		{"the same agent after a restart", record("core", "claude-code"), true},
		{"another agent there now", record("core", "codex"), true},
		{"another Core with the same short address", record("other", "claude-code"), false},
		{"a Herdr TUI pane", shares.Source{Herdr: "tui", PaneID: "w1:p1", TerminalID: "tui-1", PID: 1 << 22, Start: 7, Agent: "claude-code"}, false},
	} {
		if wakes := application.canWake(test.source); wakes != test.wakes {
			t.Errorf("%s: wakes = %v", test.name, wakes)
		}
	}
}

// Claude watched #1 in a shell and quit, and codex in the same shell asked #2.
// Claude's wake waits for claude and holds nothing back: codex is woken for #2.
// Lines go into the terminal one at a time and once a minute, whoever they are
// for.
func TestOneKindsWakeDoesntHoldBackAnothers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		claude := shares.Source{Herdr: "core", PaneID: "t5", TerminalID: "core:t5", PID: 1 << 22, Start: 7, Place: "lantern", Tab: "art", Agent: "claude-code"}
		codex := claude
		codex.Agent = "codex"
		var mu sync.Mutex
		there := codex
		store := openTickets(t)
		application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
		application.SetTickets(store, func(context.Context, string, string) (shares.LiveAgent, error) {
			mu.Lock()
			defer mu.Unlock()
			return shares.LiveAgent{Source: there, Status: "idle"}, nil
		})
		typer := &testTyper{}
		application.SetTicketTyper(typer)
		for _, asker := range []shares.Source{claude, codex} {
			if _, err := store.Agent(&asker).Ask(tickets.Question{Title: new("Which?"), Review: true}); err != nil {
				t.Fatal(err)
			}
		}
		if err := store.Person().SetWaking(true); err != nil {
			t.Fatal(err)
		}
		for _, number := range []int{1, 2} {
			if _, err := store.Person().Comment(number, "Look again", ""); err != nil {
				t.Fatal(err)
			}
		}
		round := func(home herdr.State) []string {
			for _, to := range store.DueWakes() {
				application.wake(t.Context(), home, to)
			}
			return typer.take()
		}
		time.Sleep(10 * time.Second)
		if typed := round(coreHome("codex", "idle")); len(typed) != 1 || !strings.HasSuffix(typed[0], tickets.WakeLine([]int{2})) {
			t.Fatalf("typed %q", typed)
		}
		if one, _ := store.Get(1); !one.Waking(claude) {
			t.Fatal("claude's wake ended")
		}
		// Claude is back in that shell: not within the minute, and not while
		// another line is being typed there.
		mu.Lock()
		there = claude
		mu.Unlock()
		time.Sleep(30 * time.Second)
		if typed := round(coreHome("claude-code", "idle")); len(typed) != 0 {
			t.Fatalf("typed %q within the minute", typed)
		}
		if waker := store.StartWake(claude, false); waker != nil {
			t.Fatal("claude could be woken within the minute")
		}
		time.Sleep(31 * time.Second)
		if _, err := store.Person().Comment(2, "And this", ""); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Second)
		busy := store.StartWake(claude, false)
		if busy == nil || busy.Line != tickets.WakeLine([]int{1}) {
			t.Fatalf("claude's line is %+v after the minute", busy)
		}
		if waker := store.StartWake(codex, false); waker != nil {
			t.Fatal("two lines at once")
		}
		store.EndWake(busy, tickets.Sent, "")
		mu.Lock()
		there = codex
		mu.Unlock()
		if typed := round(coreHome("codex", "idle")); len(typed) != 0 {
			t.Fatalf("typed %q within the minute", typed)
		}
		time.Sleep(time.Minute)
		if typed := round(coreHome("codex", "idle")); len(typed) != 1 || !strings.HasSuffix(typed[0], tickets.WakeLine([]int{2})) {
			t.Fatalf("typed %q", typed)
		}
	})
}
