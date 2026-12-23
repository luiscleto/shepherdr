package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/tickets"
)

// The task's creator and its assignee are both there and idle. Only the one that
// asked for the review is ever typed to, and only while it is the same agent.
func TestAReviewsAnswerIsTypedOnlyIntoTheTerminalThatAsked(t *testing.T) {
	store := openTickets(t)
	application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
	source := func(pane string) shares.Source {
		return shares.Source{Herdr: "core", PaneID: pane, TerminalID: "core:" + pane, PID: 1 << 22, Start: 7, Place: "lantern", Tab: pane, Agent: "claude-code"}
	}
	var mu sync.Mutex
	var change func(*shares.LiveAgent) error
	application.SetTickets(store, func(_ context.Context, _, pane string) (shares.LiveAgent, error) {
		mu.Lock()
		defer mu.Unlock()
		live := shares.LiveAgent{Source: source(pane), Status: "idle"}
		if change != nil && pane == "art" {
			if err := change(&live); err != nil {
				return shares.LiveAgent{}, err
			}
		}
		return live, nil
	})
	typer := &testTyper{}
	application.SetTicketTyper(typer)
	server := signInOffServer(t, application)
	post := postTicket(t, server)
	art, engine := source("art"), source("engine")
	must := func(ticket tickets.Ticket, err error) tickets.Ticket {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return ticket
	}
	title, look := "Draw", "The sail"
	asked := func() tickets.Ticket {
		t.Helper()
		number := must(store.Agent(&engine).New(tickets.Question{Title: &title}, tickets.ForNobody)).Number
		must(store.Agent(&art).Take(number))
		must(store.Agent(&art).Start(number))
		return must(store.Agent(&art).AskAgain(number, tickets.Question{Review: true, Body: &look}))
	}
	changes := tickets.Answer{Kind: tickets.Changes, Note: "Bigger"}
	request := func(ticket tickets.Ticket, to shares.Source, text string) string {
		data, _ := json.Marshal(map[string]any{"number": ticket.Number, "revision": ticket.Revision, "answer": "changes", "text": "Bigger",
			"send": map[string]any{"source": tickets.Handle(to), "text": text}})
		return string(data)
	}
	result := func(number int) tickets.Delivery {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
			if delivery := must(store.Get(number)).Delivery(); delivery != nil && delivery.Result != "" {
				return *delivery
			}
		}
		t.Fatalf("#%d is still sending", number)
		return tickets.Delivery{}
	}

	ticket := asked()
	views := application.ticketList().Tickets
	if view := views[len(views)-1]; view.Review == nil || view.Review.By.From.Handle != tickets.Handle(art) || view.Review.Text != look || view.Review.At == 0 || view.Reply == nil {
		t.Fatalf("list = %+v", view)
	}
	whole := tickets.AnswerText(ticket.Number, changes)
	if code, _, _ := post("answer", request(ticket, engine, whole)); code != http.StatusConflict || len(typer.take()) != 0 {
		t.Fatalf("an answer for the creator = %d", code)
	}
	if code, _, _ := post("answer", request(ticket, art, whole)); code != http.StatusOK {
		t.Fatalf("answer = %d", code)
	}
	if got := result(ticket.Number); got.Result != tickets.Sent || *got.To != art {
		t.Fatalf("delivery = %+v", got)
	}
	if typed := typer.take(); len(typed) != 1 || typed[0] != "art if idle: "+whole {
		t.Fatalf("typed %q", typed)
	}
	if after := must(store.Get(ticket.Number)); after.State != tickets.Started {
		t.Fatalf("state = %s", after.State)
	}

	for name, test := range map[string]struct {
		change func(*shares.LiveAgent) error
		why    tickets.Unsent
	}{
		"closed":                           {func(*shares.LiveAgent) error { return shares.ErrNoTerminal }, tickets.UnsentClosed},
		"a shell":                          {func(*shares.LiveAgent) error { return shares.ErrNoAgent }, tickets.UnsentNoAgent},
		"blocked":                          {func(live *shares.LiveAgent) error { live.Status = "blocked"; return nil }, tickets.UnsentBlocked},
		"another agent in another process": {func(live *shares.LiveAgent) error { live.Source.Start++; live.Source.Agent = "codex"; return nil }, tickets.UnsentOtherAgent},
		"another core with the same address": {func(live *shares.LiveAgent) error {
			live.Source.Start++
			live.Source.TerminalID = "other:art"
			return nil
		}, tickets.UnsentClosed},
		"another agent": {func(live *shares.LiveAgent) error { live.Source.Agent = "codex"; return nil }, tickets.UnsentOtherAgent},
	} {
		ticket := asked()
		mu.Lock()
		change = test.change
		mu.Unlock()
		if code, _, _ := post("answer", request(ticket, art, tickets.AnswerText(ticket.Number, changes))); code != http.StatusOK {
			t.Fatalf("%s = %d", name, code)
		}
		if got := result(ticket.Number); got.Result != tickets.NotSent || got.Why != test.why || *got.To != art || len(typer.take()) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
		mu.Lock()
		change = nil
		mu.Unlock()
	}

	// The page is from before the task went to its creator, who asks too.
	ticket = asked()
	must(store.Person().Assign(ticket.Number, engine))
	must(store.Agent(&engine).Start(ticket.Number))
	again := must(store.Agent(&engine).AskAgain(ticket.Number, tickets.Question{Review: true}))
	text := tickets.AnswerText(ticket.Number, changes)
	for name, body := range map[string]string{"from before": request(ticket, art, text), "art with the new page": request(again, art, text)} {
		if code, _, _ := post("answer", body); code != http.StatusConflict || len(typer.take()) != 0 {
			t.Errorf("%s = %d", name, code)
		}
	}
	post("answer", request(again, engine, text))
	if got := result(ticket.Number); *got.To != engine || strings.Join(typer.take(), "") != "engine if idle: "+text {
		t.Fatalf("delivery = %+v", got)
	}
}

func TestThePersonEditsOnlyTheirOwnTask(t *testing.T) {
	store := openTickets(t)
	application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
	application.SetTickets(store, nil)
	post := postTicket(t, signInOffServer(t, application))
	if _, err := store.Person().New(tickets.NewTask{Title: "Yours", Body: "One"}); err != nil {
		t.Fatal(err)
	}
	title := "Theirs"
	if _, err := store.Agent(nil).New(tickets.Question{Title: &title}, tickets.ForNobody); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		body string
		code int
		want string // title and details of ticket 1 after it
	}{
		{`{"number":1,"title":"New"}`, 200, "New|One"},
		{`{"number":1,"text":""}`, 200, "New|"},
		{`{"number":1,"title":"Both","text":"Two"}`, 200, "Both|Two"},
		{`{"number":1,"title":""}`, 409, "Both|Two"},
		{`{"number":1}`, 400, "Both|Two"},
		{`{"title":"X"}`, 400, "Both|Two"},
		{`{"number":1,"title":"X","state":"finished"}`, 400, "Both|Two"},
		{`{"number":2,"title":"Mine"}`, 409, "Both|Two"},
		{`{"number":3,"title":"None"}`, 404, "Both|Two"},
	} {
		code, _, _ := post("edit", test.body)
		ticket, _ := store.Get(1)
		if got := ticket.Title + "|" + ticket.Body; code != test.code || got != test.want {
			t.Errorf("%s = %d %q", test.body, code, got)
		}
	}
	if theirs, _ := store.Get(2); theirs.Title != "Theirs" {
		t.Fatalf("theirs = %+v", theirs)
	}
}
