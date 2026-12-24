package server

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/tickets"
)

// Only the person moves a closed terminal's tickets, only once Shepherdr's own
// reads say it is gone, and only to the agent the sheet showed.
func TestMovingAClosedTerminalsTicketsFromThePage(t *testing.T) {
	store := openTickets(t)
	core := liveCore(t, "0.1.23", "idle")
	application := New(nil, herdr.NewProjector(nil), core, nil)
	record := func(pane, coreID, agent string) shares.Source {
		return shares.Source{Herdr: "core", PaneID: pane, TerminalID: coreID + ":" + pane, PID: 1 << 22, Start: 7, Place: "harbor", Tab: "06 Engine", Agent: agent}
	}
	engine, elsewhere := record("t9", "core", "claude-code"), record("t9", "other", "claude-code")
	codex := record("t6", "core", "codex")
	codex.PID = 1<<22 + 1
	agentKind := "codex"
	application.SetTickets(store, func(_ context.Context, herdrName, pane string) (shares.LiveAgent, error) {
		switch {
		case herdrName == "core" && pane == "t6":
			live := codex
			live.Agent = agentKind
			return shares.LiveAgent{Source: live, Status: "idle"}, nil
		case herdrName == "core" && pane == "t5":
			return shares.LiveAgent{Source: record("t5", "core", "claude-code"), Status: "idle"}, nil
		}
		return shares.LiveAgent{}, shares.ErrNoTerminal
	})
	there := record("t5", "core", "claude-code")
	for _, asker := range []shares.Source{engine, engine, elsewhere, there} {
		if _, err := store.Agent(&asker).Ask(tickets.Question{Title: new("Which?"), Options: []string{"A", "B"}}); err != nil {
			t.Fatal(err)
		}
	}
	server := signInOffServer(t, application)
	move := func(body string) (int, ticketMoveResponse) {
		t.Helper()
		request, _ := http.NewRequest(http.MethodPost, server.URL+ticketMovePath, strings.NewReader(body))
		request.Header.Set("Origin", server.URL)
		request.Header.Set("Content-Type", "application/json")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		var answer ticketMoveResponse
		_ = json.NewDecoder(response.Body).Decode(&answer)
		return response.StatusCode, answer
	}
	body := func(gone shares.Source, agent string, numbers string, key string) string {
		return `{"gone":"` + tickets.Handle(gone) + `","to":{"herdr":"core","pane_id":"t6","terminal_id":"core:t6","agent":"` + agent + `"},"numbers":[` + numbers + `],"key":"` + strings.Repeat(key, 32) + `"}`
	}

	// The page is told only of a terminal its own Core no longer has.
	if gone := application.ticketList().Gone; !slices.Equal(gone, []string{tickets.Handle(engine)}) {
		t.Fatalf("gone = %q", gone)
	}
	for _, invalid := range []string{
		`{}`, body(engine, "", "1", "a"), body(engine, "codex", "", "a"), body(engine, "codex", "1,1", "a"), body(engine, "codex", "0", "a"),
		strings.Replace(body(engine, "codex", "1", "a"), `"key":"`, `"key":"x`, 1), strings.Replace(body(engine, "codex", "1", "a"), `"herdr":"core"`, `"herdr":"app"`, 1),
		strings.Replace(body(engine, "codex", "1", "a"), `}`, `,"more":1}`, 1),
	} {
		if status, _ := move(invalid); status != http.StatusBadRequest {
			t.Errorf("%s = %d", invalid, status)
		}
	}
	for _, test := range []struct {
		name, body, reason string
	}{
		{"another Core's terminal", body(elsewhere, "codex", "3", "a"), moveNotGone},
		{"a terminal that is there", body(there, "codex", "4", "a"), moveNotGone},
		{"a terminal that holds none of them", body(there, "codex", "1", "a"), ""},
		{"another agent than shown", body(engine, "claude-code", "1", "a"), moveOtherAgent},
	} {
		status, answer := move(test.body)
		if test.reason == "" && (status != http.StatusOK || len(answer.Moved) != 0) || test.reason != "" && (status != http.StatusConflict || answer.Reason != test.reason) {
			t.Errorf("%s: %d %+v", test.name, status, answer)
		}
	}
	agentKind = "claude-code"
	if status, answer := move(body(engine, "codex", "1", "a")); status != http.StatusConflict || answer.Reason != moveOtherAgent {
		t.Errorf("another kind of agent in it now: %d %+v", status, answer)
	}
	agentKind = "codex"
	if ticket, _ := store.Get(1); tickets.Handle(*ticket.AskedBy.Terminal) != tickets.Handle(engine) {
		t.Fatal("a refused move changed #1")
	}

	// #2 wasn't ticked, so it stays with the closed terminal.
	status, answer := move(body(engine, "codex", "1", "a"))
	if status != http.StatusOK || !slices.Equal(answer.Moved, []int{1}) || len(answer.Skipped) != 0 {
		t.Fatalf("move = %d %+v", status, answer)
	}
	if again, repeated := move(body(engine, "codex", "1", "a")); again != http.StatusOK || !slices.Equal(repeated.Moved, []int{1}) {
		t.Fatalf("the same tap again = %d %+v", again, repeated)
	}
	if other, already := move(body(engine, "codex", "1", "b")); other != http.StatusConflict || already.Reason != moveAlready {
		t.Fatalf("another device = %d %+v", other, already)
	}
	one, _ := store.Get(1)
	two, _ := store.Get(2)
	if tickets.Handle(*one.AskedBy.Terminal) != tickets.Handle(codex) || tickets.Handle(*two.AskedBy.Terminal) != tickets.Handle(engine) {
		t.Fatalf("#1 asked by %+v, #2 by %+v", one.AskedBy.Terminal, two.AskedBy.Terminal)
	}
	// #2 keeps the button. (This Core's Home has only t5, so the picked one is gone too.)
	if gone := application.ticketList().Gone; !slices.Contains(gone, tickets.Handle(engine)) {
		t.Fatalf("gone after the move = %q", gone)
	}
	detail := application.ticketDetail(one)
	if last := detail.Trail[len(detail.Trail)-2]; last.What != tickets.TerminalMoved || last.Was == nil || last.Was.From.Handle != tickets.Handle(engine) ||
		detail.WrittenBy.From.Handle != tickets.Handle(engine) || detail.AskedBy.From.Handle != tickets.Handle(codex) {
		t.Fatalf("detail = %+v", detail)
	}

	// The target picked closed meanwhile.
	if status, answer := move(`{"gone":"` + tickets.Handle(engine) + `","to":{"herdr":"core","pane_id":"t7","terminal_id":"core:t7","agent":"codex"},"numbers":[2],"key":"` + strings.Repeat("c", 32) + `"}`); status != http.StatusConflict || answer.Reason != moveTargetGone {
		t.Fatalf("a closed target = %d %+v", status, answer)
	}

	// While Herdr Core can't be reached, nothing is gone and nothing moves.
	unreachable := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
	unreachable.SetTickets(store, func(context.Context, string, string) (shares.LiveAgent, error) {
		return shares.LiveAgent{}, context.DeadlineExceeded
	})
	if gone := unreachable.ticketList().Gone; len(gone) != 0 {
		t.Fatalf("gone while Core can't be reached = %q", gone)
	}
	if reason, _ := unreachable.confirmGone(t.Context(), engine); reason != moveUnreachable {
		t.Fatalf("confirm while Core can't be reached = %q", reason)
	}
	// A Herdr TUI terminal is gone once its process ended.
	tui := shares.Source{Herdr: "tui", PaneID: "w1:p1", TerminalID: "tui-1", PID: 1 << 22, Start: 7, Agent: "claude-code"}
	if reason, _ := unreachable.confirmGone(t.Context(), tui); reason != "" || !unreachable.terminalClosed(tui) {
		t.Fatalf("a Herdr TUI terminal whose process ended: %q", reason)
	}
}
