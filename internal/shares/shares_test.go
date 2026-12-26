package shares

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/luiscleto/shepherdr/internal/uploads"
)

// shortDir keeps socket paths under the Unix socket length limit, which a
// test's own temporary folder can pass.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "sh")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

func quietLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func openStore(t *testing.T, dir string, limit, total int64) *Store {
	t.Helper()
	store, err := Open(dir, uploads.Limit{Bytes: limit}, uploads.Limit{Bytes: total}, quietLogger())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func put(t *testing.T, store *Store, name, content string, source *Source) Record {
	t.Helper()
	incoming, err := store.Begin(name, int64(len(content)))
	if err != nil {
		t.Fatal(err)
	}
	if err := incoming.Copy(context.Background(), strings.NewReader(content)); err != nil {
		t.Fatal(err)
	}
	record, err := incoming.Commit(source)
	if err != nil {
		t.Fatal(err)
	}
	return record
}

func entries(t *testing.T, dir string) []string {
	t.Helper()
	list, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range list {
		names = append(names, entry.Name())
	}
	return names
}

func TestStoreKeepsCopiesAcrossRestartAndClearsLeftovers(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shared")
	store := openStore(t, dir, 1<<20, 1<<20)
	first := put(t, store, "report.md", "# hi\n", &Source{Herdr: "core", PaneID: "t1", TerminalID: "c:t1", PID: 5, Start: 9, Place: "site"})
	second := put(t, store, "report.md", "again", nil)
	if first.ID == second.ID || first.Name != "report.md" || second.Name != "report.md" {
		t.Fatalf("duplicate names = %+v %+v", first, second)
	}
	info, err := os.Stat(filepath.Join(dir, first.ID, first.Name))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("copy mode = %v, %v", info, err)
	}
	store.Close()

	// An interrupted share, a lost file and a folder the index never named.
	if err := os.WriteFile(filepath.Join(dir, incomingName, "partial"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, second.ID, second.Name)); err != nil {
		t.Fatal(err)
	}
	orphan := strings.Repeat("ab", 16)
	if err := os.Mkdir(filepath.Join(dir, orphan), 0o700); err != nil {
		t.Fatal(err)
	}
	// An index write that stopped before its rename.
	if err := os.WriteFile(filepath.Join(dir, ".shared-123"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	reopened := openStore(t, dir, 1<<20, 1<<20)
	list := reopened.List()
	if len(list) != 1 || list[0].ID != first.ID || list[0].Source == nil || list[0].Source.Place != "site" {
		t.Fatalf("after restart = %+v", list)
	}
	if got := entries(t, filepath.Join(dir, incomingName)); len(got) != 0 {
		t.Fatalf(".incoming = %v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, orphan)); !os.IsNotExist(err) {
		t.Fatalf("orphan folder kept: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".shared-123")); !os.IsNotExist(err) {
		t.Fatalf("temporary index kept: %v", err)
	}
}

// openLogged opens the store and returns what it warned about.
func openLogged(t *testing.T, dir string, total int64) (*Store, string) {
	t.Helper()
	var log bytes.Buffer
	store, err := Open(dir, uploads.Limit{Bytes: 1 << 20}, uploads.Limit{Bytes: total}, slog.New(slog.NewTextHandler(&log, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return store, log.String()
}

// Files whose list was lost stay through any number of starts and new shares,
// and are shown again once the list is back.
func TestFilesTheListDoesNotNameAreKept(t *testing.T) {
	names := func(store *Store) string {
		all := []string{}
		for _, record := range store.List() {
			all = append(all, record.Name)
		}
		return strings.Join(all, " ")
	}
	for lost, list := range map[string]string{"missing": "", "empty": `{"files":[],"version":1}`, "null": `{"files":null,"version":1}`, "no files": `{"version":1}`} {
		t.Run(lost, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "shared")
			index := filepath.Join(dir, indexName)
			store := openStore(t, dir, 1<<20, 10)
			first, second := put(t, store, "a.txt", "01234", nil), put(t, store, "b.txt", "56789", nil)
			store.Close()
			old, err := os.ReadFile(index)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(index); err != nil {
				t.Fatal(err)
			}
			if list != "" {
				if err := os.WriteFile(index, []byte(list), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			// Neither of these is a shared file's folder.
			for _, name := range []string{strings.Repeat("cd", 16), "notes"} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			kept := func(records ...Record) {
				t.Helper()
				for _, record := range records {
					if data, err := os.ReadFile(filepath.Join(dir, record.ID, record.Name)); err != nil || len(data) != int(record.Size) {
						t.Fatalf("%s = %q, %v", record.Name, data, err)
					}
				}
			}
			ids := []string{first.ID, second.ID}
			slices.Sort(ids)

			store, log := openLogged(t, dir, 10)
			kept(first, second)
			if _, _, open := store.Open(first.ID); open || names(store) != "" {
				t.Fatalf("shown without the list: %q, can be opened = %t", names(store), open)
			}
			if strings.Count(log, "level=WARN") != 1 || !strings.Contains(log, `count=2 size="10 B" folder=`+dir+` ids="`+strings.Join(ids, " ")+`"`) {
				t.Fatalf("log = %s", log)
			}
			// They don't count towards the total, so sharing goes on, and a list
			// that names something again deletes nothing.
			third := put(t, store, "c.txt", "0123456789", nil)
			store.Close()
			store, log = openLogged(t, dir, 10)
			kept(first, second, third)
			if names(store) != "c.txt" || strings.Count(log, "level=WARN") != 1 || !strings.Contains(log, "count=2 ") {
				t.Fatalf("second start: %q, log = %s", names(store), log)
			}
			store.Close()

			if err := os.WriteFile(index, old, 0o600); err != nil {
				t.Fatal(err)
			}
			store, log = openLogged(t, dir, 10)
			kept(first, second, third)
			if names(store) != "a.txt b.txt" || !strings.Contains(log, `count=1 size="10 B"`) || !strings.Contains(log, "ids="+third.ID) {
				t.Fatalf("with the list back: %q, log = %s", names(store), log)
			}
		})
	}
}

// A listed file is dropped only when it is really gone. Any other trouble keeps
// it and its entry. It isn't given out meanwhile, and is again without a restart.
func TestAListedFileThatCannotBeOpenedIsKept(t *testing.T) {
	path := func(store *Store, record Record) string { return filepath.Join(store.dir, record.ID, record.Name) }
	must := func(t *testing.T, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct {
		name, reason string
		spoil, mend  func(file string) error
	}{
		{"can't be opened", "permission denied", func(file string) error { return os.Chmod(file, 0) }, func(file string) error { return os.Chmod(file, 0o600) }},
		{"other permissions", "shared file must be one owner-only 0600 regular file", func(file string) error { return os.Chmod(file, 0o644) }, func(file string) error { return os.Chmod(file, 0o600) }},
		{"other folder permissions", "shared file folder must be an owner-only 0700 folder", func(file string) error { return os.Chmod(filepath.Dir(file), 0o755) }, func(file string) error { return os.Chmod(filepath.Dir(file), 0o700) }},
		{"another size", "shared file has another size than when it was shared", func(file string) error { return os.Truncate(file, 1) }, func(file string) error { return os.WriteFile(file, []byte("picture"), 0o600) }},
		{"a link to nothing", "no such file or directory", func(file string) error {
			return errors.Join(os.Rename(file, file+".away"), os.Symlink("nowhere", file))
		}, func(file string) error { return errors.Join(os.Remove(file), os.Rename(file+".away", file)) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			if os.Getuid() == 0 {
				t.Skip("root opens everything")
			}
			dir := filepath.Join(t.TempDir(), "shared")
			store := openStore(t, dir, 1<<20, 1<<20)
			fine, spoiled, gone := put(t, store, "a.txt", "a", nil), put(t, store, "b.png", "picture", nil), put(t, store, "c.txt", "c", nil)
			file, goneFile := path(store, spoiled), path(store, gone)
			store.Close()
			thumbnail := []byte("\xffthumbnail")
			must(t, os.WriteFile(filepath.Join(dir, spoiled.ID, thumbnailName), thumbnail, 0o600))
			must(t, os.WriteFile(filepath.Join(dir, gone.ID, thumbnailName), thumbnail, 0o600))
			must(t, os.Remove(goneFile))
			must(t, test.spoil(file))
			t.Cleanup(func() { _ = os.Chmod(filepath.Dir(file), 0o700) })

			given := func(store *Store) string {
				got := []string{}
				for _, record := range []Record{fine, spoiled, gone} {
					opened, _, ok := store.Open(record.ID)
					if ok {
						opened.Close()
					}
					small, _, _, okSmall := store.Thumbnail(t.Context(), record.ID)
					if okSmall {
						small.Close()
					}
					got = append(got, fmt.Sprint(ok, okSmall))
				}
				return strings.Join(got, ", ")
			}
			for start := range 2 {
				var log string
				store, log = openLogged(t, dir, 1<<20)
				if list := store.List(); len(list) != 2 || list[0].ID != fine.ID || list[1].ID != spoiled.ID {
					t.Fatalf("start %d: list = %+v", start, list)
				}
				if got := given(store); got != "true false, false false, false false" {
					t.Fatalf("start %d: given out = %s", start, got)
				}
				want := `count=1 size="7 B" folder=` + dir + " ids=" + spoiled.ID + ` error="` + test.reason + `"`
				if strings.Count(log, "can't be opened as they were shared") != 1 || !strings.Contains(log, want) {
					t.Fatalf("start %d: log = %s\nwant %s", start, log, want)
				}
				if start == 0 {
					store.Close()
				}
			}
			if _, err := os.Lstat(filepath.Dir(goneFile)); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("the folder of the missing file stayed: %v", err)
			}
			must(t, test.mend(file))
			if got := given(store); got != "true false, true true, false false" {
				t.Fatalf("mended: given out = %s", got)
			}
			must(t, test.spoil(file))
			if deleted, _, err := store.Delete([]string{spoiled.ID}); err != nil || len(deleted) != 1 {
				t.Fatalf("delete = %v, %v", deleted, err)
			}
		})
	}
}

func TestAListThatIsRightlyEmptyKeepsAndSaysNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shared")
	store, log := openLogged(t, dir, 1<<20)
	only := put(t, store, "a.txt", "a", nil)
	if deleted, _, err := store.Delete([]string{only.ID}); err != nil || len(deleted) != 1 {
		t.Fatalf("delete = %v, %v", deleted, err)
	}
	store.Close()
	_, again := openLogged(t, dir, 1<<20)
	if got := strings.Join(entries(t, dir), " "); log+again != "" || got != incomingName+" "+indexName {
		t.Fatalf("left %q, log = %s%s", got, log, again)
	}
}

// A share stopped after the list was written, but before its folder moved into
// place, was never reported. Nothing of it stays.
func TestAShareStoppedBeforeItsFolderMovedLeavesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shared")
	store := openStore(t, dir, 1<<20, 1<<20)
	first, stopped := put(t, store, "a.txt", "a", nil), put(t, store, "b.txt", "b", nil)
	store.Close()
	if err := os.Rename(filepath.Join(dir, stopped.ID), filepath.Join(dir, incomingName, stopped.ID+".new")); err != nil {
		t.Fatal(err)
	}
	store, _ = openLogged(t, dir, 1<<20)
	if list := store.List(); len(list) != 1 || list[0].ID != first.ID {
		t.Fatalf("list = %+v", list)
	}

	// A folder that can't move into place takes its entry out of the list again.
	incoming, err := store.Begin("c.txt", 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := incoming.Copy(context.Background(), strings.NewReader("c")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, incoming.id, "in the way"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := incoming.Commit(nil); err == nil {
		t.Fatal("it was reported as shared")
	}
	store.Close()
	store, log := openLogged(t, dir, 1<<20)
	left := entries(t, filepath.Join(dir, incomingName))
	if list := store.List(); len(list) != 1 || len(left) != 0 || len(entries(t, dir)) != 3 || log != "" {
		t.Fatalf("list = %+v, .incoming = %v, folder = %v, log = %s", list, left, entries(t, dir), log)
	}
}

func TestStoreRefusesBeforeStoringAndAbortLeavesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shared")
	store := openStore(t, dir, 10, 15)
	if _, err := store.Begin("big", 11); err != ErrTooLarge {
		t.Fatalf("too large = %v", err)
	}
	put(t, store, "a", "0123456789", nil)
	_, err := store.Begin("b", 6)
	full, ok := err.(*FullError)
	if !ok || full.Kept != 10 || full.Total != 15 {
		t.Fatalf("full = %v", err)
	}
	incoming, err := store.Begin("c", 5)
	if err != nil {
		t.Fatal(err)
	}
	// The reservation counts while the bytes arrive.
	if _, err := store.Begin("d", 1); err == nil {
		t.Fatal("reserved bytes were not counted")
	}
	if err := incoming.Copy(context.Background(), strings.NewReader("12")); err != io.ErrUnexpectedEOF {
		t.Fatalf("short copy = %v", err)
	}
	incoming.Abort()
	if got := entries(t, filepath.Join(dir, incomingName)); len(got) != 0 {
		t.Fatalf(".incoming after abort = %v", got)
	}
	if len(store.List()) != 1 {
		t.Fatal("aborted share was listed")
	}
	if _, err := store.Begin("e", 5); err != nil {
		t.Fatalf("reservation not released: %v", err)
	}
}

func TestStoreDeletesExactlyTheListedFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shared")
	store := openStore(t, dir, 100, 100)
	a := put(t, store, "a.txt", "a", nil)
	b := put(t, store, "b.txt", "b", nil)
	missing := strings.Repeat("cd", 16)
	deleted, gone, err := store.Delete([]string{a.ID, missing})
	if err != nil || len(deleted) != 1 || deleted[0] != a.ID || len(gone) != 1 || gone[0] != missing {
		t.Fatalf("delete = %v %v %v", deleted, gone, err)
	}
	if _, _, ok := store.Open(a.ID); ok {
		t.Fatal("deleted file still opens")
	}
	if _, err := os.Stat(filepath.Join(dir, a.ID)); !os.IsNotExist(err) {
		t.Fatal("deleted folder kept")
	}
	if file, _, ok := store.Open(b.ID); !ok {
		t.Fatal("other file was deleted")
	} else {
		file.Close()
	}
}

func TestHostileNamesBecomeSafeSeparateCopies(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shared")
	store := openStore(t, dir, 1<<20, 1<<20)
	names := map[string]string{
		"../../etc/passwd":                "passwd",
		"evil\u202egnp.exe":               "evilgnp.exe",
		"a\x1b[31mred\x07.txt":            "a[31mred.txt",
		"$(rm -rf ~)`x`;|&.sh":            "rm -rf ~x.sh",
		"..":                              "file",
		strings.Repeat("é", 300) + ".png": strings.Repeat("é", 98) + ".png",
	}
	for input, want := range names {
		record := put(t, store, input, "x", nil)
		if record.Name != want {
			t.Errorf("%q stored as %q, want %q", input, record.Name, want)
		}
		if strings.ContainsAny(record.Name, "/\x00") {
			t.Errorf("unsafe stored name %q", record.Name)
		}
	}
	twice := put(t, store, "../../etc/passwd", "y", nil)
	count := 0
	for _, record := range store.List() {
		if record.Name == "passwd" {
			count++
		}
	}
	if count != 2 || twice.Name != "passwd" {
		t.Fatalf("duplicate hostile names kept %d copies", count)
	}
	// Nothing escaped the store's folder.
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "etc")); !os.IsNotExist(err) {
		t.Fatal("a name escaped the store")
	}
}

func TestViewsMarkListedFilesSeen(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shared")
	store := openStore(t, dir, 100, 100)
	source := &Source{Herdr: "tui", PaneID: "w1:p1", TerminalID: "term_a", PID: 7, Start: 1}
	other := &Source{Herdr: "tui", PaneID: "w1:p2", TerminalID: "term_b", PID: 8, Start: 1}
	put(t, store, "a", "a", source)
	put(t, store, "b", "b", other)
	owner := new(byte)
	store.SetView(owner, &View{Handle: source.Handle()})
	seen := map[string]bool{}
	for _, record := range store.List() {
		seen[record.Name] = record.Seen
	}
	if !seen["a"] || seen["b"] {
		t.Fatalf("terminal view marked %v", seen)
	}
	// While the view stays, a new file from that terminal is seen at once.
	c := put(t, store, "c", "c", source)
	d := put(t, store, "d", "d", nil)
	if !c.Seen || d.Seen {
		t.Fatalf("arrivals: c=%v d=%v", c.Seen, d.Seen)
	}
	store.SetView(owner, nil)
	e := put(t, store, "e", "e", source)
	if e.Seen {
		t.Fatal("a left view still marked files")
	}
	// A view by current IDs needs the terminal to be current.
	store.SetCurrent(func(s Source) bool { return s.PaneID == "w1:p2" })
	store.SetView(owner, &View{Herdr: "tui", PaneID: "w1:p2", TerminalID: "term_b"})
	for _, record := range store.List() {
		if record.Name == "b" && !record.Seen {
			t.Fatal("view by IDs didn't mark its terminal's file")
		}
	}
	store.Close()
	reopened := openStore(t, dir, 100, 100)
	for _, record := range reopened.List() {
		if record.Name == "a" && !record.Seen {
			t.Fatal("seen was not kept")
		}
	}
}

func TestSourceKeyNeverMatchesALaterTerminalWithTheSameIDs(t *testing.T) {
	first := Source{Herdr: "tui", PaneID: "w1:p1", TerminalID: "term_1", PID: 100, Start: 5000}
	later := first
	later.PID, later.Start = 200, 9000
	if first.Key() == later.Key() || first.Handle() == later.Handle() {
		t.Fatal("a later terminal with the same IDs got the same key")
	}
	if Running(first) {
		t.Fatal("a process that never ran counts as running")
	}
	_, start, err := processFacts(os.Getpid())
	if err != nil || !Running(Source{PID: os.Getpid(), Start: start}) {
		t.Fatalf("this process isn't running: %v", err)
	}
}

func TestListenRefusesAnOpenFolderAndReplacesOnlyAStaleSocket(t *testing.T) {
	base := shortDir(t)
	open := filepath.Join(base, "open")
	if err := os.Mkdir(open, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Listen(filepath.Join(open, "share.sock")); err == nil {
		t.Fatal("a 0755 folder was accepted")
	}
	path := filepath.Join(base, "private", "share.sock")
	listener, err := Listen(path)
	if err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(filepath.Dir(path)); info.Mode().Perm() != 0o700 {
		t.Fatalf("folder mode %v", info.Mode())
	}
	if _, err := Listen(path); err == nil || !strings.Contains(err.Error(), "already sharing") {
		t.Fatalf("second listener = %v", err)
	}
	// A socket left behind without a listener is stale.
	listener.SetUnlinkOnClose(false)
	listener.Close()
	again, err := Listen(path)
	if err != nil {
		t.Fatalf("stale socket = %v", err)
	}
	again.Close()
}

type served struct {
	path   string
	store  *Store
	shared chan []Record
}

func serve(t *testing.T, attribute func(context.Context, int, Claim) (*Source, *Space), limit, total int64) served {
	t.Helper()
	base := shortDir(t)
	store := openStore(t, filepath.Join(base, "shared"), limit, total)
	path := filepath.Join(base, "run", "share.sock")
	listener, err := Listen(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	shared := make(chan []Record, 8)
	service := &Service{Store: store, Attribute: attribute, Origin: "https://host.example", MinRate: 1, Logger: quietLogger(),
		Shared: func(records []Record) { shared <- records }}
	done := make(chan struct{})
	go func() { service.Serve(ctx, listener); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	return served{path: path, store: store, shared: shared}
}

func runShare(t *testing.T, env map[string]string, arguments ...string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := RunShare(arguments, &stdout, &stderr, func(name string) string { return env[name] })
	return stdout.String(), stderr.String(), code
}

func TestShareCommandStreamsFilesAndReportsEach(t *testing.T) {
	server := serve(t, nil, 1<<20, 1<<20)
	dir := t.TempDir()
	image := filepath.Join(dir, "pricing.png")
	if err := os.WriteFile(image, bytes.Repeat([]byte{1}, 96_000), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := runShare(t, nil, "-socket", server.path, image, dir, filepath.Join(dir, "missing.txt"))
	if code == 0 {
		t.Fatal("a failure exited 0")
	}
	list := server.store.List()
	if len(list) != 1 || list[0].Name != "pricing.png" || list[0].Size != 96_000 || list[0].Source != nil {
		t.Fatalf("list = %+v", list)
	}
	wantOut := "Shared pricing.png (96 KB) in Shepherdr.\n  ID " + list[0].ID + "\n  https://host.example/#shared=" + list[0].ID + "\n"
	if stdout != wantOut {
		t.Fatalf("stdout = %q", stdout)
	}
	if !strings.Contains(stderr, "Share files, not folders.") || !strings.Contains(stderr, "missing.txt wasn't shared: there's no such file.") {
		t.Fatalf("stderr = %q", stderr)
	}
	if burst := <-server.shared; len(burst) != 1 {
		t.Fatalf("burst = %v", burst)
	}
	stored, err := os.ReadFile(filepath.Join(server.store.dir, list[0].ID, list[0].Name))
	if err != nil || len(stored) != 96_000 {
		t.Fatalf("stored = %d %v", len(stored), err)
	}
}

func TestShareCommandSaysWhenShepherdrIsNotRunningOrFull(t *testing.T) {
	_, stderr, code := runShare(t, nil, "-socket", filepath.Join(shortDir(t), "none.sock"), "x")
	if code == 0 || !strings.Contains(stderr, "Shepherdr isn't running") {
		t.Fatalf("not running: %d %q", code, stderr)
	}
	// A socket folder Shepherdr refuses to listen in is not "not running".
	open := shortDir(t)
	if err := os.Chmod(open, 0o755); err != nil {
		t.Fatal(err)
	}
	_, stderr, code = runShare(t, nil, "-socket", filepath.Join(open, "share.sock"), "x")
	if code == 0 || strings.Contains(stderr, "isn't running") || !strings.Contains(stderr, "Shepherdr couldn't open its share socket in "+open) {
		t.Fatalf("refused folder: %d %q", code, stderr)
	}
	// A socket that is there but can't be reached is not "not running".
	blocked := serve(t, nil, 1, 1)
	if err := os.Chmod(filepath.Dir(blocked.path), 0); err != nil {
		t.Fatal(err)
	}
	_, stderr, code = runShare(t, nil, "-socket", blocked.path, "x")
	os.Chmod(filepath.Dir(blocked.path), 0o700)
	if code == 0 || strings.Contains(stderr, "isn't running") || !strings.Contains(stderr, "can't be reached from here (permission denied)") {
		t.Fatalf("blocked socket: %d %q", code, stderr)
	}
	server := serve(t, nil, 10, 12)
	dir := t.TempDir()
	big, small := filepath.Join(dir, "big.bin"), filepath.Join(dir, "small.bin")
	os.WriteFile(big, make([]byte, 11), 0o600)
	os.WriteFile(small, make([]byte, 7), 0o600)
	_, stderr, code = runShare(t, nil, "-socket", server.path, big, small, small)
	if code == 0 || !strings.Contains(stderr, "big.bin wasn't shared: it's larger than 10 B") ||
		!strings.Contains(stderr, "small.bin wasn't shared: shared files are full: 7 B of 12 B kept") {
		t.Fatalf("limits: %d %q", code, stderr)
	}
	if len(server.store.List()) != 1 {
		t.Fatal("refused files were stored")
	}
}

func TestAKilledShareLeavesNoFileAndNoEntry(t *testing.T) {
	server := serve(t, nil, 1<<20, 1<<20)
	connection, err := net.Dial("unix", server.path)
	if err != nil {
		t.Fatal(err)
	}
	encoder := json.NewEncoder(connection)
	encoder.Encode(opening{})
	encoder.Encode(fileHeader{Name: "half.bin", Size: 1000})
	reply := make([]byte, 64)
	count, _ := connection.Read(reply)
	if !strings.Contains(string(reply[:count]), `"ready":true`) {
		t.Fatalf("reply = %q", reply[:count])
	}
	connection.Write(make([]byte, 400))
	time.Sleep(50 * time.Millisecond)
	connection.Close()
	// The aborted share removes its bytes, then gives back its room.
	var next *Incoming
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && next == nil {
		next, err = server.store.Begin("next", 1<<20)
		time.Sleep(10 * time.Millisecond)
	}
	if next == nil {
		t.Fatalf("killed share kept its reservation: %v", err)
	}
	next.Abort()
	if got := entries(t, filepath.Join(server.store.dir, incomingName)); len(got) != 0 || len(server.store.List()) != 0 {
		t.Fatalf("left %v and %d entries", got, len(server.store.List()))
	}
}

func TestAttributionChecksTheClaimedTerminalIsAnAncestor(t *testing.T) {
	// A process that is not our ancestor stands for another terminal.
	stranger := exec.Command("sleep", "30")
	if err := stranger.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stranger.Process.Kill(); stranger.Wait() })
	lookup := func(pid int) Lookup {
		return func(_ context.Context, claimed string) (Terminal, bool, error) {
			return Terminal{PID: pid, PaneID: claimed, TerminalID: "term_x", Place: "site", Agent: "claude"}, true, nil
		}
	}
	claim := Claim{TUI: &TUIClaim{Socket: "/run/herdr.sock", Pane: "w1:p1"}}
	honest := Herdrs{TUISocket: "/run/herdr.sock", TUI: lookup(os.Getppid())}
	source, _ := honest.Attribute(context.Background(), os.Getpid(), claim)
	if source == nil || source.Herdr != "tui" || source.PaneID != "w1:p1" || source.PID != os.Getppid() || source.Start == 0 {
		t.Fatalf("honest claim = %+v", source)
	}
	forged := Herdrs{TUISocket: "/run/herdr.sock", TUI: lookup(stranger.Process.Pid)}
	if source, _ := forged.Attribute(context.Background(), os.Getpid(), claim); source != nil {
		t.Fatalf("forged claim = %+v", source)
	}
	otherSocket := Herdrs{TUISocket: "/run/other.sock", TUI: lookup(os.Getppid())}
	if source, _ := otherSocket.Attribute(context.Background(), os.Getpid(), claim); source != nil {
		t.Fatal("a claim naming an unfollowed Herdr was accepted")
	}
	if source, _ := honest.Attribute(context.Background(), os.Getpid(), Claim{}); source != nil {
		t.Fatal("no claim was attributed")
	}
}

func TestFileTypesAndSizes(t *testing.T) {
	for name, want := range map[string]string{
		"a.PNG": "image/png image", "a.svg": "image/svg+xml image", "a.mov": "video/quicktime video",
		"a.mp3": "audio/mpeg audio", "a.M4A": "audio/mp4 audio", "a.aac": "audio/aac audio", "a.wav": "audio/wav audio",
		"a.ogg": "audio/ogg audio", "a.oga": "audio/ogg audio", "a.opus": "audio/ogg audio", "a.flac": "audio/flac audio",
		"a.mp3.html": "application/octet-stream other",
		"a.md":       "text/plain; charset=utf-8 text", "a.pdf": "application/pdf pdf",
		"a.html": "application/octet-stream other", "a": "application/octet-stream other",
	} {
		contentType, kind := TypeOf(name)
		if got := contentType + " " + string(kind); got != want {
			t.Errorf("%s = %s, want %s", name, got, want)
		}
	}
	for size, want := range map[int64]string{0: "0 B", 999: "999 B", 96_000: "96 KB", 1_200_000: "1.2 MB", 600_000_000: "600 MB", 1 << 30: "1.1 GB"} {
		if got := FormatSize(size); got != want {
			t.Errorf("FormatSize(%d) = %s, want %s", size, got, want)
		}
	}
	// Limits read in the binary units they are given in.
	for size, want := range map[int64]string{12: "12 B", 10 << 10: "10 KiB", 39_000: "38 KiB", 1 << 30: "1 GiB", 10 << 30: "10 GiB", 1536 << 20: "1.5 GiB"} {
		if got := formatLimit(size); got != want {
			t.Errorf("formatLimit(%d) = %s, want %s", size, got, want)
		}
	}
	if Tag("x.jpeg") != "JPG" || Tag("x.tar.gz") != "GZ" || Tag("x.verylong") != "FILE" || Tag("noext") != "FILE" {
		t.Fatal("tags")
	}
}

func TestASecondStoreOnTheSameFolderIsRefusedAndChangesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shared")
	first := openStore(t, dir, 1<<20, 1<<20)
	put(t, first, "kept.txt", "kept", nil)
	// The first store has a share in flight.
	inFlight := filepath.Join(dir, incomingName, "in-flight")
	if err := os.WriteFile(inFlight, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	index, _ := os.ReadFile(filepath.Join(dir, indexName))
	second, err := Open(dir, uploads.Limit{Unlimited: true}, uploads.Limit{Unlimited: true}, quietLogger())
	if !errors.Is(err, ErrInUse) || second != nil {
		t.Fatalf("second open = %v, %v", second, err)
	}
	after, _ := os.ReadFile(filepath.Join(dir, indexName))
	if _, err := os.Stat(inFlight); err != nil || string(after) != string(index) {
		t.Fatalf("second open changed the folder: %v, index equal %v", err, string(after) == string(index))
	}
	first.Close()
	reopened := openStore(t, dir, 1<<20, 1<<20)
	if list := reopened.List(); len(list) != 1 || list[0].Name != "kept.txt" {
		t.Fatalf("after the first closed = %+v", list)
	}
}

func TestATicketLineStoresNothingInAShepherdrWithoutTickets(t *testing.T) {
	// A Shepherdr from before tickets reads only the name and size of these
	// lines. The size makes it refuse them instead of storing an empty file.
	server := serve(t, nil, 1<<20, 1<<20)
	if _, err := server.store.Begin("", -1); err == nil {
		t.Fatal("a size of -1 was accepted")
	}
	_, stderr, code := runShare(t, nil, "-socket", server.path, "--ticket", "3", os.Args[0])
	if code != 1 || !strings.Contains(stderr, "Nothing was shared: tickets are off") || len(server.store.List()) != 0 {
		t.Fatalf("share --ticket = %d %q", code, stderr)
	}
	line, err := SendTicket(server.path, func(string) string { return "" }, map[string]string{"op": "list"})
	if err != nil || !strings.Contains(string(line), "tickets are off") {
		t.Fatalf("ticket = %s %v", line, err)
	}
}

func TestPickingALiveAgentTerminalMatchesItsOwnClaim(t *testing.T) {
	agent := "claude"
	herdrs := Herdrs{CoreSocket: "/core.sock", Core: func(_ context.Context, claimed string) (Terminal, bool, error) {
		return Terminal{PID: os.Getppid(), PaneID: claimed, TerminalID: "c:" + claimed, Place: "site", Agent: agent}, claimed == "t1", nil
	}}
	claimed, _ := herdrs.Attribute(context.Background(), os.Getpid(), Claim{Core: &CoreClaim{Socket: "/core.sock", Terminal: "t1"}})
	live, err := herdrs.AgentTerminal(context.Background(), "core", "t1")
	picked := live.Source
	if err != nil || claimed == nil || picked.Key() != claimed.Key() {
		t.Fatalf("picked %+v %v, claimed %+v", picked, err, claimed)
	}
	if Closed(picked) {
		t.Fatal("a running terminal counts as closed")
	}
	later := picked
	later.Start++
	if !Closed(later) {
		t.Fatal("another process with the same ID counts as the terminal")
	}
	if _, err := herdrs.AgentTerminal(context.Background(), "core", "t2"); !errors.Is(err, ErrNoTerminal) {
		t.Fatal("a missing terminal was picked")
	}
	if _, err := herdrs.AgentTerminal(context.Background(), "tui", "t1"); err == nil {
		t.Fatal("a Herdr that isn't followed was read")
	}
	agent = ""
	if _, err := herdrs.AgentTerminal(context.Background(), "core", "t1"); !errors.Is(err, ErrNoAgent) {
		t.Fatal("a terminal without an agent was picked")
	}
	gone := exec.Command("true")
	if err := gone.Run(); err != nil {
		t.Fatal(err)
	}
	if !Closed(Source{PID: gone.Process.Pid, Start: 1}) {
		t.Fatal("an ended process doesn't count as closed")
	}
}

func TestAnIDAnAgentGaveIsOneLiveAgentsTerminal(t *testing.T) {
	process := os.Getpid()
	lookup := func(id, agent string, err error) Lookup {
		return func(_ context.Context, claimed string) (Terminal, bool, error) {
			return Terminal{PID: process, PaneID: id, TerminalID: "x" + id, Agent: agent}, claimed == id, err
		}
	}
	down := errors.New("no Herdr")
	for name, test := range map[string]struct {
		core, tui Lookup
		id, herdr string
		err       error
	}{
		"in the app":                  {lookup("t5", "codex", nil), lookup("w1:p1", "codex", nil), "t5", "core", nil},
		"in the TUI":                  {lookup("t5", "codex", nil), lookup("w1:p1", "codex", nil), "w1:p1", "tui", nil},
		"in the app, the TUI is down": {lookup("t5", "codex", nil), lookup("", "", down), "t5", "core", nil},
		"only the app is followed":    {lookup("t5", "codex", nil), nil, "t5", "core", nil},
		"closed":                      {lookup("t5", "codex", nil), lookup("w1:p1", "codex", nil), "t6", "", ErrNoTerminal},
		"closed, the TUI is down":     {lookup("t5", "codex", nil), lookup("", "", down), "t6", "", ErrNoTerminal},
		"a shell":                     {lookup("t5", "", nil), lookup("w1:p1", "codex", nil), "t5", "", ErrNoAgent},
		"in both":                     {lookup("t5", "codex", nil), lookup("t5", "codex", nil), "t5", "", ErrNoTerminal},
		"both down":                   {lookup("", "", down), lookup("", "", down), "t5", "", down},
	} {
		live, err := Herdrs{Core: test.core, TUI: test.tui}.AgentByID(context.Background(), test.id)
		if !errors.Is(err, test.err) || live.Source.Herdr != test.herdr || err == nil && (live.Source.PID != process || live.Source.Start == 0) {
			t.Errorf("%s = %+v, %v", name, live.Source, err)
		}
	}
}
