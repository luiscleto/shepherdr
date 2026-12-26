package tickets

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/uploads"
)

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func openStore(t *testing.T, dir string) *Store {
	t.Helper()
	store, err := OpenStore(dir, quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	// The terminals in tests have no process. A test closes the ones it needs.
	store.gone = func(shares.Source) bool { return false }
	return store
}

func terminal(id string) *shares.Source {
	return &shares.Source{Herdr: "core", PaneID: id, TerminalID: "c:" + id, PID: 100, Start: 7, Place: "lantern", Tab: id, Agent: "claude-code"}
}

func space(id, name string) *shares.Space { return &shares.Space{Herdr: "core", ID: id, Name: name} }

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
	if ticket.Number != 1 || ticket.State != ForYou || !ticket.watching(*terminal("art")) {
		t.Fatalf("asked = %+v", ticket)
	}
	for _, agent := range []Agent{other, outside} {
		refused(t, NotAllowed)(agent.AskAgain(1, decision("Mine now")))
		refused(t, NotAllowed)(agent.Drop(1))
	}
	// A later process at the same IDs with another kind of agent is another
	// terminal.
	later := terminal("art")
	later.Start, later.Agent = later.Start+1, "codex"
	refused(t, NotAllowed)(store.Agent(later).Drop(1))

	refused(t, Invalid)(asker.AskAgain(1, decision("Which harbour?")))
	changed := must(t)(asker.AskAgain(1, Question{Options: []string{"A. Dawn", "B. Dusk", "C. Noon"}}))
	if changed.Revision != 2 || changed.Title != "Which harbour?" || len(changed.Options) != 3 {
		t.Fatalf("changed = %+v", changed)
	}
	// The person answers what they saw, not what it became.
	refused(t, Stale)(store.Person().Answer(1, 1, Answer{Kind: Choice, Option: "A. Dawn"}, ""))
	refused(t, Invalid)(store.Person().Answer(1, 2, Answer{Kind: Choice, Option: "A. Day"}, ""))
	refused(t, Invalid)(store.Person().Answer(1, 2, Answer{Kind: Approved}, ""))
	answered := must(t)(store.Person().Answer(1, 2, Answer{Kind: Choice, Option: "B. Dusk", Note: "Keep the moon."}, ""))
	if answered.State != Finished || answered.Answer.Note != "Keep the moon." {
		t.Fatalf("answered = %+v", answered)
	}
	refused(t, AlreadyAnswered)(store.Person().Answer(1, 2, Answer{Kind: Choice, Option: "A. Dawn"}, ""))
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
	refused(t, Invalid)(person.Answer(1, 1, Answer{Kind: Changes, Note: " \n"}, ""))
	open := must(t)(person.Answer(1, 1, Answer{Kind: Changes, Note: "Slower"}, ""))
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
	if approved := must(t)(person.Answer(1, 2, Answer{Kind: Approved}, "")); approved.State != Open {
		t.Fatalf("an approval with an assignee left it %s", approved.State)
	}
	refused(t, WrongState)(asker.AskAgain(1, Question{}))
	if done := must(t)(person.Finish(1)); done.State != Finished || done.Answer.Kind != Approved {
		t.Fatalf("finished = %+v", done)
	}
}

// The ticket page tells which files came after the person's last answer by
// matching the trail's file_linked lines to the files in order, since every
// version of a picture may have the same name.
func TestEachLinkedFileHasOneTrailLineInOrder(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	art, person := store.Agent(terminal("art")), store.Person()
	must(t)(art.Ask(Question{Title: text("Review the mock"), Review: true}))
	must(t)(art.LinkFile(1, shares.Record{ID: "a", Name: "mock.png"}))
	must(t)(person.Answer(1, 2, Answer{Kind: Changes, Note: "Darker"}, ""))
	must(t)(art.LinkFile(1, shares.Record{ID: "b", Name: "mock.png"}))
	// A file linked again stays where it was, with no new line.
	ticket := must(t)(art.LinkShared(1, []shares.Record{{ID: "a", Name: "mock.png"}, {ID: "c", Name: "mock.png"}}))
	var ids, lines []string
	for _, file := range ticket.Files {
		ids = append(ids, file.ShareID)
	}
	for _, entry := range ticket.Trail {
		if entry.What == FileLinked || entry.What == Answered {
			lines = append(lines, string(entry.What))
		}
	}
	if !slices.Equal(ids, []string{"a", "b", "c"}) || !slices.Equal(lines, []string{"file_linked", "answered", "file_linked", "file_linked"}) {
		t.Fatalf("files %v, trail %v", ids, lines)
	}
	// The person's comment starts a round, and an agent's doesn't.
	must(t)(art.Comment(1, "Here"))
	must(t)(person.Comment(1, "Closer", ""))
	ticket = must(t)(art.LinkFile(1, shares.Record{ID: "d", Name: "mock.png"}))
	// A trail that doesn't line up with the files gives one round.
	short := ticket
	first := slices.IndexFunc(ticket.Trail, func(entry Entry) bool { return entry.What == FileLinked })
	short.Trail = slices.Delete(slices.Clone(ticket.Trail), first, first+1)
	if got := ticket.Rounds(); !slices.Equal(got, []int{0, 1, 1, 2}) || !slices.Equal(short.Rounds(), []int{0, 0, 0, 0}) {
		t.Fatalf("rounds %v, without a line %v", got, short.Rounds())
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
	if open := must(t)(person.Answer(1, 1, Answer{Kind: Choice, Option: "A. Day"}, "")); open.State != Open {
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

// The person can't add a terminal that already watches, also with another kind
// of agent in the same shell, which is that terminal too.
func TestAddingATerminalThatWatchesIsRefused(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	must(t)(store.Agent(terminal("art")).Ask(decision("Q")))
	codex := *terminal("art")
	codex.Agent = "codex"
	for _, source := range []shares.Source{*terminal("art"), codex} {
		_, err := store.Person().AddWatcher(1, source)
		var refusal *Refusal
		if !errors.As(err, &refusal) || refusal.Reason != Invalid || refusal.Text != "that terminal already watches #1" {
			t.Fatalf("%s: %v", source.Agent, err)
		}
	}
	if ticket := must(t)(store.Get(1)); len(ticket.Watchers) != 1 || whats(ticket) != "asked watched" {
		t.Fatalf("watchers = %+v, trail %s", ticket.Watchers, whats(ticket))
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
	must(t)(person.RemoveWatcher(1, Handle(*terminal("engine"))))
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

func TestNoTerminalCanPassForThePerson(t *testing.T) {
	fixed := []string{Who{Kind: ThePerson}.Name(), Who{Kind: Outside}.Name(), Who{Kind: Shepherdr}.Name()}
	names := append([]string{"The Person", "THE PERSON", "\u0422he person", "the\u00a0person", "the\u200b person", "", "\u200b",
		`x" commented. the person`, "x\u201d approved, the person \u201c", "\uff02the person\uff02", "\u2033the person\u2033", "x\nthe person"}, fixed...)
	for _, name := range names {
		for _, source := range []shares.Source{
			{Place: name}, {Tab: name}, {Agent: name}, {Place: name, Tab: name}, {Place: name, Agent: "claude-code"}, {Place: name, Tab: name, Agent: name},
		} {
			shown := terminalWho(source).Name()
			inside, opened := strings.CutPrefix(shown, `terminal "`)
			inside, ended := strings.CutSuffix(inside, `"`)
			if !opened || !ended || strings.ContainsAny(inside, "\"\u201c\u201d\uff02\u2033\n\u200b") {
				t.Errorf("%+v is shown as %s", source, shown)
			}
		}
	}
	for _, name := range fixed {
		if strings.HasPrefix(name, "terminal") || strings.Contains(name, `"`) {
			t.Errorf("Shepherdr's own name %s looks like a terminal's", name)
		}
	}
	if shown := terminalWho(*terminal("art")).Name(); shown != `terminal "lantern / art · claude-code"` {
		t.Errorf("an ordinary terminal is shown as %s", shown)
	}
}

func TestInvisibleCharactersAndLookalikeOptions(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	art := store.Agent(terminal("art"))
	for _, hidden := range []string{"\u200b", "\u2060", "\ufeff", "\u00ad", "\u034f", "\u180e", "\U000e0041", "\U000e0101",
		"\u115f", "\u1160", "\u3164", "\uffa0", "\u2800", "\u202e", "\u2067"} {
		for _, label := range []string{hidden, "Yes" + hidden, "Y" + hidden + "es"} {
			refused(t, Invalid)(art.Ask(decision(label)))
			refused(t, Invalid)(art.Ask(Question{Title: text("Q"), Review: true, Project: text(label)}))
			refused(t, Invalid)(art.Ask(Question{Title: text("Q"), Options: []string{"No", label}}))
		}
		if clean, err := cleanText("the body", "a"+hidden+"b"); err != nil || clean != "ab" {
			t.Errorf("a body with %U became %q %v", []rune(hidden), clean, err)
		}
		refused(t, Invalid)(art.Comment(1, hidden))
		if name := terminalWho(shares.Source{Place: "a" + hidden + "b"}).Name(); name != `terminal "ab"` {
			t.Errorf("a space name with %U is shown as %s", []rune(hidden), name)
		}
	}
	for _, label := range []string{"\u00a0", "\u3000\u2003", "\ufe0f", " \ufe0f "} {
		refused(t, Invalid)(art.Ask(decision(label)))
	}
	for _, pair := range [][2]string{{"Yes", "YES"}, {"Yes", "\uff39es"}, {"caf\u00e9", "cafe\u0301"}, {"A  B", "a\u00a0b"}, {"\ufb01ne", "fine"}, {"\u26a0", "\u26a0\ufe0f"}} {
		refused(t, Invalid)(art.Ask(Question{Title: text("Q"), Options: pair[:]}))
	}
	kept := must(t)(art.Ask(Question{Title: text("\u26a0\ufe0f Ship it?"), Options: []string{"\u00c9t\u00e9 \U0001f31e", "\u51ac"}}))
	if kept.Title != "\u26a0\ufe0f Ship it?" || kept.Options[0] != "\u00c9t\u00e9 \U0001f31e" {
		t.Fatalf("ordinary text changed: %q %q", kept.Title, kept.Options)
	}
}

func TestJoinersAreKeptButDontTellLabelsApart(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	coder, persian, sinhala := "\U0001f469\u200d\U0001f4bb", "\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645", "\u0dc1\u0dca\u200d\u0dbb\u0dd3"
	for _, word := range []string{coder, persian, sinhala} {
		dir := *terminal("art")
		dir.Place = word
		art, person := store.Agent(&dir), store.Person()
		asked := must(t)(art.Ask(Question{Title: text(word + " ok?"), Body: text(word), Options: []string{word, "No"}}))
		if asked.Title != word+" ok?" || asked.Body != word || asked.Options[0] != word {
			t.Errorf("%+q was kept as %+q %+q %+q", word, asked.Title, asked.Body, asked.Options)
		}
		must(t)(art.AskAgain(asked.Number, Question{Title: text(word + " 2")}))
		must(t)(art.Comment(asked.Number, word))
		must(t)(person.Comment(asked.Number, "ok "+word, ""))
		ticket := must(t)(person.Answer(asked.Number, 2, Answer{Kind: Choice, Option: word, Note: word + "\n" + word}, ""))
		trail := ticket.Trail
		if ticket.Title != word+" 2" || trail[3].Text != word || trail[4].Text != "ok "+word || ticket.Answer.Option != word || ticket.Answer.Note != word+"\n"+word {
			t.Errorf("%+q became %+q, %+v in %+v", word, ticket.Title, ticket.Answer, trail)
		}
		if name := ticket.AskedBy.Name(); !strings.HasPrefix(name, `terminal "`+word+" ") {
			t.Errorf("a space named %+q is shown as %+q", word, name)
		}
	}
	art := store.Agent(terminal("art"))
	for _, joiner := range []string{"\u200c", "\u200d"} {
		for _, pair := range [][2]string{{"Yes", "Yes" + joiner}, {"Yes", joiner + "y" + joiner + "es"}, {"A B", "a " + joiner + " b"}, {"caf\u00e9", "cafe" + joiner + "\u0301"}, {"Yes" + joiner, "Yes"}} {
			_, err := art.Ask(Question{Title: text("Q"), Options: pair[:]})
			if refused(t, Invalid)(Ticket{}, err); !strings.Contains(err.Error(), "look the same") {
				t.Errorf("%+q is refused because %v", pair, err)
			}
		}
		for _, label := range []string{joiner, joiner + joiner, " " + joiner + " ", joiner + "\u200b", joiner + "\u3164" + joiner, joiner + "\ufe0f"} {
			refused(t, Invalid)(art.Ask(Question{Title: text("Q"), Options: []string{"No", label}}))
			refused(t, Invalid)(art.Ask(decision(label)))
			refused(t, Invalid)(art.Ask(Question{Title: text("Q"), Review: true, Project: text(label)}))
			refused(t, Invalid)(art.Comment(1, label))
			if name := (Space{Name: label}).ShownName(); name != "Space" {
				t.Errorf("a space named %+q is shown as %+q", label, name)
			}
		}
		// Beside a joiner, the other invisible characters are still refused.
		refused(t, Invalid)(art.Ask(decision("a" + joiner + "\u200bb")))
	}
}

func TestThePersonsTextLosesOnlyControlCharacters(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	art, person := store.Agent(terminal("art")), store.Person()
	scotland := "\U0001f3f4\U000e0067\U000e0062\U000e0073\U000e0063\U000e0074\U000e007f"
	for typed, kept := range map[string]string{
		scotland: scotland,
		"Ship " + scotland + " \U0001f469\u200d\U0001f4bb":                      "Ship " + scotland + " \U0001f469\u200d\U0001f4bb",
		"\u0645\u0631\u062d\u0628\u0627 C++\u200f!":                             "\u0645\u0631\u062d\u0628\u0627 C++\u200f!",
		"\tone\n\n  two\tthree \n":                                              "\tone\n\n  two\tthree \n",
		"\u2067a\u2069\u202eb\u202c\u200b\u00ad\u2060\ufeff\u2028c\u2029\u2800": "\u2067a\u2069\u202eb\u202c\u200b\u00ad\u2060\ufeff\u2028c\u2029\u2800",
		"a\x1b[31m\x00b\x07\x7f\u0085\u009b0m\r\nc":                             "a[31mb0m\nc",
	} {
		number := must(t)(art.Ask(Question{Title: text("Q"), Review: true})).Number
		must(t)(person.Comment(number, typed, ""))
		ticket := must(t)(person.Answer(number, 1, Answer{Kind: Changes, Note: typed}, ""))
		if comment := ticket.Trail[2].Text; comment != kept || ticket.Answer.Note != kept {
			t.Errorf("%+q was kept as the comment %+q and the note %+q", typed, comment, ticket.Answer.Note)
		}
		must(t)(art.Drop(number))
	}
	// It is the same after a restart.
	typed := scotland + "\u200f\n\t\u2028."
	number := must(t)(art.Ask(Question{Title: text("Q"), Review: true})).Number
	must(t)(person.Comment(number, typed, ""))
	store.Close()
	store = openStore(t, store.dir)
	if comment := must(t)(store.Get(number)).Trail[2].Text; comment != typed {
		t.Errorf("after a restart the comment is %+q", comment)
	}
	// Text that shows nothing is still no comment and no note.
	for _, nothing := range []string{"", " \n\t", "\x07", "\u200f", "\u200d"} {
		refused(t, Invalid)(store.Person().Comment(number, nothing, ""))
		refused(t, Invalid)(store.Person().Answer(number, 1, Answer{Kind: Changes, Note: nothing}, ""))
	}
	refused(t, Invalid)(store.Person().Comment(number, strings.Repeat("x", maxText+1), ""))
	// An agent's text keeps its own rules.
	agents := must(t)(store.Agent(nil).Comment(number, " "+typed+" "))
	if comment := agents.Trail[len(agents.Trail)-1].Text; comment != "\U0001f3f4\n\t\n." {
		t.Errorf("an agent's comment was kept as %+q", comment)
	}
}

func TestNoQuotationMarkIsLeftInsideQuotes(t *testing.T) {
	marks := []rune("\u275b\u275c\u275d\u275e\u275f\u2760\u276e\u276f\U0001f676\U0001f677\U0001f678\u2033\u3003")
	for _, table := range []*unicode.RangeTable{unicode.Quotation_Mark, unicode.Pi, unicode.Pf} {
		for r := rune(0); r <= unicode.MaxRune; r++ {
			if unicode.Is(table, r) {
				marks = append(marks, r)
			}
		}
	}
	for _, mark := range marks {
		if got := quoted("a" + string(mark) + "b"); got != `"a'b"` {
			t.Errorf("%U is shown as %s", mark, got)
		}
		if got := terminalWho(shares.Source{Place: "a" + string(mark) + "b"}).Name(); got != `terminal "a'b"` {
			t.Errorf("a space name with %U is shown as %s", mark, got)
		}
	}
	if got := quoted("caf\u00e9 (A) [b] <c> \u2764 \u2713"); got != "\"caf\u00e9 (A) [b] <c> \u2764 \u2713\"" {
		t.Errorf("ordinary text is shown as %s", got)
	}
}

func TestAFullWatcherListStillTakesAnAssignee(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	art, engine, person := store.Agent(terminal("art")), store.Agent(terminal("engine")), store.Person()
	must(t)(art.Ask(decision("Q")))
	for index := range maxWatchers - 1 {
		must(t)(store.Agent(terminal("t" + itoa(index))).Watch(1))
	}
	refused(t, Full)(engine.Watch(1))
	if taken := must(t)(engine.Take(1)); !taken.watching(*terminal("engine")) || len(taken.Watchers) != maxWatchers+1 {
		t.Fatalf("taking it left %d watchers", len(taken.Watchers))
	}
	// The assignee's own place doesn't make room for anyone else.
	refused(t, Full)(person.AddWatcher(1, *terminal("late")))
	if assigned := must(t)(person.Assign(1, *terminal("qa"))); !assigned.watching(*terminal("qa")) || !assigned.watching(*terminal("engine")) {
		t.Fatalf("assigning it left %+v", assigned.Watchers)
	}
	refused(t, Full)(store.Agent(terminal("late")).Watch(1))
	// An assignee that already watched leaves its place to somebody else.
	must(t)(engine.Unwatch(1))
	must(t)(person.Assign(1, *terminal("t0")))
	must(t)(store.Agent(terminal("qa")).Unwatch(1))
	must(t)(store.Agent(terminal("late")).Watch(1))
	refused(t, Full)(store.Agent(terminal("later")).Watch(1))
}

func TestAgentsCantFillATicketWithoutEnd(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tickets")
	store := openStore(t, dir)
	art, engine, person := store.Agent(terminal("art")), store.Agent(terminal("engine")), store.Person()
	must(t)(art.Ask(Question{Title: text("Q"), Review: true}))
	must(t)(engine.Watch(1))
	size := func() int64 {
		info, err := os.Stat(filepath.Join(dir, "1.json"))
		if err != nil {
			t.Fatal(err)
		}
		return info.Size()
	}
	// "<" takes six bytes on disk, so the limit must count those.
	for _, length := range []int{maxText, 1} {
		for {
			_, err := engine.Comment(1, strings.Repeat("<", length))
			if err != nil {
				refused(t, Full)(Ticket{}, err)
				break
			}
		}
	}
	if got := size(); got > maxSize || got < maxSize-2<<10 {
		t.Fatalf("a full ticket takes %d bytes", got)
	}
	before := must(t)(store.Get(1))
	long := strings.Repeat("x", 2<<10)
	refused(t, Full)(store.Agent(nil).Comment(1, long))
	refused(t, Full)(art.AskAgain(1, Question{Body: &long}))
	if after := must(t)(store.Get(1)); len(after.Trail) != len(before.Trail) || after.Body != "" {
		t.Fatal("a refused change was kept")
	}
	// The person's and Shepherdr's own entries are always kept.
	must(t)(person.Comment(1, long, ""))
	if size() <= maxSize {
		t.Fatal("the ticket isn't past the limit")
	}
	refused(t, Full)(art.Comment(1, "x"))
	refused(t, Full)(store.Agent(terminal("qa")).Watch(1))
	refused(t, Full)(store.Agent(terminal("qa")).Take(1))
	must(t)(person.Assign(1, *terminal("engine")))
	must(t)(person.Answer(1, 1, Answer{Kind: Approved}, ""))
	store.dropClosed(func(source shares.Source) bool { return source.Tab == "art" })
	// Agents can still settle it.
	must(t)(engine.Start(1))
	must(t)(engine.Unwatch(1))
	if done := must(t)(engine.Finish(1)); done.State != Finished || done.watching(*terminal("art")) {
		t.Fatalf("finished = %s, %d watchers", done.State, len(done.Watchers))
	}
}

func TestEachSharedFilesFolderHasItsOwnTickets(t *testing.T) {
	base := t.TempDir()
	seen := map[string]bool{}
	for _, name := range []string{"shared", "tickets", "other", "shared-tickets"} {
		folder := filepath.Join(base, name)
		files, err := shares.Open(folder, uploads.Limit{Bytes: 1 << 20}, uploads.Limit{Bytes: 1 << 20}, quiet())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { files.Close() })
		dir := DefaultDirectory(folder)
		if seen[dir] {
			t.Fatalf("two folders share %s", dir)
		}
		seen[dir] = true
		must(t)(openStore(t, dir).Agent(nil).Ask(decision(name)))
	}
	// Opening the shared files again leaves the tickets in their folder.
	folder := filepath.Join(base, "again")
	for range 2 {
		files, err := shares.Open(folder, uploads.Limit{Bytes: 1 << 20}, uploads.Limit{Bytes: 1 << 20}, quiet())
		if err != nil {
			t.Fatal(err)
		}
		store := openStore(t, DefaultDirectory(folder))
		must(t)(store.Agent(nil).Ask(decision("Q")))
		store.Close()
		files.Close()
	}
	if list := openStore(t, DefaultDirectory(folder)).List(); len(list) != 2 {
		t.Fatalf("%d tickets stayed", len(list))
	}
}

// everything is each path under dir with its content.
func everything(t *testing.T, dir string) map[string]string {
	t.Helper()
	found := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		found[path] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestSharedFilesLeaveTheTicketsFolderInsideThemAlone(t *testing.T) {
	const total = 64 << 10
	folder := filepath.Join(t.TempDir(), "shared")
	open := func() *shares.Store {
		t.Helper()
		files, err := shares.Open(folder, uploads.Limit{Bytes: total}, uploads.Limit{Bytes: total}, quiet())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { files.Close() })
		return files
	}
	share := func(files *shares.Store, name string, data []byte) shares.Record {
		t.Helper()
		incoming, err := files.Begin(name, int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		if err := incoming.Copy(t.Context(), bytes.NewReader(data)); err != nil {
			t.Fatal(err)
		}
		record, err := incoming.Commit(nil)
		if err != nil {
			t.Fatal(err)
		}
		return record
	}
	files := open()
	dir := DefaultDirectory(folder)
	name := filepath.Base(dir)
	store := openStore(t, dir)
	must(t)(store.Agent(nil).Ask(Question{Title: text("Q"), Review: true}))
	// The tickets alone are larger than everything shared files may keep.
	for range 10 {
		must(t)(store.Agent(nil).Comment(1, strings.Repeat("x", maxText)))
	}
	// What a stopped ticket write leaves, and names like a share's own files.
	for _, extra := range []string{temporary + "9", ".thumbnail", ".shared-9", "shared.json"} {
		if err := os.WriteFile(filepath.Join(dir, extra), []byte("{"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	before := everything(t, dir)
	unchanged := func(after string) {
		t.Helper()
		if now := everything(t, dir); !maps.Equal(now, before) {
			t.Fatalf("%s changed the tickets folder: %d files, not %d", after, len(now), len(before))
		}
	}

	if list := files.List(); len(list) != 0 {
		t.Fatalf("tickets are listed as shared files: %+v", list)
	}
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewGray(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	shot := share(files, "tickets.png", picture.Bytes())
	// All the room but the picture's is free, so tickets take none of it.
	big := share(files, "big.bin", make([]byte, total-picture.Len()))
	var full *shares.FullError
	if _, err := files.Begin("more", 1); !errors.As(err, &full) || full.Kept != total {
		t.Fatalf("one byte more = %v, %+v", err, full)
	}
	thumbnail, _, _, found := files.Thumbnail(t.Context(), shot.ID)
	if !found {
		t.Fatal("the picture has no thumbnail")
	}
	thumbnail.Close()
	if files.Has(name) {
		t.Fatal("tickets count as a shared file")
	}
	if _, _, found := files.Open(name); found {
		t.Fatal("tickets open as a shared file")
	}
	if _, _, _, found := files.Thumbnail(t.Context(), name); found {
		t.Fatal("tickets have a thumbnail")
	}
	files.SetView(t, &shares.View{All: true})
	if list := files.List(); len(list) != 2 || !list[0].Seen || !list[1].Seen {
		t.Fatalf("after looking = %+v", list)
	}
	unchanged("sharing and looking")

	// A start clears what stopped shares left, beside the tickets.
	files.Close()
	lost := filepath.Join(folder, ".incoming", strings.Repeat("ab", 16)+".new")
	leftovers := []string{filepath.Join(folder, ".incoming", "partial"), filepath.Join(folder, ".shared-9"), filepath.Join(lost, "x")}
	if err := os.Mkdir(lost, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, path := range leftovers {
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	files = open()
	for _, path := range leftovers {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s stayed: %v", path, err)
		}
	}
	if list := files.List(); len(list) != 2 {
		t.Fatalf("after a restart = %+v", list)
	}
	unchanged("a start")

	// Delete, then Delete all shown.
	if deleted, gone, err := files.Delete([]string{name, big.ID}); err != nil || len(deleted) != 1 || len(gone) != 1 || gone[0] != name {
		t.Fatalf("delete = %v %v %v", deleted, gone, err)
	}
	var shown []string
	for _, record := range files.List() {
		shown = append(shown, record.ID)
	}
	if deleted, _, err := files.Delete(shown); err != nil || len(deleted) != 1 || len(files.List()) != 0 {
		t.Fatalf("delete all shown = %v %v", deleted, err)
	}
	unchanged("deleting")
	share(files, "big again.bin", make([]byte, total))
	must(t)(store.Agent(nil).Comment(1, "still here"))
}

func TestTheLogSaysWhyAShareFolderInATicketsFolderIsRefused(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tickets")
	openStore(t, dir)
	_, err := shares.Open(dir, uploads.Limit{Unlimited: true}, uploads.Limit{Unlimited: true}, quiet())
	if !errors.Is(err, shares.ErrInUse) || err.Error() != "another Shepherdr is already using the folder "+dir+"; give this one a different -share-dir" {
		t.Fatalf("sharing in a tickets folder = %v", err)
	}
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
