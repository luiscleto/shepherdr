package server

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/tickets"
	"github.com/luiscleto/shepherdr/internal/uploads"
)

func sharedTestStore(t *testing.T, files map[string]string) (*shares.Store, map[string]string) {
	t.Helper()
	store, err := shares.Open(filepath.Join(t.TempDir(), "shared"), uploads.Limit{Unlimited: true}, uploads.Limit{Unlimited: true},
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	ids := map[string]string{}
	for name, content := range files {
		incoming, err := store.Begin(name, int64(len(content)))
		if err != nil {
			t.Fatal(err)
		}
		if err := incoming.Copy(context.Background(), strings.NewReader(content)); err != nil {
			t.Fatal(err)
		}
		record, err := incoming.Commit(nil)
		if err != nil {
			t.Fatal(err)
		}
		ids[name] = record.ID
	}
	return store, ids
}

func TestSharedRoutesAreInTheProtectedInventory(t *testing.T) {
	id := strings.Repeat("0f", 16)
	for _, test := range []struct {
		method, path string
		want         protectedRoute
	}{
		{http.MethodGet, "/api/shared/" + id, routeProtected},
		{http.MethodHead, "/api/shared/" + id, routeProtected},
		{http.MethodGet, "/api/shared/" + id + "/thumb", routeProtected},
		{http.MethodGet, "/api/shared/" + id + "/thumb/thumb", routeUnknown},
		{http.MethodGet, "/api/shared/" + id + "/other", routeUnknown},
		{http.MethodPost, "/api/shared/" + id + "/thumb", routeUnknown},
		{http.MethodPost, "/api/shared/delete", routeProtected},
		{http.MethodGet, "/api/shared/" + strings.ToUpper(id), routeUnknown},
		{http.MethodGet, "/api/shared/../home", routeUnknown},
		{http.MethodGet, "/api/shared/delete", routeUnknown},
		{http.MethodPost, "/api/shared/" + id, routeUnknown},
		{http.MethodDelete, "/api/shared/delete", routeUnknown},
	} {
		if got := classifyProtectedRoute(test.path, test.method); got != test.want {
			t.Errorf("%s %s = %d, want %d", test.method, test.path, got, test.want)
		}
	}
}

func TestSharedFilesAreServedWithFixedConfiningHeaders(t *testing.T) {
	store, ids := sharedTestStore(t, map[string]string{
		"evil.html":        "<script>fetch('/api/home')</script>",
		"evil.svg":         `<svg xmlns="http://www.w3.org/2000/svg"><script>fetch('/api/home')</script></svg>`,
		"evil.png":         "<html><script>fetch('/api/home')</script></html>",
		"notes.md":         "# notes",
		"clip.mp4":         "0123456789",
		"evil.mp3":         "<html><script>fetch('/api/home')</script></html>",
		"naïve report.pdf": "%PDF-1.4",
	})
	application := New(nil, nil, herdr.NewNotFollowedProjector(), nil)
	application.SetShares(store)
	server := signInOffServer(t, application)
	get := func(method, name, query string, header http.Header) *http.Response {
		t.Helper()
		request, _ := http.NewRequest(method, server.URL+"/api/shared/"+ids[name]+query, nil)
		for key, values := range header {
			request.Header[key] = values
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { response.Body.Close() })
		return response
	}
	for _, test := range []struct {
		name, query, contentType, disposition string
	}{
		{"evil.html", "", "application/octet-stream", `attachment; filename=evil.html`},
		{"evil.svg", "", "image/svg+xml", `inline; filename=evil.svg`},
		{"evil.png", "", "image/png", `inline; filename=evil.png`},
		{"evil.mp3", "", "audio/mpeg", `inline; filename=evil.mp3`},
		{"evil.mp3", "?download=1", "audio/mpeg", `attachment; filename=evil.mp3`},
		{"notes.md", "", "text/plain; charset=utf-8", `inline; filename=notes.md`},
		{"notes.md", "?download=1", "text/plain; charset=utf-8", `attachment; filename=notes.md`},
		{"naïve report.pdf", "", "application/pdf", `inline; filename*=utf-8''na%C3%AFve%20report.pdf`},
	} {
		response := get(http.MethodGet, test.name, test.query, nil)
		header := response.Header
		got := []string{header.Get("Content-Type"), header.Get("Content-Disposition"), header.Get("Content-Security-Policy"),
			header.Get("X-Content-Type-Options"), header.Get("Cross-Origin-Resource-Policy"), header.Get("Cache-Control"),
			header.Get("X-Frame-Options"), header.Get("Referrer-Policy"), header.Get("ETag")}
		want := []string{test.contentType, test.disposition, sharedFilePolicy, "nosniff", "same-origin", "private, max-age=31536000, immutable", "DENY", "no-referrer", `"` + ids[test.name] + `"`}
		for index := range want {
			if got[index] != want[index] {
				t.Errorf("%s%s header %d = %q, want %q", test.name, test.query, index, got[index], want[index])
			}
		}
		if response.StatusCode != http.StatusOK {
			t.Errorf("%s status %d", test.name, response.StatusCode)
		}
	}
	// Video needs ranges; HEAD sends no body.
	ranged := get(http.MethodGet, "clip.mp4", "", http.Header{"Range": {"bytes=2-4"}})
	body, _ := io.ReadAll(ranged.Body)
	if ranged.StatusCode != http.StatusPartialContent || string(body) != "234" ||
		ranged.Header.Get("Cache-Control") != "private, max-age=31536000, immutable" || ranged.Header.Get("ETag") != `"`+ids["clip.mp4"]+`"` {
		t.Fatalf("range = %d %q %v", ranged.StatusCode, body, ranged.Header)
	}
	// Audio seeks the same way, under the same headers as the whole file.
	audio := get(http.MethodGet, "evil.mp3", "", http.Header{"Range": {"bytes=0-1"}})
	if audio.StatusCode != http.StatusPartialContent || audio.Header.Get("Content-Range") != "bytes 0-1/48" ||
		audio.Header.Get("Content-Type") != "audio/mpeg" || audio.Header.Get("X-Content-Type-Options") != "nosniff" ||
		audio.Header.Get("Content-Security-Policy") != sharedFilePolicy || audio.Header.Get("Cache-Control") != sharedFileCache {
		t.Fatalf("audio range = %d %v", audio.StatusCode, audio.Header)
	}
	// A browser asks for the rest of a file it keeps part of with If-Range.
	rest := get(http.MethodGet, "clip.mp4", "", http.Header{"Range": {"bytes=5-"}, "If-Range": {ranged.Header.Get("ETag")}})
	if rest.StatusCode != http.StatusPartialContent || rest.Header.Get("Content-Range") != "bytes 5-9/10" {
		t.Fatalf("if-range = %d %v", rest.StatusCode, rest.Header)
	}
	// Only a response carrying the bytes may be kept.
	unchanged := get(http.MethodGet, "clip.mp4", "", http.Header{"If-Modified-Since": {ranged.Header.Get("Last-Modified")}})
	requireFixedSharedHeaders(t, "304", unchanged, http.StatusNotModified)
	sameTag := get(http.MethodGet, "clip.mp4", "", http.Header{"If-None-Match": {ranged.Header.Get("ETag")}})
	requireFixedSharedHeaders(t, "304 by ETag", sameTag, http.StatusNotModified)
	head := get(http.MethodHead, "clip.mp4", "", nil)
	requireFixedSharedHeaders(t, "HEAD", head, http.StatusOK)
	if head.StatusCode != http.StatusOK || head.Header.Get("Content-Length") != "10" || head.Header.Get("Content-Security-Policy") != sharedFilePolicy {
		t.Fatalf("head = %d %v", head.StatusCode, head.Header)
	}
	// Errors carry the same fixed headers: a range past the end, an unknown
	// id and a malformed one.
	past := get(http.MethodGet, "clip.mp4", "", http.Header{"Range": {"bytes=100-"}})
	requireFixedSharedHeaders(t, "416", past, http.StatusRequestedRangeNotSatisfiable)
	if tag := past.Header.Get("ETag"); tag != "" {
		t.Errorf("416 ETag = %q", tag)
	}
	for _, path := range []string{strings.Repeat("ab", 16), "xyz"} {
		missing, err := http.Get(server.URL + "/api/shared/" + path)
		if err != nil {
			t.Fatal(err)
		}
		missing.Body.Close()
		requireFixedSharedHeaders(t, "404 "+path, missing, http.StatusNotFound)
	}
}

func TestSharedFileRefusalsCarryTheFixedHeaders(t *testing.T) {
	application, manager, store, _ := newProtectedTestServer(t, nil)
	defer manager.Close()
	defer store.Close()
	shared, ids := sharedTestStore(t, map[string]string{"a.png": "png", "a.mp3": "mp3"})
	application.SetShares(shared)
	server := httptest.NewServer(application.Handler())
	defer server.Close()
	for _, suffix := range []string{"", "/thumb"} {
		request, _ := http.NewRequest(http.MethodGet, server.URL+"/api/shared/"+ids["a.png"]+suffix, nil)
		request.Host = "shepherdr.private"
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		requireFixedSharedHeaders(t, "no session"+suffix, response, http.StatusUnauthorized)
	}
	// A seek is a request of its own, and is checked like any other.
	request, _ := http.NewRequest(http.MethodGet, server.URL+"/api/shared/"+ids["a.mp3"], nil)
	request.Host = "shepherdr.private"
	request.Header.Set("Range", "bytes=1-")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	requireFixedSharedHeaders(t, "no session, range", response, http.StatusUnauthorized)
}

func TestThumbnailsAreServedLikeTheirFiles(t *testing.T) {
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewGray(image.Rect(0, 0, 400, 300))); err != nil {
		t.Fatal(err)
	}
	store, ids := sharedTestStore(t, map[string]string{"photo.png": picture.String(), "broken.png": "png", "drawing.svg": "<svg/>"})
	application := New(nil, nil, herdr.NewNotFollowedProjector(), nil)
	application.SetShares(store)
	server := signInOffServer(t, application)
	get := func(id, tag string) *http.Response {
		t.Helper()
		request, _ := http.NewRequest(http.MethodGet, server.URL+"/api/shared/"+id+"/thumb", nil)
		if tag != "" {
			request.Header.Set("If-None-Match", tag)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		return response
	}
	made := get(ids["photo.png"], "")
	tag := `"` + ids["photo.png"] + `-thumbnail"`
	for name, want := range map[string]string{
		"Content-Type": "image/jpeg", "Content-Disposition": "inline", "Content-Security-Policy": sharedFilePolicy,
		"X-Content-Type-Options": "nosniff", "Cross-Origin-Resource-Policy": "same-origin", "X-Frame-Options": "DENY",
		"Referrer-Policy": "no-referrer", "Cache-Control": "private, max-age=31536000, immutable", "ETag": tag,
	} {
		if got := made.Header.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if made.StatusCode != http.StatusOK {
		t.Errorf("status %d", made.StatusCode)
	}
	requireFixedSharedHeaders(t, "304", get(ids["photo.png"], tag), http.StatusNotModified)
	for name, id := range map[string]string{"broken": ids["broken.png"], "svg": ids["drawing.svg"], "unknown": strings.Repeat("ab", 16), "malformed": "xyz"} {
		requireFixedSharedHeaders(t, name, get(id, ""), http.StatusNotFound)
	}
}

func requireFixedSharedHeaders(t *testing.T, name string, response *http.Response, status int) {
	t.Helper()
	header := response.Header
	got := []string{header.Get("Content-Security-Policy"), header.Get("X-Content-Type-Options"), header.Get("Cross-Origin-Resource-Policy"),
		header.Get("Cache-Control"), header.Get("X-Frame-Options"), header.Get("Referrer-Policy")}
	want := []string{sharedFilePolicy, "nosniff", "same-origin", "private, no-store", "DENY", "no-referrer"}
	if response.StatusCode != status || strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("%s: %d %q, want %d %q", name, response.StatusCode, got, status, want)
	}
}

func TestSharedDeleteRemovesExactlyThoseFilesAndUpdatesHome(t *testing.T) {
	store, ids := sharedTestStore(t, map[string]string{"a.txt": "a", "b.txt": "b"})
	application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
	application.SetShares(store)
	server := signInOffServer(t, application)
	connection := signInOffDial(t, server.URL, "/api/home")
	defer connection.Close()
	readShared := func() []sharedFile {
		t.Helper()
		for {
			_ = connection.SetReadDeadline(time.Now().Add(2 * time.Second))
			_, data, err := connection.ReadMessage()
			if err != nil {
				t.Fatal(err)
			}
			var message sharedMessage
			if json.Unmarshal(data, &message) == nil && message.Type == "shared" {
				return message.Files
			}
		}
	}
	first := readShared()
	if len(first) != 2 || first[0].Seen || first[0].Kind != shares.KindText || first[0].Tag != "TXT" || first[0].From != nil {
		t.Fatalf("first list = %+v", first)
	}
	// Showing the whole list marks every file seen, on every device.
	if err := connection.WriteMessage(1, []byte(`{"type":"shared.view","all":true}`)); err != nil {
		t.Fatal(err)
	}
	seen := readShared()
	if !seen[0].Seen || !seen[1].Seen {
		t.Fatalf("after view = %+v", seen)
	}
	post := func(contentType, body string) *http.Response {
		request, _ := http.NewRequest(http.MethodPost, server.URL+"/api/shared/delete", strings.NewReader(body))
		request.Header.Set("Content-Type", contentType)
		request.Header.Set("Origin", server.URL)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}
	if response := post("text/plain", `{"ids":["`+ids["a.txt"]+`"]}`); response.StatusCode == http.StatusOK {
		t.Fatal("a text/plain delete was accepted")
	}
	// The tickets folder is beside the files, but isn't one of them.
	if response := post("application/json", `{"ids":["tickets"]}`); response.StatusCode != http.StatusBadRequest {
		t.Fatalf("deleting the tickets folder = %d", response.StatusCode)
	}
	gone := strings.Repeat("cd", 16)
	response := post("application/json", `{"ids":["`+ids["a.txt"]+`","`+gone+`"]}`)
	var result sharedDeleteResponse
	json.NewDecoder(response.Body).Decode(&result)
	response.Body.Close()
	if cache := response.Header.Get("Cache-Control"); cache != "no-store" {
		t.Fatalf("delete Cache-Control = %q", cache)
	}
	if response.StatusCode != http.StatusOK || len(result.Deleted) != 1 || result.Deleted[0] != ids["a.txt"] || len(result.Gone) != 1 || result.Gone[0] != gone {
		t.Fatalf("delete = %d %+v", response.StatusCode, result)
	}
	after := readShared()
	if len(after) != 1 || after[0].ID != ids["b.txt"] {
		t.Fatalf("after delete = %+v", after)
	}
	deleted, _ := http.Get(server.URL + "/api/shared/" + ids["a.txt"])
	deleted.Body.Close()
	requireFixedSharedHeaders(t, "deleted", deleted, http.StatusNotFound)
}

func TestPageAllowsSameOriginMediaOnly(t *testing.T) {
	application := New(nil, nil, herdr.NewNotFollowedProjector(), nil)
	server := signInOffServer(t, application)
	response, err := http.Get(server.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if policy := response.Header.Get("Content-Security-Policy"); !strings.Contains(policy, "; media-src 'self';") {
		t.Fatalf("policy = %q", policy)
	}
}

func TestShareTerminalRecordsOtherTerminalsForATerminalOutsideEverySpace(t *testing.T) {
	// A title moves with renumbering and programs, so a terminal outside
	// every space is recorded by its group, which the page shows once it is gone.
	terminal := func(pane, title string) herdr.Terminal {
		return herdr.Terminal{PaneID: pane, TerminalID: "c:" + pane, Title: title}
	}
	home := herdr.Home{Workspaces: []herdr.Workspace{
		{ID: "sp1", Label: "reports", Tabs: []herdr.Tab{{ID: "tb1", Label: "1", Terminals: []herdr.Terminal{terminal("t3", "reports")}}}},
		{ID: herdr.OtherTerminalsID, Label: "Other terminals", Tabs: []herdr.Tab{{ID: herdr.OtherTerminalsID, Label: "Other terminals", Terminals: []herdr.Terminal{terminal("t4", "claude-code 1"), terminal("t2", "notes")}}}},
	}}
	for pane, place := range map[string]string{"t3": "reports", "t4": "Other terminals", "t2": "Other terminals"} {
		found, ok := shareTerminal(home, pane, true)
		if !ok || found.Place != place || found.Tab != "" {
			t.Fatalf("%s: got %+v %v, want place %q", pane, found, ok, place)
		}
	}
}

func TestShareTerminalRecordsOnlyAGivenTabNameElseItsPosition(t *testing.T) {
	// The automatic name follows whatever runs at that moment, so a file keeps
	// the tab's position, as before; the page shows the live name while the
	// terminal is current.
	given := "Build"
	terminal := func(pane string) []herdr.Terminal {
		return []herdr.Terminal{{PaneID: pane, TerminalID: "c:" + pane, Title: "Terminal"}}
	}
	home := herdr.Home{Workspaces: []herdr.Workspace{{ID: "sp1", Label: "multi", Tabs: []herdr.Tab{
		{ID: "tb1", Label: "sleep", Number: 1, Terminals: terminal("t1")},
		{ID: "tb2", Label: given, ManualName: &given, Number: 2, Terminals: terminal("t2")},
	}}}}
	for pane, tab := range map[string]string{"t1": "1", "t2": "Build"} {
		found, ok := shareTerminal(home, pane, true)
		if !ok || found.Place != "multi" || found.Tab != tab {
			t.Fatalf("%s: got %+v %v, want tab %q", pane, found, ok, tab)
		}
	}
}

func TestSharedDeleteAsksBeforeFilesOfUnfinishedTickets(t *testing.T) {
	store, ids := sharedTestStore(t, map[string]string{"open.txt": "o", "done.txt": "d", "free.txt": "f", "late.txt": "l"})
	ticketStore := openTickets(t)
	application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
	application.SetShares(store)
	application.SetTickets(ticketStore, nil)
	server := signInOffServer(t, application)
	agent := ticketStore.Agent(&shares.Source{Herdr: "core", PaneID: "t1", TerminalID: "core:t1", PID: 1 << 22, Agent: "claude-code"})
	link := func(title string, files ...string) int {
		t.Helper()
		ticket, err := ticketStore.Person().New(tickets.NewTask{Title: title})
		if err != nil {
			t.Fatal(err)
		}
		var records []shares.Record
		for _, name := range files {
			record, _ := store.Get(ids[name])
			records = append(records, record)
		}
		if _, err := agent.LinkShared(ticket.Number, records); err != nil {
			t.Fatal(err)
		}
		return ticket.Number
	}
	open := link("Open", "open.txt")
	done := link("Done", "done.txt")
	if _, err := ticketStore.Person().Finish(done); err != nil {
		t.Fatal(err)
	}
	remove := func(body string) (int, sharedDeleteResponse) {
		t.Helper()
		request, _ := http.NewRequest(http.MethodPost, server.URL+"/api/shared/delete", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", server.URL)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		var result sharedDeleteResponse
		_ = json.NewDecoder(response.Body).Decode(&result)
		return response.StatusCode, result
	}
	kept := func(name string) bool {
		_, found := store.Get(ids[name])
		return found
	}
	// A file of an unfinished ticket deletes nothing without the person's say,
	// not even the other files.
	if code, _ := remove(`{"ids":["` + ids["free.txt"] + `","` + ids["open.txt"] + `"]}`); code != http.StatusConflict || !kept("free.txt") || !kept("open.txt") {
		t.Fatalf("unasked = %d, free kept %v, open kept %v", code, kept("free.txt"), kept("open.txt"))
	}
	if code, _ := remove(`{"ids":["` + ids["open.txt"] + `"],"linked":"yes"}`); code != http.StatusBadRequest {
		t.Fatalf("a wrong linked = %d", code)
	}
	// A file of a finished ticket, or of none, goes as before.
	if code, result := remove(`{"ids":["` + ids["free.txt"] + `","` + ids["done.txt"] + `"]}`); code != http.StatusOK || len(result.Deleted) != 2 {
		t.Fatalf("not linked to open = %d %+v", code, result)
	}
	// Skipping: the page sends only the others. A ticket that changed since it
	// asked is read now: late.txt was linked to an open ticket in between.
	link("Late", "late.txt")
	if code, _ := remove(`{"ids":["` + ids["late.txt"] + `"]}`); code != http.StatusConflict || !kept("late.txt") {
		t.Fatalf("linked in between = %d", code)
	}
	if code, result := remove(`{"ids":["` + ids["open.txt"] + `","` + ids["late.txt"] + `"],"linked":true}`); code != http.StatusOK || len(result.Deleted) != 2 || kept("open.txt") {
		t.Fatalf("delete all = %d %+v", code, result)
	}
	if ticket, _ := ticketStore.Get(open); len(ticket.Files) != 1 {
		t.Fatalf("the ticket lost its file record: %+v", ticket.Files)
	}
}
