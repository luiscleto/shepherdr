package server

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/tickets"
)

func changeRoutes() []string {
	return append(slices.AppendSeq(slices.Collect(maps.Keys(ticketRoutes)), maps.Keys(projectRoutes)), "waking", "assigning", "edit", "move-tickets")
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
	application.SetTickets(store, func(_ context.Context, herdrName, pane string) (shares.LiveAgent, error) {
		if herdrName != "core" || pane == "t9" {
			return shares.LiveAgent{}, shares.ErrNoAgent
		}
		return shares.LiveAgent{Source: *terminal(pane)}, nil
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
	connection := signInOffDial(t, server.URL, "/api/home?tickets=5")
	defer connection.Close()
	older := signInOffDial(t, server.URL, "/api/home")
	defer older.Close()
	// A page from before tickets moved, or before linked files had rounds, gets
	// none, rather than ones it can't read.
	beforeMoving := signInOffDial(t, server.URL, "/api/home?tickets=3")
	defer beforeMoving.Close()
	beforeRounds := signInOffDial(t, server.URL, "/api/home?tickets=4")
	defer beforeRounds.Close()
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
	for _, page := range []*websocket.Conn{older, beforeMoving, beforeRounds} {
		for range 2 {
			_ = page.SetReadDeadline(time.Now().Add(5 * time.Second))
			_, data, err := page.ReadMessage()
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(data), `"tickets"`) {
				t.Fatalf("an older page got %s", data)
			}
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

func TestThePersonCreatesATask(t *testing.T) {
	store := openTickets(t)
	application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
	lantern, engine := shares.Space{Herdr: "core", ID: "sp1", Name: "lantern"}, shares.Space{Herdr: "core", ID: "sp2", Name: "engine"}
	store.SeeSpaces("core", 1, []shares.Space{lantern, engine})
	keys := map[string]string{}
	for _, space := range store.Groups().Spaces {
		keys[space.Name] = space.Key
	}
	game, err := store.Person().SaveProject("", 0, "Game", []string{keys["lantern"]})
	if err != nil {
		t.Fatal(err)
	}
	application.SetTickets(store, func(_ context.Context, herdrName, pane string) (shares.LiveAgent, error) {
		source := shares.Source{Herdr: herdrName, PaneID: pane, TerminalID: "core:" + pane, PID: 1 << 22, Place: "lantern", Agent: "claude-code"}
		switch pane {
		case "t1":
			return shares.LiveAgent{Source: source, Space: &lantern}, nil
		case "t2": // under Other terminals
			return shares.LiveAgent{Source: source}, nil
		}
		return shares.LiveAgent{}, shares.ErrNoAgent
	})
	server := signInOffServer(t, application)
	create := func(body string) (int, ticketResponse) {
		t.Helper()
		request, _ := http.NewRequest(http.MethodPost, server.URL+ticketsPath+"new", strings.NewReader(body))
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
	picked := func(pane string) string {
		return `"to":"terminal","terminal":{"herdr":"core","pane_id":"` + pane + `","terminal_id":"core:` + pane + `"}`
	}
	for _, test := range []struct{ name, body, space, project, assignee string }{
		{"the agent's space comes first", picked("t1") + `,"space":"` + keys["engine"] + `"`, "lantern", "Game", "terminal"},
		{"an agent without a space", picked("t2") + `,"space":"` + keys["engine"] + `"`, "engine", "", "terminal"},
		{"a space's menu", `"to":"nobody","space":"` + keys["lantern"] + `"`, "lantern", "Game", ""},
		{"for the person, put in a project", `"to":"person","project":"` + game.ID + `"`, "", "Game", "person"},
		{"nothing chosen", `"to":"nobody"`, "", "", ""},
	} {
		status, answer := create(`{"title":"Fix it","text":"one\ntwo",` + test.body + `}`)
		if status != http.StatusOK || answer.Ticket == nil {
			t.Fatalf("%s: %d %+v", test.name, status, answer)
		}
		ticket, _ := store.Get(answer.Ticket.Number)
		groups := store.Groups()
		space, projects, assignee := groups.SpaceName(ticket), "", ""
		for _, project := range groups.Of(ticket) {
			projects += project.Name
		}
		if ticket.Assignee != nil {
			assignee = string(ticket.Assignee.Who.Kind)
		}
		if space != test.space || projects != test.project || assignee != test.assignee || ticket.Kind != tickets.Task || ticket.State != tickets.Open ||
			ticket.Body != "one\ntwo" || ticket.AskedBy.Kind != tickets.ThePerson || answer.Ticket.AskedAt == 0 {
			t.Errorf("%s: space %q, projects %q, assignee %q, %+v", test.name, space, projects, assignee, ticket)
		}
	}
	for body, want := range map[string]int{
		`{"title":"x","to":"nobody","number":1}`:                   http.StatusBadRequest,
		`{"title":"x"}`:                                            http.StatusBadRequest,
		`{"title":"x","to":"terminal"}`:                            http.StatusBadRequest,
		`{"title":"x","to":"nobody","key":"short"}`:                http.StatusBadRequest,
		`{"title":" ","to":"nobody"}`:                              http.StatusConflict,
		`{"title":"a\u202eb","to":"nobody"}`:                       http.StatusConflict,
		`{"title":"x","to":"nobody","project":"0000000000000000"}`: http.StatusConflict,
		`{"title":"x","to":"nobody","space":"0000000000000000"}`:   http.StatusConflict,
		`{"title":"x",` + picked("t9") + `}`:                       http.StatusConflict,
	} {
		if status, answer := create(body); status != want || answer.Ticket != nil {
			t.Errorf("%s = %d %+v, want %d", body, status, answer, want)
		}
	}
	if got := len(store.List()); got != 5 {
		t.Fatalf("%d tickets, want 5", got)
	}
}

// postTicket makes one change and returns the ticket it came back with.
func postTicket(t *testing.T, server *httptest.Server) func(path, body string) (status, number, changes int) {
	return func(path, body string) (status, number, changes int) {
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
}

func TestANewTicketSentAgainIsThereWhenItsAgentHasClosed(t *testing.T) {
	store := openTickets(t)
	application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
	closed := false
	application.SetTickets(store, func(_ context.Context, herdrName, pane string) (shares.LiveAgent, error) {
		if closed {
			return shares.LiveAgent{}, shares.ErrNoAgent
		}
		return shares.LiveAgent{Source: shares.Source{Herdr: herdrName, PaneID: pane, TerminalID: "core:" + pane, PID: 1 << 22, Place: "lantern", Agent: "claude-code"}}, nil
	})
	post := postTicket(t, signInOffServer(t, application))
	body := func(digit string) string {
		return `{"title":"Once","to":"terminal","terminal":{"herdr":"core","pane_id":"t1","terminal_id":"core:t1"},"key":"` + strings.Repeat(digit, 32) + `"}`
	}
	if status, number, _ := post("new", body("a")); status != http.StatusOK || number != 1 {
		t.Fatalf("new = %d, #%d", status, number)
	}
	closed = true
	if status, number, _ := post("new", body("a")); status != http.StatusOK || number != 1 {
		t.Errorf("sent again = %d, #%d", status, number)
	}
	// Another ticket still needs its agent.
	if status, number, _ := post("new", body("b")); status != http.StatusConflict || number != 0 {
		t.Errorf("another = %d, #%d", status, number)
	}
	if got := len(store.List()); got != 1 {
		t.Errorf("%d tickets, want 1", got)
	}
}

func TestANewTicketSentAgainIsThereWhenItsProjectWasDeleted(t *testing.T) {
	store := openTickets(t)
	application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
	application.SetTickets(store, nil)
	post := postTicket(t, signInOffServer(t, application))
	game, err := store.Person().SaveProject("", 0, "Game", nil)
	if err != nil {
		t.Fatal(err)
	}
	// The page may have heard that the project was deleted, or not yet.
	for _, project := range []string{game.ID, game.ID, ""} {
		body := `{"title":"Once","to":"nobody","project":"` + project + `","key":"` + strings.Repeat("a", 32) + `"}`
		if status, number, _ := post("new", body); status != http.StatusOK || number != 1 {
			t.Errorf("new in %q = %d, #%d", project, status, number)
		}
		if len(store.Groups().Projects) > 0 {
			if err := store.Person().DeleteProject(game.ID, game.Revision); err != nil {
				t.Fatal(err)
			}
		}
	}
	if got := len(store.List()); got != 1 {
		t.Errorf("%d tickets, want 1", got)
	}
}

func TestAChangeSentAgainAfterARestartIsMadeOnce(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tickets")
	title := "Which?"
	for start := range 3 {
		store, err := tickets.OpenStore(dir, slog.New(slog.NewTextHandler(io.Discard, nil)))
		if err != nil {
			t.Fatal(err)
		}
		if start == 0 {
			if _, err := store.Agent(nil).Ask(tickets.Question{Title: &title, Options: []string{"A", "B"}}); err != nil {
				t.Fatal(err)
			}
		}
		application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
		application.SetTickets(store, nil)
		post := postTicket(t, signInOffServer(t, application))
		for _, test := range []struct {
			path, body      string
			number, changes int
		}{
			{"new", `{"title":"Once","to":"nobody","key":"` + strings.Repeat("a", 32) + `"}`, 2, 1},
			{"comment", `{"number":2,"text":"ok","key":"` + strings.Repeat("b", 32) + `"}`, 2, 2},
			{"answer", `{"number":1,"revision":1,"answer":"choice","option":"A","key":"` + strings.Repeat("c", 32) + `"}`, 1, 2},
		} {
			want := test.changes
			if test.path == "new" && start > 0 {
				want = 2 // with the comment
			}
			if status, number, changes := post(test.path, test.body); status != http.StatusOK || number != test.number || changes != want {
				t.Errorf("start %d: %s = %d, #%d with %d changes", start, test.path, status, number, changes)
			}
		}
		if got := len(store.List()); got != 2 {
			t.Errorf("start %d: %d tickets, want 2", start, got)
		}
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAChangeSentAgainWithItsKeyIsMadeOnce(t *testing.T) {
	store := openTickets(t)
	application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
	application.SetTickets(store, nil)
	post := postTicket(t, signInOffServer(t, application))
	key := func(digit string) string { return `"key":"` + strings.Repeat(digit, 32) + `"` }
	// Also when both arrive at once.
	var both sync.WaitGroup
	for range 8 {
		both.Go(func() {
			if status, number, _ := post("new", `{"title":"Once","to":"nobody",`+key("a")+`}`); status != http.StatusOK || number != 1 {
				t.Errorf("new = %d, #%d", status, number)
			}
		})
	}
	both.Wait()
	// A refused one can be sent again and made.
	if status, _, _ := post("new", `{"title":"","to":"nobody",`+key("b")+`}`); status != http.StatusConflict {
		t.Errorf("no title = %d", status)
	}
	if _, number, _ := post("new", `{"title":"Twice","to":"nobody",`+key("b")+`}`); number != 2 {
		t.Errorf("second = #%d", number)
	}
	for _, test := range []struct {
		digit   string
		changes int
	}{{"c", 2}, {"c", 2}, {"d", 3}} {
		if status, _, changes := post("comment", `{"number":1,"text":"ok",`+key(test.digit)+`}`); status != http.StatusOK || changes != test.changes {
			t.Errorf("comment %s = %d with %d changes, want %d", test.digit, status, changes, test.changes)
		}
	}
	title := "Which?"
	if _, err := store.Agent(nil).Ask(tickets.Question{Title: &title, Options: []string{"A", "B"}}); err != nil {
		t.Fatal(err)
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
