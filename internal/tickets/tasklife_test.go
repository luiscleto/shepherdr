package tickets

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/luiscleto/shepherdr/internal/shares"
)

func review(body string) Question { return Question{Review: true, Body: text(body)} }

// startedTask is ticket 1, created by engine and started by art.
func startedTask(t *testing.T, store *Store) (art, engine Agent) {
	t.Helper()
	art, engine = store.Agent(terminal("art")), store.Agent(terminal("engine"))
	must(t)(engine.New(Question{Title: text("Draw"), Body: text("Boats.")}, ForNobody))
	must(t)(art.Take(1))
	must(t)(art.Start(1))
	return art, engine
}

func TestTheReviewOfATask(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tickets")
	store := openStore(t, dir)
	art, engine := startedTask(t, store)
	person := store.Person()

	asked := must(t)(art.AskAgain(1, review("Look at the sail.")))
	if asked.State != ForYou || asked.Kind != Task || asked.Revision != 2 || asked.Title != "Draw" || asked.Body != "Boats." ||
		asked.Review == nil || asked.Review.Text != "Look at the sail." || !asked.AnswersTo().is(terminalWho(*terminal("art"))) {
		t.Fatalf("asked = %+v", asked)
	}
	refused(t, WrongState)(art.AskAgain(1, review("Other text")))
	refused(t, WrongState)(art.Finish(1))
	refused(t, WrongState)(art.Pause(1))
	refused(t, WrongState)(person.Finish(1))
	refused(t, Invalid)(person.Answer(1, 2, Answer{Kind: Changes}, ""))
	refused(t, Invalid)(person.Answer(1, 2, Answer{Kind: Choice, Option: "A"}, ""))
	changes := must(t)(person.Answer(1, 2, Answer{Kind: Changes, Note: "Bigger"}, ""))
	if changes.State != Started || changes.Answer.Note != "Bigger" || changes.Review == nil {
		t.Fatalf("changes = %+v", changes)
	}
	refused(t, AlreadyAnswered)(person.Answer(1, 2, Answer{Kind: Approved}, ""))

	// Asking again clears the answer, and a page from before is refused.
	if again := must(t)(art.AskAgain(1, Question{Review: true})); again.Answer != nil || again.Review.Text != "" || again.Revision != 3 {
		t.Fatalf("again = %+v", again)
	}
	refused(t, Stale)(person.Answer(1, 2, Answer{Kind: Approved}, ""))
	if back := must(t)(art.Start(1)); back.State != Started || back.Review != nil || !back.AnswersTo().is(Who{Kind: Outside}) {
		t.Fatalf("taken back = %+v", back)
	}
	refused(t, WrongState)(person.Answer(1, 3, Answer{Kind: Approved}, ""))

	// A file or an edit while it waits is something the page hasn't shown.
	must(t)(art.AskAgain(1, Question{Review: true}))
	must(t)(art.LinkFile(1, shares.Record{ID: "f", Name: "boat.png"}))
	refused(t, Stale)(person.Answer(1, 4, Answer{Kind: Approved}, ""))
	must(t)(engine.Edit(1, Question{Title: text("Draw two")}))
	refused(t, Stale)(person.Answer(1, 5, Answer{Kind: Approved}, ""))

	store.Close()
	store = openStore(t, dir)
	// What waited for a wake still waits after a restart.
	if kept := must(t)(store.Get(1)); kept.Review == nil || !kept.Review.By.is(terminalWho(*terminal("art"))) {
		t.Fatalf("after a restart = %+v", kept)
	}
	if done := must(t)(store.Person().Answer(1, 6, Answer{Kind: Approved}, "")); done.State != Finished {
		t.Fatalf("approved = %+v", done)
	}
	if got, want := whats(must(t)(store.Get(1))), "created watched assigned watched started review_asked answered review_asked review_withdrawn review_asked file_linked task_changed answered"; got != want {
		t.Fatalf("trail = %s\nwant    %s", got, want)
	}
}

func TestWhoMayAskForTheReviewOfATask(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	art, engine := store.Agent(terminal("art")), store.Agent(terminal("engine"))
	because := func(want string, agent Agent, question Question) {
		t.Helper()
		if _, err := agent.AskAgain(1, question); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("error = %v, want %q", err, want)
		}
	}
	must(t)(engine.New(task("Draw"), ForNobody))
	because("only the terminal #1 is assigned to can ask for its review", art, review("x"))
	must(t)(art.Take(1))
	because("#1 is Open. Start it before you ask for a review", art, review("x"))
	must(t)(art.Start(1))
	// The creator, Outside Herdr, and another kind of agent in a later process at
	// the same terminal IDs.
	later := terminal("art")
	later.Start, later.Agent = later.Start+1, "codex"
	for _, agent := range []Agent{engine, store.Agent(nil), store.Agent(later)} {
		because("only the terminal #1 is assigned to", agent, review("x"))
	}
	because("--body", art, Question{Review: true, Title: text("Other")})
	because("--review", art, Question{Options: []string{"A", "B"}})
	because("--review", art, Question{Body: text("x")})
	must(t)(art.Pause(1))
	because("#1 is Paused. Start it before", art, review("x"))
	must(t)(art.Start(1))
	must(t)(store.Person().Assign(1, *terminal("engine")))
	because("only the terminal #1 is assigned to", art, review("x"))
	must(t)(engine.Finish(1))
	because("#1 is Finished", engine, review("x"))
	if ticket := must(t)(store.Get(1)); ticket.Review != nil || ticket.State != Finished {
		t.Fatalf("ticket = %+v", ticket)
	}
}

// It ends when somebody else gets the task, nobody does, or it is dropped.
func TestAReviewEndsWithTheTasksAssignee(t *testing.T) {
	for name, test := range map[string]struct {
		change func(*Store) (Ticket, error)
		state  State
	}{
		"to another agent":  {func(s *Store) (Ticket, error) { return s.Person().Assign(1, *terminal("qa")) }, Open},
		"to its creator":    {func(s *Store) (Ticket, error) { return s.Person().Assign(1, *terminal("engine")) }, Open},
		"to the person":     {func(s *Store) (Ticket, error) { return s.Person().AssignToMe(1) }, Open},
		"to nobody":         {func(s *Store) (Ticket, error) { return s.Person().AssignNobody(1) }, Open},
		"given up":          {func(s *Store) (Ticket, error) { return s.Agent(terminal("art")).GiveUp(1) }, Open},
		"given to a person": {func(s *Store) (Ticket, error) { return s.Agent(terminal("art")).GiveToPerson(1) }, Open},
		"dropped":           {func(s *Store) (Ticket, error) { return s.Person().Drop(1) }, Dropped},
	} {
		store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
		art, _ := startedTask(t, store)
		asked := must(t)(art.AskAgain(1, review("x")))
		after := must(t)(test.change(store))
		if after.State != test.state || after.Review != nil || after.AnswersTo().Terminal != nil {
			t.Fatalf("%s = %+v", name, after)
		}
		approved := Answer{Kind: Approved}
		for _, who := range []string{"art", "engine", "qa"} {
			_, of, err := store.Person().AnswerAndSend(1, asked.Revision, approved, "", Reply{Source: Handle(*terminal(who)), Text: AnswerText(1, approved), Now: Whole})
			if err == nil || of != 0 {
				t.Fatalf("%s: an answer is still sent to %s", name, who)
			}
		}
	}
	// Assigned to the same agent again, nothing changes.
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	art, _ := startedTask(t, store)
	must(t)(art.AskAgain(1, review("x")))
	if same := must(t)(store.Person().Assign(1, *terminal("art"))); same.State != ForYou || same.Review == nil {
		t.Fatalf("the same agent = %+v", same)
	}
	// A question still waits for its answer, whoever has it.
	must(t)(art.Ask(decision("Which?")))
	if question := must(t)(store.Person().Assign(2, *terminal("engine"))); question.State != ForYou {
		t.Fatalf("question = %+v", question)
	}
}

// The answer goes to the terminal that asked for the review and to no other,
// also for the one the trail names later.
func TestATasksAnswerIsOnlyForTheTerminalThatAsked(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	art, engine := startedTask(t, store)
	must(t)(art.AskAgain(1, review("x")))
	changes := Answer{Kind: Changes, Note: "Bigger"}
	later := terminal("art")
	later.Start, later.Agent = later.Start+1, "codex"
	for _, to := range []string{Handle(*terminal("engine")), Handle(*later), ""} {
		ticket, of, err := store.Person().AnswerAndSend(1, 2, changes, "k", Reply{Source: to, Text: AnswerText(1, changes), Now: Whole})
		refused(t, Differs)(ticket, err)
		if kept, _ := store.Get(1); of != 0 || kept.State != ForYou || kept.Answer != nil {
			t.Fatalf("saved %+v", kept)
		}
	}
	sent, of, err := store.Person().AnswerAndSend(1, 2, changes, "k", Reply{Source: Handle(*terminal("art")), Text: AnswerText(1, changes), Now: Whole})
	if err != nil || of == 0 || *sent.AnswersTo().Terminal != *terminal("art") || *sent.Delivery().To != *terminal("art") {
		t.Fatalf("sent = %d %v %+v", of, err, sent)
	}
	// Its creator and watcher gets the fixed notice at most, never the answer.
	if got := waiting(store, 1); got != "engine" {
		t.Fatalf("%q is woken", got)
	}
	// While Herdr holds the answer back, somebody else has the task and asks.
	sending := store.StartSend(t.Context(), 1, of)
	must(t)(store.Person().Assign(1, *terminal("engine")))
	must(t)(engine.Start(1))
	if sending.Context.Err() != nil {
		t.Fatal("an answer that was given is stopped")
	}
	again := must(t)(engine.AskAgain(1, review("y")))
	if *again.AnswersTo().Terminal != *terminal("engine") || again.Delivery() != nil {
		t.Fatalf("again = %+v", again)
	}
	store.EndSend(sending, Sent, "")
	ticket := must(t)(store.Get(1))
	if last := ticket.Trail[len(ticket.Trail)-1]; last.What != Sent || *last.Whom.Terminal != *terminal("art") {
		t.Fatalf("the trail says %+v", last)
	}
	// Taken back and given to art again, the earlier answer is no news.
	must(t)(engine.Start(1))
	if back := must(t)(store.Person().Assign(1, *terminal("art"))); back.Delivery() != nil {
		t.Fatalf("delivery = %+v", back.Delivery())
	}
}

// A task the person created without sending it isn't one they sent, whatever
// they sent about its review.
func TestSendingAReviewsAnswerIsntSendingTheTask(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	art := store.Agent(terminal("art"))
	must(t)(store.Person().New(NewTask{Title: "Draw", Terminal: terminal("art")}))
	must(t)(art.Start(1))
	must(t)(art.AskAgain(1, review("x")))
	approved := Answer{Kind: Approved}
	ticket, of, err := store.Person().AnswerAndSend(1, 2, approved, "", Reply{Source: Handle(*terminal("art")), Text: AnsweredLine(1), Now: Notice})
	if err != nil || of == 0 || ticket.ToldToSend() || ticket.State != Finished {
		t.Fatalf("answered = %d %v %+v", of, err, ticket)
	}
	store.Close()
	store = openStore(t, store.dir)
	if delivery := must(t)(store.Get(1)).Delivery(); delivery == nil || delivery.Result != Unconfirmed || *delivery.To != *terminal("art") {
		t.Fatalf("after a restart = %+v", delivery)
	}
}

func TestAReviewCountsAsAWaitingQuestionOfWhoAsked(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	art, engine := startedTask(t, store)
	for range maxUnanswered - 1 {
		must(t)(art.Ask(decision("Which?")))
	}
	must(t)(art.AskAgain(1, review("x")))
	refused(t, Full)(art.Ask(decision("One more?")))
	// Not of the task's creator.
	for range maxUnanswered {
		must(t)(engine.Ask(decision("Which?")))
	}
	must(t)(art.Start(1))
	must(t)(art.Ask(decision("One more?")))
	refused(t, Full)(art.AskAgain(1, review("x")))
}

func TestPausing(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	art, engine := store.Agent(terminal("art")), store.Agent(terminal("engine"))
	must(t)(engine.New(task("Draw"), ForNobody))
	must(t)(art.Take(1))
	refused(t, WrongState)(art.Pause(1))
	must(t)(art.Start(1))
	refused(t, NotAllowed)(engine.Pause(1))
	paused := must(t)(art.Pause(1))
	if paused.State != Paused || !paused.assignedTo(*terminal("art")) || len(must(t)(art.Pause(1)).Trail) != len(paused.Trail) {
		t.Fatalf("paused = %+v", paused)
	}
	if again := must(t)(art.Start(1)); again.State != Started || again.Trail[len(again.Trail)-1].From != Paused {
		t.Fatalf("started again = %+v", again)
	}
	must(t)(art.Pause(1))
	if moved := must(t)(store.Person().Assign(1, *terminal("engine"))); moved.State != Open {
		t.Fatalf("a paused task for somebody else is %s", moved.State)
	}
	must(t)(engine.Start(1))
	must(t)(engine.Pause(1))
	if done := must(t)(engine.Finish(1)); done.State != Finished {
		t.Fatalf("finished = %+v", done)
	}
	refused(t, WrongState)(engine.Pause(1))
	// A question isn't paused.
	must(t)(art.Ask(decision("Which?")))
	must(t)(store.Person().Assign(2, *terminal("art")))
	must(t)(store.Person().Answer(2, 1, Answer{Kind: Choice, Option: "A. Day"}, ""))
	must(t)(art.Start(2))
	refused(t, WrongState)(art.Pause(2))
}

func TestEditingATask(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	art, engine := startedTask(t, store)
	person := store.Person()
	edited := must(t)(engine.Edit(1, Question{Title: text(" Draw two "), Body: text("Boats.")}))
	last := edited.Trail[len(edited.Trail)-1]
	if edited.Title != "Draw two" || edited.Body != "Boats." || edited.Revision != 2 || last.What != TaskChanged || last.Text != "title" || edited.State != Started {
		t.Fatalf("edited = %+v", edited)
	}
	if both := must(t)(engine.Edit(1, Question{Title: text("Draw"), Body: text("")})); both.Body != "" || both.Trail[len(both.Trail)-1].Text != "title, body" {
		t.Fatalf("both = %+v", both)
	}
	refused(t, Invalid)(engine.Edit(1, Question{Title: text("Draw")}))
	refused(t, Invalid)(engine.Edit(1, Question{Title: text(" ")}))
	refused(t, Invalid)(engine.Edit(1, Question{Title: text("X"), Review: true}))
	refused(t, Invalid)(engine.Edit(1, Question{Title: text("X"), Project: text("P")}))
	later := terminal("engine")
	later.Start, later.Agent = later.Start+1, "codex"
	for _, other := range []Agent{art, store.Agent(nil), store.Agent(later)} {
		refused(t, NotAllowed)(other.Edit(1, Question{Title: text("Mine")}))
	}
	refused(t, NotAllowed)(person.Edit(1, text("Mine"), nil))

	must(t)(person.New(NewTask{Title: "Yours", Body: "One", Terminal: terminal("art")}))
	refused(t, NotAllowed)(art.Edit(2, Question{Title: text("Mine")}))
	if yours := must(t)(person.Edit(2, nil, text("Two\nlines"))); yours.Title != "Yours" || yours.Body != "Two\nlines" || yours.Trail[len(yours.Trail)-1].Text != "body" {
		t.Fatalf("yours = %+v", yours)
	}
	if same := must(t)(person.Edit(2, text("Yours"), nil)); same.Revision != 2 {
		t.Fatalf("nothing new = %+v", same)
	}
	refused(t, Invalid)(person.Edit(2, text(""), nil))
	must(t)(person.Drop(2))
	refused(t, WrongState)(person.Edit(2, text("Late"), nil))
	must(t)(art.Finish(1))
	refused(t, WrongState)(engine.Edit(1, Question{Title: text("Late")}))
	// A question is changed with ask.
	must(t)(art.Ask(decision("Which?")))
	refused(t, WrongState)(art.Edit(3, Question{Title: text("What?")}))
	refused(t, NotAllowed)(person.Edit(3, text("What?"), nil))
}

func TestAFullTaskCantGrowWithoutEnd(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	art, engine := startedTask(t, store)
	for range 100 {
		if _, err := engine.Comment(1, strings.Repeat("<", maxText)); err != nil {
			break
		}
	}
	// Pausing and starting alone reach the limit.
	var full error
	for range 10_000 {
		if _, full = art.Pause(1); full != nil {
			break
		}
		must(t)(art.Start(1))
	}
	refused(t, Full)(Ticket{}, full)
	refused(t, Full)(engine.Edit(1, Question{Body: text(strings.Repeat("x", maxText))}))
	refused(t, Full)(art.AskAgain(1, review(strings.Repeat("x", maxText))))
	must(t)(art.Finish(1))
}

func TestWhoTheLifeOfATaskWakes(t *testing.T) {
	art := func(s *Store) Agent { return s.Agent(terminal("art")) }
	engine := func(s *Store) Agent { return s.Agent(terminal("engine")) }
	asked := func(s *Store) { _, _ = art(s).AskAgain(1, review("x")) }
	for _, test := range []struct {
		name   string
		before func(*Store)
		change func(*Store) (Ticket, error)
		wakes  string
	}{
		{"asking for a review", nil, func(s *Store) (Ticket, error) { return art(s).AskAgain(1, review("x")) }, "engine qa"},
		{"taking it back", asked, func(s *Store) (Ticket, error) { return art(s).Start(1) }, "engine qa"},
		{"pausing", nil, func(s *Store) (Ticket, error) { return art(s).Pause(1) }, "engine qa"},
		{"its creator's edit", nil, func(s *Store) (Ticket, error) { return engine(s).Edit(1, Question{Title: text("X")}) }, "art qa"},
		{"an answer that is only saved", asked, func(s *Store) (Ticket, error) { return s.Person().Answer(1, 2, Answer{Kind: Approved}, "") }, ""},
		{"an answer that is sent", asked, func(s *Store) (Ticket, error) {
			ticket, _, err := s.Person().AnswerAndSend(1, 2, Answer{Kind: Approved}, "", Reply{Source: Handle(*terminal("art")), Text: AnsweredLine(1), Now: Notice})
			return ticket, err
		}, "engine qa"},
	} {
		store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
		startedTask(t, store)
		must(t)(store.Agent(terminal("qa")).Watch(1))
		if test.before != nil {
			test.before(store)
		}
		for _, name := range []string{"art", "engine", "qa"} {
			store.DropWake(*terminal(name), UnsentClosed)
		}
		must(t)(test.change(store))
		if got := waiting(store, 1); got != test.wakes {
			t.Errorf("%s wakes %q, want %q", test.name, got, test.wakes)
		}
	}
}

// Only a Started task interrupts its working agent: not a paused one, nor one that
// waits for a review, also when the wake waited before.
func TestAPausedTaskDoesntWakeItsWorkingAssignee(t *testing.T) {
	art := func(s *Store) Agent { return s.Agent(terminal("art")) }
	comment := func(s *Store) { _, _ = s.Person().Comment(1, "Hm", "") }
	pause := func(s *Store) { _, _ = art(s).Pause(1) }
	start := func(s *Store) { _, _ = art(s).Start(1) }
	ask := func(s *Store) { _, _ = art(s).AskAgain(1, review("x")) }
	for _, test := range []struct {
		name    string
		steps   []func(*Store)
		working bool
	}{
		{"a comment", []func(*Store){comment}, true},
		{"paused, then a comment", []func(*Store){pause, comment}, false},
		{"a comment, then paused", []func(*Store){comment, pause}, false},
		{"paused, a comment, then started", []func(*Store){pause, comment, start}, true},
		{"paused, then dropped", []func(*Store){pause, func(s *Store) { _, _ = s.Person().Drop(1) }}, false},
		{"paused, then the last ticket it waits on is finished", []func(*Store){pause, func(s *Store) {
			_, _ = s.Person().New(NewTask{Title: "First"})
			_, _ = s.Person().WaitOn(1, 2)
			_, _ = s.Person().Finish(2)
		}}, false},
		{"a review asked for, then a comment", []func(*Store){ask, comment}, false},
		{"a comment, then a review asked for", []func(*Store){comment, ask}, false},
		{"a comment, a review asked for and taken back", []func(*Store){comment, ask, start}, true},
	} {
		synctest.Test(t, func(t *testing.T) {
			store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
			startedTask(t, store)
			for _, step := range test.steps {
				step(store)
			}
			time.Sleep(gatherTime)
			if got := store.WakesWorking(*terminal("art")); got != test.working {
				t.Errorf("%s: wakes it while it works: %v", test.name, got)
			}
			if waker := store.StartWake(*terminal("art"), true); (waker != nil) != test.working {
				t.Errorf("%s: types while it works: %v", test.name, waker != nil)
			} else if waker == nil {
				// Once it is idle or done, it comes all the same.
				if waker = store.StartWake(*terminal("art"), false); waker == nil || waker.Line != WakeLine([]int{1}) {
					t.Errorf("%s: once idle, %+v", test.name, waker)
				}
			}
		})
	}
}

// Herdr may hold the line back while somebody types there. Pausing then stops it,
// and it waits again until its agent is idle.
func TestPausingStopsTheLineHerdrHoldsBack(t *testing.T) {
	for name, change := range map[string]func(Agent) (Ticket, error){
		"pause": func(a Agent) (Ticket, error) { return a.Pause(1) },
		"ask":   func(a Agent) (Ticket, error) { return a.AskAgain(1, review("x")) },
	} {
		for _, typed := range []bool{false, true} {
			synctest.Test(t, func(t *testing.T) {
				store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
				art, _ := startedTask(t, store)
				must(t)(store.Person().New(NewTask{Title: "Two", Terminal: terminal("art")}))
				must(t)(art.Start(2))
				store.DropWake(*terminal("engine"), UnsentClosed)
				must(t)(store.Person().Comment(1, "Hm", ""))
				must(t)(store.Person().Comment(2, "Hm", ""))
				time.Sleep(gatherTime)
				waker, other := store.StartWake(*terminal("art"), true), store.StartWake(*terminal("engine"), false)
				if waker.Line != WakeLine([]int{1, 2}) {
					t.Fatalf("line = %q", waker.Line)
				}
				must(t)(change(art))
				if waker.Context.Err() == nil || other.Context.Err() != nil {
					t.Fatalf("%s stops its line: %v, and another's: %v", name, waker.Context.Err(), other.Context.Err())
				}
				if typed {
					store.EndWake(waker, Sent, "") // just before
				} else {
					store.EndWake(waker, NotSent, UnsentStopped)
				}
				// The change itself wakes engine.
				want := "engine, "
				if !typed {
					want = "art engine, art"
				}
				if got := waiting(store, 1) + ", " + waiting(store, 2); got != want {
					t.Fatalf("%s, typed %v: %q waits", name, typed, got)
				}
				if typed {
					return
				}
				// The other one, still Started, comes right away, and this one later.
				if next := store.StartWake(*terminal("art"), true); next == nil || next.Line != WakeLine([]int{2}) {
					t.Fatalf("next = %+v", next)
				}
			})
		}
	}
}

func TestTaskLifeCommands(t *testing.T) {
	s := serve(t)
	run := func(from, want string, code int, arguments ...string) string {
		t.Helper()
		out, errOut, got := s.ticket(from, arguments...)
		if got != code || !strings.Contains(out+errOut, want) {
			t.Fatalf("%v = %d\n%s%s\nwant %d with %q", arguments, got, out, errOut, code, want)
		}
		return out
	}
	run("engine", "Created task #1", 0, "new", "--title", "Draw")
	run("art", "Only the terminal #1 is assigned to can ask for its review.\n", 1, "ask", "1", "--review")
	run("art", "", 0, "assign", "1", "me")
	run("art", "#1 is Open. Start it before you ask for a review.\n", 1, "ask", "1", "--review")
	run("art", "#1 is Started.", 0, "start", "1")
	run("art", "#1 is Paused.", 0, "pause", "1")
	run("art", "#1  Paused  \"Draw\"", 0, "list")
	run("art", "#1 is Started.", 0, "start", "1")
	run("engine", "Changed task #1.", 0, "edit", "1", "--title", "Draw two", "--body", "Now")
	run("engine", "ive a new --title or --body", 2, "edit", "1")
	run("engine", "lag provided but not defined", 2, "edit", "1", "--review")
	run("art", "only --body", 1, "ask", "1", "--review", "--title", "Other")
	run("art", "only --body", 1, "ask", "1", "--review", "--title", "Other", "--json")
	run("art", "has no answer to wait for", 1, "wait", "1")
	run("art", "Asked the person to review #1. It is For you.\n", 0, "ask", "1", "--review", "--body", "The sail\nApproved")

	waits := make(chan string, 1)
	go func() {
		out, _, code := s.ticket("art", "wait", "1")
		waits <- itoa(code) + " " + out
	}()
	time.Sleep(200 * time.Millisecond)
	must(t)(s.store.Person().Answer(1, 3, Answer{Kind: Changes, Note: "Bigger"}, ""))
	if got := <-waits; got != "0 The person answered #1.\nAsked for changes\nNote from the person:\n  | Bigger\n" {
		t.Fatalf("wait = %q", got)
	}
	run("art", "review", 0, "ask", "1", "--review", "--body", "The sail")
	go func() {
		out, _, code := s.ticket("engine", "wait", "1")
		waits <- itoa(code) + " " + out
	}()
	time.Sleep(200 * time.Millisecond)
	run("art", "#1 is Started.", 0, "start", "1")
	if got := <-waits; got != "1 #1 is Started without an answer.\n" {
		t.Fatalf("wait = %q", got)
	}
	run("art", "", 0, "ask", "1", "--review", "--body", "The sail")
	show := run("art", "", 0, "show", "1")
	for _, line := range []string{
		"\nReview asked for by this terminal, ", "\nWhat to look at, written by this terminal:\n  | The sail\n", "\nNo answer from the person.\n",
		"this terminal paused [Paused]\n", "this terminal started again [Started]\n", "\"lantern / engine\" changed the task: title, body\n",
		"this terminal asked the person to review this [For you]\n", "this terminal took the review back [Started]\n", "the person answered [Started]\n",
	} {
		if !strings.Contains(show, line) {
			t.Errorf("show misses %q:\n%s", line, show)
		}
	}
	if out := run("engine", "", 0, "show", "1", "--json"); !strings.Contains(out, `"review":{"by":{"kind":"terminal","name":"terminal \"lantern / art · claude-code\""`) || !strings.Contains(out, `"text":"The sail"}`) {
		t.Errorf("json = %s", out)
	}
	// Another agent's words are never bare.
	if unmarked := unmarked(show); strings.Contains(unmarked, "The sail") || slices.Contains(strings.Split(unmarked, "\n"), "Approved") {
		t.Errorf("show has an agent's words bare:\n%s", show)
	}
}
