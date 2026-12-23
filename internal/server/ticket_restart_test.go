package server

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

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

// A file shared and then linked by the same agent says so after a restart too.
// Shared files keep naming the process that shared it.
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
	file := application.ticketDetail(ticket).Files[0]
	if file.SharedBy == "" || file.SharedBy != file.By.From.Handle || file.SharedBy == before.Handle() {
		t.Fatalf("shared by %q, linked by %q", file.SharedBy, file.By.From.Handle)
	}
	if shared := application.sharedList().Files[0].From; shared.Handle != before.Handle() {
		t.Fatalf("Shared files names %q", shared.Handle)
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
