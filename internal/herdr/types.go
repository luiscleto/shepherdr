package herdr

import (
	"encoding/json"
	"fmt"
	"sort"
)

const Protocol = 19

type Status string

const (
	StatusWorking Status = "working"
	StatusBlocked Status = "blocked"
	StatusIdle    Status = "idle"
	StatusDone    Status = "done"
	StatusUnknown Status = "unknown"
	// StatusError comes only from the Herdr app's core; the Herdr TUI never reports it.
	StatusError Status = "error"
)

func (s Status) Valid() bool {
	switch s {
	case StatusWorking, StatusBlocked, StatusIdle, StatusDone, StatusUnknown:
		return true
	default:
		return false
	}
}

type AgentSession struct {
	Agent  string `json:"agent"`
	Kind   string `json:"kind"`
	Source string `json:"source"`
	Value  string `json:"value"`
}

type AgentInfo struct {
	Agent          *string       `json:"agent"`
	AgentSession   *AgentSession `json:"agent_session"`
	AgentStatus    Status        `json:"agent_status"`
	DisplayAgent   *string       `json:"display_agent"`
	Name           *string       `json:"name"`
	PaneID         string        `json:"pane_id"`
	Revision       uint64        `json:"revision"`
	StateChangeSeq uint64        `json:"state_change_seq"`
	TabID          string        `json:"tab_id"`
	TerminalID     string        `json:"terminal_id"`
	Title          *string       `json:"title"`
	WorkspaceID    string        `json:"workspace_id"`
}

type PaneInfo struct {
	CWD                   string  `json:"cwd"`
	Focused               bool    `json:"focused"`
	Label                 *string `json:"label"`
	PaneID                string  `json:"pane_id"`
	TabID                 string  `json:"tab_id"`
	TerminalID            string  `json:"terminal_id"`
	TerminalTitle         string  `json:"terminal_title"`
	TerminalTitleStripped string  `json:"terminal_title_stripped"`
	WorkspaceID           string  `json:"workspace_id"`
}

type TabInfo struct {
	Focused     bool   `json:"focused"`
	Label       string `json:"label"`
	Number      uint   `json:"number"`
	PaneCount   uint   `json:"pane_count"`
	TabID       string `json:"tab_id"`
	WorkspaceID string `json:"workspace_id"`
}

type WorkspaceInfo struct {
	ActiveTabID string        `json:"active_tab_id"`
	Focused     bool          `json:"focused"`
	Label       string        `json:"label"`
	Number      uint          `json:"number"`
	WorkspaceID string        `json:"workspace_id"`
	Worktree    *WorktreeInfo `json:"worktree"`
}

type WorktreeInfo struct {
	IsLinkedWorktree bool   `json:"is_linked_worktree"`
	RepoKey          string `json:"repo_key"`
	CheckoutPath     string `json:"checkout_path"`
	Valid            bool   `json:"-"`
}

func (w *WorktreeInfo) UnmarshalJSON(data []byte) error {
	w.Valid = false
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil || fields == nil {
		return nil
	}
	linked, hasLinked := fields["is_linked_worktree"]
	repoKey, hasRepoKey := fields["repo_key"]
	checkoutPath := fields["checkout_path"]
	if !hasLinked || !hasRepoKey || json.Unmarshal(linked, &w.IsLinkedWorktree) != nil ||
		json.Unmarshal(repoKey, &w.RepoKey) != nil || w.RepoKey == "" {
		return nil
	}
	if checkoutPath != nil {
		_ = json.Unmarshal(checkoutPath, &w.CheckoutPath)
	}
	w.Valid = true
	return nil
}

type Rectangle struct {
	Height int `json:"height"`
	Width  int `json:"width"`
	X      int `json:"x"`
	Y      int `json:"y"`
}

type LayoutPane struct {
	Focused bool      `json:"focused"`
	PaneID  string    `json:"pane_id"`
	Rect    Rectangle `json:"rect"`
}

type LayoutInfo struct {
	FocusedPaneID string       `json:"focused_pane_id"`
	Panes         []LayoutPane `json:"panes"`
	TabID         string       `json:"tab_id"`
	WorkspaceID   string       `json:"workspace_id"`
	Zoomed        bool         `json:"zoomed"`
}

type Snapshot struct {
	// CoreID is Herdr Core's own: it stays through its restarts. Its terminal IDs
	// start with it. The Herdr TUI has none.
	CoreID string `json:"-"`
	// NoLayout: Herdr Core has no layout from the Herdr app, or one without a
	// single space. Workspaces then lists only spaces live terminals name, so
	// a space it leaves out may still be open.
	NoLayout           bool            `json:"-"`
	Agents             []AgentInfo     `json:"agents"`
	FocusedPaneID      string          `json:"focused_pane_id"`
	FocusedTabID       string          `json:"focused_tab_id"`
	FocusedWorkspaceID string          `json:"focused_workspace_id"`
	Layouts            []LayoutInfo    `json:"layouts"`
	Panes              []PaneInfo      `json:"panes"`
	Protocol           uint32          `json:"protocol"`
	Tabs               []TabInfo       `json:"tabs"`
	Version            string          `json:"version"`
	Workspaces         []WorkspaceInfo `json:"workspaces"`
}

type Agent struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Status Status `json:"status"`
	// Pinned is set only on Herdr Core, from the herdr.pinned label.
	Pinned bool `json:"pinned,omitempty"`
}

type Terminal struct {
	Actions []TerminalAction `json:"actions"`
	Agent   *Agent           `json:"agent,omitempty"`
	// AgentKey picks the agent shortcut row and nothing else: a known agent's
	// short key, or empty.
	AgentKey   string  `json:"agent_key,omitempty"`
	ManualName *string `json:"manual_name,omitempty"`
	// OwnName is the terminal's own name in its Herdr: ManualName, or the name a
	// Herdr Core terminal was started with. The page doesn't get it.
	OwnName    string `json:"-"`
	PaneID     string `json:"pane_id"`
	TerminalID string `json:"terminal_id"`
	Title      string `json:"title"`
}

type TerminalAction string

const (
	TerminalActionSplit  TerminalAction = "split_terminal"
	TerminalActionRename TerminalAction = "rename_terminal"
	TerminalActionClose  TerminalAction = "close_terminal"
	// Herdr Core agents only: pin to the top of the Herdr app's agent lists,
	// or unpin.
	TerminalActionPin   TerminalAction = "pin_agent"
	TerminalActionUnpin TerminalAction = "unpin_agent"
)

type Tab struct {
	Current bool   `json:"current"`
	ID      string `json:"id"`
	Label   string `json:"label"`
	// ManualName is the name a person gave a Herdr Core tab; without one the
	// app names it after its program or agent.
	ManualName *string    `json:"manual_name,omitempty"`
	Number     uint       `json:"number"`
	Terminals  []Terminal `json:"terminals"`
}

type Workspace struct {
	AgentCounts      *AgentCounts      `json:"agent_counts,omitempty"`
	Actions          []WorkspaceAction `json:"actions"`
	CheckoutPath     string            `json:"checkout_path,omitempty"`
	GroupAgentCounts *AgentCounts      `json:"group_agent_counts,omitempty"`
	ID               string            `json:"id"`
	Label            string            `json:"label"`
	ManualName       *string           `json:"manual_name,omitempty"`
	Number           uint              `json:"number"`
	Tabs             []Tab             `json:"tabs"`
	Worktrees        []Workspace       `json:"worktrees,omitempty"`
}

type AgentCounts struct {
	Working int `json:"working,omitempty"`
	Blocked int `json:"blocked,omitempty"`
	Error   int `json:"error,omitempty"`
	Idle    int `json:"idle,omitempty"`
	Done    int `json:"done,omitempty"`
	Unknown int `json:"unknown,omitempty"`
}

// HomeAction is an action for Home as a whole. Only Herdr Core with the Herdr
// app offers one: New space.
type HomeAction string

const HomeActionCreateSpace HomeAction = "create_space"

type Home struct {
	Actions []HomeAction `json:"actions,omitempty"`
	// AppWindow is "closed" while Herdr Core's app window is closed, so New
	// space and New terminal start in core; it is omitted otherwise.
	AppWindow    string      `json:"app_window,omitempty"`
	BlockedCount int         `json:"blocked_count"`
	ErrorCount   int         `json:"error_count"`
	WorkingCount int         `json:"working_count"`
	Workspaces   []Workspace `json:"workspaces"`
}

func Project(snapshot Snapshot) (Home, error) {
	workspaceSources := make(map[string]WorkspaceInfo, len(snapshot.Workspaces))
	for _, workspace := range snapshot.Workspaces {
		if workspace.WorkspaceID == "" {
			return Home{}, incoherent("workspace has an empty id")
		}
		if _, exists := workspaceSources[workspace.WorkspaceID]; exists {
			return Home{}, incoherent("workspace id is duplicated")
		}
		workspaceSources[workspace.WorkspaceID] = workspace
	}

	tabSources := make(map[string]TabInfo, len(snapshot.Tabs))
	tabsByWorkspace := make(map[string][]TabInfo, len(snapshot.Workspaces))
	for _, tab := range snapshot.Tabs {
		if tab.TabID == "" {
			return Home{}, incoherent("tab has an empty id")
		}
		if _, exists := tabSources[tab.TabID]; exists {
			return Home{}, incoherent("tab id is duplicated")
		}
		if _, exists := workspaceSources[tab.WorkspaceID]; !exists {
			return Home{}, incoherent("tab references an unknown workspace")
		}
		tabSources[tab.TabID] = tab
		tabsByWorkspace[tab.WorkspaceID] = append(tabsByWorkspace[tab.WorkspaceID], tab)
	}
	for _, workspace := range snapshot.Workspaces {
		if workspace.ActiveTabID == "" {
			continue
		}
		tab, exists := tabSources[workspace.ActiveTabID]
		if !exists || tab.WorkspaceID != workspace.WorkspaceID {
			return Home{}, incoherent("workspace active tab is unknown or mismatched")
		}
	}

	paneSources := make(map[string]PaneInfo, len(snapshot.Panes))
	terminalIDs := make(map[string]struct{}, len(snapshot.Panes))
	panesByTab := make(map[string][]PaneInfo, len(snapshot.Tabs))
	for _, pane := range snapshot.Panes {
		if pane.PaneID == "" || pane.TerminalID == "" {
			return Home{}, incoherent("pane has an empty pane or terminal id")
		}
		if _, exists := paneSources[pane.PaneID]; exists {
			return Home{}, incoherent("pane id is duplicated")
		}
		if _, exists := terminalIDs[pane.TerminalID]; exists {
			return Home{}, incoherent("terminal id is duplicated")
		}
		tab, exists := tabSources[pane.TabID]
		if !exists || tab.WorkspaceID != pane.WorkspaceID {
			return Home{}, incoherent("pane references an unknown or mismatched tab")
		}
		if _, exists := workspaceSources[pane.WorkspaceID]; !exists {
			return Home{}, incoherent("pane references an unknown workspace")
		}
		paneSources[pane.PaneID] = pane
		terminalIDs[pane.TerminalID] = struct{}{}
		panesByTab[pane.TabID] = append(panesByTab[pane.TabID], pane)
	}
	if snapshot.FocusedWorkspaceID != "" {
		if _, exists := workspaceSources[snapshot.FocusedWorkspaceID]; !exists {
			return Home{}, incoherent("focused workspace is unknown")
		}
	}
	if snapshot.FocusedTabID != "" {
		tab, exists := tabSources[snapshot.FocusedTabID]
		if !exists || (snapshot.FocusedWorkspaceID != "" && tab.WorkspaceID != snapshot.FocusedWorkspaceID) {
			return Home{}, incoherent("focused tab is unknown or mismatched")
		}
	}
	if snapshot.FocusedPaneID != "" {
		pane, exists := paneSources[snapshot.FocusedPaneID]
		if !exists || (snapshot.FocusedWorkspaceID != "" && pane.WorkspaceID != snapshot.FocusedWorkspaceID) ||
			(snapshot.FocusedTabID != "" && pane.TabID != snapshot.FocusedTabID) {
			return Home{}, incoherent("focused pane is unknown or mismatched")
		}
	}

	agentsByPane := make(map[string]Agent, len(snapshot.Agents))
	agentKeysByPane := make(map[string]string, len(snapshot.Agents))
	home := Home{Workspaces: []Workspace{}}
	for _, source := range snapshot.Agents {
		if !source.AgentStatus.Valid() {
			return Home{}, &InvalidStatusError{Status: string(source.AgentStatus)}
		}
		pane, exists := paneSources[source.PaneID]
		if !exists || pane.WorkspaceID != source.WorkspaceID || pane.TabID != source.TabID || pane.TerminalID != source.TerminalID {
			return Home{}, incoherent("agent references an unknown or mismatched terminal")
		}
		if _, exists := agentsByPane[source.PaneID]; exists {
			return Home{}, incoherent("pane has duplicate agent decoration")
		}
		name := firstNonEmpty(source.Name, source.Title, source.DisplayAgent, source.Agent)
		kind := valueOrEmpty(source.DisplayAgent)
		if kind == "" {
			kind = valueOrEmpty(source.Agent)
		}
		if name == "" {
			name = "Agent"
		}
		agentsByPane[source.PaneID] = Agent{Kind: kind, Name: name, Status: source.AgentStatus}
		// The detected agent, never display_agent, which is free text.
		agentKeysByPane[source.PaneID] = agentKey(valueOrEmpty(source.Agent))
		switch source.AgentStatus {
		case StatusWorking:
			home.WorkingCount++
		case StatusBlocked:
			home.BlockedCount++
		case StatusError:
			home.ErrorCount++
		}
	}

	layoutsByTab := make(map[string][]LayoutInfo, len(snapshot.Layouts))
	for _, layout := range snapshot.Layouts {
		layoutsByTab[layout.TabID] = append(layoutsByTab[layout.TabID], layout)
	}

	for _, workspaceSource := range snapshot.Workspaces {
		workspace := Workspace{
			Actions: AvailableWorkspaceActions(snapshot, workspaceSource.WorkspaceID), ID: workspaceSource.WorkspaceID,
			Label: displayWorkspaceLabel(workspaceSource.Label), Number: workspaceSource.Number, Tabs: []Tab{},
		}
		if target, found, applicable := ResolveWorkspaceAction(snapshot, WorkspaceActionCreateWorktree, workspace.ID); found && applicable && target.CheckoutPath != "" {
			workspace.CheckoutPath = target.CheckoutPath
		}
		tabs := append([]TabInfo(nil), tabsByWorkspace[workspace.ID]...)
		sort.Slice(tabs, func(i, j int) bool {
			if tabs[i].Number != tabs[j].Number {
				return tabs[i].Number < tabs[j].Number
			}
			return tabs[i].TabID < tabs[j].TabID
		})
		for _, tabSource := range tabs {
			tab := Tab{
				Current: tabSource.TabID == workspaceSource.ActiveTabID,
				ID:      tabSource.TabID, Label: displayTabLabel(tabSource.Label), Number: tabSource.Number, Terminals: []Terminal{},
			}
			for _, pane := range orderPanes(panesByTab[tab.ID], layoutsByTab[tab.ID], workspace.ID, tab.ID) {
				terminalActions := availableTerminalActions(snapshot.Version)
				if pane.CWD == "" && len(terminalActions) > 0 {
					terminalActions = []TerminalAction{TerminalActionRename}
				}
				terminal := Terminal{
					Actions: terminalActions, AgentKey: agentKeysByPane[pane.PaneID], PaneID: pane.PaneID, TerminalID: pane.TerminalID,
				}
				if agent, exists := agentsByPane[pane.PaneID]; exists {
					copy := agent
					terminal.Agent = &copy
				}
				terminal.ManualName = paneManualName(pane)
				terminal.OwnName = valueOrEmpty(terminal.ManualName)
				terminal.Title = displayTerminalTitle(pane, terminal.Agent, terminal.ManualName)
				tab.Terminals = append(tab.Terminals, terminal)
			}
			workspace.Tabs = append(workspace.Tabs, tab)
		}
		counts := countAgents([]Workspace{workspace})
		if counts.nonzero() {
			workspace.AgentCounts = &counts
		}
		if terminalManagementAvailable(snapshot.Version) {
			_, workspaceCanClose := ResolveWorkspaceCloseAction(snapshot, workspace.ID)
			if terminalCount(workspace) > 1 || workspaceCanClose {
				for tabIndex := range workspace.Tabs {
					for terminalIndex := range workspace.Tabs[tabIndex].Terminals {
						workspace.Tabs[tabIndex].Terminals[terminalIndex].Actions = append(
							workspace.Tabs[tabIndex].Terminals[terminalIndex].Actions,
							TerminalActionClose,
						)
					}
				}
			}
		}
		home.Workspaces = append(home.Workspaces, workspace)
	}

	assignContextualTitles(&home)
	home.Workspaces = groupWorktrees(home.Workspaces, snapshot.Workspaces)
	return home, nil
}

func groupWorktrees(workspaces []Workspace, sources []WorkspaceInfo) []Workspace {
	type candidates struct {
		ordinary []string
		linked   []string
	}
	byRepo := make(map[string]*candidates)
	for _, source := range sources {
		if source.Worktree == nil || !source.Worktree.Valid {
			continue
		}
		candidate := byRepo[source.Worktree.RepoKey]
		if candidate == nil {
			candidate = &candidates{}
			byRepo[source.Worktree.RepoKey] = candidate
		}
		if source.Worktree.IsLinkedWorktree {
			candidate.linked = append(candidate.linked, source.WorkspaceID)
		} else {
			candidate.ordinary = append(candidate.ordinary, source.WorkspaceID)
		}
	}

	parentForChild := make(map[string]string)
	childrenForParent := make(map[string]map[string]struct{})
	for _, candidate := range byRepo {
		if len(candidate.ordinary) != 1 || len(candidate.linked) == 0 {
			continue
		}
		parentID := candidate.ordinary[0]
		children := make(map[string]struct{}, len(candidate.linked))
		for _, childID := range candidate.linked {
			parentForChild[childID] = parentID
			children[childID] = struct{}{}
		}
		childrenForParent[parentID] = children
	}

	grouped := make([]Workspace, 0, len(workspaces))
	for _, workspace := range workspaces {
		if _, isChild := parentForChild[workspace.ID]; isChild {
			continue
		}
		childIDs, isParent := childrenForParent[workspace.ID]
		if !isParent {
			grouped = append(grouped, workspace)
			continue
		}
		workspace.Worktrees = make([]Workspace, 0, len(childIDs))
		members := []Workspace{workspace}
		for _, candidate := range workspaces {
			if _, ok := childIDs[candidate.ID]; !ok {
				continue
			}
			workspace.Worktrees = append(workspace.Worktrees, candidate)
			members = append(members, candidate)
		}
		counts := countAgents(members)
		if counts.nonzero() {
			workspace.GroupAgentCounts = &counts
		}
		grouped = append(grouped, workspace)
	}
	return grouped
}

func (c AgentCounts) nonzero() bool {
	return c.Working != 0 || c.Blocked != 0 || c.Error != 0 || c.Idle != 0 || c.Done != 0 || c.Unknown != 0
}

func countAgents(workspaces []Workspace) AgentCounts {
	var counts AgentCounts
	for _, workspace := range workspaces {
		for _, tab := range workspace.Tabs {
			for _, terminal := range tab.Terminals {
				if terminal.Agent == nil {
					continue
				}
				switch terminal.Agent.Status {
				case StatusWorking:
					counts.Working++
				case StatusBlocked:
					counts.Blocked++
				case StatusError:
					counts.Error++
				case StatusIdle:
					counts.Idle++
				case StatusDone:
					counts.Done++
				case StatusUnknown:
					counts.Unknown++
				}
			}
		}
	}
	return counts
}

func orderPanes(panes []PaneInfo, layouts []LayoutInfo, workspaceID, tabID string) []PaneInfo {
	fallback := append([]PaneInfo(nil), panes...)
	sort.Slice(fallback, func(i, j int) bool { return fallback[i].PaneID < fallback[j].PaneID })
	if len(layouts) != 1 || layouts[0].WorkspaceID != workspaceID || layouts[0].TabID != tabID || layouts[0].Zoomed {
		return fallback
	}
	layout := layouts[0]
	if len(layout.Panes) != len(panes) {
		return fallback
	}
	byID := make(map[string]PaneInfo, len(panes))
	for _, pane := range panes {
		byID[pane.PaneID] = pane
	}
	type positionedPane struct {
		pane PaneInfo
		rect Rectangle
	}
	positioned := make([]positionedPane, 0, len(layout.Panes))
	seen := make(map[string]struct{}, len(layout.Panes))
	for _, candidate := range layout.Panes {
		pane, exists := byID[candidate.PaneID]
		if !exists || candidate.Rect.Width <= 0 || candidate.Rect.Height <= 0 {
			return fallback
		}
		if _, duplicate := seen[candidate.PaneID]; duplicate {
			return fallback
		}
		seen[candidate.PaneID] = struct{}{}
		positioned = append(positioned, positionedPane{pane: pane, rect: candidate.Rect})
	}
	sort.Slice(positioned, func(i, j int) bool {
		if positioned[i].rect.Y != positioned[j].rect.Y {
			return positioned[i].rect.Y < positioned[j].rect.Y
		}
		if positioned[i].rect.X != positioned[j].rect.X {
			return positioned[i].rect.X < positioned[j].rect.X
		}
		return positioned[i].pane.PaneID < positioned[j].pane.PaneID
	})
	ordered := make([]PaneInfo, 0, len(positioned))
	for _, item := range positioned {
		ordered = append(ordered, item.pane)
	}
	return ordered
}

func assignContextualTitles(home *Home) {
	for workspaceIndex := range home.Workspaces {
		workspace := &home.Workspaces[workspaceIndex]
		if terminalCount(*workspace) != 1 {
			continue
		}
		for tabIndex := range workspace.Tabs {
			if len(workspace.Tabs[tabIndex].Terminals) == 1 {
				terminal := &workspace.Tabs[tabIndex].Terminals[0]
				if terminal.ManualName == nil {
					terminal.Title = workspace.Label
				}
			}
		}
	}

	for workspaceIndex := range home.Workspaces {
		workspace := &home.Workspaces[workspaceIndex]
		if terminalCount(*workspace) <= 1 {
			continue
		}
		for tabIndex := range workspace.Tabs {
			counts := make(map[string]int)
			used := make(map[string]struct{})
			for terminalIndex := range workspace.Tabs[tabIndex].Terminals {
				terminal := &workspace.Tabs[tabIndex].Terminals[terminalIndex]
				counts[terminal.Title]++
				used[terminal.Title] = struct{}{}
			}
			nextSuffix := make(map[string]int)
			for terminalIndex := range workspace.Tabs[tabIndex].Terminals {
				terminal := &workspace.Tabs[tabIndex].Terminals[terminalIndex]
				if terminal.ManualName == nil && counts[terminal.Title] > 1 {
					base := terminal.Title
					for {
						nextSuffix[base]++
						candidate := fmt.Sprintf("%s %d", base, nextSuffix[base])
						if _, exists := used[candidate]; exists {
							continue
						}
						terminal.Title = candidate
						used[candidate] = struct{}{}
						break
					}
				}
			}
		}
	}
}

func terminalCount(workspace Workspace) int {
	total := 0
	for _, tab := range workspace.Tabs {
		total += len(tab.Terminals)
	}
	return total
}

func displayWorkspaceLabel(label string) string {
	if label == "" {
		return "Workspace"
	}
	return label
}

func displayTabLabel(label string) string {
	if label == "" {
		return "Tab"
	}
	return label
}

func paneManualName(pane PaneInfo) *string {
	if pane.Label == nil || *pane.Label == "" {
		return nil
	}
	name := *pane.Label
	return &name
}

func displayTerminalTitle(pane PaneInfo, agent *Agent, manualName *string) string {
	if manualName != nil {
		return *manualName
	}
	if agent != nil && agent.Name != "Agent" {
		return agent.Name
	}
	if pane.TerminalTitleStripped != "" {
		return pane.TerminalTitleStripped
	}
	if pane.TerminalTitle != "" {
		return pane.TerminalTitle
	}
	return "Terminal"
}

func incoherent(detail string) error {
	return &IncoherentSnapshotError{Detail: detail}
}

func firstNonEmpty(values ...*string) string {
	for _, value := range values {
		if value != nil && *value != "" {
			return *value
		}
	}
	return ""
}

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
