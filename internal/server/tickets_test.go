package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/tickets"
)

func changeRoutes() []string {
	return slices.AppendSeq(slices.Collect(maps.Keys(ticketRoutes)), maps.Keys(projectRoutes))
}

func TestTicketRoutesAreInTheProtectedInventory(t *testing.T) {
	for _, name := range changeRoutes() {
		if got := classifyProtectedRoute(ticketsPath+name, http.MethodPost); got != routeProtected {
			t.Errorf("POST %s = %d, want protected", name, got)
		}
		if got := classifyProtectedRoute(ticketsPath+name, http.MethodGet); got != routeUnknown {
			t.Errorf("GET %s = %d, want unknown", name, got)
		}
	}
	for path, want := range map[string]protectedRoute{
		"14": routeProtected, "0": routeUnknown, "-1": routeUnknown, "+1": routeUnknown, "014": routeUnknown, "14/": routeUnknown,
		"14/trail": routeUnknown, "": routeUnknown, "99999999999999999999": routeUnknown,
	} {
		if got := classifyProtectedRoute(ticketsPath+path, http.MethodGet); got != want {
			t.Errorf("GET %q = %d, want %d", path, got, want)
		}
	}
	for _, path := range []string{"14", "watchers", "other"} {
		if got := classifyProtectedRoute(ticketsPath+path, http.MethodPost); got != routeUnknown {
			t.Errorf("POST %q = %d, want unknown", path, got)
		}
	}
}

func TestTicketRoutesNeedTheSessionOriginAndJSON(t *testing.T) {
	application, manager, store, token := newProtectedTestServer(t, nil)
	defer manager.Close()
	defer store.Close()
	ticketStore := openTickets(t)
	application.SetTickets(ticketStore, nil)
	title := "One?"
	if _, err := ticketStore.Agent(nil).Ask(tickets.Question{Title: &title, Review: true}); err != nil {
		t.Fatal(err)
	}
	handler := application.Handler()
	const origin = "https://shepherdr.private"
	for _, name := range changeRoutes() {
		path := ticketsPath + name
		for why, got := range map[string]int{
			"no session":   serveProtected(handler, http.MethodPost, path, origin, "", true).Code,
			"other origin": serveProtected(handler, http.MethodPost, path, "https://evil.example", token, true).Code,
			"no origin":    serveProtected(handler, http.MethodPost, path, "", token, true).Code,
			"not JSON":     serveProtected(handler, http.MethodPost, path, origin, token, false).Code,
		} {
			want := http.StatusForbidden
			if why == "no session" {
				want = http.StatusUnauthorized
			}
			if got != want {
				t.Errorf("%s with %s = %d, want %d", name, why, got, want)
			}
		}
		// The session gets as far as the empty request being refused.
		if got := serveProtected(handler, http.MethodPost, path, origin, token, true).Code; got != http.StatusBadRequest {
			t.Errorf("%s with an empty request = %d", name, got)
		}
	}
	if got := serveProtected(handler, http.MethodGet, ticketsPath+"1", "", "", false).Code; got != http.StatusUnauthorized {
		t.Errorf("reading without a session = %d", got)
	}
	if got := serveProtected(handler, http.MethodGet, ticketsPath+"1", "", token, false).Code; got != http.StatusOK {
		t.Errorf("reading = %d", got)
	}
}

func openTickets(t *testing.T) *tickets.Store {
	t.Helper()
	store, err := tickets.OpenStore(filepath.Join(t.TempDir(), "tickets"), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func TestThePersonsChangesToATicket(t *testing.T) {
	store := openTickets(t)
	application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
	terminal := func(pane string) *shares.Source {
		return &shares.Source{Herdr: "core", PaneID: pane, TerminalID: "core:" + pane, PID: 1 << 22, Place: "lantern", Tab: "art", Agent: "claude-code"}
	}
	application.SetTickets(store, func(_ context.Context, herdrName, pane string) (*shares.Source, error) {
		if herdrName != "core" || pane == "t9" {
			return nil, errors.New("no agent")
		}
		return terminal(pane), nil
	})
	server := signInOffServer(t, application)
	do := func(method, path, body string) (int, ticketResponse) {
		t.Helper()
		request, _ := http.NewRequest(method, server.URL+ticketsPath+path, strings.NewReader(body))
		request.Header.Set("Origin", server.URL)
		request.Header.Set("Content-Type", "application/json")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		var answer ticketResponse
		_ = json.NewDecoder(response.Body).Decode(&answer)
		return response.StatusCode, answer
	}
	want := func(path, body string, status int, reason tickets.Reason) ticketResponse {
		t.Helper()
		got, answer := do(http.MethodPost, path, body)
		if got != status || answer.Reason != reason {
			t.Fatalf("%s %s = %d %+v, want %d %s", path, body, got, answer, status, reason)
		}
		return answer
	}

	asker := store.Agent(terminal("t5"))
	title, body := "<b>Which?</b>", "line one\n<script>alert(1)</script>"
	if _, err := asker.Ask(tickets.Question{Title: &title, Body: &body, Options: []string{"A", "B"}}); err != nil {
		t.Fatal(err)
	}

	// The list has no body or trail, and only for a page that asks for it.
	connection := signInOffDial(t, server.URL, "/api/home?tickets=1")
	defer connection.Close()
	older := signInOffDial(t, server.URL, "/api/home")
	defer older.Close()
	for {
		_ = connection.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, data, err := connection.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		var message ticketsMessage
		if json.Unmarshal(data, &message) != nil || message.Type != "tickets" {
			continue
		}
		if len(message.Tickets) != 1 || message.Tickets[0].Title != title || message.Tickets[0].Changes != 2 ||
			message.Tickets[0].AskedAt == 0 || message.Tickets[0].ChangedAt < message.Tickets[0].AskedAt || strings.Contains(string(data), "script") || strings.Contains(string(data), `"trail"`) {
			t.Fatalf("list = %s", data)
		}
		break
	}
	for range 2 {
		_ = older.SetReadDeadline(time.Now().Add(5 * time.Second))
		_, data, err := older.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), `"tickets"`) {
			t.Fatalf("an older page got %s", data)
		}
	}

	if status, answer := do(http.MethodGet, "1", ""); status != http.StatusOK || answer.Ticket.Body != body || len(answer.Ticket.Trail) != 2 {
		t.Fatalf("show = %d %+v", status, answer)
	}
	if status, answer := do(http.MethodGet, "2", ""); status != http.StatusNotFound || answer.Reason != tickets.NotFound {
		t.Fatalf("show of no ticket = %d %+v", status, answer)
	}

	// A picked terminal must be the one shown, with an agent in it.
	want("watchers/add", `{"number":1,"terminal":{"herdr":"core","pane_id":"t6","terminal_id":"core:old"}}`, http.StatusConflict, tickets.NotFound)
	want("watchers/add", `{"number":1,"terminal":{"herdr":"core","pane_id":"t9","terminal_id":"core:t9"}}`, http.StatusConflict, tickets.NotFound)
	want("watchers/add", `{"number":1}`, http.StatusBadRequest, "invalid_request")
	added := want("watchers/add", `{"number":1,"terminal":{"herdr":"core","pane_id":"t6","terminal_id":"core:t6"}}`, http.StatusOK, "")
	if len(added.Ticket.Watchers) != 2 || added.Ticket.Watchers[1].Why != tickets.WhyPerson {
		t.Fatalf("watchers = %+v", added.Ticket.Watchers)
	}
	removed := want("watchers/remove", `{"number":1,"watcher":"`+added.Ticket.Watchers[1].From.Handle+`"}`, http.StatusOK, "")
	if len(removed.Ticket.Watchers) != 1 {
		t.Fatalf("watchers = %+v", removed.Ticket.Watchers)
	}
	want("assign", `{"number":1,"to":"terminal","terminal":{"herdr":"core","pane_id":"t6","terminal_id":"core:t6"}}`, http.StatusOK, "")
	want("assign", `{"number":1,"to":"person"}`, http.StatusOK, "")
	want("assign", `{"number":1,"to":"nobody"}`, http.StatusOK, "")
	want("assign", `{"number":1,"to":"terminal"}`, http.StatusBadRequest, "invalid_request")
	want("assign", `{"number":1}`, http.StatusConflict, tickets.Invalid)
	want("comment", `{"number":1,"text":"`+strings.Repeat("x", 8<<10+1)+`"}`, http.StatusConflict, tickets.Invalid)
	want("comment", `{"number":1,"text":"looking"}`, http.StatusOK, "")
	want("finish", `{"number":1}`, http.StatusConflict, tickets.WrongState)

	// The question changed since this device showed it.
	if _, err := asker.AskAgain(1, tickets.Question{Options: []string{"A", "C"}}); err != nil {
		t.Fatal(err)
	}
	stale := want("answer", `{"number":1,"revision":1,"answer":"choice","option":"A"}`, http.StatusConflict, tickets.Stale)
	if stale.Ticket == nil || stale.Ticket.Revision != 2 || stale.Ticket.Options[1] != "C" {
		t.Fatalf("stale = %+v", stale)
	}
	// Two devices answer: the first one stands, and the second sees it.
	want("answer", `{"number":1,"revision":2,"answer":"choice","option":"C","text":"first"}`, http.StatusOK, "")
	second := want("answer", `{"number":1,"revision":2,"answer":"choice","option":"A","text":"second"}`, http.StatusConflict, tickets.AlreadyAnswered)
	if second.Ticket == nil || second.Ticket.Answer == nil || second.Ticket.Answer.Option != "C" || second.Ticket.Answer.Note != "first" || second.Ticket.State != tickets.Finished {
		t.Fatalf("second device saw %+v", second.Ticket)
	}
	want("drop", `{"number":1}`, http.StatusConflict, tickets.WrongState)
	want("delete", `{"number":1,"extra":true}`, http.StatusBadRequest, "invalid_request")
	want("delete", `{"number":1}`, http.StatusOK, "")
	want("delete", `{"number":1}`, http.StatusNotFound, tickets.NotFound)
}

func TestAChangeSentAgainWithItsKeyIsMadeOnce(t *testing.T) {
	store := openTickets(t)
	application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
	application.SetTickets(store, nil)
	server := signInOffServer(t, application)
	post := func(path, body string) (status, number, changes int) {
		t.Helper()
		request, _ := http.NewRequest(http.MethodPost, server.URL+ticketsPath+path, strings.NewReader(body))
		request.Header.Set("Origin", server.URL)
		request.Header.Set("Content-Type", "application/json")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Error(err)
			return
		}
		defer response.Body.Close()
		var answer ticketResponse
		if json.NewDecoder(response.Body).Decode(&answer); answer.Ticket != nil {
			number, changes = answer.Ticket.Number, answer.Ticket.Changes
		}
		return response.StatusCode, number, changes
	}
	key := func(digit string) string { return `"key":"` + strings.Repeat(digit, 32) + `"` }
	title := "Which?"
	for range 3 {
		if _, err := store.Agent(nil).Ask(tickets.Question{Title: &title, Options: []string{"A", "B"}}); err != nil {
			t.Fatal(err)
		}
	}
	// Also when both arrive at once.
	var both sync.WaitGroup
	for range 8 {
		both.Go(func() {
			if status, _, _ := post("comment", `{"number":2,"text":"once",`+key("a")+`}`); status != http.StatusOK {
				t.Errorf("comment = %d", status)
			}
		})
	}
	both.Wait()
	if ticket, _ := store.Get(2); len(ticket.Trail) != 2 {
		t.Errorf("%d changes, want 2", len(ticket.Trail))
	}
	// A refused one can be sent again and made.
	if status, _, _ := post("comment", `{"number":1,"text":"",`+key("b")+`}`); status != http.StatusConflict {
		t.Errorf("empty comment = %d", status)
	}
	if status, _, _ := post("comment", `{"number":2,"text":"again",`+key("b")+`}`); status != http.StatusOK {
		t.Errorf("sent again = %d", status)
	}
	for _, test := range []struct {
		digit   string
		changes int
	}{{"c", 2}, {"c", 2}, {"d", 3}} {
		if status, _, changes := post("comment", `{"number":1,"text":"ok",`+key(test.digit)+`}`); status != http.StatusOK || changes != test.changes {
			t.Errorf("comment %s = %d with %d changes, want %d", test.digit, status, changes, test.changes)
		}
	}
	for _, test := range []struct {
		digit, option string
		status        int
	}{{"e", "A", http.StatusOK}, {"e", "A", http.StatusOK}, {"f", "B", http.StatusConflict}} {
		if status, _, changes := post("answer", `{"number":3,"revision":1,"answer":"choice","option":"`+test.option+`",`+key(test.digit)+`}`); status != test.status || changes != 2 {
			t.Errorf("answer %s = %d with %d changes", test.digit, status, changes)
		}
	}
	if ticket, _ := store.Get(3); ticket.Answer.Option != "A" {
		t.Errorf("answer = %+v", ticket.Answer)
	}
}
