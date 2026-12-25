package tickets

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/luiscleto/shepherdr/internal/shares"
)

const (
	projectsName   = "projects.json"
	maxProjectName = 40 // characters
	maxProjects    = 50
	// maxSpaceProjects is how many projects a space can be in before its agents
	// can't create another one.
	maxSpaceProjects = 5
	maxProjectSpaces = 500
	// adoptedTime is how long a space an agent's request showed first can be
	// missing from Home, whose read may be a little older.
	adoptedTime = 10 * time.Second

	tui = "tui"
)

// Project is a name and the spaces linked to it. It filters tickets and does
// nothing else.
type Project struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Spaces are the keys of the linked spaces.
	Spaces []string  `json:"spaces,omitempty"`
	By     Who       `json:"by"`
	At     time.Time `json:"at"`
	// Revision goes up with every edit.
	Revision int `json:"revision"`
}

// Space is a space or workspace. Its key is Shepherdr's own, because a Herdr
// TUI can give a closed workspace's ID to another one. Only those a ticket or
// a project refers to are kept on disk.
type Space struct {
	Key   string `json:"key"`
	Herdr string `json:"herdr"`
	ID    string `json:"id"`
	// Name is its last known name.
	Name string `json:"name"`
	// Parent is the key of the workspace Home groups this worktree under, or
	// last did.
	Parent string `json:"parent,omitempty"`
	// Terminals are the Herdr terminal IDs an open Herdr TUI workspace last had.
	Terminals []string  `json:"terminals,omitempty"`
	ClosedAt  time.Time `json:"closed_at,omitzero"`

	// order is its place in Home.
	order int
	// seen says a published Home has had it since Shepherdr started.
	seen    bool
	adopted time.Time
	// saved says it is in the file.
	saved bool
}

func (s Space) Closed() bool { return !s.ClosedAt.IsZero() }

func (s *Space) close() { s.ClosedAt, s.Terminals = now(), nil }

// still reports whether seen, which has this open space's ID, is this space.
// Herdr Core never gives an ID to another space. A Herdr TUI can, but only
// after it restarts, so there the ID is enough while the connection to it is
// unbroken. After a break its name must match too, or one of its terminals
// must still be there: a workspace nobody named takes its folder's name, which
// changes by itself.
func (s *Space) still(seen shares.Space, unbroken bool) bool {
	return s.Herdr != tui || unbroken || s.Name == seen.Name ||
		slices.ContainsFunc(s.Terminals, func(id string) bool { return slices.Contains(seen.Terminals, id) })
}

type projectsFile struct {
	Version  int       `json:"version"`
	Projects []Project `json:"projects"`
	Spaces   []Space   `json:"spaces"`
}

// Groups are the projects by name, and the spaces: open ones in Home's order,
// then closed ones, the last closed first.
type Groups struct {
	Projects []Project
	Spaces   []Space
	// Unreadable says the projects can't be read, and so can't be changed.
	Unreadable bool
}

// Space is the space with this key.
func (g Groups) Space(key string) (Space, bool) {
	index := slices.IndexFunc(g.Spaces, func(space Space) bool { return space.Key == key })
	if key == "" || index < 0 {
		return Space{}, false
	}
	return g.Spaces[index], true
}

// With are the projects that include a space: those linked to it, or to the
// workspace it is a worktree of.
func (g Groups) With(key string) []Project {
	space, found := g.Space(key)
	if !found {
		return nil
	}
	var with []Project
	for _, project := range g.Projects {
		if slices.Contains(project.Spaces, key) || space.Parent != "" && slices.Contains(project.Spaces, space.Parent) {
			with = append(with, project)
		}
	}
	return with
}

// Put is the project a ticket was put in, while that project exists.
func (g Groups) Put(t Ticket) (Project, bool) {
	index := slices.IndexFunc(g.Projects, func(project Project) bool { return project.ID == t.Project })
	if t.Project == "" || index < 0 {
		return Project{}, false
	}
	return g.Projects[index], true
}

// Of are the projects a ticket is in: the one it was put in, else every
// project that includes its space.
func (g Groups) Of(t Ticket) []Project {
	if put, found := g.Put(t); found {
		return []Project{put}
	}
	return g.With(t.Space)
}

// TerminalProject is a terminal's latest active project, by its ID.
type TerminalProject struct {
	Terminal shares.Source
	Project  string
	// At is when the terminal was last active on it.
	At time.Time
}

// LatestProjects are the latest active projects of the terminals that have one:
// the project of the ticket that terminal most recently created, changed,
// commented on, started, finished or was assigned. A ticket in several projects
// or none gives none.
func (g Groups) LatestProjects(tickets []Ticket) []TerminalProject {
	type last struct {
		terminal shares.Source
		ticket   Ticket
		at       time.Time
	}
	latest := map[string]last{}
	for _, ticket := range tickets {
		for _, entry := range ticket.Trail {
			var terminal *shares.Source
			switch entry.What {
			case Created, Asked, QuestionChanged, AskedAgain, TaskChanged, ReviewAsked, FileLinked, Commented, StartedIt, FinishedIt:
				terminal = entry.Who.Terminal
			case Assigned:
				if entry.Whom != nil {
					terminal = entry.Whom.Terminal
				}
			}
			if terminal == nil {
				continue
			}
			if key := terminalKey(*terminal); !entry.At.Before(latest[key].at) {
				latest[key] = last{*terminal, ticket, entry.At}
			}
		}
	}
	projects := make([]TerminalProject, 0, len(latest))
	for _, key := range slices.Sorted(maps.Keys(latest)) {
		if of := g.Of(latest[key].ticket); len(of) == 1 {
			projects = append(projects, TerminalProject{latest[key].terminal, of[0].ID, latest[key].at})
		}
	}
	return projects
}

// SpaceName is the name of a ticket's space, or empty for none. When the
// projects can't be read, it is the name the space of whoever wrote it had.
func (g Groups) SpaceName(t Ticket) string {
	if space, found := g.Space(t.Space); found {
		return space.ShownName()
	}
	if writer := t.Trail[0].Who; g.Unreadable && writer.Terminal != nil {
		return plainLine(writer.Terminal.Place)
	}
	return ""
}

// Groups are the projects and spaces as they are now.
func (s *Store) Groups() Groups {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.groups()
}

func (s *Store) groups() Groups {
	groups := Groups{Projects: slices.Clone(s.projects), Spaces: make([]Space, 0, len(s.spaces)), Unreadable: s.projectsUnreadable}
	slices.SortStableFunc(groups.Projects, func(a, b Project) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	for _, space := range s.spaces {
		groups.Spaces = append(groups.Spaces, *space)
	}
	slices.SortStableFunc(groups.Spaces, func(a, b Space) int {
		switch {
		case a.Closed() != b.Closed():
			if a.Closed() {
				return 1
			}
			return -1
		case a.Closed():
			return b.ClosedAt.Compare(a.ClosedAt)
		case a.Herdr != b.Herdr:
			return strings.Compare(a.Herdr, b.Herdr)
		}
		return a.order - b.order
	})
	return groups
}

func randomID() string {
	var value [8]byte
	_, _ = rand.Read(value[:]) // it never fails
	return hex.EncodeToString(value[:])
}

func validID(id string) bool {
	data, err := hex.DecodeString(id)
	return err == nil && len(data) == 8
}

// loadProjects reads the projects. A file that can't be read is left as it is:
// tickets still work, and projects can't be changed.
func (s *Store) loadProjects() {
	var file projectsFile
	err := s.read(projectsName, &file)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err == nil {
		err = file.check()
	}
	if err != nil {
		s.projectsUnreadable = true
		s.logger.Error("Projects can't be read, so they aren't shown and can't be changed", "file", projectsName, "error", err)
		return
	}
	// Names are checked when they are given, but the file may have been edited.
	for i, project := range file.Projects {
		file.Projects[i].Name = shown(project.Name, maxProjectName, "Project")
	}
	s.projects = file.Projects
	for _, space := range file.Spaces {
		space.saved = true
		s.spaces = append(s.spaces, &space)
	}
	s.projectsData, _ = encode(file)
}

func (f projectsFile) check() error {
	if f.Version != version {
		return errors.New("the file isn't one this Shepherdr can read")
	}
	keys := map[string]bool{}
	for _, space := range f.Spaces {
		if !validID(space.Key) || keys[space.Key] {
			return errors.New("a space has no key of its own")
		}
		keys[space.Key] = true
	}
	ids := map[string]bool{}
	for _, project := range f.Projects {
		if !validID(project.ID) || ids[project.ID] || (project.By.Kind == Terminal) != (project.By.Terminal != nil) {
			return errors.New("a project isn't one this Shepherdr can read")
		}
		ids[project.ID] = true
	}
	return nil
}

// used are the keys of the spaces that tickets, projects and also, which may be
// nil, refer to, with the workspaces their worktrees are grouped under.
func (s *Store) used(also *Space) map[string]bool {
	used := map[string]bool{}
	for _, ticket := range s.tickets {
		used[ticket.Space] = true
	}
	for _, project := range s.projects {
		for _, key := range project.Spaces {
			used[key] = true
		}
	}
	if also != nil {
		used[also.Key] = true
	}
	for _, space := range s.spaces {
		// A ticket that can't be read may refer to any of them.
		if len(s.unreadable) > 0 && space.saved {
			used[space.Key] = true
		}
	}
	for _, space := range s.spaces {
		if used[space.Key] && space.Parent != "" {
			used[space.Parent] = true
		}
	}
	return used
}

// saveProjects writes the projects and the spaces in use, when that changes the
// file.
func (s *Store) saveProjects(also *Space) error {
	if s.projectsUnreadable {
		return nil
	}
	used := s.used(also)
	file := projectsFile{Version: version, Projects: append([]Project{}, s.projects...), Spaces: []Space{}}
	for _, space := range s.spaces {
		if used[space.Key] {
			file.Spaces = append(file.Spaces, *space)
		}
	}
	data, err := encode(file)
	if err != nil {
		return err
	}
	if bytes.Equal(data, s.projectsData) || s.projectsData == nil && len(file.Projects) == 0 && len(file.Spaces) == 0 {
		return nil
	}
	if err := s.writeData(projectsName, data); err != nil {
		return err
	}
	s.projectsData = data
	for _, space := range s.spaces {
		space.saved = used[space.Key]
	}
	return nil
}

// tidy forgets closed spaces nothing refers to and saves the rest.
func (s *Store) tidy() error {
	used := s.used(nil)
	s.spaces = slices.DeleteFunc(s.spaces, func(space *Space) bool { return space.Closed() && !used[space.Key] })
	return s.saveProjects(nil)
}

// tidySpaces is tidy where a failure changes nothing the caller asked for. What
// changed is saved with the next change.
func (s *Store) tidySpaces() {
	if err := s.tidy(); err != nil {
		s.logger.Error("The spaces that tickets and projects use couldn't be saved", "error", err)
	}
}

func (s *Store) space(match func(*Space) bool) *Space {
	if index := slices.IndexFunc(s.spaces, match); index >= 0 {
		return s.spaces[index]
	}
	return nil
}

// record is the record of an open space. Herdr Core never gives an ID to
// another space, so one that comes back is the same one. A Herdr TUI does, so
// a workspace that closed stays closed.
func (s *Store) record(herdr, id string) *Space {
	space := s.space(func(space *Space) bool {
		return space.Herdr == herdr && space.ID == id && (herdr != tui || !space.Closed())
	})
	if space != nil {
		space.ClosedAt = time.Time{}
	}
	return space
}

func (s *Store) newSpace(seen shares.Space) *Space {
	space := &Space{Key: randomID(), Herdr: seen.Herdr, ID: seen.ID, Name: seen.Name, order: len(s.spaces), adopted: now()}
	s.spaces = append(s.spaces, space)
	return space
}

// SeeSpaces takes every space a Herdr has open, in Home's order, from the Home
// Shepherdr just published over this connection to it.
func (s *Store) SeeSpaces(herdr string, connection uint64, open []shares.Space) {
	s.seeSpaces(herdr, connection, open, true)
}

// SeeSomeSpaces is SeeSpaces for a read that may leave out open spaces, so it
// closes none.
func (s *Store) SeeSomeSpaces(herdr string, connection uint64, open []shares.Space) {
	s.seeSpaces(herdr, connection, open, false)
}

func (s *Store) seeSpaces(herdr string, connection uint64, open []shares.Space, every bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	last, watched := s.connections[herdr]
	unbroken := watched && last == connection
	s.connections[herdr] = connection
	byID := make(map[string]shares.Space, len(open))
	for _, space := range open {
		byID[space.ID] = space
	}
	// moved says only terminals changed, which nobody is shown.
	changed, moved := false, false
	for _, space := range s.spaces {
		if !every || space.Herdr != herdr || space.Closed() {
			continue
		}
		seen, present := byID[space.ID]
		if present && space.still(seen, unbroken) ||
			!present && !space.seen && time.Since(space.adopted) < adoptedTime {
			continue
		}
		space.close()
		changed = true
	}
	keys := make(map[string]string, len(open))
	for order, seen := range open {
		count := len(s.spaces)
		space := s.record(herdr, seen.ID)
		if space == nil {
			space = s.newSpace(seen)
		}
		changed = changed || len(s.spaces) != count || !space.seen || space.Name != seen.Name || space.order != order
		moved = moved || !slices.Equal(space.Terminals, seen.Terminals)
		space.Name, space.Terminals, space.order, space.seen = seen.Name, seen.Terminals, order, true
		keys[seen.ID] = space.Key
	}
	for _, seen := range open {
		if seen.Parent == nil || keys[seen.Parent.ID] == "" {
			continue
		}
		space := s.record(herdr, seen.ID)
		changed = changed || space.Parent != keys[seen.Parent.ID]
		space.Parent = keys[seen.Parent.ID]
	}
	if changed || moved {
		s.tidySpaces()
	}
	if changed {
		s.announce()
	}
}

// adopt is the record of the space a fresh read found a caller in, under the
// same rules as SeeSpaces, which may not have had it yet.
func (s *Store) adopt(seen *shares.Space) *Space {
	if seen == nil {
		return nil
	}
	parent := s.adopt(seen.Parent)
	last, watched := s.connections[seen.Herdr]
	unbroken := seen.Connection != nil && watched && *seen.Connection == last
	space := s.record(seen.Herdr, seen.ID)
	if space != nil && !space.still(*seen, unbroken) {
		space.close()
		space = nil
	}
	if space == nil {
		space = s.newSpace(*seen)
	}
	space.Name, space.Terminals = seen.Name, seen.Terminals
	if parent != nil {
		space.Parent = parent.Key
	}
	return space
}

// sameProject reports two names that look the same, here or in what agents
// read, where every quotation mark looks alike.
func sameProject(a, b string) bool { return sameLabel(quoted(a), quoted(b)) }

func named(projects []Project, name string) (Project, bool) {
	index := slices.IndexFunc(projects, func(project Project) bool { return sameProject(project.Name, name) })
	if index < 0 {
		return Project{}, false
	}
	return projects[index], true
}

// projectNames writes the names an agent may use, such as "Moon" or "Sun".
func projectNames(projects []Project) string {
	names := make([]string, 0, len(projects))
	for _, project := range projects {
		names = append(names, quoted(project.Name))
	}
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}

func (s *Store) changeable() error {
	if s.projectsUnreadable {
		return refuse(NotAllowed, "Shepherdr can't read its projects, so it can't change them; its log says why")
	}
	return nil
}

// projectName checks a name for the project with this ID, or for a new one.
func (s *Store) projectName(id, name string) (string, error) {
	name, err := checkLine("the project's name", name, maxProjectName)
	if err != nil {
		return "", err
	}
	for _, own := range ownNames {
		if looksLike(name, own) {
			return "", refuse(Invalid, "a project can't have this name, because Shepherdr uses %s itself; pick another one", quoted(own))
		}
	}
	for _, project := range s.projects {
		if project.ID != id && sameProject(project.Name, name) {
			return "", refuse(Invalid, "there's already a project that looks the same: %s", quoted(project.Name))
		}
	}
	return name, nil
}

// replaceProjects keeps a new list of projects, or on an error the old one.
func (s *Store) replaceProjects(projects []Project) error {
	before := s.projects
	s.projects = projects
	if err := s.tidy(); err != nil {
		s.projects = before
		s.logger.Error("Projects couldn't be saved", "error", err)
		return errors.New("Shepherdr couldn't save the project, so nothing changed")
	}
	s.announce()
	return nil
}

func (s *Store) addProject(name string, spaces []string, by Who) (Project, error) {
	if len(s.projects) >= maxProjects {
		return Project{}, refuse(Full, "there are already %d projects, the most there can be", maxProjects)
	}
	project := Project{ID: randomID(), Name: name, Spaces: spaces, By: by, At: now(), Revision: 1}
	return project, s.replaceProjects(append(slices.Clone(s.projects), project))
}

// NewProject creates a project linked to the caller's own space, and no other.
func (a Agent) NewProject(name string) (Project, error) {
	s := a.store
	s.mu.Lock()
	defer s.mu.Unlock()
	if a.who.Terminal == nil {
		return Project{}, refuse(NotAllowed, "Shepherdr can't tell which terminal this is, so it can't create a project; the person can")
	}
	if a.space == nil {
		return Project{}, refuse(NotAllowed, "this terminal isn't in a space, so it can't create a project; the person can")
	}
	if err := s.changeable(); err != nil {
		return Project{}, err
	}
	name, err := s.projectName("", name)
	if err != nil {
		return Project{}, err
	}
	space := s.adopt(a.space)
	if with := s.groups().With(space.Key); len(with) >= maxSpaceProjects {
		return Project{}, refuse(Full, "this space is already in %d projects, the most an agent can add to; use %s", len(with), projectNames(with))
	}
	return s.addProject(name, []string{space.Key}, a.who)
}

// choose is the project of the caller's space with this name.
func (a Agent) choose(name string) (Project, error) {
	if a.who.Terminal == nil {
		return Project{}, refuse(NotAllowed, "Shepherdr can't tell which space this is, so it can't choose a project; leave out --project, and the person can put the ticket in one")
	}
	s := a.store
	if err := s.changeable(); err != nil {
		return Project{}, err
	}
	var with []Project
	if space := s.adopt(a.space); space != nil {
		with = s.groups().With(space.Key)
	}
	if project, found := named(with, name); found {
		return project, nil
	}
	if len(with) == 0 {
		return Project{}, refuse(NotAllowed, "this terminal's space isn't in a project, so leave out --project")
	}
	return Project{}, refuse(NotAllowed, "%s isn't a project of this terminal's space; use %s", quoted(plainLine(name)), projectNames(with))
}

// Projects are every project, and which include the caller's space.
func (a Agent) Projects() (all []Project, here map[string]bool, err error) {
	s := a.store
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.projectsUnreadable {
		return nil, nil, refuse(NotFound, "Shepherdr can't read its projects; its log says why")
	}
	here = map[string]bool{}
	space := s.adopt(a.space)
	groups := s.groups()
	if space != nil {
		for _, project := range groups.With(space.Key) {
			here[project.ID] = true
		}
	}
	return groups.Projects, here, nil
}

// Listed are the tickets in the named project, if any, and with ownSpace only
// those of the caller's own space.
func (a Agent) Listed(tickets []Ticket, project string, ownSpace bool) ([]Ticket, error) {
	s := a.store
	s.mu.Lock()
	defer s.mu.Unlock()
	var space *Space
	if ownSpace {
		if a.who.Terminal == nil {
			return nil, refuse(NotAllowed, "Shepherdr can't tell which space this is; use shepherdr ticket list")
		}
		if space = s.adopt(a.space); space == nil {
			return nil, refuse(NotAllowed, "this terminal isn't in a space; use shepherdr ticket list")
		}
	}
	groups := s.groups()
	wanted := ""
	if project != "" {
		if groups.Unreadable {
			return nil, refuse(NotFound, "Shepherdr can't read its projects; its log says why")
		}
		found, ok := named(groups.Projects, project)
		if !ok {
			if len(groups.Projects) == 0 {
				return nil, refuse(NotFound, "there are no projects")
			}
			return nil, refuse(NotFound, "there's no project %s; use %s", quoted(plainLine(project)), projectNames(groups.Projects))
		}
		wanted = found.ID
	}
	return slices.DeleteFunc(slices.Clone(tickets), func(t Ticket) bool {
		return space != nil && t.Space != space.Key ||
			wanted != "" && !slices.ContainsFunc(groups.Of(t), func(project Project) bool { return project.ID == wanted })
	}), nil
}

// SaveProject creates a project, or with an id changes the one the person saw
// at revision. spaces are the keys of all its linked spaces.
func (p Person) SaveProject(id string, revision int, name string, spaces []string) (Project, error) {
	s := p.store
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.changeable(); err != nil {
		return Project{}, err
	}
	index := -1
	if id != "" {
		var err error
		if index, err = s.editing(id, revision); err != nil {
			return Project{}, err
		}
	}
	name, err := s.projectName(id, name)
	if err != nil {
		return Project{}, err
	}
	var linked []string
	for _, key := range spaces {
		if s.space(func(space *Space) bool { return space.Key == key }) == nil {
			return Project{}, refuse(NotFound, "something you ticked has closed; look again")
		}
		if !slices.Contains(linked, key) {
			linked = append(linked, key)
		}
	}
	if len(linked) > maxProjectSpaces {
		return Project{}, refuse(Full, "a project can have at most %d linked", maxProjectSpaces)
	}
	if index < 0 {
		return s.addProject(name, linked, person)
	}
	project := s.projects[index]
	if project.Name == name && len(linked) == len(project.Spaces) &&
		!slices.ContainsFunc(linked, func(key string) bool { return !slices.Contains(project.Spaces, key) }) {
		return project, nil
	}
	project.Name, project.Spaces = name, linked
	project.Revision++
	projects := slices.Clone(s.projects)
	projects[index] = project
	return project, s.replaceProjects(projects)
}

// editing finds a project the person changes as they saw it at revision.
func (s *Store) editing(id string, revision int) (int, error) {
	index := slices.IndexFunc(s.projects, func(project Project) bool { return project.ID == id })
	if index < 0 {
		return -1, refuse(NotFound, "this project was deleted")
	}
	if s.projects[index].Revision != revision {
		return -1, refuse(Stale, "this project has changed")
	}
	return index, nil
}

// DeleteProject removes a project as the person saw it at revision. No ticket
// changes: one that was put in it follows its space again.
func (p Person) DeleteProject(id string, revision int) error {
	s := p.store
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.changeable(); err != nil {
		return err
	}
	index, err := s.editing(id, revision)
	if err != nil {
		return err
	}
	return s.replaceProjects(slices.Delete(slices.Clone(s.projects), index, index+1))
}

// Move puts a ticket in one project or, without an id, lets it follow its space
// again.
func (p Person) Move(number int, id string) (Ticket, error) {
	s := p.store
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.changeable(); err != nil {
		return Ticket{}, err
	}
	groups := s.groups()
	to, found := groups.Put(Ticket{Project: id})
	if id != "" && !found {
		return Ticket{}, refuse(NotFound, "that project was deleted")
	}
	return s.changeLocked(number, 0, func(t *Ticket) error {
		if now, _ := groups.Put(*t); now.ID == to.ID {
			return nil
		}
		t.Project = to.ID
		t.add(Entry{Who: person, What: Moved, Text: to.Name})
		return nil
	})
}

// PutBy is who put the ticket in its project: the person who last moved it, or
// whoever made the ticket with one.
func (t Ticket) PutBy() Who {
	for _, entry := range slices.Backward(t.Trail) {
		if entry.What == Moved {
			return entry.Who
		}
	}
	return t.Trail[0].Who
}

// shown is a name on one line of at most limit characters, or otherwise if
// that shows nothing.
func shown(name string, limit int, otherwise string) string {
	runes := []rune(plainLine(name))
	if len(runes) > limit {
		runes = append(runes[:limit-1], '…')
	}
	if name = string(runes); blank(name) {
		return otherwise
	}
	return name
}

// ShownName is the space's name on one line, for showing.
func (s Space) ShownName() string {
	if s.Herdr == tui {
		return shown(s.Name, maxTitle, "Workspace")
	}
	return shown(s.Name, maxTitle, "Space")
}
