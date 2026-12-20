package tickets

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/luiscleto/shepherdr/internal/shares"
)

func TestWhatAListLeavesOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
		art, engine, person := store.Agent(terminal("art")), store.Agent(terminal("engine")), store.Person()
		must(t)(art.New(task("1 open"), ForNobody))
		must(t)(art.newTask(task("2 waits"), ForItself, nil, []int{1}))
		must(t)(art.newTask(task("3 started"), ForNobody, terminal("engine"), nil))
		must(t)(engine.Start(3))
		must(t)(art.Ask(decision("4 asks")))
		must(t)(art.Ask(ask("5 is saved only")))
		must(t)(person.Answer(5, 1, Answer{Kind: Approved}, ""))
		must(t)(engine.New(task("6 dropped, and not art's"), ForThePerson))
		must(t)(person.Drop(6))
		must(t)(engine.New(task("7 for you"), ForThePerson))
		check := func(want string, hidden int, request Request) {
			t.Helper()
			list, left, err := art.List(request)
			var got []string
			for _, ticket := range list {
				got = append(got, itoa(ticket.Number))
			}
			if err != nil || strings.Join(got, " ") != want || left != hidden {
				t.Errorf("%+v = %v and %d hidden, %v, want %s and %d", request, got, left, err, want, hidden)
			}
		}
		check("1 2 3 4 7", 2, Request{})
		check("1 2 3 4 5 6 7", 0, Request{Filter: Filter{All: true}})
		check("1 7", 0, Request{Filter: Filter{Ready: true}})
		check("3 4", 0, Request{Filter: Filter{States: []string{"started", "for-you"}}})
		check("5 6", 0, Request{Filter: Filter{States: []string{"finished", "dropped"}}})
		check("", 0, Request{Filter: Filter{States: []string{"paused"}}})
		check("2", 0, Request{Filter: Filter{Assignee: "me"}})
		check("7", 1, Request{Filter: Filter{Assignee: "you"}})
		check("1 4", 1, Request{Filter: Filter{Assignee: "none"}})
		check("3", 0, Request{Filter: Filter{Assignee: "engine"}})
		check("4", 0, Request{Filter: Filter{Kind: Decision}})
		check("", 1, Request{Filter: Filter{Kind: Review}})
		check("1", 0, Request{Filter: Filter{Kind: Task, Ready: true, Assignee: "none"}})
		check("1 2 3 4 5", 0, Request{Watching: true})
		time.Sleep(watchingOver - time.Second)
		check("1 2 3 4 5", 0, Request{Watching: true})
		time.Sleep(time.Second)
		check("1 2 3 4", 1, Request{Watching: true})
		check("5", 0, Request{Watching: true, Filter: Filter{States: []string{"finished"}}})
		for _, bad := range []Filter{{States: []string{"open", "for_you"}}, {Kind: "bug"}, {Assignee: "lantern / art"}} {
			if _, _, err := art.List(Request{Filter: bad}); err == nil {
				t.Errorf("%+v was taken", bad)
			}
		}
		if _, _, err := store.Agent(nil).List(Request{Filter: Filter{Assignee: "me"}}); err == nil {
			t.Error("me is nobody Outside Herdr")
		}
	})
}

func TestTheListSaysHowManyItLeavesOut(t *testing.T) {
	s := serve(t)
	for number := range 2 {
		s.ticket("art", "new", "--title", "T")
		s.ticket("art", "drop", itoa(number+1))
		want := "No unfinished tickets.\n1 finished or dropped ticket isn't listed. Add --all to list it.\n"
		if number == 1 {
			want = "No unfinished tickets.\n2 finished or dropped tickets aren't listed. Add --all to list them.\n"
		}
		if out, _, code := s.ticket("art", "list"); code != 0 || out != want {
			t.Fatalf("list = %q", out)
		}
	}
	if out, _, _ := s.ticket("", "list", "--json"); out != `{"tickets":[],"hidden":2}`+"\n" {
		t.Fatalf("list --json = %s", out)
	}
	if out, _, _ := s.ticket("", "list", "--kind", "task", "--state", "open"); out != "No such tickets.\n" {
		t.Fatalf("no such = %q", out)
	}
}

func TestLinkingAFileThatIsAlreadyShared(t *testing.T) {
	s := serve(t)
	dir := t.TempDir()
	for _, name := range []string{"a.png", "b’ by the person.md", "secret.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
		var out, errOut strings.Builder
		if code := shares.RunShare([]string{"-socket", s.socket, filepath.Join(dir, name)}, &out, &errOut, s.environment("engine")); code != 0 || !strings.Contains(out.String(), "\n  ID "+s.files.List()[len(s.files.List())-1].ID+"\n") {
			t.Fatalf("share = %s%s", out.String(), errOut.String())
		}
	}
	files := s.files.List()
	a, b, secret := files[0].ID, files[1].ID, files[2].ID
	s.ticket("art", "new", "--title", "One")
	s.ticket("art", "new", "--title", "Two")

	out, errOut, code := s.ticket("art", "link", "1", a, "https://host.example/#shared="+b, a)
	if code != 0 || out != "\"a.png\" is linked to #1.\n\"b' by the person.md\" is linked to #1.\n" {
		t.Fatalf("link = %d %s%s", code, out, errOut)
	}
	one := must(t)(s.store.Get(1))
	if len(one.Files) != 2 || whats(one) != "created watched file_linked file_linked" || one.Revision != 3 || !one.Files[0].By.is(terminalWho(*terminal("art"))) {
		t.Fatalf("linked = %+v %s", one.Files, whats(one))
	}
	// Again changes nothing, and it goes on another ticket too.
	s.ticket("engine", "link", "1", b)
	s.ticket("engine", "link", "2", a)
	if again, two := must(t)(s.store.Get(1)), must(t)(s.store.Get(2)); len(again.Trail) != len(one.Trail) || len(two.Files) != 1 {
		t.Fatalf("again = %s, two = %+v", whats(again), two.Files)
	}
	if got := s.files.List(); len(got) != 3 {
		t.Fatalf("%d files are kept", len(got))
	}

	// Whatever isn't the ID of a kept file gets one answer, and nothing of the
	// others is linked.
	if _, _, err := s.files.Delete([]string{secret}); err != nil {
		t.Fatal(err)
	}
	for _, wrong := range []string{secret, strings.Repeat("0", 32), a[:31], strings.ToUpper(a) + "x", "a.png", "../" + a, "", "*", "https://host.example/#shared=" + secret} {
		before := must(t)(s.store.Get(2))
		out, errOut, code := s.ticket("art", "link", "2", b, wrong)
		if code != 1 || out != "" || errOut != "There's no shared file with that ID.\n" {
			t.Errorf("%q = %d %q %q", wrong, code, out, errOut)
		}
		if after := must(t)(s.store.Get(2)); len(after.Files) != len(before.Files) {
			t.Errorf("%q linked something", wrong)
		}
	}

	// The most files a ticket can have.
	var ids []string
	for number := range maxFiles {
		name := filepath.Join(dir, fmt.Sprint(number, ".txt"))
		if err := os.WriteFile(name, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		var none strings.Builder
		shares.RunShare([]string{"-socket", s.socket, name}, &none, &none, s.environment("art"))
	}
	for _, file := range s.files.List()[2:] {
		ids = append(ids, file.ID)
	}
	if _, errOut, code := s.ticket("art", append([]string{"link", "2"}, ids...)...); code != 1 || !strings.Contains(errOut, "at most 20 files") {
		t.Fatalf("too many = %d %s", code, errOut)
	}
	if two := must(t)(s.store.Get(2)); len(two.Files) != 1 {
		t.Fatalf("some were linked: %d", len(two.Files))
	}
	if _, errOut, code := s.ticket("art", append([]string{"link", "2"}, ids[1:]...)...); code != 0 {
		t.Fatalf("the most = %s", errOut)
	}
}

// Nothing an agent can send lists shared files, or says more about one than the
// ticket it is on.
func TestAgentsStillCantListReadOrDeleteSharedFiles(t *testing.T) {
	s := serve(t)
	name := filepath.Join(t.TempDir(), "private-name.txt")
	if err := os.WriteFile(name, []byte("private bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	var none strings.Builder
	shares.RunShare([]string{"-socket", s.socket, name}, &none, &none, s.environment("engine"))
	id := s.files.List()[0].ID
	s.ticket("art", "new", "--title", "One")
	for _, op := range []string{"files", "shared", "read", "open", "get", "unlink", "delete", "delete-file", "list", "show", "agents", "projects", "wait", "link"} {
		line, err := shares.SendTicket(s.socket, s.environment("art"), map[string]any{"op": op, "number": 1, "numbers": []int{1}, "change": false, "files": []string{id[:31], id}})
		if err != nil || strings.Contains(string(line), "private") || strings.Contains(string(line), id) {
			t.Errorf("%s = %s %v", op, line, err)
		}
	}
	line, err := shares.SendTicket(s.socket, s.environment("art"), Request{Op: "link", Number: 1, Files: []string{id}})
	var linked Response
	if err != nil || json.Unmarshal(line, &linked) != nil || len(linked.Ticket.Files) != 1 || strings.Contains(string(line), "private bytes") {
		t.Fatalf("link = %s", line)
	}
	if !s.files.Has(id) {
		t.Fatal("the file is gone")
	}
}
