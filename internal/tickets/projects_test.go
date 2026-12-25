package tickets

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/luiscleto/shepherdr/internal/shares"
)

func ask(title string) Question { return Question{Title: text(title), Review: true} }

// in are the names of the projects a ticket is in now.
func in(t *testing.T, store *Store, number int) string {
	t.Helper()
	var names []string
	for _, project := range store.Groups().Of(must(t)(store.Get(number))) {
		names = append(names, project.Name)
	}
	return strings.Join(names, " ")
}

// keyed is the one record of a space with this name that is open, or closed.
func keyed(t *testing.T, store *Store, name string, closed bool) Space {
	t.Helper()
	var found []Space
	for _, space := range store.Groups().Spaces {
		if space.Name == name && space.Closed() == closed {
			found = append(found, space)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d spaces named %s, closed %v: %+v", len(found), name, closed, store.Groups().Spaces)
	}
	return found[0]
}

func project(t *testing.T) func(Project, error) Project {
	return func(project Project, err error) Project {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return project
	}
}

func because(t *testing.T, want Reason, err error) {
	t.Helper()
	refused(t, want)(Ticket{}, err)
}

func workspace(id, name string, parent *shares.Space) shares.Space {
	return shares.Space{Herdr: "tui", ID: id, Name: name, Parent: parent}
}

func TestATicketFollowsItsSpaceUnlessPutInAProject(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tickets")
	store := openStore(t, dir)
	store.SeeSpaces("core", 0, []shares.Space{*space("sp1", "lantern"), *space("sp2", "engine")})
	art, person := store.Agent(terminal("art")).In(space("sp1", "lantern")), store.Person()
	must(t)(art.Ask(ask("Early")))
	lantern := keyed(t, store, "lantern", false).Key

	// Linking brings in the tickets the space already has.
	game := project(t)(person.SaveProject("", 0, "Game", nil))
	if got := in(t, store, 1); got != "" {
		t.Fatalf("in %q before it is linked", got)
	}
	game = project(t)(person.SaveProject(game.ID, game.Revision, "Game", []string{lantern, lantern}))
	music := project(t)(person.SaveProject("", 0, "Music", []string{lantern}))
	must(t)(art.Ask(ask("Later")))
	for _, number := range []int{1, 2} {
		if got := in(t, store, number); got != "Game Music" {
			t.Fatalf("#%d is in %q", number, got)
		}
	}

	moved := must(t)(person.Move(2, music.ID))
	last := moved.Trail[len(moved.Trail)-1]
	if in(t, store, 2) != "Music" || last.What != Moved || last.Text != "Music" || moved.PutBy().Kind != ThePerson || len(moved.Trail) != 3 {
		t.Fatalf("moved = %+v", moved)
	}
	if again := must(t)(person.Move(2, music.ID)); len(again.Trail) != 3 {
		t.Fatal("moving it where it is added to the trail")
	}
	if back := must(t)(person.Move(2, "")); in(t, store, 2) != "Game Music" || len(back.Trail) != 4 || back.Trail[3].Text != "" {
		t.Fatalf("back = %+v", back)
	}
	refused(t, NotFound)(person.Move(2, "0123456789abcdef"))

	// Deleting a project rewrites no ticket, and its tickets follow their space.
	must(t)(person.Move(2, music.ID))
	before, _ := os.ReadFile(filepath.Join(dir, "2.json"))
	if err := person.DeleteProject(music.ID, music.Revision); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(filepath.Join(dir, "2.json"))
	if string(before) != string(after) || in(t, store, 2) != "Game" {
		t.Fatalf("after the delete it is in %q", in(t, store, 2))
	}
	project(t)(person.SaveProject(game.ID, game.Revision, "Game", nil))
	if got := in(t, store, 1); got != "" {
		t.Fatalf("in %q after it is unlinked", got)
	}

	// It all reads back.
	store.Close()
	store = openStore(t, dir)
	if groups := store.Groups(); groups.Unreadable || len(groups.Projects) != 1 || len(groups.Spaces) != 1 || groups.Spaces[0].Key != lantern {
		t.Fatalf("read back %+v", groups)
	}
}

func TestAnAgentUsesOnlyItsOwnSpacesProjects(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	lantern, engine := space("sp1", "lantern"), space("sp2", "engine")
	store.SeeSpaces("core", 0, []shares.Space{*lantern, *engine})
	art, other := store.Agent(terminal("art")).In(lantern), store.Agent(terminal("fix")).In(engine)
	outside, loose := store.Agent(nil).In(lantern), store.Agent(terminal("loose"))

	game := project(t)(art.NewProject("Game"))
	if game.By.Terminal == nil || game.By.Terminal.Tab != "art" || len(game.Spaces) != 1 || game.Spaces[0] != keyed(t, store, "lantern", false).Key {
		t.Fatalf("new project = %+v", game)
	}
	for _, caller := range []Agent{outside, loose} {
		_, err := caller.NewProject("Mine")
		because(t, NotAllowed, err)
		refused(t, NotAllowed)(caller.Ask(Question{Title: text("Q"), Review: true, Project: text("Game")}))
		if ticket := must(t)(caller.Ask(ask("Q"))); ticket.Space != "" || in(t, store, ticket.Number) != "" {
			t.Fatalf("a caller in no space has %+v", ticket)
		}
	}

	// A wrong name is refused with those that work, and creates nothing.
	_, err := other.Ask(Question{Title: text("Q"), Review: true, Project: text("Game")})
	if because(t, NotAllowed, err); strings.Contains(err.Error(), "Music") {
		t.Fatalf("error = %v", err)
	}
	project(t)(other.NewProject("Music"))
	_, err = other.Ask(Question{Title: text("Q"), Review: true, Project: text("Game")})
	if because(t, NotAllowed, err); !strings.Contains(err.Error(), `use "Music"`) {
		t.Fatalf("error = %v", err)
	}
	put := must(t)(art.Ask(Question{Title: text("Q"), Review: true, Project: text("game")}))
	if put.Project != game.ID || put.PutBy().Terminal == nil || put.PutBy().Terminal.Tab != "art" {
		t.Fatalf("put = %+v", put)
	}
	refused(t, NotAllowed)(art.AskAgain(put.Number, Question{Project: text("Game")}))

	for _, name := range []string{"A", "B", "C", "D"} {
		project(t)(art.NewProject(name))
	}
	_, err = art.NewProject("E")
	if because(t, Full, err); !strings.Contains(err.Error(), `"A", "B", "C", "D" or "Game"`) {
		t.Fatalf("error = %v", err)
	}
	// The person isn't held to that, up to the most there can be.
	for index := len(store.Groups().Projects); index < maxProjects; index++ {
		project(t)(store.Person().SaveProject("", 0, "P"+itoa(index), nil))
	}
	_, err = store.Person().SaveProject("", 0, "One more", nil)
	because(t, Full, err)
}

func TestProjectNames(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	person := store.Person()
	saved := project(t)(person.SaveProject("", 0, " Say \"hi\" <b>now</b> ", nil))
	if saved.Name != `Say "hi" <b>now</b>` {
		t.Fatalf("name = %q", saved.Name)
	}
	for _, name := range []string{"", " ", "\u200d", "a\x1b[31mb", "a\nb", "a\u202eb", "a\u200bb", strings.Repeat("x", maxProjectName+1), "SAY \"HI\" <B>NOW</B>", "Say 'hi' <b>now</b>", "Say \u201chi\u201d <b>now</b>"} {
		_, err := person.SaveProject("", 0, name, nil)
		because(t, Invalid, err)
	}
	if _, err := person.SaveProject(saved.ID, saved.Revision, `Say 'hi' <b>now</b>`, nil); err != nil {
		t.Fatalf("its own name in another form: %v", err)
	}
	// The limit counts characters, and holds for a rename and for an agent too.
	longest := strings.Repeat("é", maxProjectName)
	long := project(t)(person.SaveProject("", 0, longest, nil))
	_, err := person.SaveProject(long.ID, long.Revision, longest+"é", nil)
	because(t, Invalid, err)
	agent := store.Agent(terminal("art")).In(space("sp1", "lantern"))
	_, err = agent.NewProject(strings.Repeat("x", maxProjectName+1))
	because(t, Invalid, err)
	project(t)(agent.NewProject(strings.Repeat("x", maxProjectName)))
}

func TestNoProjectHasOneOfShepherdrsOwnNames(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	person, agent := store.Person(), store.Agent(terminal("art")).In(space("sp1", "lantern"))
	game := project(t)(person.SaveProject("", 0, "Game", nil))
	for _, name := range []string{
		"No project", "Follow its space", "Follow its workspace", "All projects and spaces", "All projects and workspaces", "Closed spaces", "Closed workspaces",
		"NO PROJECT", "no  project", "No\u00a0project", "No pro\u200dject", "N\u043e project", "\u039do project", "No pr\u03bfject", "N0 project",
		"\uff2e\uff4f project", "\U0001d40d\U0001d428 project", "N\u00f3 project", "Fo||ow its space", "FoIIow its space", "Fo11ow 1ts space", "\u0410ll projects and spaces",
	} {
		_, err := person.SaveProject("", 0, name, nil)
		because(t, Invalid, err)
		_, err = person.SaveProject(game.ID, game.Revision, name, nil)
		because(t, Invalid, err)
		_, err = agent.NewProject(name)
		because(t, Invalid, err)
	}
	for _, name := range []string{"No projects", "Project", "Spaces", "Closed", "Follow", "\u041f\u0440\u043e\u0435\u043a\u0442", "\u00c9lan"} {
		project(t)(person.SaveProject("", 0, name, nil))
	}
}

func TestEveryListedLookalikeIsRefused(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	for letter, others := range lookalikes {
		// An i in a name is listed under l.
		letters := string(letter)
		if letter == 'l' {
			letters = "il"
		}
		at, own := -1, ""
		for _, name := range ownNames {
			if at = strings.IndexAny(strings.ToLower(name), letters); at >= 0 {
				own = name
				break
			}
		}
		if at < 0 {
			t.Errorf("no name has %q", letter)
			continue
		}
		for _, other := range others {
			for _, form := range []rune{other, unicode.ToUpper(other), unicode.ToLower(other)} {
				name := own[:at] + string(form) + own[at+1:]
				if _, err := store.Person().SaveProject("", 0, name, nil); err == nil {
					t.Errorf("%q with %U for %q was accepted", name, form, letter)
				} else {
					because(t, Invalid, err)
				}
			}
		}
	}
}

func TestTwoDevicesEditAProject(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	person := store.Person()
	seen := project(t)(person.SaveProject("", 0, "Game", nil))
	first := project(t)(person.SaveProject(seen.ID, seen.Revision, "Lantern game", nil))
	_, err := person.SaveProject(seen.ID, seen.Revision, "Boat game", nil)
	because(t, Stale, err)
	because(t, Stale, person.DeleteProject(seen.ID, seen.Revision))
	if projects := store.Groups().Projects; len(projects) != 1 || projects[0].Name != "Lantern game" {
		t.Fatalf("projects = %+v", projects)
	}
	if err := person.DeleteProject(first.ID, first.Revision); err != nil {
		t.Fatal(err)
	}
	_, err = person.SaveProject(first.ID, first.Revision, "Boat game", nil)
	because(t, NotFound, err)
	_, err = person.SaveProject("", 0, "Gone", []string{"0123456789abcdef"})
	because(t, NotFound, err)
}

func TestAClosedSpaceStaysLinkedAndANamesakeIsnt(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tickets")
	store := openStore(t, dir)
	store.SeeSpaces("core", 0, []shares.Space{*space("sp1", "lantern")})
	project(t)(store.Agent(terminal("art")).In(space("sp1", "lantern")).NewProject("Game"))
	must(t)(store.Agent(terminal("art")).In(space("sp1", "lantern")).Ask(ask("Q")))
	store.SeeSpaces("core", 0, []shares.Space{*space("sp2", "lantern")})
	if keyed(t, store, "lantern", true).ID != "sp1" || keyed(t, store, "lantern", false).ID != "sp2" || in(t, store, 1) != "Game" {
		t.Fatalf("spaces = %+v", store.Groups().Spaces)
	}
	if ticket := must(t)(store.Agent(terminal("new")).In(space("sp2", "lantern")).Ask(ask("Q"))); in(t, store, ticket.Number) != "" {
		t.Fatal("a new space with the same name is in the project")
	}
	// For Herdr Core the ID alone decides, also under another name.
	store.Close()
	store = openStore(t, dir)
	store.SeeSpaces("core", 9, []shares.Space{*space("sp1", "renamed"), *space("sp2", "lantern")})
	if back := keyed(t, store, "renamed", false); back.ID != "sp1" || in(t, store, 1) != "Game" {
		t.Fatalf("spaces = %+v", store.Groups().Spaces)
	}
}

func TestAHerdrTUIWorkspaceThatClosedStaysClosed(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tickets")
	store := openStore(t, dir)
	source := terminal("w3:p1")
	source.Herdr = "tui"
	see := func(connection uint64, open ...shares.Space) { store.SeeSpaces("tui", connection, open) }
	see(0, workspace("w1", "main", nil), workspace("w3", "boats", nil))
	boats := workspace("w3", "boats", nil)
	project(t)(store.Agent(source).In(&boats).NewProject("Boats"))
	must(t)(store.Agent(source).In(&boats).Ask(ask("Q")))
	old := keyed(t, store, "boats", false).Key

	// A rename within one connection, and a break with the same name, keep it.
	see(0, workspace("w1", "main", nil), workspace("w3", "ships", nil))
	see(1, workspace("w1", "main", nil), workspace("w3", "ships", nil))
	if keyed(t, store, "ships", false).Key != old {
		t.Fatal("the workspace became another one")
	}
	// It closes, and its ID comes back, even with its name.
	see(1, workspace("w1", "main", nil))
	see(2, workspace("w1", "main", nil), workspace("w3", "ships", nil))
	if keyed(t, store, "ships", true).Key != old || keyed(t, store, "ships", false).Key == old {
		t.Fatalf("spaces = %+v", store.Groups().Spaces)
	}
	ships := workspace("w3", "ships", nil)
	if ticket := must(t)(store.Agent(source).In(&ships).Ask(ask("Q"))); in(t, store, ticket.Number) != "" || in(t, store, 1) != "Boats" {
		t.Fatal("the new workspace is in the old one's project")
	}

	// While Shepherdr is off, a new workspace gets the ID with another name. A
	// request before Home is read again gets the same answer.
	newer := keyed(t, store, "ships", false).Key
	store.Close()
	store = openStore(t, dir)
	harbour := workspace("w3", "harbour", nil)
	ticket := must(t)(store.Agent(source).In(&harbour).Ask(ask("Q")))
	see(0, workspace("w1", "main", nil), harbour)
	if space, _ := store.Groups().Space(newer); !space.Closed() || ticket.Space == newer || keyed(t, store, "harbour", false).Key != ticket.Space {
		t.Fatalf("spaces = %+v", store.Groups().Spaces)
	}
	// Herdr Core's spaces aren't closed by what the TUI has.
	store.SeeSpaces("core", 0, []shares.Space{*space("w1", "core")})
	see(0)
	if keyed(t, store, "core", false).Closed() {
		t.Fatal("the TUI closed a space of Herdr Core")
	}
}

func TestAfterABreakAHerdrTUIWorkspaceIsKnownByItsNameOrATerminal(t *testing.T) {
	seen := func(name string, terminals ...string) shares.Space {
		return shares.Space{Herdr: "tui", ID: "w4", Name: name, Terminals: terminals}
	}
	before := seen("sub", "term_a", "term_b")
	for name, test := range map[string]struct {
		after shares.Space
		same  bool
	}{
		"its folder's name changed":            {seen("repo", "term_b", "term_c"), true},
		"Herdr restarted and it kept its name": {seen("sub", "term_x"), true},
		"its name and terminals changed":       {seen("repo", "term_x"), false},
		"it has no terminals":                  {seen("repo"), false},
		"another ID has its terminal":          {shares.Space{Herdr: "tui", ID: "w5", Name: "repo", Terminals: []string{"term_a"}}, false},
	} {
		for _, agentFirst := range []bool{false, true} {
			for _, restart := range []bool{false, true} {
				dir := filepath.Join(t.TempDir(), "tickets")
				store := openStore(t, dir)
				store.SeeSpaces("tui", 0, []shares.Space{seen("repo", "term_a")})
				old := keyed(t, store, "repo", false).Key
				project(t)(store.Person().SaveProject("", 0, "Game", []string{old}))
				// Within one connection the ID is enough, and the rest is kept up to date.
				store.SeeSpaces("tui", 0, []shares.Space{seen("sub", "term_a")})
				store.SeeSpaces("tui", 0, []shares.Space{before})
				if keyed(t, store, "sub", false).Key != old {
					t.Fatalf("%s: a rename made it another space", name)
				}
				if restart {
					store.Close()
					store = openStore(t, dir)
				}
				source := terminal("w4:p1")
				source.Herdr = "tui"
				if agentFirst {
					must(t)(store.Agent(source).In(&test.after).Ask(ask("Q")))
				}
				store.SeeSpaces("tui", 1, []shares.Space{test.after})
				ticket := must(t)(store.Agent(source).In(&test.after).Ask(ask("Q")))
				for number := 1; number <= ticket.Number; number++ {
					if got := in(t, store, number) == "Game"; got != test.same {
						t.Fatalf("%s (agent first %v, restart %v): #%d in the project = %v", name, agentFirst, restart, number, got)
					}
				}
				if record, _ := store.Groups().Space(old); record.Closed() == test.same || test.same && record.Name != test.after.Name || !test.same && record.Terminals != nil {
					t.Fatalf("%s (agent first %v, restart %v): the old record is %+v", name, agentFirst, restart, record)
				}
				store.Close()
			}
		}
	}
}

func TestAWorktreeIsInItsWorkspacesProjects(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tickets")
	store := openStore(t, dir)
	parent := workspace("w1", "shop", nil)
	tree := workspace("w2", "shop-fix", &parent)
	store.SeeSpaces("tui", 0, []shares.Space{parent, tree})
	shop := project(t)(store.Person().SaveProject("", 0, "Shop", []string{keyed(t, store, "shop", false).Key}))
	source := terminal("w2:p1")
	source.Herdr = "tui"
	agent := store.Agent(source).In(&tree)
	must(t)(agent.Ask(Question{Title: text("Q"), Review: true, Project: text("Shop")}))
	must(t)(agent.Ask(ask("Q")))
	store.SeeSpaces("tui", 0, []shares.Space{parent})
	store.Close()
	store = openStore(t, dir)
	if in(t, store, 2) != "Shop" || !keyed(t, store, "shop-fix", true).Closed() {
		t.Fatalf("after it closed it is in %q", in(t, store, 2))
	}
	if err := store.Person().DeleteProject(shop.ID, shop.Revision); err != nil {
		t.Fatal(err)
	}
	// The workspace's record stays while a worktree's ticket needs it.
	if keyed(t, store, "shop", false).Key != keyed(t, store, "shop-fix", true).Parent {
		t.Fatalf("spaces = %+v", store.Groups().Spaces)
	}
}

func TestOnlySpacesInUseAreKept(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tickets")
	store := openStore(t, dir)
	name := filepath.Join(dir, projectsName)
	store.SeeSpaces("core", 0, []shares.Space{*space("sp1", "lantern"), *space("sp2", "engine")})
	if _, err := os.Stat(name); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a file was written for spaces nothing uses: %v", err)
	}
	must(t)(store.Agent(terminal("art")).In(space("sp1", "lantern")).Ask(ask("Q")))
	var file projectsFile
	data, _ := os.ReadFile(name)
	if json.Unmarshal(data, &file) != nil || len(file.Spaces) != 1 || file.Spaces[0].Name != "lantern" {
		t.Fatalf("file = %s", data)
	}
	if info, _ := os.Stat(name); info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v", info.Mode())
	}
	store.SeeSpaces("core", 0, nil)
	if spaces := store.Groups().Spaces; len(spaces) != 1 {
		t.Fatalf("spaces = %+v", spaces)
	}
	if err := store.Person().Delete(1); err != nil {
		t.Fatal(err)
	}
	if spaces := store.Groups().Spaces; len(spaces) != 0 {
		t.Fatalf("spaces = %+v", spaces)
	}
}

// Without the Herdr app's layout, a read names only some of the open spaces.
func TestAReadThatMayLeaveSpacesOutClosesNone(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tickets")
	store := openStore(t, dir)
	lantern, engine, idle := *space("sp1", "lantern"), *space("sp2", "engine"), *space("sp3", "idle")
	store.SeeSpaces("core", 0, []shares.Space{lantern, engine, idle})
	must(t)(store.Agent(terminal("art")).In(&lantern).Ask(ask("Q")))
	project(t)(store.Agent(terminal("art")).In(&engine).NewProject("Game"))
	open := func(want string) {
		t.Helper()
		var names []string
		for _, space := range store.Groups().Spaces {
			name := space.Name
			if space.Closed() {
				name += " closed"
			}
			names = append(names, name)
		}
		slices.Sort(names)
		if got := strings.Join(names, ", "); got != want {
			t.Fatalf("spaces = %s, want %s", got, want)
		}
	}
	key := keyed(t, store, "idle", false).Key
	store.SeeSomeSpaces("core", 0, []shares.Space{*space("sp2", "motor"), *space("sp4", "new")})
	open("idle, lantern, motor, new")
	store.SeeSomeSpaces("core", 1, nil)
	open("idle, lantern, motor, new")
	if keyed(t, store, "idle", false).Key != key {
		t.Fatal("a space nothing uses was forgotten")
	}
	// Also when Shepherdr starts meanwhile, for the spaces it kept.
	store.Close()
	store = openStore(t, dir)
	store.SeeSomeSpaces("core", 2, nil)
	open("lantern, motor")
	// The layout is back, without engine.
	store.SeeSpaces("core", 2, []shares.Space{lantern, idle})
	open("idle, lantern, motor closed")
	closed := keyed(t, store, "motor", true).ClosedAt
	store.SeeSpaces("core", 2, []shares.Space{lantern, idle})
	if again := keyed(t, store, "motor", true).ClosedAt; !again.Equal(closed) {
		t.Fatal("the space closed twice")
	}
}

func TestAProjectNameEditedInTheFileIsOneShortLine(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tickets")
	store := openStore(t, dir)
	if _, err := store.Person().SaveProject("", 0, "Game", nil); err != nil {
		t.Fatal(err)
	}
	store.Close()
	name := filepath.Join(dir, projectsName)
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	for written, want := range map[string]string{`\u001b[2JGa\u202eme\n#8 For you`: "[2JGame #8 For you", `\u202e\n`: "Project",
		strings.Repeat("W", 10_000): strings.Repeat("W", maxProjectName-1) + "…"} {
		if err := os.WriteFile(name, bytes.Replace(data, []byte(`"Game"`), []byte(`"`+written+`"`), 1), 0o600); err != nil {
			t.Fatal(err)
		}
		store := openStore(t, dir)
		if got := store.Groups().Projects[0].Name; got != want {
			t.Fatalf("%.50s is shown as %q", written, got)
		}
		// It can still be edited and saved.
		game := store.Groups().Projects[0]
		project(t)(store.Person().SaveProject(game.ID, game.Revision, game.Name, nil))
		store.Close()
	}
}

func TestProjectsThatCantBeReadAreLeftAlone(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tickets")
	store := openStore(t, dir)
	must(t)(store.Agent(terminal("art")).In(space("sp1", "lantern")).Ask(ask("Q")))
	store.Close()
	name := filepath.Join(dir, projectsName)
	if err := os.WriteFile(name, []byte(`{"version":2}`), 0o600); err != nil {
		t.Fatal(err)
	}
	store = openStore(t, dir)
	store.SeeSpaces("core", 0, []shares.Space{*space("sp1", "lantern")})
	art := store.Agent(terminal("art")).In(space("sp1", "lantern"))
	must(t)(art.Ask(ask("Q")))
	_, err := art.NewProject("Game")
	because(t, NotAllowed, err)
	_, err = store.Person().SaveProject("", 0, "Game", nil)
	because(t, NotAllowed, err)
	refused(t, NotAllowed)(store.Person().Move(1, ""))
	for _, number := range []int{1, 2} {
		if got := store.Groups().SpaceName(must(t)(store.Get(number))); got != "lantern" {
			t.Fatalf("#%d is in the space %q", number, got)
		}
	}
	if data, _ := os.ReadFile(name); string(data) != `{"version":2}` {
		t.Fatalf("the file became %s", data)
	}
}

func TestTheOldProjectTextIsIgnored(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tickets")
	store := openStore(t, dir)
	must(t)(store.Agent(nil).Ask(ask("Q")))
	store.Close()
	name := filepath.Join(dir, "1.json")
	data, _ := os.ReadFile(name)
	old := strings.Replace(string(data), `"number": 1,`, `"number": 1, "project": "lantern",`, 1)
	if err := os.WriteFile(name, []byte(old), 0o600); err != nil || old == string(data) {
		t.Fatal(err)
	}
	store = openStore(t, dir)
	if ticket := must(t)(store.Get(1)); ticket.Project != "" {
		t.Fatalf("project = %q", ticket.Project)
	}
}

func TestASpaceAnAgentShowedFirstWaitsForHome(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	store.SeeSpaces("core", 0, nil)
	ticket := must(t)(store.Agent(terminal("art")).In(space("sp1", "lantern")).Ask(ask("Q")))
	store.SeeSpaces("core", 0, nil) // read before the space opened
	if keyed(t, store, "lantern", false).Key != ticket.Space {
		t.Fatal("an older read closed it")
	}
	store.spaces[0].adopted = time.Now().Add(-2 * adoptedTime)
	store.SeeSpaces("core", 0, nil)
	if !keyed(t, store, "lantern", true).Closed() {
		t.Fatal("it never closed")
	}
}

func TestProjectCommands(t *testing.T) {
	server := serve(t)
	run := func(from string, want int, arguments ...string) string {
		t.Helper()
		stdout, stderr, code := server.ticket(from, arguments...)
		if code != want {
			t.Fatalf("%v = %d %q %q", arguments, code, stdout, stderr)
		}
		return stdout + stderr
	}
	if out := run("art", 0, "projects"); out != "No projects.\n" {
		t.Fatalf("projects = %q", out)
	}
	if out := run("art", 0, "new-project", "Lantern", "game"); out != "Created the project \"Lantern game\" with this terminal's space in it.\n" {
		t.Fatalf("new-project = %q", out)
	}
	project(t)(server.store.Person().SaveProject("", 0, "Engine", nil))
	if out := run("art", 0, "projects"); !strings.HasPrefix(out, "\"Engine\"  created by the person\n\"Lantern game\"  includes this space; created by this terminal\n") {
		t.Fatalf("projects = %q", out)
	}
	run("art", 0, "ask", "--title", "In it", "--review", "--project", "Lantern game")
	run("", 0, "ask", "--title", "Not in it", "--review")
	for _, refused := range [][]string{
		{"ask", "1", "--project", "Engine"}, {"ask", "--title", "Q", "--review", "--project", "Engine"}, {"list", "--project", "Nope"},
	} {
		if out := run("art", 1, refused...); strings.Contains(out, "Nope") && !strings.Contains(out, `use "Engine" or "Lantern game"`) {
			t.Fatalf("%v = %q", refused, out)
		}
	}
	run("", 1, "new-project", "Mine")
	run("", 1, "ask", "--title", "Q", "--review", "--project", "Lantern game")
	run("", 1, "list", "--space")
	run("art", 2, "new-project", "a\x1b[31mb")
	run("art", 2, "projects", "x")
	for _, arguments := range [][]string{{"list", "--project", "lantern game"}, {"list", "--space"}} {
		if out := run("art", 0, arguments...); !strings.Contains(out, `"In it"`) || strings.Contains(out, "Not in it") || !strings.Contains(out, `; project "Lantern game";`) {
			t.Fatalf("%v = %q", arguments, out)
		}
	}
	if out := run("", 0, "list", "--project", "Lantern game"); !strings.Contains(out, `"In it"`) {
		t.Fatalf("Outside Herdr can't filter: %q", out)
	}
	if slices.Contains([]string{commandHelp["projects"], commandHelp["new-project"]}, "") {
		t.Fatal("a command has no help")
	}
}
