package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/tickets"
)

// An answer saved without Send wakes the watchers only when Shepherdr's own fresh
// read says Send isn't available, and only from a page that showed that.
func TestSavingAnAnswerThatCantBeSent(t *testing.T) {
	store := openTickets(t)
	application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
	at := func(pane, tab string) shares.Source {
		return shares.Source{Herdr: "core", PaneID: pane, TerminalID: "core:" + pane, PID: 1 << 22, Start: 7, Place: "lantern", Tab: tab, Agent: "claude-code"}
	}
	asker, music, engine := at("t5", "art"), at("t6", "music"), at("t7", "engine")
	var mu sync.Mutex
	now, gone := shares.LiveAgent{Source: asker, Status: "idle"}, error(nil)
	// reads counts the fresh reads of the asker's terminal.
	reads := 0
	set := func(status string, err error) {
		mu.Lock()
		defer mu.Unlock()
		now, gone = shares.LiveAgent{Source: asker, Status: status}, err
	}
	other := func() {
		mu.Lock()
		defer mu.Unlock()
		now.Source.Agent = "codex"
	}
	application.SetTickets(store, func(_ context.Context, _, pane string) (shares.LiveAgent, error) {
		mu.Lock()
		defer mu.Unlock()
		if pane != asker.PaneID {
			return shares.LiveAgent{Source: map[string]shares.Source{"t6": music, "t7": engine}[pane], Status: "idle"}, nil
		}
		reads++
		return now, gone
	})
	typer := &testTyper{}
	application.SetTicketTyper(typer)
	server := signInOffServer(t, application)
	post := postTicket(t, server)
	body := func(value map[string]any) string {
		data, _ := json.Marshal(value)
		return string(data)
	}
	title := "Which?"
	ask := func(from *shares.Source, review bool) int {
		t.Helper()
		question := tickets.Question{Title: &title, Options: []string{"A. Day", "B. Night"}}
		if review {
			question = tickets.Question{Title: &title, Review: true}
		}
		ticket, err := store.Agent(from).Ask(question)
		if err != nil {
			t.Fatal(err)
		}
		if from != nil {
			if _, err := store.Agent(&music).Watch(ticket.Number); err != nil {
				t.Fatal(err)
			}
		}
		return ticket.Number
	}
	save := func(number int, more map[string]any) map[string]any {
		request := map[string]any{"number": number, "revision": 1, "answer": "choice", "option": "A. Day"}
		for key, value := range more {
			request[key] = value
		}
		return request
	}
	// woken names the watchers that a wake waits for.
	woken := func(number int) string {
		t.Helper()
		ticket, err := store.Get(number)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, source := range []shares.Source{asker, music, engine} {
			if ticket.Waking(source) {
				names = append(names, source.Tab)
			}
		}
		return strings.Join(names, " ")
	}
	state := func(number int) tickets.State {
		ticket, _ := store.Get(number)
		return ticket.State
	}

	for _, test := range []struct {
		name    string
		status  string
		gone    error
		other   bool // another kind of agent is there
		review  bool
		offered any // what the page says it showed, or nil for a page from before
		code    int
		woken   string
	}{
		{name: "away for now", gone: shares.ErrNoAgent, offered: false, code: 200, woken: "art music"},
		{name: "another kind of agent there", status: "idle", other: true, offered: false, code: 200, woken: "art music"},
		{name: "blocked", status: "blocked", offered: false, code: 200, woken: "art music"},
		{name: "in error", status: "error", offered: false, code: 200, woken: "art music"},
		{name: "unreadable", gone: context.DeadlineExceeded, offered: false, code: 200, woken: "art music"},
		{name: "a review, blocked", status: "blocked", review: true, offered: false, code: 200, woken: "art music"},
		{name: "Save only", status: "idle", offered: true, code: 200},
		{name: "Save only to an agent that is done", status: "done", offered: true, code: 200},
		{name: "a review, Save only", status: "working", review: true, offered: true, code: 200},
		// Send came back since the page showed Save: the person may want it.
		{name: "Send came back", status: "idle", offered: false, code: 409},
		// Save only does as the page said, also when Send went away, or Herdr
		// hangs.
		{name: "Send went away", status: "blocked", offered: true, code: 200},
		{name: "Send went away, the agent too", gone: shares.ErrNoAgent, offered: true, code: 200},
		{name: "Herdr hangs", gone: context.DeadlineExceeded, offered: true, code: 200},
		// A page from before wakes nobody, as it said.
		{name: "a page from before, blocked", status: "blocked", code: 200},
		{name: "a page from before, Send there", status: "idle", code: 200},
	} {
		set("idle", nil)
		number := ask(&asker, test.review)
		set(test.status, test.gone)
		if test.other {
			other()
		}
		more := map[string]any{}
		if test.offered != nil {
			more["send_offered"] = test.offered
		}
		request := save(number, more)
		if test.review {
			request["answer"], request["option"] = "approved", ""
		}
		mu.Lock()
		before := reads
		mu.Unlock()
		code, _, _ := post("answer", body(request))
		if code != test.code || woken(number) != test.woken || len(typer.take()) != 0 {
			t.Errorf("%s: %d, woken %q", test.name, code, woken(number))
		}
		mu.Lock()
		if read := reads > before; read != (test.offered == false) {
			t.Errorf("%s: Herdr read: %v", test.name, read)
		}
		mu.Unlock()
		if code == 409 && state(number) != tickets.ForYou {
			t.Errorf("%s: a refused save was kept", test.name)
		}
	}

	// A refusal says why.
	set("idle", nil)
	number := ask(&asker, false)
	request, _ := json.Marshal(save(number, map[string]any{"send_offered": false}))
	if refusal := postRefusal(t, server, string(request)); refusal != "Send is available now. Choose Send or Save only." {
		t.Errorf("refusal = %q", refusal)
	}

	// A forged request is refused before anything happens.
	for name, request := range map[string]map[string]any{
		"with Send": save(number, map[string]any{"send_offered": false, "send": map[string]any{"source": tickets.Handle(asker), "text": "x"}}),
		"a word":    save(number, map[string]any{"send_offered": "no"}),
	} {
		if code, _, _ := post("answer", body(request)); code != 400 {
			t.Errorf("%s = %d", name, code)
		}
	}
	if code, _, _ := post("comment", body(map[string]any{"number": number, "text": "Hm", "send_offered": false})); code != 400 {
		t.Errorf("a comment with it = %d", code)
	}
	if state(number) != tickets.ForYou || woken(number) != "" {
		t.Fatal("a forged request changed the ticket")
	}

	// Two taps: the second, once Send is back, finds the first saved.
	set("blocked", nil)
	twice := save(number, map[string]any{"send_offered": false, "key": strings.Repeat("a", 32)})
	if code, _, changes := post("answer", body(twice)); code != 200 || woken(number) != "art music" {
		t.Fatalf("first tap = %d", code)
	} else {
		set("idle", nil)
		if code, _, again := post("answer", body(twice)); code != 200 || again != changes {
			t.Fatalf("second tap = %d, %d changes after %d", code, again, changes)
		}
	}

	// A task's review wakes its creator and the agent that asked for the review.
	set("idle", nil)
	task, err := store.Agent(&engine).New(tickets.Question{Title: &title}, tickets.ForNobody)
	if err != nil {
		t.Fatal(err)
	}
	art := store.Agent(&asker)
	for _, step := range []func(int) (tickets.Ticket, error){art.Take, art.Start} {
		if _, err := step(task.Number); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := art.AskAgain(task.Number, tickets.Question{Review: true}); err != nil {
		t.Fatal(err)
	}
	store.DropWake(engine, tickets.UnsentClosed) // asking for the review woke it
	set("blocked", nil)
	review := map[string]any{"number": task.Number, "revision": 2, "answer": "approved", "send_offered": false}
	if code, _, _ := post("answer", body(review)); code != 200 || woken(task.Number) != "art engine" {
		t.Fatalf("the task's review = %d, woken %q", code, woken(task.Number))
	}

	// With waking off, or nobody watching, it wakes nobody.
	if err := store.Person().SetWaking(false); err != nil {
		t.Fatal(err)
	}
	off := ask(&asker, false)
	if code, _, _ := post("answer", body(save(off, map[string]any{"send_offered": false}))); code != 200 || woken(off) != "" || state(off) != tickets.Finished {
		t.Fatalf("with waking off = %d, woken %q", code, woken(off))
	}
	if err := store.Person().SetWaking(true); err != nil {
		t.Fatal(err)
	}
	outside := ask(nil, false)
	if code, _, _ := post("answer", body(save(outside, map[string]any{"send_offered": false}))); code != 200 || state(outside) != tickets.Finished {
		t.Fatalf("from outside Herdr = %d", code)
	}
	if typed := typer.take(); len(typed) != 0 {
		t.Fatalf("typed %q", typed)
	}
}

// postRefusal posts an answer and returns why it was refused.
func postRefusal(t *testing.T, server *httptest.Server, body string) string {
	t.Helper()
	request, _ := http.NewRequest(http.MethodPost, server.URL+ticketsPath+"answer", strings.NewReader(body))
	request.Header.Set("Origin", server.URL)
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var answer ticketResponse
	_ = json.NewDecoder(response.Body).Decode(&answer)
	return answer.Text
}

// The terminal that asked is away when the person saves, and its agent comes back
// later: the notice waits for it.
func TestASavedAnswerWaitsForTheAgentThatAsked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		asker := shares.Source{Herdr: "core", PaneID: "t5", TerminalID: "core:t5", PID: 1 << 22, Start: 7, Place: "lantern", Tab: "art", Agent: "claude-code"}
		store := openTickets(t)
		application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
		var mu sync.Mutex
		back := false
		application.SetTickets(store, func(context.Context, string, string) (shares.LiveAgent, error) {
			mu.Lock()
			defer mu.Unlock()
			if !back {
				return shares.LiveAgent{}, shares.ErrNoAgent
			}
			// A new process after a restart, with the same kind of agent.
			later := asker
			later.PID, later.Start = 9, 8
			return shares.LiveAgent{Source: later, Status: "idle"}, nil
		})
		typer := &testTyper{}
		application.SetTicketTyper(typer)
		title := "Which?"
		if _, err := store.Agent(&asker).Ask(tickets.Question{Title: &title, Options: []string{"A. Day", "B. Night"}}); err != nil {
			t.Fatal(err)
		}
		offered := false
		request := ticketRequest{Number: 1, Revision: 1, Answer: tickets.Choice, Option: "A. Day", SendOffered: &offered}
		request.now = application.nowTyped(t.Context(), 1)
		if _, err := application.answerTicket(request); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Second)
		for range 3 {
			for _, to := range store.DueWakes() {
				application.wake(t.Context(), coreHome("", ""), to)
			}
		}
		if typed := typer.take(); len(typed) != 0 {
			t.Fatalf("typed into a shell: %q", typed)
		}
		time.Sleep(time.Hour)
		mu.Lock()
		back = true
		mu.Unlock()
		for _, to := range store.DueWakes() {
			application.wake(t.Context(), coreHome("claude-code", herdr.StatusIdle), to)
		}
		if typed := typer.take(); len(typed) != 1 || typed[0] != "t5 if idle: "+tickets.WakeLine([]int{1}) {
			t.Fatalf("typed %q", typed)
		}
		ticket, _ := store.Get(1)
		if last := ticket.Trail[len(ticket.Trail)-1]; last.What != tickets.Woke || !last.ByPerson || ticket.Waking(asker) {
			t.Fatalf("trail ends with %+v", last)
		}
	})
}
