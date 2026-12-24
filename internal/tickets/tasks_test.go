package tickets

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func task(title string) Question { return Question{Title: text(title)} }

func TestATaskIsStartedAndFinishedByItsAssignee(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	art, engine := store.Agent(terminal("art")), store.Agent(terminal("engine"))
	ticket := must(t)(art.New(Question{Title: text("Fix the lamp"), Body: text("It flickers.")}, ForNobody))
	if ticket.Kind != Task || ticket.State != Open || ticket.Body != "It flickers." || ticket.Assignee != nil || !ticket.watching(*terminal("art")) {
		t.Fatalf("created = %+v", ticket)
	}
	if got := whats(ticket); got != "created watched" {
		t.Fatalf("trail = %s", got)
	}
	refused(t, NotAllowed)(engine.Start(1))
	must(t)(engine.Take(1))
	refused(t, NotAllowed)(art.Start(1))
	if started := must(t)(engine.Start(1)); started.State != Started {
		t.Fatalf("started = %+v", started)
	}
	if finished := must(t)(engine.Finish(1)); finished.State != Finished || finished.Answer != nil {
		t.Fatalf("finished = %+v", finished)
	}
	// It is never a question.
	must(t)(art.New(task("Second"), ForItself))
	refused(t, WrongState)(art.AskAgain(2, decision("Which?")))
	refused(t, WrongState)(store.Person().Answer(2, 1, Answer{Kind: Approved}, ""))
	if finished := must(t)(store.Person().Finish(2)); finished.State != Finished {
		t.Fatalf("finished by the person = %+v", finished)
	}
}

func TestWhoAnAgentCanCreateATaskFor(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	art, outside := store.Agent(terminal("art")), store.Agent(nil)
	if mine := must(t)(art.New(task("Mine"), ForItself)); !mine.assignedTo(*terminal("art")) || len(mine.Watchers) != 1 {
		t.Fatalf("mine = %+v", mine)
	}
	for _, agent := range []Agent{art, outside} {
		if yours := must(t)(agent.New(task("Yours"), ForThePerson)); yours.Assignee == nil || yours.Assignee.Who.Kind != ThePerson || yours.State != Open {
			t.Fatalf("yours = %+v", yours)
		}
	}
	must(t)(outside.New(task("Anyone's"), ForNobody))
	refused(t, NotAllowed)(outside.New(task("Mine"), ForItself))
	refused(t, NotAllowed)(art.New(task("Theirs"), "engine"))
	refused(t, Invalid)(art.New(Question{Body: text("no title")}, ForNobody))
	refused(t, Invalid)(art.New(decision("Which?"), ForNobody))
	refused(t, Invalid)(art.New(ask("Look"), ForNobody))
	refused(t, Invalid)(art.New(task("a\u202eb"), ForNobody))
	project := Question{Title: text("Outside"), Project: text("Game")}
	refused(t, NotAllowed)(outside.New(project, ForNobody))
	if got := len(store.List()); got != 4 {
		t.Fatalf("%d tickets, want 4", got)
	}
}

func TestATasksProjectIsOneOfItsSpaces(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	art := store.Agent(terminal("art")).In(space("sp1", "lantern"))
	engine := store.Agent(terminal("engine")).In(space("sp2", "engine"))
	project(t)(art.NewProject("Game"))
	project(t)(engine.NewProject("Motor"))
	must(t)(art.New(Question{Title: text("One"), Project: text("Game")}, ForNobody))
	refused(t, NotAllowed)(art.New(Question{Title: text("Two"), Project: text("Motor")}, ForNobody))
	must(t)(engine.New(task("Three"), ForNobody))
	if got := in(t, store, 1) + " " + in(t, store, 2); got != "Game Motor" {
		t.Fatalf("projects = %s", got)
	}
}

func TestACreatorDropsItsTaskUntilSomebodyElseStarted(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	art, engine := store.Agent(terminal("art")), store.Agent(terminal("engine"))
	must(t)(art.New(task("One"), ForItself))
	must(t)(art.Start(1))
	refused(t, NotAllowed)(engine.Drop(1))
	must(t)(art.Drop(1))
	refused(t, WrongState)(art.Drop(1))

	must(t)(art.New(task("Two"), ForNobody))
	must(t)(engine.Take(2))
	must(t)(engine.Start(2))
	refused(t, NotAllowed)(art.Drop(2))
	// Work has begun, whoever has it now.
	must(t)(engine.GiveUp(2))
	refused(t, NotAllowed)(art.Drop(2))
	must(t)(store.Person().Drop(2))

	must(t)(store.Person().New(NewTask{Title: "Three", Terminal: terminal("art")}))
	refused(t, NotAllowed)(art.Drop(3))
}

func TestOneTerminalHasFewUnfinishedTasks(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	for _, agent := range []Agent{store.Agent(terminal("art")), store.Agent(nil)} {
		var last Ticket
		for range maxUnfinished {
			last = must(t)(agent.New(task("One"), ForThePerson))
		}
		refused(t, Full)(agent.New(task("Too many"), ForNobody))
		// Questions have their own limit.
		must(t)(agent.Ask(decision("Which?")))
		must(t)(store.Person().Finish(last.Number))
		must(t)(agent.New(task("Room again"), ForNobody))
	}
	must(t)(store.Agent(terminal("engine")).New(task("Another terminal"), ForNobody))
	must(t)(store.Person().New(NewTask{Title: "The person has no limit"}))
}

func TestTheLatestActiveProject(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	person := store.Person()
	lantern := space("sp1", "lantern")
	art, engine := store.Agent(terminal("art")).In(lantern), store.Agent(terminal("engine")).In(lantern)
	game := project(t)(art.NewProject("Game"))
	music := project(t)(person.SaveProject("", 0, "Music", nil))
	names := map[string]string{game.ID: "Game", music.ID: "Music"}
	latest := func() map[string]string {
		found := map[string]string{}
		for _, one := range store.Groups().LatestProjects(store.List()) {
			found[one.Terminal.PaneID] = names[one.Project]
		}
		return found
	}
	want := func(what, terminal, project string) {
		t.Helper()
		if got := latest()[terminal]; got != project {
			t.Errorf("after %s, %s has %q, want %q", what, terminal, got, project)
		}
		time.Sleep(2 * time.Millisecond) // the trail keeps milliseconds
	}
	want("nothing", "art", "")
	must(t)(art.New(task("One"), ForNobody))
	want("creating a task", "art", "Game")
	must(t)(person.New(NewTask{Title: "Two", Terminal: terminal("art"), Project: music.ID}))
	want("being assigned", "art", "Music")
	must(t)(art.Comment(1, "hello"))
	want("commenting", "art", "Game")
	must(t)(art.Start(2))
	want("starting", "art", "Music")
	must(t)(art.Edit(1, Question{Title: text("One more")}))
	want("editing", "art", "Game")
	must(t)(art.AskAgain(2, review("Look")))
	want("asking for a review", "art", "Music")
	must(t)(art.Start(2))
	must(t)(art.Ask(decision("Which?")))
	want("asking", "art", "Game")
	must(t)(person.Move(3, music.ID))
	want("the person moving that ticket", "art", "Music")
	must(t)(art.Comment(1, "again"))
	must(t)(art.AskAgain(3, Question{Title: text("Which one?")}))
	want("changing its question", "art", "Music")
	must(t)(art.Finish(2))
	want("finishing", "art", "Music")
	must(t)(art.Comment(1, "again"))
	time.Sleep(2 * time.Millisecond)
	// Others' changes, and only watching, aren't its own.
	must(t)(engine.Comment(3, "hello"))
	must(t)(person.Comment(2, "hello", ""))
	must(t)(engine.Watch(1))
	must(t)(art.Unwatch(2))
	want("others' changes", "art", "Game")
	want("watching", "engine", "Music")
	// After a restart the same kind of agent there keeps its history, and another
	// kind has none.
	later, other := terminal("art"), terminal("art")
	later.Start++
	other.Start, other.Agent = other.Start+1, "codex"
	for _, one := range store.Groups().LatestProjects(store.List()) {
		if SameTerminal(one.Terminal, *other) {
			t.Error("another agent at the same terminal has a history")
		}
	}
	if !slices.ContainsFunc(store.Groups().LatestProjects(store.List()), func(one TerminalProject) bool { return SameTerminal(one.Terminal, *later) }) {
		t.Error("the same agent after a restart has no history")
	}
	must(t)(store.Agent(later).In(lantern).Comment(1, "back"))
	if found := latest(); found["art"] != "Game" || len(store.Groups().LatestProjects(store.List())) != 2 {
		t.Errorf("after a restart = %v", found)
	}
	// In several projects, or none, it has none.
	two := project(t)(person.SaveProject("", 0, "Two", []string{store.Groups().Projects[0].Spaces[0]}))
	want("its ticket being in two", "art", "")
	if err := person.DeleteProject(two.ID, two.Revision); err != nil {
		t.Fatal(err)
	}
	want("its ticket being in one again", "art", "Game")
	if err := person.DeleteProject(game.ID, game.Revision); err != nil {
		t.Fatal(err)
	}
	want("its ticket being in none", "art", "")
}

func TestATaskForAnAgentWhenProjectsCantBeRead(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	store.projectsUnreadable = true
	ticket := must(t)(store.Person().New(NewTask{Title: "One", Terminal: terminal("art"), In: space("sp1", "lantern")}))
	if ticket.Space != "" {
		t.Fatalf("space = %q", ticket.Space)
	}
	refused(t, NotAllowed)(store.Person().New(NewTask{Title: "Two", Project: "0000000000000000"}))
}

func TestTaskCommands(t *testing.T) {
	s := serve(t)
	run := func(from, want string, code int, arguments ...string) string {
		t.Helper()
		out, errOut, got := s.ticket(from, arguments...)
		if got != code || !strings.Contains(out+errOut, want) {
			t.Fatalf("%v = %d\n%s%s\nwant %d with %q", arguments, got, out, errOut, code, want)
		}
		return out
	}
	run("", "Created task #1, assigned to nobody.", 0, "new", "--title", "Fix the lamp", "--body", "It \"flickers\".\nBadly.")
	run("", "assigned to the person", 0, "new", "--title", "Look", "--for", "you")
	run("", "can't tell which terminal this is", 1, "new", "--title", "Look", "--for", "engine")
	run("", "can't tell which terminal this is", 1, "new", "--title", "Look", "--for", "me")
	run("", "can't choose a project", 1, "new", "--title", "Look", "--project", "Game")
	run("", "--title", 2, "new")
	run("", "New takes no", 2, "new", "--title", "Look", "words")
	run("", "lag provided but not defined", 2, "new", "--title", "Look", "--option", "A")
	run("", "has no answer to wait for", 1, "wait", "1")
	run("", "is a task, not a question", 1, "ask", "1", "--title", "Other")

	ticket := must(t)(s.store.Person().New(NewTask{Title: "From you", Body: "The details."}))
	if ticket.Number != 3 {
		t.Fatalf("number = %d", ticket.Number)
	}
	out := run("", "Task, written by the person:\n  | From you\n  | \n  | The details.", 0, "show", "3")
	for _, not := range []string{"Question", "answer", "Asked"} {
		if strings.Contains(out, not) {
			t.Errorf("a task's text has %q:\n%s", not, out)
		}
	}
	if !strings.Contains(out, "Task. Created by the person") || !strings.Contains(out, "the person created the task [Open]") {
		t.Errorf("show = %s", out)
	}
	run("", "task created by the person", 0, "list")
	run("", "Task, written by Outside Herdr:", 0, "show", "1")
	run("", "#1 is Dropped.", 0, "drop", "1")
}
