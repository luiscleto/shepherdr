package tickets

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/luiscleto/shepherdr/internal/shares"
)

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func openStore(t *testing.T, dir string) *Store {
	t.Helper()
	store, err := OpenStore(dir, quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func terminal(id string) *shares.Source {
	return &shares.Source{Herdr: "core", PaneID: id, TerminalID: "c:" + id, PID: 100, Start: 7, Place: "lantern", Tab: id, Agent: "claude-code"}
}

func text(value string) *string { return &value }

func decision(title string) Question {
	return Question{Title: text(title), Options: []string{"A. Day", "B. Night"}}
}

// must returns the ticket of a change that has to work.
func must(t *testing.T) func(Ticket, error) Ticket {
	return func(ticket Ticket, err error) Ticket {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return ticket
	}
}

func refused(t *testing.T, want Reason) func(Ticket, error) {
	return func(_ Ticket, err error) {
		t.Helper()
		var refusal *Refusal
		if !errors.As(err, &refusal) || refusal.Reason != want {
			t.Fatalf("error = %v, want a refusal for %s", err, want)
		}
	}
}

func whats(ticket Ticket) string {
	var list []string
	for _, entry := range ticket.Trail {
		list = append(list, string(entry.What))
	}
	return strings.Join(list, " ")
}

func TestOnlyTheAskerChangesOrWithdrawsItsQuestion(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	asker, other, outside := store.Agent(terminal("art")), store.Agent(terminal("engine")), store.Agent(nil)
	ticket := must(t)(asker.Ask(decision("Which harbour?")))
	if ticket.Number != 1 || ticket.State != ForYou || ticket.Project != "lantern" || !ticket.watching(*terminal("art")) {
		t.Fatalf("asked = %+v", ticket)
	}
	for _, agent := range []Agent{other, outside} {
		refused(t, NotAllowed)(agent.AskAgain(1, decision("Mine now")))
		refused(t, NotAllowed)(agent.Drop(1))
	}
	// A later terminal with the same IDs has another process.
	later := terminal("art")
	later.Start++
	refused(t, NotAllowed)(store.Agent(later).Drop(1))

	refused(t, Invalid)(asker.AskAgain(1, decision("Which harbour?")))
	changed := must(t)(asker.AskAgain(1, Question{Options: []string{"A. Dawn", "B. Dusk", "C. Noon"}}))
	if changed.Revision != 2 || changed.Title != "Which harbour?" || len(changed.Options) != 3 {
		t.Fatalf("changed = %+v", changed)
	}
	// The person answers what they saw, not what it became.
	refused(t, Stale)(store.Person().Answer(1, 1, Answer{Kind: Choice, Option: "A. Dawn"}))
	refused(t, Invalid)(store.Person().Answer(1, 2, Answer{Kind: Choice, Option: "A. Day"}))
	refused(t, Invalid)(store.Person().Answer(1, 2, Answer{Kind: Approved}))
	answered := must(t)(store.Person().Answer(1, 2, Answer{Kind: Choice, Option: "B. Dusk", Note: "Keep the moon."}))
	if answered.State != Finished || answered.Answer.Note != "Keep the moon." {
		t.Fatalf("answered = %+v", answered)
	}
	refused(t, AlreadyAnswered)(store.Person().Answer(1, 2, Answer{Kind: Choice, Option: "A. Dawn"}))
	refused(t, WrongState)(asker.AskAgain(1, decision("Again?")))
	refused(t, WrongState)(asker.Drop(1))
	if got := whats(answered); got != "asked watched question_changed answered" {
		t.Fatalf("trail = %s", got)
	}

	// Callers Outside Herdr can't be told apart, so they share a question.
	must(t)(outside.Ask(Question{Title: text("Outside"), Review: true}))
	refused(t, NotAllowed)(asker.Drop(2))
	if dropped := must(t)(store.Agent(nil).Drop(2)); dropped.State != Dropped {
		t.Fatalf("dropped = %+v", dropped)
	}
}

func TestAskingForChangesLetsTheAskerAskAgain(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	asker, person := store.Agent(terminal("art")), store.Person()
	must(t)(asker.Ask(Question{Title: text("Review the music"), Review: true}))
	refused(t, Invalid)(person.Answer(1, 1, Answer{Kind: Changes, Note: " \n"}))
	open := must(t)(person.Answer(1, 1, Answer{Kind: Changes, Note: "Slower"}))
	if open.State != Open {
		t.Fatalf("asking for changes left it %s", open.State)
	}
	again := must(t)(asker.AskAgain(1, Question{}))
	if again.State != ForYou || again.Answer != nil || again.Revision != 2 {
		t.Fatalf("asked again = %+v", again)
	}
	if kept := again.Trail[2].Answer; kept == nil || kept.Note != "Slower" {
		t.Fatalf("the trail lost the first answer: %+v", again.Trail)
	}
	must(t)(person.AssignToMe(1))
	if approved := must(t)(person.Answer(1, 2, Answer{Kind: Approved})); approved.State != Open {
		t.Fatalf("an approval with an assignee left it %s", approved.State)
	}
	refused(t, WrongState)(asker.AskAgain(1, Question{}))
	if done := must(t)(person.Finish(1)); done.State != Finished || done.Answer.Kind != Approved {
		t.Fatalf("finished = %+v", done)
	}
}

func TestAgentsAssignOnlyThemselvesAndThePerson(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	art, engine, outside, person := store.Agent(terminal("art")), store.Agent(terminal("engine")), store.Agent(nil), store.Person()
	must(t)(art.Ask(decision("Q")))
	refused(t, NotAllowed)(outside.Take(1))
	refused(t, NotAllowed)(engine.GiveUp(1))
	refused(t, NotAllowed)(engine.Start(1))
	taken := must(t)(engine.Take(1))
	if !taken.watching(*terminal("engine")) || taken.Assignee.Who.Terminal.Tab != "engine" {
		t.Fatalf("taken = %+v", taken)
	}
	for _, agent := range []Agent{art, outside} {
		refused(t, NotAllowed)(agent.GiveToPerson(1))
		refused(t, NotAllowed)(agent.GiveUp(1))
		refused(t, NotAllowed)(agent.Finish(1))
	}
	refused(t, NotAllowed)(art.Take(1))
	// Never while it is For you, even for the assignee or by the person.
	refused(t, WrongState)(engine.Start(1))
	refused(t, WrongState)(engine.Finish(1))
	refused(t, WrongState)(person.Finish(1))
	if open := must(t)(person.Answer(1, 1, Answer{Kind: Choice, Option: "A. Day"})); open.State != Open {
		t.Fatalf("answered with an assignee = %s", open.State)
	}
	must(t)(engine.Start(1))
	if given := must(t)(engine.GiveToPerson(1)); given.State != Open || given.Assignee.Who.Kind != ThePerson {
		t.Fatalf("given to the person = %+v", given)
	}
	refused(t, NotAllowed)(engine.Take(1))
	refused(t, NotAllowed)(engine.GiveUp(1))
	must(t)(person.Assign(1, *terminal("engine")))
	must(t)(engine.Start(1))
	finished := must(t)(engine.Finish(1))
	if finished.State != Finished || finished.Answer.Option != "A. Day" {
		t.Fatalf("finished = %+v", finished)
	}
	refused(t, WrongState)(person.AssignNobody(1))
	if got := whats(finished); got != "asked watched assigned watched answered started assigned assigned started finished" {
		t.Fatalf("trail = %s", got)
	}
}

func TestARemovedTerminalCantWatchAgain(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	art, engine, person := store.Agent(terminal("art")), store.Agent(terminal("engine")), store.Person()
	must(t)(art.Ask(decision("Q")))
	refused(t, NotAllowed)(store.Agent(nil).Watch(1))
	must(t)(engine.Watch(1))
	if twice := must(t)(engine.Watch(1)); len(twice.Watchers) != 2 {
		t.Fatalf("watchers = %+v", twice.Watchers)
	}
	must(t)(person.RemoveWatcher(1, terminal("engine").Handle()))
	refused(t, NotAllowed)(engine.Watch(1))
	// Taking the ticket doesn't add it back either.
	if taken := must(t)(engine.Take(1)); taken.watching(*terminal("engine")) {
		t.Fatal("a removed terminal watches again by taking the ticket")
	}
	if list, err := engine.Watching(); err != nil || len(list) != 0 {
		t.Fatalf("watching = %v %v", list, err)
	}
	must(t)(person.AddWatcher(1, *terminal("engine")))
	must(t)(engine.Unwatch(1))
	must(t)(engine.Watch(1))

	// When the terminal closes its watch ends, and the trail says so.
	store.dropClosed(func(source shares.Source) bool { return source.Tab == "engine" })
	after := must(t)(store.Get(1))
	last := after.Trail[len(after.Trail)-1]
	if after.watching(*terminal("engine")) || !after.watching(*terminal("art")) || last.What != WatcherClosed || last.Who.Kind != Shepherdr {
		t.Fatalf("after closing = %+v", after)
	}
}

func TestLimitsAndHostileText(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	art := store.Agent(terminal("art"))
	for _, title := range []string{"", "  ", "two\nlines", "\x1b[31mred", "abc\u202edef", "\u2066x", strings.Repeat("é", 121)} {
		refused(t, Invalid)(art.Ask(decision(title)))
	}
	for _, options := range [][]string{nil, {"one"}, {"a", "b", "c", "d", "e", "f"}, {"same", "same"}, {"ok", "no\u202e"}, {"ok", "a\rb"}, {"ok", strings.Repeat("x", 61)}} {
		refused(t, Invalid)(art.Ask(Question{Title: text("Q"), Options: options}))
	}
	refused(t, Invalid)(art.Ask(Question{Title: text("Q"), Review: true, Options: []string{"a", "b"}}))
	refused(t, Invalid)(art.Ask(Question{Title: text("Q"), Review: true, Body: text(strings.Repeat("x", maxText+1))}))
	ticket := must(t)(art.Ask(Question{Title: text(strings.Repeat("é", 120)), Review: true, Body: text("a\x1b]0;x\x07\r\n\u202e<b>$(rm)</b>\tz")}))
	if ticket.Body != "a]0;x\n<b>$(rm)</b>\tz" {
		t.Fatalf("body = %q", ticket.Body)
	}
	refused(t, Invalid)(art.Comment(1, "\x07 "))
	refused(t, Invalid)(art.Comment(1, strings.Repeat("x", maxText+1)))

	for range maxUnanswered - 1 {
		must(t)(art.Ask(decision("Q")))
	}
	refused(t, Full)(art.Ask(decision("One too many")))
	must(t)(store.Agent(terminal("engine")).Ask(decision("Another terminal may")))
	must(t)(art.Drop(2))
	must(t)(art.Ask(decision("Room again")))

	for index := range maxFiles {
		ticket = must(t)(art.LinkFile(1, shares.Record{ID: itoa(index), Name: "a.mp3", Size: 5}))
	}
	if ticket.Revision != 1+maxFiles || ticket.Files[0].Kind != shares.KindAudio {
		t.Fatalf("linked = %+v", ticket.Files[0])
	}
	refused(t, Full)(art.LinkFile(1, shares.Record{ID: "x", Name: "b"}))
	for index := range maxWatchers - 1 {
		must(t)(store.Agent(terminal("t" + itoa(index))).Watch(1))
	}
	refused(t, Full)(store.Agent(terminal("late")).Watch(1))
}

func TestTicketsSurviveRestartAndNumbersAreNeverReused(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tickets")
	store := openStore(t, dir)
	art, person := store.Agent(terminal("art")), store.Person()
	must(t)(art.Ask(decision("One")))
	must(t)(art.Ask(decision("Two")))
	must(t)(art.Comment(1, "kept"))
	must(t)(art.Ask(decision("Three")))
	if err := person.Delete(3); err != nil {
		t.Fatal(err)
	}
	refused(t, NotFound)(store.Get(3))
	if _, err := OpenStore(dir, quiet()); err == nil || !strings.Contains(err.Error(), "another Shepherdr") {
		t.Fatalf("a second store opened: %v", err)
	}
	before := must(t)(store.Get(1))
	store.Close()
	if _, err := art.Comment(1, "after closing"); err == nil {
		t.Fatal("a closed store kept a change")
	}
	for _, name := range []string{"1.json", lastName} {
		if info, err := os.Stat(filepath.Join(dir, name)); err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("%s mode = %v %v", name, info, err)
		}
	}
	// A write that stopped before its rename, and a file that can't be read.
	if err := os.WriteFile(filepath.Join(dir, temporary+"9"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "2.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	again := openStore(t, dir)
	if _, err := os.Stat(filepath.Join(dir, temporary+"9")); !os.IsNotExist(err) {
		t.Fatal("a temporary file stayed")
	}
	after := must(t)(again.Get(1))
	if whats(after) != whats(before) || after.Trail[2].Text != "kept" || !after.Trail[2].At.Equal(before.Trail[2].At) {
		t.Fatalf("after restart = %+v", after)
	}
	if _, err := again.Get(2); err == nil || !strings.Contains(err.Error(), "can't read #2") {
		t.Fatalf("damaged ticket = %v", err)
	}
	if next := must(t)(again.Agent(nil).Ask(decision("Four"))); next.Number != 4 {
		t.Fatalf("next number = %d", next.Number)
	}
}
