package server

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"

	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/shares"
)

// madeTerminal is a terminal of the made-up Herdrs.
type madeTerminal struct {
	Herdr, Pane, ID, Space, Tab, Agent, Status, OwnName string
	PID                                                 int
	Start                                               uint64
	// Down is a terminal that Herdr Core starts again: it is there without a process.
	Down bool
}

type madeSpace struct{ Herdr, ID, Name, Parent string }

// madeWorld is what the Herdrs have. Home shows it as it was when it was last
// published.
type madeWorld struct {
	terminals        []madeTerminal
	spaces           []madeSpace
	coreLive         bool
	coreAnswers      bool
	coreID           string
	coreVersion      string
	canType          bool
	noLayout         bool
	gap              uint64
	nextPID          int
	nextID           int
	ended            []benchProcess
	allIDs           []string
	home, tuiHome    herdr.State
	shown, tuiShown  benchHerdr
	seenCore, seenUI *benchSeen
}

const firstPID = 1<<22 + 10

func newWorld() *madeWorld {
	w := &madeWorld{coreLive: true, coreAnswers: true, coreID: "core", coreVersion: "0.1.22", canType: true, gap: 1, nextPID: firstPID}
	w.spaces = []madeSpace{{"core", "s1", "harbor", ""}, {"core", "s2", "lantern", ""}, {"core", "s3", "harbor / \"fix\"\u202e", "s1"}, {"tui", "w1", "harbor", ""}, {"tui", "w2", "", ""}}
	w.add("core", "s1", "qa", "codex", "idle")
	w.add("core", "s1", "art", "claude-code", "working")
	w.add("core", "s2", "", "claude-code", "idle")
	w.add("core", "s3", "", "my \"own\"\u200d agent", "done")
	w.add("core", "", "", "codex", "blocked")
	w.add("tui", "w1", "", "claude", "idle")
	w.add("tui", "w2", "", "codex", "working")
	w.add("core", "s2", "logs", "", "")
	return w
}

func (w *madeWorld) add(name, space, tab, agent, status string) *madeTerminal {
	w.nextID++
	w.nextPID++
	terminal := madeTerminal{Herdr: name, Space: space, Tab: tab, Agent: agent, Status: status, PID: w.nextPID, Start: uint64(1000 + w.nextID)}
	if name == "core" {
		terminal.Pane = fmt.Sprintf("t%d", w.nextID)
		terminal.ID = w.coreID + ":" + terminal.Pane
	} else {
		// A Herdr TUI gives the lowest free ID again.
		number := 1
		for slices.ContainsFunc(w.terminals, func(other madeTerminal) bool { return other.Pane == fmt.Sprintf("p%d", number) }) {
			number++
		}
		terminal.Pane, terminal.ID = fmt.Sprintf("p%d", number), fmt.Sprintf("term-%d", number)
	}
	if !slices.Contains(w.allIDs, terminal.Pane) {
		w.allIDs = append(w.allIDs, terminal.Pane)
	}
	w.terminals = append(w.terminals, terminal)
	return &w.terminals[len(w.terminals)-1]
}

func (w *madeWorld) find(pane string) *madeTerminal {
	for index := range w.terminals {
		if w.terminals[index].Pane == pane {
			return &w.terminals[index]
		}
	}
	return nil
}

func (w *madeWorld) remove(pane string) {
	w.terminals = slices.DeleteFunc(w.terminals, func(terminal madeTerminal) bool { return terminal.Pane == pane })
}

func (w *madeWorld) spaceName(name, id string) string {
	for _, space := range w.spaces {
		if space.Herdr == name && space.ID == id {
			return space.Name
		}
	}
	return ""
}

// state is one Herdr as its Home would show it now.
func (w *madeWorld) state(name string) (herdr.State, benchHerdr) {
	state := herdr.State{Connection: herdr.ConnectionLive, HasHome: true, HerdrVersion: "0.8.2", Gap: w.gap}
	shown := benchHerdr{Live: true, Panes: []benchPane{}}
	if name == "core" {
		state.Snapshot.CoreID, state.Snapshot.NoLayout, state.HerdrVersion = w.coreID, w.noLayout, w.coreVersion
		shown.ID, shown.Old = w.coreID, !herdr.CoreCanSend(w.coreVersion)
		if !w.coreLive {
			state.Connection, state.LastKnown = herdr.ConnectionReconnecting, true
			shown.Live, shown.Old = false, false
		}
	}
	workspaces := map[string]*herdr.Workspace{}
	order := []string{}
	for _, space := range w.spaces {
		if space.Herdr == name {
			state.Snapshot.Workspaces = append(state.Snapshot.Workspaces, herdr.WorkspaceInfo{WorkspaceID: space.ID, Label: space.Name})
			workspaces[space.ID] = &herdr.Workspace{ID: space.ID, Label: space.Name}
			order = append(order, space.ID)
		}
	}
	workspaces[""] = &herdr.Workspace{ID: "", Label: "Other terminals"}
	order = append(order, "")
	for _, terminal := range w.terminals {
		// A space that closed doesn't show its terminals.
		if terminal.Herdr != name || workspaces[terminal.Space] == nil {
			continue
		}
		state.Snapshot.Panes = append(state.Snapshot.Panes, herdr.PaneInfo{PaneID: terminal.Pane, TerminalID: terminal.ID, WorkspaceID: terminal.Space})
		seen := herdr.Terminal{PaneID: terminal.Pane, TerminalID: terminal.ID, OwnName: terminal.OwnName}
		if terminal.Agent != "" {
			seen.Agent = &herdr.Agent{Kind: terminal.Agent, Name: terminal.Agent, Status: herdr.Status(terminal.Status)}
			state.Snapshot.Agents = append(state.Snapshot.Agents, herdr.AgentInfo{PaneID: terminal.Pane, TerminalID: terminal.ID, AgentStatus: herdr.Status(terminal.Status)})
		}
		workspace := workspaces[terminal.Space]
		index := slices.IndexFunc(workspace.Tabs, func(tab herdr.Tab) bool { return tab.Label == terminal.Tab })
		if index < 0 {
			index = len(workspace.Tabs)
			tab := herdr.Tab{Label: terminal.Tab, Number: uint(index + 1)}
			if terminal.Tab != "" {
				tab.ManualName = &terminal.Tab
			}
			workspace.Tabs = append(workspace.Tabs, tab)
		}
		workspace.Tabs[index].Terminals = append(workspace.Tabs[index].Terminals, seen)
		pane := benchPane{Space: terminal.Space, Pane: terminal.Pane, ID: terminal.ID, Agent: terminal.Agent}
		if terminal.Agent != "" {
			pane.Status = terminal.Status
		}
		shown.Panes = append(shown.Panes, pane)
	}
	for _, space := range w.spaces {
		if space.Herdr == name && space.Parent != "" && workspaces[space.Parent] != nil {
			workspaces[space.Parent].Worktrees = append(workspaces[space.Parent].Worktrees, *workspaces[space.ID])
			order = slices.DeleteFunc(order, func(id string) bool { return id == space.ID })
		}
	}
	for _, id := range order {
		if id != "" || len(workspaces[id].Tabs) > 0 {
			state.Home.Workspaces = append(state.Home.Workspaces, *workspaces[id])
		}
	}
	return state, shown
}

// source is the terminal as a check of its process finds it.
func (w *madeWorld) source(terminal madeTerminal) shares.Source {
	state, _ := w.state(terminal.Herdr)
	labels, _ := shareTerminal(state.Home, terminal.Pane, terminal.Herdr == "core")
	return shares.Source{Herdr: terminal.Herdr, PaneID: terminal.Pane, TerminalID: terminal.ID, PID: terminal.PID, Start: terminal.Start, Place: labels.Place, Tab: labels.Tab, Agent: terminal.Agent}
}

// spaceOf is the space a fresh read finds the terminal in.
func (w *madeWorld) spaceOf(terminal madeTerminal, connected bool) *shares.Space {
	state, _ := w.state(terminal.Herdr)
	var connection *uint64
	if connected {
		connection = &w.gap
	}
	return terminalSpace(openSpaces(herdr.Backend(terminal.Herdr), state.Snapshot, state.Home, connection), state.Snapshot, terminal.Pane)
}

// publish has the Homes show what is there now.
func (w *madeWorld) publish() {
	w.home, w.shown = w.state("core")
	w.tuiHome, w.tuiShown = w.state("tui")
	seen := func(name string, state herdr.State) *benchSeen {
		out := &benchSeen{Herdr: name, Connection: state.Gap, Every: !state.Snapshot.NoLayout, Spaces: []benchSpace{}}
		for _, space := range openSpaces(herdr.Backend(name), state.Snapshot, state.Home, &state.Gap) {
			out.Spaces = append(out.Spaces, *spaceFact(&space))
		}
		return out
	}
	w.seenUI = seen("tui", w.tuiHome)
	if w.coreLive {
		w.seenCore = seen("core", w.home)
	}
}

// facts are the world for one step.
func (b *bench) facts(w *madeWorld, connected bool) *benchWorld {
	b.tuiNow, b.coreNow = w.tuiHome, w.home
	out := &benchWorld{Core: w.shown, TUI: w.tuiShown, CanType: w.canType, Fresh: []benchFresh{}, Found: []benchFound{}, Agents: []benchLive{}, Processes: slices.Clone(w.ended)}
	for _, terminal := range w.terminals {
		if !terminal.Down {
			out.Processes = append(out.Processes, benchProcess{terminal.PID, terminal.Start})
		}
		live := benchLive{Gone: "empty"}
		switch {
		case terminal.Herdr == "core" && !w.coreAnswers:
			live = benchLive{Gone: "unread"}
		case terminal.Agent != "" && !terminal.Down:
			source := w.source(terminal)
			live = benchLive{Terminal: &source, Space: spaceFact(w.spaceOf(terminal, connected)), Status: terminal.Status}
		}
		out.Fresh = append(out.Fresh, benchFresh{Herdr: terminal.Herdr, ID: terminal.Pane, Live: live})
	}
	if !w.coreAnswers {
		for _, id := range w.allIDs {
			if id[0] == 't' && w.find(id) == nil {
				out.Fresh = append(out.Fresh, benchFresh{Herdr: "core", ID: id, Live: benchLive{Gone: "unread"}})
			}
		}
	}
	for _, seen := range []*benchSeen{w.seenUI, w.seenCore} {
		if seen != nil {
			out.Seen = append(out.Seen, *seen)
		}
	}
	w.seenUI, w.seenCore = nil, nil
	// What an ID alone names is today's own answer.
	before := b.world
	b.world = out
	b.show()
	herdrs := shares.Herdrs{TUI: b.lookup("tui"), Core: b.lookup("core")}
	for _, id := range w.allIDs {
		live, err := herdrs.AgentByID(context.Background(), id)
		if fact := liveFact(live, err); err != nil {
			out.Found = append(out.Found, benchFound{ID: id, Gone: fact.Gone})
		} else {
			out.Found = append(out.Found, benchFound{ID: id, Herdr: live.Source.Herdr})
		}
	}
	if b.server != nil {
		b.server.projector.SetState(b.tuiNow)
		b.server.coreProjector.SetState(b.coreNow)
		agents, reached := b.server.AgentTerminals()
		out.Reached = reached
		for _, live := range agents {
			out.Agents = append(out.Agents, liveFact(live, nil))
		}
	}
	b.world = before
	return out
}

var (
	madeAgents = []string{"codex", "claude-code", "claude", "pi", "", "my \"own\"\u200d agent"}
	madeStates = []string{"idle", "working", "blocked", "done", "unknown", "error"}
	madeNames  = []string{"harbor", "lantern", "harbor / \"fix\"\u202e", "", "tide\npool", "\u2028", "日本 spaces", "Space"}
)

func pick[T any](random *rand.Rand, from []T) T { return from[random.IntN(len(from))] }

// turn changes something at random.
func (w *madeWorld) turn(random *rand.Rand) {
	var terminal *madeTerminal
	if len(w.terminals) > 0 {
		terminal = &w.terminals[random.IntN(len(w.terminals))]
	}
	switch n := random.IntN(40); {
	case n < 18 && terminal != nil:
		if terminal.Agent != "" {
			terminal.Status = pick(random, madeStates[:4])
			if random.IntN(6) == 0 {
				terminal.Status = pick(random, madeStates)
			}
		}
	case n < 20 && terminal != nil:
		terminal.Agent, terminal.Status = pick(random, madeAgents), "idle"
	case n < 22 && terminal != nil:
		// It starts again: another process in the same terminal.
		w.nextPID++
		terminal.PID, terminal.Start, terminal.Down = w.nextPID, terminal.Start+1, random.IntN(3) == 0
	case n < 23 && terminal != nil:
		// Another program gets the same process ID.
		terminal.Start++
	case n < 26 && terminal != nil && len(w.terminals) > 4:
		w.remove(terminal.Pane)
	case n < 29 && len(w.terminals) < 10:
		var in []madeSpace
		name := pick(random, []string{"core", "core", "tui"})
		for _, space := range w.spaces {
			if space.Herdr == name {
				in = append(in, space)
			}
		}
		space := ""
		if len(in) > 0 && random.IntN(6) > 0 {
			space = pick(random, in).ID
		}
		if space != "" || name == "core" {
			added := w.add(name, space, pick(random, []string{"", "", "qa", "art"}), pick(random, madeAgents), "idle")
			added.OwnName = pick(random, []string{"", "", "builder", "the person"})
		}
	case n < 31:
		w.coreLive = !w.coreLive
		w.coreAnswers = w.coreLive || random.IntN(2) == 0
		w.gap++
	case n < 32:
		w.gap++
	case n < 33:
		w.coreVersion = pick(random, []string{"0.1.22", "0.1.22", "0.1.19", "odd"})
	case n < 34:
		w.canType = random.IntN(4) > 0
	case n < 35:
		w.noLayout = !w.noLayout
	case n < 37 && len(w.spaces) > 0:
		w.spaces[random.IntN(len(w.spaces))].Name = pick(random, madeNames)
	case n < 38 && len(w.spaces) > 1:
		gone := random.IntN(len(w.spaces))
		space := w.spaces[gone]
		w.spaces = slices.Delete(w.spaces, gone, gone+1)
		w.terminals = slices.DeleteFunc(w.terminals, func(terminal madeTerminal) bool { return terminal.Herdr == space.Herdr && terminal.Space == space.ID })
		for index := range w.spaces {
			if w.spaces[index].Herdr == space.Herdr && w.spaces[index].Parent == space.ID {
				w.spaces[index].Parent = ""
			}
		}
	case n < 39 && len(w.spaces) < 7:
		name, letter := "core", "s"
		if random.IntN(2) == 0 {
			name, letter = "tui", "w"
		}
		for number := 1; ; number++ {
			id := fmt.Sprintf("%s%d", letter, number)
			if name == "core" && random.IntN(2) == 0 {
				id = fmt.Sprintf("%s%d", letter, number+random.IntN(20))
			}
			if !slices.ContainsFunc(w.spaces, func(space madeSpace) bool { return space.ID == id }) {
				w.spaces = append(w.spaces, madeSpace{name, id, pick(random, madeNames), ""})
				break
			}
		}
	case len(w.spaces) > 1:
		a, b := random.IntN(len(w.spaces)), random.IntN(len(w.spaces))
		if a != b && w.spaces[a].Herdr == w.spaces[b].Herdr && w.spaces[b].Parent == "" &&
			!slices.ContainsFunc(w.spaces, func(space madeSpace) bool { return space.Herdr == w.spaces[a].Herdr && space.Parent == w.spaces[a].ID }) {
			w.spaces[a].Parent = w.spaces[b].ID
		} else {
			w.spaces[a].Parent = ""
		}
	}
}
