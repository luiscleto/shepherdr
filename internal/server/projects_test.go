package server

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/tickets"
)

func TestThePersonsChangesToProjects(t *testing.T) {
	store := openTickets(t)
	application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
	application.SetTickets(store, nil)
	server := signInOffServer(t, application)
	post := func(path, body string, status int, reason tickets.Reason) ticketResponse {
		t.Helper()
		request, _ := http.NewRequest(http.MethodPost, server.URL+ticketsPath+path, strings.NewReader(body))
		request.Header.Set("Origin", server.URL)
		request.Header.Set("Content-Type", "application/json")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		var answer ticketResponse
		_ = json.NewDecoder(response.Body).Decode(&answer)
		if response.StatusCode != status || answer.Reason != reason {
			t.Fatalf("%s %s = %d %+v, want %d %s", path, body, response.StatusCode, answer, status, reason)
		}
		return answer
	}
	lantern := shares.Space{Herdr: "core", ID: "sp1", Name: "lan\x1btern"}
	store.SeeSpaces("core", 0, []shares.Space{lantern, {Herdr: "core", ID: "sp2", Name: "engine"}})
	source := &shares.Source{Herdr: "core", PaneID: "t5", TerminalID: "core:t5", PID: 1 << 22, Place: "lantern", Tab: "art"}
	title := "Which?"
	if _, err := store.Agent(source).In(&lantern).Ask(tickets.Question{Title: &title, Review: true}); err != nil {
		t.Fatal(err)
	}
	list := application.ticketList()
	if len(list.Spaces) != 2 || list.Spaces[0].Name != "lan tern" || list.Spaces[0].ID != "sp1" || list.Tickets[0].Space != list.Spaces[0].Key || len(list.Tickets[0].Projects) != 0 {
		t.Fatalf("list = %+v", list)
	}

	post("projects/save", `{"name":"Game","spaces":["`+list.Spaces[0].Key+`"]}`, http.StatusOK, "")
	post("projects/save", `{"name":"game","spaces":[]}`, http.StatusConflict, tickets.Invalid)
	post("projects/save", `{"name":"Music","spaces":[]}`, http.StatusOK, "")
	list = application.ticketList()
	game, music := list.Projects[0], list.Projects[1]
	if game.Name != "Game" || game.By.Kind != tickets.ThePerson || list.Tickets[0].Projects[0] != game.ID || list.Tickets[0].PutBy != nil {
		t.Fatalf("list = %+v", list)
	}
	moved := post("move", `{"number":1,"project":"`+music.ID+`"}`, http.StatusOK, "")
	if moved.Ticket.Projects[0] != music.ID || moved.Ticket.PutBy == nil || moved.Ticket.PutBy.Kind != tickets.ThePerson {
		t.Fatalf("moved = %+v", moved.Ticket)
	}
	if back := post("move", `{"number":1}`, http.StatusOK, ""); back.Ticket.Projects[0] != game.ID || back.Ticket.PutBy != nil {
		t.Fatalf("back = %+v", back.Ticket)
	}

	// Two devices edit it: the second is told, and nothing is replaced.
	post("projects/save", `{"id":"`+game.ID+`","revision":1,"name":"Lantern game","spaces":[]}`, http.StatusOK, "")
	post("projects/save", `{"id":"`+game.ID+`","revision":1,"name":"Boat game","spaces":[]}`, http.StatusConflict, tickets.Stale)
	post("projects/delete", `{"id":"`+game.ID+`","revision":1}`, http.StatusConflict, tickets.Stale)
	post("projects/delete", `{"id":"`+game.ID+`","revision":2}`, http.StatusOK, "")
	post("projects/delete", `{"id":"`+game.ID+`","revision":2}`, http.StatusConflict, tickets.NotFound)
	post("projects/save", `{"name":"X","extra":1}`, http.StatusBadRequest, "invalid_request")

	// A closed space has no Herdr ID, as it may be another's by now.
	store.SeeSpaces("core", 0, nil)
	if list = application.ticketList(); len(list.Spaces) != 1 || !list.Spaces[0].Closed || list.Spaces[0].ID != "" {
		t.Fatalf("spaces = %+v", list.Spaces)
	}
}

func TestOpenSpacesHaveTheirParentsAndOnlySpaces(t *testing.T) {
	snapshot := herdr.Snapshot{
		Workspaces: []herdr.WorkspaceInfo{{WorkspaceID: "w2", Label: "shop-fix"}, {WorkspaceID: "w1", Label: "shop"}, {WorkspaceID: "w3", Label: "empty"}},
		Panes:      []herdr.PaneInfo{{PaneID: "p1", WorkspaceID: "w2", TerminalID: "term_b"}, {PaneID: "p4", WorkspaceID: "w2", TerminalID: "term_a"}, {PaneID: "p2", WorkspaceID: herdr.OtherTerminalsID}},
	}
	home := herdr.Home{Workspaces: []herdr.Workspace{{ID: "w1", Worktrees: []herdr.Workspace{{ID: "w2"}}}}}
	spaces := openSpaces(herdr.BackendTUI, snapshot, home, nil)
	if len(spaces) != 3 || spaces[0].ID != "w1" || spaces[1].ID != "w2" || spaces[1].Parent == nil || spaces[1].Parent.ID != "w1" || spaces[2].Name != "empty" {
		t.Fatalf("spaces = %+v", spaces)
	}
	if got := strings.Join(spaces[1].Terminals, " "); got != "term_a term_b" || len(spaces[0].Terminals) != 0 {
		t.Fatalf("terminals = %+v", spaces)
	}
	if space := terminalSpace(spaces, snapshot, "p1"); space == nil || space.ID != "w2" || space.Parent == nil {
		t.Fatalf("space = %+v", space)
	}
	for _, pane := range []string{"p2", "p3"} {
		if space := terminalSpace(spaces, snapshot, pane); space != nil {
			t.Fatalf("%s is in %+v", pane, space)
		}
	}
}

// The pages refuse a list with a name over 512 characters, and then close the
// connection.
func TestALongProjectNameInTheFileReachesThePagesShort(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tickets")
	store, err := tickets.OpenStore(dir, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Person().SaveProject("", 0, "Game", nil); err != nil {
		t.Fatal(err)
	}
	store.Close()
	name := filepath.Join(dir, "projects.json")
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, bytes.Replace(data, []byte("Game"), bytes.Repeat([]byte("W"), 10_000), 1), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err = tickets.OpenStore(dir, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
	application.SetTickets(store, nil)
	if projects := application.ticketList().Projects; len(projects) != 1 || len([]rune(projects[0].Name)) != 40 {
		t.Fatalf("projects = %.200v", projects)
	}
}

// While Herdr Core has no layout from the Herdr app, a read leaves out spaces
// that are still open.
func TestSpacesStayOpenWithoutALayout(t *testing.T) {
	store := openTickets(t)
	watch := WatchSpaces(herdr.NewNotFollowedProjector(), herdr.BackendCore, store, nil)
	see := func(noLayout bool, ids ...string) string {
		snapshot := herdr.Snapshot{NoLayout: noLayout}
		for _, id := range ids {
			snapshot.Workspaces = append(snapshot.Workspaces, herdr.WorkspaceInfo{WorkspaceID: id, Label: id})
		}
		watch.ObservePublishedSnapshot(snapshot, false)
		var open []string
		for _, space := range store.Groups().Spaces {
			if !space.Closed() {
				open = append(open, space.Name)
			}
		}
		slices.Sort(open)
		return strings.Join(open, " ")
	}
	for _, step := range []struct {
		noLayout bool
		ids      []string
		want     string
	}{
		{false, []string{"sp1", "sp2"}, "sp1 sp2"},
		{true, nil, "sp1 sp2"},
		{true, []string{"sp3"}, "sp1 sp2 sp3"},
		{false, []string{"sp1", "sp3"}, "sp1 sp3"},
	} {
		if got := see(step.noLayout, step.ids...); got != step.want {
			t.Fatalf("no layout %v with %v: open spaces = %q, want %q", step.noLayout, step.ids, got, step.want)
		}
	}
}
