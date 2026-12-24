package server

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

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

// Nothing is gone, and nothing moves, unless Shepherdr's own reads agree: not a
// Herdr TUI terminal whose process runs, not one a fresh read of Core still
// finds, not while Home isn't live, and not while Core doesn't answer. The
// picked terminal must have the terminal ID the sheet showed.
func TestWhatAMoveChecksFirst(t *testing.T) {
	record := func(pane string) shares.Source {
		return shares.Source{Herdr: "core", PaneID: pane, TerminalID: "core:" + pane, PID: 1 << 22, Start: 7, Place: "harbor", Agent: "codex"}
	}
	socket, stop := stoppableCore(t, "0.1.23", "idle")
	core := herdr.NewCoreProjector(herdr.NewCoreClient(socket, nil), "/home/user")
	updates, unsubscribe := core.Subscribe()
	defer unsubscribe()
	go core.Run(t.Context())
	waitFor := func(want bool) {
		t.Helper()
		for deadline := time.After(5 * time.Second); live(core.Current()) != want; {
			select {
			case <-updates:
			case <-deadline:
				t.Fatalf("Core live = %v, want %v: %+v", !want, want, core.Current())
			}
		}
	}
	waitFor(true)
	application := New(nil, herdr.NewProjector(nil), core, nil)
	var answer error
	application.SetTickets(openTickets(t), func(_ context.Context, herdrName, pane string) (shares.LiveAgent, error) {
		switch {
		case answer != nil:
			return shares.LiveAgent{}, answer
		case herdrName == "core" && pane == "t6":
			return shares.LiveAgent{Source: record("t6"), Status: "idle"}, nil
		}
		return shares.LiveAgent{}, shares.ErrNoTerminal
	})
	// Home has only t5.
	if reason, _ := application.confirmGone(t.Context(), record("t9")); reason != "" {
		t.Fatalf("t9, in neither = %q", reason)
	}
	if reason, _ := application.confirmGone(t.Context(), record("t6")); reason != moveNotGone {
		t.Errorf("t6, which Home lacks and a fresh read finds = %q", reason)
	}
	// A picked terminal whose ID isn't the one shown, as an older Core's t6.
	picked := movedTo{pickedTerminal: pickedTerminal{Herdr: "core", PaneID: "t6", TerminalID: "old:t6"}, Agent: "codex"}
	if _, reason, _ := application.moveTarget(t.Context(), picked); reason != moveTargetGone {
		t.Errorf("a picked terminal with another ID = %q", reason)
	}
	picked.TerminalID = "core:t6"
	if to, reason, _ := application.moveTarget(t.Context(), picked); reason != "" || to.TerminalID != "core:t6" {
		t.Errorf("the picked terminal = %q %+v", reason, to)
	}
	// A Herdr TUI terminal whose process runs: this one.
	running, err := shares.Herdrs{Core: func(context.Context, string) (shares.Terminal, bool, error) {
		return shares.Terminal{PID: os.Getpid(), PaneID: "t5", TerminalID: "core:t5", Place: "lantern", Agent: "claude-code"}, true, nil
	}}.AgentTerminal(t.Context(), "core", "t5")
	if err != nil {
		t.Fatal(err)
	}
	tui := running.Source
	tui.Herdr, tui.PaneID, tui.TerminalID = "tui", "w1:p1", "tui-1"
	if reason, _ := application.confirmGone(t.Context(), tui); reason != moveNotGone || application.terminalClosed(tui) {
		t.Errorf("a Herdr TUI terminal whose process runs = %q", reason)
	}
	// Core doesn't answer, as while it hangs, though Home is still live.
	answer = context.DeadlineExceeded
	if reason, _ := application.confirmGone(t.Context(), record("t9")); reason != moveUnreachable {
		t.Errorf("while Core doesn't answer = %q", reason)
	}
	answer = nil
	// Home isn't live, though the last one it had lacks t9.
	stop()
	waitFor(false)
	if state := core.Current(); state.Snapshot.CoreID != "core" || len(state.Snapshot.Panes) == 0 {
		t.Fatalf("the last Home is gone: %+v", state)
	}
	if reason, _ := application.confirmGone(t.Context(), record("t9")); reason != moveUnreachable || application.removedFromCore(record("t9")) {
		t.Errorf("while Home isn't live = %q", reason)
	}
}

// After a move, the review still names the agent that asked for it, as its
// writer, and the agent that has it now as By. A review never moved names one
// agent for both.
func TestAMovedReviewNamesWhoAskedForIt(t *testing.T) {
	store := openTickets(t)
	application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
	application.SetTickets(store, func(context.Context, string, string) (shares.LiveAgent, error) {
		return shares.LiveAgent{}, shares.ErrNoTerminal
	})
	record := func(pane, agent string) shares.Source {
		return shares.Source{Herdr: "core", PaneID: pane, TerminalID: "core:" + pane, PID: 1 << 22, Start: 7, Place: "harbor", Tab: pane, Agent: agent}
	}
	engine, codex := record("t9", "claude-code"), record("t6", "codex")
	for number := 1; number <= 2; number++ {
		agent := store.Agent(&engine)
		if _, err := agent.New(tickets.Question{Title: new("Lamp")}, tickets.ForItself); err != nil {
			t.Fatal(err)
		}
		if _, err := agent.Start(number); err != nil {
			t.Fatal(err)
		}
		if _, err := agent.AskAgain(number, tickets.Question{Review: true, Body: new("Look at the edges.")}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.Person().MoveTerminal(tickets.TerminalMove{Gone: tickets.Handle(engine), To: codex, Numbers: []int{1}, Key: strings.Repeat("a", 32)}); err != nil {
		t.Fatal(err)
	}
	views := application.ticketViews()
	for number, want := range map[int][2]string{1: {tickets.Handle(codex), tickets.Handle(engine)}, 2: {tickets.Handle(engine), tickets.Handle(engine)}} {
		ticket, _ := store.Get(number)
		review := views.summary(ticket).Review
		if review == nil || review.By.From.Handle != want[0] || review.WrittenBy.From.Handle != want[1] {
			t.Errorf("#%d review = %+v", number, review)
		}
	}
	// Once the agent it moved to takes the review back and asks again, the review
	// is its own.
	again := store.Agent(&codex)
	if _, err := again.Start(1); err != nil {
		t.Fatal(err)
	}
	if _, err := again.AskAgain(1, tickets.Question{Review: true, Body: new("Look again.")}); err != nil {
		t.Fatal(err)
	}
	ticket, _ := store.Get(1)
	if review := application.ticketViews().summary(ticket).Review; review == nil || review.WrittenBy.From.Handle != tickets.Handle(codex) {
		t.Errorf("#1 review asked again = %+v", review)
	}
}

// Send on a moved decision types the answer into the agent that has it now, and
// never into the closed one that wrote it.
func TestAMovedDecisionIsSentToItsHolder(t *testing.T) {
	store := openTickets(t)
	application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
	record := func(pane, agent string) shares.Source {
		return shares.Source{Herdr: "core", PaneID: pane, TerminalID: "core:" + pane, PID: 1 << 22, Start: 7, Place: "harbor", Tab: pane, Agent: agent}
	}
	engine, codex := record("t9", "claude-code"), record("t6", "codex")
	application.SetTickets(store, func(_ context.Context, _, pane string) (shares.LiveAgent, error) {
		if pane != codex.PaneID {
			return shares.LiveAgent{}, shares.ErrNoTerminal
		}
		return shares.LiveAgent{Source: codex, Status: "idle"}, nil
	})
	typer := &testTyper{}
	application.SetTicketTyper(typer)
	post := postTicket(t, signInOffServer(t, application))
	asked, err := store.Agent(&engine).Ask(tickets.Question{Title: new("Which?"), Options: []string{"A. Day", "B. Night"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Person().MoveTerminal(tickets.TerminalMove{Gone: tickets.Handle(engine), To: codex, Numbers: []int{asked.Number}, Key: strings.Repeat("a", 32)}); err != nil {
		t.Fatal(err)
	}
	day := tickets.Answer{Kind: tickets.Choice, Option: "A. Day", Note: "Go."}
	text := tickets.AnswerText(asked.Number, day)
	answer := func(source string) string {
		data, _ := json.Marshal(map[string]any{"number": asked.Number, "revision": 1, "answer": "choice", "option": day.Option, "text": day.Note,
			"send": map[string]any{"source": source, "text": text}})
		return string(data)
	}
	if code, _, _ := post("answer", answer(tickets.Handle(engine))); code != 409 {
		t.Fatalf("sent to the closed writer: %d", code)
	}
	if code, _, _ := post("answer", answer(tickets.Handle(codex))); code != 200 {
		t.Fatalf("send to the holder = %d", code)
	}
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		ticket, _ := store.Get(asked.Number)
		if delivery := ticket.Delivery(); delivery != nil && delivery.Result != "" {
			if delivery.Result != tickets.Sent {
				t.Fatalf("delivery = %+v", delivery)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("still sending")
		}
	}
	if got := typer.take(); !slices.Equal(got, []string{"t6 if idle: " + text}) {
		t.Fatalf("typed %q", got)
	}
}
