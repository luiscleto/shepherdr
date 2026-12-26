package server

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/tickets"
)

// testTyper records what it is asked to type.
type testTyper struct {
	mu    sync.Mutex
	typed []string
	err   error
	// at is the status Core typed at, when it isn't the condition or done.
	at *herdr.Status
	// then happens right after.
	then func()
}

func (typer *testTyper) Send(_ context.Context, address, text string, onlyIf herdr.Status) (herdr.Status, error) {
	typer.mu.Lock()
	defer typer.mu.Unlock()
	typer.typed = append(typer.typed, address+" if "+string(onlyIf)+": "+text)
	if typer.then != nil {
		typer.then()
	}
	if typer.at != nil {
		return *typer.at, typer.err
	}
	return cmp.Or(onlyIf, herdr.StatusDone), typer.err
}

func (typer *testTyper) take() []string {
	typer.mu.Lock()
	defer typer.mu.Unlock()
	typed := typer.typed
	typer.typed = nil
	return typed
}

func TestSendingFromThePage(t *testing.T) {
	store := openTickets(t)
	application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
	asker := shares.Source{Herdr: "core", PaneID: "t5", TerminalID: "core:t5", PID: 1 << 22, Start: 7, Place: "lantern", Tab: "art", Agent: "claude-code"}
	var mu sync.Mutex
	now, gone := shares.LiveAgent{}, error(nil)
	set := func(change func(*shares.LiveAgent), err error) {
		mu.Lock()
		defer mu.Unlock()
		now, gone = shares.LiveAgent{Source: asker, Status: "idle"}, err
		if change != nil {
			change(&now)
		}
	}
	application.SetTickets(store, func(context.Context, string, string) (shares.LiveAgent, error) {
		mu.Lock()
		defer mu.Unlock()
		return now, gone
	})
	typer := &testTyper{}
	application.SetTicketTyper(typer)
	post := postTicket(t, signInOffServer(t, application))
	// result waits for the trail to say how it went.
	result := func(number int) (tickets.What, tickets.Unsent) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
			ticket, err := store.Get(number)
			if err != nil {
				t.Fatal(err)
			}
			if delivery := ticket.Delivery(); delivery == nil || delivery.Result != "" {
				if delivery == nil {
					return "", ""
				}
				return delivery.Result, delivery.Why
			}
		}
		t.Fatalf("#%d is still sending", number)
		return "", ""
	}
	body := func(value map[string]any) string {
		data, _ := json.Marshal(value)
		return string(data)
	}
	day := tickets.Answer{Kind: tickets.Choice, Option: "A. Day", Note: "Go."}
	ask := func(from *shares.Source) int {
		t.Helper()
		title := "Which?"
		ticket, err := store.Agent(from).Ask(tickets.Question{Title: &title, Options: []string{"A. Day", "B. Night"}})
		if err != nil {
			t.Fatal(err)
		}
		return ticket.Number
	}
	answer := func(number int, source, text string) string {
		return body(map[string]any{"number": number, "revision": 1, "answer": "choice", "option": day.Option, "text": day.Note, "send": map[string]any{"source": source, "text": text}})
	}
	status := func(word string) func(*shares.LiveAgent) { return func(live *shares.LiveAgent) { live.Status = word } }

	for _, test := range []struct {
		name   string
		live   func(*shares.LiveAgent)
		gone   error
		err    error
		notice bool
		typed  string // the condition, or "none" when nothing may be typed
		what   tickets.What
		why    tickets.Unsent
	}{
		{name: "idle", typed: "idle", what: tickets.Sent},
		{name: "working", live: status("working"), typed: "working", what: tickets.Sent},
		{name: "done", live: status("done"), notice: true, typed: "", what: tickets.Sent},
		{name: "blocked", live: status("blocked"), typed: "none", what: tickets.NotSent, why: tickets.UnsentBlocked},
		{name: "error", live: status("error"), typed: "none", what: tickets.NotSent, why: tickets.UnsentError},
		{name: "unknown", live: status("unknown"), typed: "none", what: tickets.NotSent, why: tickets.UnsentUnknown},
		{name: "closed", gone: shares.ErrNoTerminal, typed: "none", what: tickets.NotSent, why: tickets.UnsentClosed},
		{name: "a shell", gone: shares.ErrNoAgent, typed: "none", what: tickets.NotSent, why: tickets.UnsentNoAgent},
		{name: "unreadable", gone: errors.New("no core"), typed: "none", what: tickets.NotSent, why: tickets.UnsentUnreachable},
		// Herdr Core keeps a terminal's ID through restarts: with the same kind of
		// agent, another process there is the same terminal.
		{name: "another process", live: func(live *shares.LiveAgent) { live.Source.PID++ }, typed: "idle", what: tickets.Sent},
		{name: "the same process ID later", live: func(live *shares.LiveAgent) { live.Source.Start++ }, typed: "idle", what: tickets.Sent},
		{name: "another agent", live: func(live *shares.LiveAgent) { live.Source.Agent = "codex" }, typed: "none", what: tickets.NotSent, why: tickets.UnsentOtherAgent},
		{name: "another agent in another process", live: func(live *shares.LiveAgent) { live.Source.PID, live.Source.Agent = live.Source.PID+1, "codex" }, typed: "none", what: tickets.NotSent, why: tickets.UnsentOtherAgent},
		{name: "another core with the same address", live: func(live *shares.LiveAgent) { live.Source.PID, live.Source.TerminalID = live.Source.PID+1, "other:t5" }, typed: "none", what: tickets.NotSent, why: tickets.UnsentClosed},
		{name: "core says blocked", err: &herdr.APIError{Code: "blocked"}, typed: "idle", what: tickets.NotSent, why: tickets.UnsentBlocked},
		{name: "core says it changed", err: &herdr.APIError{Code: "status_mismatch"}, typed: "idle", what: tickets.NotSent, why: tickets.UnsentChanged},
		{name: "core is too old", err: &herdr.MutationError{Err: herdr.ErrSendTooOld}, typed: "idle", what: tickets.NotSent, why: tickets.UnsentOldCore},
		{name: "no reply", err: &herdr.MutationError{Err: context.DeadlineExceeded, Submitted: true}, typed: "idle", what: tickets.Unconfirmed},
		{name: "not reached", err: &herdr.MutationError{Err: errors.New("refused")}, typed: "idle", what: tickets.NotSent, why: tickets.UnsentUnreachable},
		{name: "core can't send", err: &herdr.MutationError{Err: herdr.ErrSendUnsupported}, typed: "idle", what: tickets.NotSent, why: tickets.UnsentUnsupported},
		{name: "core says it isn't there", err: &herdr.APIError{Code: "not_found"}, typed: "idle", what: tickets.NotSent, why: tickets.UnsentClosed},
		{name: "core says it finished", err: &herdr.APIError{Code: "finished"}, typed: "idle", what: tickets.NotSent, why: tickets.UnsentClosed},
		{name: "core refuses the request", err: &herdr.APIError{Code: "invalid_params"}, typed: "idle", what: tickets.NotSent, why: tickets.UnsentUnsupported},
		{name: "core gives up holding it back", err: &herdr.APIError{Code: herdr.SendCancelled}, typed: "idle", what: tickets.Unconfirmed},
		{name: "core fails after it was asked", err: &herdr.MutationError{Err: errors.New("reset"), Submitted: true}, typed: "idle", what: tickets.Unconfirmed},
	} {
		set(nil, nil)
		number := ask(&asker)
		text := tickets.AnswerText(number, day)
		if test.notice {
			text = tickets.AnsweredLine(number)
		}
		set(test.live, test.gone)
		typer.err = test.err
		if code, _, _ := post("answer", answer(number, tickets.Handle(asker), text)); code != 200 {
			t.Fatalf("%s = %d", test.name, code)
		}
		what, why := result(number)
		want := ""
		if test.typed != "none" {
			want = "t5 if " + test.typed + ": " + text
		}
		if got := strings.Join(typer.take(), "\n---\n"); got != want || what != test.what || why != test.why {
			t.Errorf("%s: typed %q, %s %s", test.name, got, what, why)
		}
		// Only an answer that typed nothing is followed by a wake to the asker.
		if ticket, _ := store.Get(number); ticket.Waking(asker) != (what == tickets.NotSent) {
			t.Errorf("%s: %s %s, and the asker waits to be woken: %v", test.name, what, why, ticket.Waking(asker))
		}
	}
	typer.err = nil

	// Core typed it, but the agent wasn't there for it any more.
	ended, failed, done := herdr.Status(""), herdr.StatusError, herdr.StatusDone
	for _, test := range []struct {
		name string
		at   *herdr.Status
		then func()
		what tickets.What
		why  tickets.Unsent
	}{
		{"ended first", &ended, nil, tickets.Unconfirmed, tickets.UnsentNoAgent},
		{"in error first", &failed, nil, tickets.Unconfirmed, tickets.UnsentError},
		{"ended, and Core noticed later", &done, func() { set(nil, shares.ErrNoAgent) }, tickets.Unconfirmed, tickets.UnsentNoAgent},
		{"closed, and Core noticed later", &done, func() { set(nil, shares.ErrNoTerminal) }, tickets.Unconfirmed, tickets.UnsentClosed},
		{"asks for permission to read it", &done, func() { set(status("blocked"), nil) }, tickets.Sent, ""},
	} {
		number := ask(&asker)
		set(status("done"), nil)
		typer.at, typer.then = test.at, test.then
		if code, _, _ := post("answer", answer(number, tickets.Handle(asker), tickets.AnsweredLine(number))); code != 200 {
			t.Fatalf("%s = %d", test.name, code)
		}
		if what, why := result(number); what != test.what || why != test.why || len(typer.take()) != 1 {
			t.Errorf("%s: %s %s", test.name, what, why)
		}
		if ticket, _ := store.Get(number); ticket.Waking(asker) {
			t.Errorf("%s: the asker waits to be woken", test.name)
		}
	}
	typer.at, typer.then = nil, nil
	set(nil, nil)

	// What differs from the page saves and types nothing.
	number := ask(&asker)
	whole := tickets.AnswerText(number, day)
	for name, request := range map[string]string{
		"another terminal": answer(number, "x", whole),
		"another text":     answer(number, tickets.Handle(asker), whole+"!"),
		"the one line":     answer(number, tickets.Handle(asker), tickets.AnsweredLine(number)),
		"another revision": strings.Replace(answer(number, tickets.Handle(asker), whole), `"revision":1`, `"revision":2`, 1),
	} {
		if code, _, _ := post("answer", request); code != 409 {
			t.Errorf("%s = %d", name, code)
		}
	}
	if ticket, _ := store.Get(number); ticket.State != tickets.ForYou {
		t.Fatalf("saved %+v", ticket)
	}

	// Many taps and devices at once type once.
	var taps sync.WaitGroup
	for range 8 {
		taps.Go(func() { post("answer", answer(number, tickets.Handle(asker), whole)) })
	}
	taps.Wait()
	if what, _ := result(number); what != tickets.Sent || len(typer.take()) != 1 {
		t.Fatal("several taps didn't type once")
	}

	// Save only, outside Herdr and the Herdr TUI type nothing.
	saved := ask(&asker)
	if code, _, _ := post("answer", body(map[string]any{"number": saved, "revision": 1, "answer": "choice", "option": day.Option})); code != 200 {
		t.Fatalf("save only = %d", code)
	}
	tui := asker
	tui.Herdr = "tui"
	for number, why := range map[int]tickets.Unsent{saved: "", ask(&tui): tickets.UnsentTUI} {
		if number != saved {
			post("answer", answer(number, tickets.Handle(tui), tickets.AnswerText(number, day)))
		}
		if _, got := result(number); got != why || len(typer.take()) != 0 {
			t.Fatalf("#%d typed, or said %q", number, got)
		}
	}
	outside := ask(nil)
	if code, _, _ := post("answer", answer(outside, "", tickets.AnswerText(outside, day))); code != 409 || len(typer.take()) != 0 {
		t.Fatalf("outside Herdr = %d", code)
	}

	// Create and send types only the one line, into the agent picked.
	create := func(key string, send bool) string {
		request := map[string]any{"title": "$(touch X)", "to": "terminal", "key": key, "terminal": map[string]any{"herdr": "core", "pane_id": "t5", "terminal_id": "core:t5"}}
		if send {
			request["send"] = map[string]any{"text": tickets.AssignedPreview}
		}
		return body(request)
	}
	for index, test := range []struct {
		live  func(*shares.LiveAgent)
		gone  error
		typed string
		what  tickets.What
		why   tickets.Unsent
	}{
		{typed: "t5 if idle: ", what: tickets.Sent},
		{live: status("done"), typed: "t5 if : ", what: tickets.Sent},
		{live: status("blocked"), what: tickets.NotSent, why: tickets.UnsentBlocked},
		{gone: shares.ErrNoAgent, what: tickets.NotSent, why: tickets.UnsentNoAgent},
		{gone: shares.ErrNoTerminal, what: tickets.NotSent, why: tickets.UnsentClosed},
	} {
		set(test.live, test.gone)
		key := strings.Repeat(string(rune('a'+index)), 32)
		code, number, _ := post("new", create(key, true))
		if code != 200 {
			t.Fatalf("create %d = %d", index, code)
		}
		if _, again, _ := post("new", create(key, true)); again != number {
			t.Fatalf("the same tap created #%d and #%d", number, again)
		}
		what, why := result(number)
		want := ""
		if test.typed != "" {
			want = test.typed + tickets.AssignedLine(number)
		}
		if got := strings.Join(typer.take(), "\n---\n"); got != want || what != test.what || why != test.why {
			t.Errorf("create %d: typed %q, %s %s", index, got, what, why)
		}
		// The line about a new task isn't an answer: nothing follows it.
		if ticket, _ := store.Get(number); ticket.Waking(asker) {
			t.Errorf("create %d: its agent waits to be woken", index)
		}
	}
	set(nil, nil)
	only := strings.Repeat("f", 32)
	if code, number, _ := post("new", create(only, false)); code != 200 || len(typer.take()) != 0 {
		t.Fatalf("create only = %d", code)
	} else if what, _ := result(number); what != "" {
		t.Fatalf("create only says %s", what)
	}
	// Create only went through without a reply; tapping send now sends nothing.
	if code, _, _ := post("new", create(only, true)); code != 409 || len(typer.take()) != 0 {
		t.Fatalf("send after create only = %d", code)
	}
	changed := strings.Replace(create(strings.Repeat("e", 31)+"f", true), "Shepherdr: ticket N", "Shepherdr: ticket M", 1)
	if code, _, _ := post("new", changed); code != 409 || len(typer.take()) != 0 {
		t.Fatalf("another line = %d", code)
	}
}

// waitingTyper is a terminal somebody is typing in: core answers only once it is
// asked to give up.
type waitingTyper struct{ started chan struct{} }

func (typer waitingTyper) Send(ctx context.Context, _, _ string, _ herdr.Status) (herdr.Status, error) {
	if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 15*time.Second {
		return "", errors.New("it may wait for longer than 15 seconds")
	}
	close(typer.started)
	<-ctx.Done()
	return "", &herdr.APIError{Code: herdr.SendCancelled}
}

func TestRemovingTheDeviceStopsItsSend(t *testing.T) {
	protected := newProtectedTestServerWithOptions(t, nil, protectedTestServerOptions{credentialCount: 2})
	defer protected.manager.Close()
	defer protected.store.Close()
	store := openTickets(t)
	asker := shares.Source{Herdr: "core", PaneID: "t5", TerminalID: "core:t5", PID: 1 << 22, Start: 7, Place: "lantern", Agent: "claude-code"}
	protected.application.SetTickets(store, func(context.Context, string, string) (shares.LiveAgent, error) {
		return shares.LiveAgent{Source: asker, Status: "idle"}, nil
	})
	typer := waitingTyper{make(chan struct{})}
	protected.application.SetTicketTyper(typer)
	title := "Good?"
	if _, err := store.Agent(&asker).Ask(tickets.Question{Title: &title, Review: true}); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"number": 1, "revision": 1, "answer": "approved", "send": map[string]any{
		"source": tickets.Handle(asker), "text": tickets.AnswerText(1, tickets.Answer{Kind: tickets.Approved}),
	}})
	request := httptest.NewRequest(http.MethodPost, "https://shepherdr.private"+ticketsPath+"answer", strings.NewReader(string(body)))
	request.Header.Set("Origin", "https://shepherdr.private")
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: protected.tokens[0]})
	response := httptest.NewRecorder()
	protected.application.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("answer = %d %s", response.Code, response.Body)
	}
	<-typer.started
	started := time.Now()
	if _, err := protected.manager.RevokeLocal(protected.trustIDs[0]); err != nil {
		t.Fatal(err)
	}
	for {
		ticket, _ := store.Get(1)
		if delivery := ticket.Delivery(); delivery.Result == tickets.Unconfirmed {
			break
		} else if delivery.Result != "" || time.Since(started) > 5*time.Second {
			t.Fatalf("delivery = %+v", delivery)
		}
		time.Sleep(time.Millisecond)
	}
	// Herdr held it back, so it may be typed with what somebody was typing.
	if ticket, _ := store.Get(1); ticket.Waking(asker) {
		t.Fatal("the asker waits to be woken")
	}
}

// Deleting the ticket ends an answer, or the line about a new task, that Herdr
// holds back. One whose ticket is deleted before that is never typed at all.
func TestDeletingTheTicketStopsItsSend(t *testing.T) {
	picked := shares.Source{Herdr: "core", PaneID: "t5", TerminalID: "core:t5", PID: 1 << 22, Start: 7, Place: "lantern", Agent: "claude-code"}
	for _, test := range []struct {
		name string
		send func(*tickets.Store) (tickets.Ticket, int, error)
	}{
		{"an answer", func(store *tickets.Store) (tickets.Ticket, int, error) {
			title := "Good?"
			if _, err := store.Agent(&picked).Ask(tickets.Question{Title: &title, Review: true}); err != nil {
				return tickets.Ticket{}, 0, err
			}
			answer := tickets.Answer{Kind: tickets.Approved}
			return store.Person().AnswerAndSend(1, 1, answer, "", tickets.Reply{Source: tickets.Handle(picked), Text: tickets.AnswerText(1, answer), Now: tickets.Whole})
		}},
		{"a new task", func(store *tickets.Store) (tickets.Ticket, int, error) {
			return store.Person().NewAndSend(tickets.NewTask{Title: "Do it", Terminal: &picked}, "")
		}},
	} {
		for _, before := range []bool{false, true} {
			synctest.Test(t, func(t *testing.T) {
				store := openTickets(t)
				application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
				application.SetTickets(store, func(context.Context, string, string) (shares.LiveAgent, error) {
					return shares.LiveAgent{Source: picked, Status: "idle"}, nil
				})
				typer := heldTyper{make(chan time.Duration, 2)}
				application.SetTicketTyper(typer)
				ticket, of, err := test.send(store)
				if err != nil || of == 0 {
					t.Fatalf("%s: %d, %v", test.name, of, err)
				}
				other, err := store.Person().New(tickets.NewTask{Title: "Another"})
				if err != nil {
					t.Fatal(err)
				}
				remove := func(number int) {
					if err := store.Person().Delete(number); err != nil {
						t.Fatal(err)
					}
					synctest.Wait()
				}
				if before {
					remove(ticket.Number)
				}
				application.startSend(ticketRequest{}, delivery{number: ticket.Number, of: of, to: picked, text: "x", form: tickets.Notice})
				synctest.Wait()
				if !before {
					time.Sleep(2 * time.Second)
					remove(other.Number)
					if len(typer.held) != 0 {
						t.Errorf("%s: deleting another ticket stopped it", test.name)
					}
					time.Sleep(time.Second)
					remove(ticket.Number)
				}
				var held []time.Duration
				for time.Sleep(ticketSendTime); len(typer.held) > 0; {
					held = append(held, <-typer.held)
				}
				want := []time.Duration{3 * time.Second}
				if before {
					want = nil
				}
				if !slices.Equal(held, want) {
					t.Errorf("%s, deleted before %v: held for %v, want %v", test.name, before, held, want)
				}
				if _, err := store.Get(ticket.Number); err == nil {
					t.Errorf("%s: the deleted ticket is back", test.name)
				}
			})
		}
	}
}

// Dropping a ticket, or assigning it to anyone else, ends the line about a new
// task that Herdr holds back, and the trail says why. An answer stays.
func TestDroppingOrReassigningEndsAHeldNewTicketLine(t *testing.T) {
	picked := shares.Source{Herdr: "core", PaneID: "t5", TerminalID: "core:t5", PID: 1 << 22, Start: 7, Place: "lantern", Agent: "claude-code"}
	other := picked
	other.PaneID, other.TerminalID = "t6", "core:t6"
	type change = func(*tickets.Store) (tickets.Ticket, error)
	drop := func(store *tickets.Store) (tickets.Ticket, error) { return store.Person().Drop(1) }
	toMe := func(store *tickets.Store) (tickets.Ticket, error) { return store.Person().AssignToMe(1) }
	again := func(store *tickets.Store) (tickets.Ticket, error) { return store.Person().Assign(1, picked) }
	for _, test := range []struct {
		name   string
		answer bool
		change change
		why    tickets.Unsent // empty when the text stays held
	}{
		{name: "dropped", change: drop, why: tickets.UnsentDropped},
		{name: "assigned to nobody", change: func(store *tickets.Store) (tickets.Ticket, error) { return store.Person().AssignNobody(1) }, why: tickets.UnsentReassigned},
		{name: "assigned to the person", change: toMe, why: tickets.UnsentReassigned},
		{name: "assigned to another agent", change: func(store *tickets.Store) (tickets.Ticket, error) { return store.Person().Assign(1, other) }, why: tickets.UnsentReassigned},
		{name: "given up by its agent", change: func(store *tickets.Store) (tickets.Ticket, error) { return store.Agent(&picked).GiveUp(1) }, why: tickets.UnsentReassigned},
		{name: "assigned away and back", change: func(store *tickets.Store) (tickets.Ticket, error) {
			if ticket, err := toMe(store); err != nil {
				return ticket, err
			}
			return again(store)
		}, why: tickets.UnsentReassigned},
		{name: "assigned to the same agent", change: again},
		{name: "commented on", change: func(store *tickets.Store) (tickets.Ticket, error) { return store.Person().Comment(1, "Hello", "") }},
		{name: "another ticket dropped", change: func(store *tickets.Store) (tickets.Ticket, error) { return store.Person().Drop(2) }},
		{name: "an answer, dropped", answer: true, change: drop},
		{name: "an answer, assigned to the person", answer: true, change: toMe},
	} {
		for _, before := range []bool{false, true} {
			synctest.Test(t, func(t *testing.T) {
				store := openTickets(t)
				application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
				application.SetTickets(store, func(context.Context, string, string) (shares.LiveAgent, error) {
					return shares.LiveAgent{Source: picked, Status: "idle"}, nil
				})
				typer := heldTyper{make(chan time.Duration, 2)}
				application.SetTicketTyper(typer)
				var of int
				var err error
				if test.answer {
					title := "Good?"
					_, err = store.Agent(&picked).Ask(tickets.Question{Title: &title, Review: true})
					if err == nil {
						_, err = store.Person().Assign(1, other) // so it is still open once answered
					}
					if err == nil {
						answer := tickets.Answer{Kind: tickets.Approved}
						_, of, err = store.Person().AnswerAndSend(1, 1, answer, "", tickets.Reply{Source: tickets.Handle(picked), Text: tickets.AnswerText(1, answer), Now: tickets.Whole})
					}
				} else {
					_, of, err = store.Person().NewAndSend(tickets.NewTask{Title: "Do it", Terminal: &picked}, "")
				}
				if err != nil || of == 0 {
					t.Fatalf("%s: %d, %v", test.name, of, err)
				}
				if _, err := store.Person().New(tickets.NewTask{Title: "Another", Terminal: &other}); err != nil {
					t.Fatal(err)
				}
				apply := func() {
					if _, err := test.change(store); err != nil {
						t.Fatalf("%s: %v", test.name, err)
					}
				}
				if before {
					apply()
				}
				application.startSend(ticketRequest{}, delivery{number: 1, of: of, to: picked, text: "x", form: tickets.Notice})
				if !before {
					time.Sleep(3 * time.Second)
					apply()
				}
				time.Sleep(2 * ticketSendTime)
				var held []time.Duration
				for len(typer.held) > 0 {
					held = append(held, <-typer.held)
				}
				want, what := []time.Duration{ticketSendTime}, tickets.Unconfirmed
				if test.why != "" {
					want, what = []time.Duration{3 * time.Second}, tickets.NotSent
					if before {
						want = nil
					}
				}
				if !slices.Equal(held, want) {
					t.Errorf("%s, before it started %v: held for %v, want %v", test.name, before, held, want)
				}
				ticket, _ := store.Get(1)
				var results []tickets.Entry
				for _, entry := range ticket.Trail {
					if entry.Of == of {
						results = append(results, entry)
					}
				}
				if len(results) != 1 || results[0].What != what || results[0].Text != string(test.why) || *results[0].Whom.Terminal != picked {
					t.Errorf("%s, before it started %v: the trail says %+v", test.name, before, results)
				}
			})
		}
	}
}

// heldTyper is waitingTyper that says how long each text was held back.
type heldTyper struct{ held chan time.Duration }

func (typer heldTyper) Send(ctx context.Context, _, _ string, _ herdr.Status) (herdr.Status, error) {
	started := time.Now()
	<-ctx.Done()
	typer.held <- time.Since(started)
	return "", &herdr.APIError{Code: herdr.SendCancelled}
}

// The page offers to send, and says that a watcher is woken, only with a Herdr
// Core that Send types with. This is the page's own check; Send has another.
func TestThePageOffersNothingWithAnOldCore(t *testing.T) {
	// Its process must be running, so it is this one.
	herdrs := shares.Herdrs{Core: func(context.Context, string) (shares.Terminal, bool, error) {
		return shares.Terminal{PID: os.Getpid(), PaneID: "t5", TerminalID: "core:t5", Place: "lantern", Agent: "claude-code"}, true, nil
	}}
	asker, err := herdrs.AgentTerminal(t.Context(), "core", "t5")
	if err != nil {
		t.Fatal(err)
	}
	for version, want := range map[string]ticketReply{
		"0.1.19": {Form: tickets.Nothing, Why: tickets.UnsentOldCore},
		"0.1.20": {Form: tickets.Whole},
	} {
		core := liveCore(t, version, "idle")
		store := openTickets(t)
		application := New(nil, herdr.NewProjector(nil), core, nil)
		application.SetTickets(store, nil)
		application.SetTicketTyper(&testTyper{})
		title := "Good?"
		if _, err := store.Agent(&asker.Source).Ask(tickets.Question{Title: &title, Review: true}); err != nil {
			t.Fatal(err)
		}
		if err := store.Person().SetWaking(true); err != nil {
			t.Fatal(err)
		}
		list := application.ticketList()
		ticket, old := list.Tickets[0], want.Why != ""
		if *ticket.Reply != want || list.OldCore != old || len(ticket.Watchers) != 1 || ticket.Watchers[0].Wakes == old {
			t.Errorf("%s: reply %+v, old core %v, watchers %+v", version, *ticket.Reply, list.OldCore, ticket.Watchers)
		}
	}
}

// What an answer types goes by Herdr Core's own word for the agent, while Home
// shows one with an unseen turn as done either way. An open page must hear of
// the change, or its Send is refused for as long as Home stays as it is.
func TestThePageHearsOfAnAgentsOwnStatusThatHomeDoesNotShow(t *testing.T) {
	var status atomic.Value
	status.Store("done")
	socket, _ := changingCore(t, "0.1.23", func() map[string]any {
		return map[string]any{
			"labels": map[string]string{herdr.CoreSeenLabel: "1"}, "turn": 2, // nobody saw the last one
			"status": map[string]any{"app": "claude-code", "state": status.Load()},
		}
	})
	core := followCore(t, socket)
	herdrs := shares.Herdrs{Core: func(context.Context, string) (shares.Terminal, bool, error) {
		return shares.Terminal{PID: os.Getpid(), PaneID: "t5", TerminalID: "core:t5", Place: "lantern", Agent: "claude-code"}, true, nil
	}}
	asker, err := herdrs.AgentTerminal(t.Context(), "core", "t5")
	if err != nil {
		t.Fatal(err)
	}
	store := openTickets(t)
	application := New(nil, herdr.NewProjector(nil), core, nil)
	application.SetTickets(store, nil)
	application.SetTicketTyper(&testTyper{})
	title := "Good?"
	if _, err := store.Agent(&asker.Source).Ask(tickets.Question{Title: &title, Review: true}); err != nil {
		t.Fatal(err)
	}
	server := signInOffServer(t, application)
	page := signInOffDial(t, server.URL, "/api/home?tickets=5")
	defer page.Close()
	read := func() []byte {
		t.Helper()
		_ = page.SetReadDeadline(time.Now().Add(5 * time.Second))
		for {
			_, data, err := page.ReadMessage()
			if err != nil {
				t.Fatalf("after Core said %s: %v", status.Load(), err)
			}
			if !strings.Contains(string(data), `"home.heartbeat"`) {
				return data
			}
		}
	}
	if first := read(); !strings.Contains(string(first), `"core":`) {
		t.Fatalf("first message = %s", first)
	}
	for _, next := range []struct {
		status string
		form   tickets.Form
	}{{"done", tickets.Notice}, {"idle", tickets.Whole}, {"done", tickets.Notice}} {
		status.Store(next.status)
		core.RequestRefresh()
		// Home looks the same, so the list is the very next message.
		data := read()
		var list ticketsMessage
		if err := json.Unmarshal(data, &list); err != nil || list.Type != "tickets" || len(list.Tickets) != 1 || list.Tickets[0].Reply == nil || list.Tickets[0].Reply.Form != next.form {
			t.Fatalf("after Core said %s: %s", next.status, data)
		}
	}
}

// liveCore follows a oneAgentCore.
func liveCore(t *testing.T, version, status string) *herdr.Projector {
	t.Helper()
	return followCore(t, oneAgentCore(t, version, status))
}

// followCore waits until Shepherdr follows the Herdr Core at socket.
func followCore(t *testing.T, socket string) *herdr.Projector {
	t.Helper()
	core := herdr.NewCoreProjector(herdr.NewCoreClient(socket, nil), "/home/user")
	updates, unsubscribe := core.Subscribe()
	defer unsubscribe()
	go core.Run(t.Context())
	for deadline := time.After(5 * time.Second); core.Current().Connection != herdr.ConnectionLive; {
		select {
		case <-updates:
		case <-deadline:
			t.Fatalf("Herdr Core isn't live: %+v", core.Current())
		}
	}
	return core
}

// oneAgentCore is the socket of a Herdr Core of this version, with one agent at this
// status.
func oneAgentCore(t *testing.T, version, status string) string {
	t.Helper()
	path, _ := stoppableCore(t, version, status)
	return path
}

// stoppableCore is oneAgentCore with a stop that closes it and every connection
// to it.
func stoppableCore(t *testing.T, version, status string) (string, func()) {
	t.Helper()
	return changingCore(t, version, func() map[string]any {
		return map[string]any{"status": map[string]any{"app": "claude-code", "state": status}}
	})
}

// changingCore is stoppableCore whose agent says of itself what agent returns at
// each read.
func changingCore(t *testing.T, version string, agent func() map[string]any) (string, func()) {
	t.Helper()
	path := shortSocketPath(t)
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	result := func(method string) any {
		switch method {
		case "hello":
			return map[string]any{"core": map[string]any{"id": "core"}, "generation": 1, "version": version, "features": []string{"events", "framed", "attach"},
				"methods": []string{"hello", "events.subscribe", "terminal.list", "doc.get", "terminal.attach", "terminal.keys", "terminal.kill", "terminal.run", "terminal.send"}}
		case "terminal.list":
			terminal := map[string]any{"address": "t5", "name": "lead", "argv": []string{"agent"}, "cwd": "/"}
			maps.Copy(terminal, agent())
			return map[string]any{"terminals": []any{terminal}}
		case "doc.get":
			return map[string]any{"value": nil}
		case "events.subscribe":
			return map[string]any{"seq": 1}
		}
		return nil
	}
	var mu sync.Mutex
	var conns []net.Conn
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			conns = append(conns, conn)
			mu.Unlock()
			go func() {
				defer conn.Close()
				var request struct {
					ID     int    `json:"id"`
					Method string `json:"method"`
				}
				for decoder := json.NewDecoder(conn); decoder.Decode(&request) == nil; {
					_ = json.NewEncoder(conn).Encode(map[string]any{"jsonrpc": "2.0", "id": request.ID, "result": result(request.Method)})
				}
			}()
		}
	}()
	return path, func() {
		listener.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, conn := range conns {
			conn.Close()
		}
	}
}
