package herdr

// Makes up states of the Herdr TUI and writes what today's code answers, for
// `fuzz cases` in fuzz.blood to answer the same. project.sh lays this file over
// internal/herdr.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type tuiMaker struct{ *rand.Rand }

func (m tuiMaker) of(values ...string) string { return values[m.IntN(len(values))] }

func (m tuiMaker) rarely() bool { return m.IntN(70) == 0 }

func (m tuiMaker) odd() any {
	return []any{nil, 1.5, -3, "text", true, []any{}, map[string]any{}, []any{"x"}, "1", "", 1 << 40}[m.IntN(11)]
}

func (m tuiMaker) maybe(values ...string) any {
	if m.IntN(3) == 0 {
		return nil
	}
	return m.of(values...)
}

func (m tuiMaker) title() string {
	return m.of("", "", " ", "Terminal", "claude", "✳ Claude Code", "bash", "bash", "zsh 2", "zsh", "zsh", "bash 1", "bash 2", "a\u2028b", "<b>&", "日本語", "\u202eabc")
}

func (m tuiMaker) folder() string {
	return m.of("", "/", "/srv/repo", "/srv/repo", "/home/person/work", "relative/x", "~", "/a b", "/über/ñ")
}

func (m tuiMaker) worktree() any {
	switch m.IntN(12) {
	case 0, 1, 2, 3, 4:
		return nil
	case 5:
		if m.IntN(3) == 0 {
			return m.odd()
		}
	}
	w := map[string]any{"is_linked_worktree": m.IntN(3) > 0, "repo_key": m.of("r1", "r1", "r2", "r3"), "checkout_path": m.of("/srv/repo", "/srv/a", "/srv/b", ""), "repo_name": "x"}
	if m.IntN(15) == 0 {
		w[m.of("is_linked_worktree", "repo_key", "checkout_path")] = m.odd()
	}
	if m.IntN(25) == 0 {
		delete(w, m.of("is_linked_worktree", "repo_key", "checkout_path"))
	}
	if m.IntN(40) == 0 {
		w["Repo_Key"] = "r9"
	}
	return w
}

// spoil changes one member of one of the things in a list.
func (m tuiMaker) spoil(list []any, names ...string) {
	if len(list) > 0 && m.rarely() {
		list[m.IntN(len(list))].(map[string]any)[m.of(names...)] = m.odd()
	}
	if len(list) > 0 && m.rarely() {
		list[m.IntN(len(list))].(map[string]any)[m.of(names...)] = m.of("w1", "w1:t1", "w1:p1", "term1", "nowhere", "")
	}
}

func (m tuiMaker) result() map[string]any {
	workspaces, tabs, panes, agents, layouts := []any{}, []any{}, []any{}, []any{}, []any{}
	for wi := range m.IntN(6) {
		w := "w" + strconv.Itoa(wi+1)
		active := ""
		for ti := range m.IntN(4) {
			t := w + ":t" + strconv.Itoa(ti+1)
			if active == "" || m.IntN(3) == 0 {
				active = t
			}
			tabs = append(tabs, map[string]any{"focused": m.IntN(2) == 0, "label": m.of("", "", "main", " ", "<t>", "2"), "number": m.IntN(4), "pane_count": m.IntN(3), "tab_id": t, "workspace_id": w})
			placed := []any{}
			front := ""
			for range m.IntN(5) {
				n := strconv.Itoa(len(panes) + 1)
				p := w + ":p" + m.of("", "", "A") + n
				if front == "" || m.IntN(3) == 0 {
					front = p
				}
				pane := map[string]any{"cwd": m.folder(), "focused": m.IntN(2) == 0, "label": m.maybe("", "", "named", "bash", "bash 2"), "pane_id": p, "tab_id": t, "terminal_id": "term" + n, "terminal_title": m.title(), "terminal_title_stripped": m.title(), "workspace_id": w}
				if m.IntN(2) == 0 {
					delete(pane, m.of("label", "terminal_title", "terminal_title_stripped", "cwd"))
				}
				panes = append(panes, pane)
				if m.IntN(3) == 0 {
					a := map[string]any{"agent": m.maybe("claude", "codex", "", "Claude Code", "pi", "amp"), "agent_status": m.of("working", "blocked", "idle", "done", "unknown"), "display_agent": m.maybe("Claude", "", "Codex", "x"), "name": m.maybe("", "", "worker", "bash"), "pane_id": p, "revision": m.IntN(9), "state_change_seq": m.IntN(9), "tab_id": t, "terminal_id": "term" + n, "title": m.maybe("", "", "does things"), "workspace_id": w}
					if m.IntN(3) == 0 {
						a["agent_session"] = map[string]any{"agent": "claude", "kind": "id", "source": "x", "value": "y"}
					}
					if m.rarely() {
						a["agent_status"] = m.of("", "error", "Working", "other")
					}
					agents = append(agents, a)
				}
				if m.IntN(25) > 0 {
					placed = append(placed, map[string]any{"focused": false, "pane_id": p, "rect": map[string]any{"height": m.IntN(40) - 1, "width": m.IntN(90) - 1, "x": m.IntN(3) * 40, "y": m.IntN(3) * 20}})
				}
			}
			if m.IntN(20) == 0 && len(placed) > 0 {
				placed = append(placed, placed[0])
			}
			if m.IntN(15) == 0 {
				front = m.of("", "nowhere")
			}
			m.Shuffle(len(placed), func(a, b int) { placed[a], placed[b] = placed[b], placed[a] })
			for range 1 + max(0, m.IntN(20)-18) {
				if m.IntN(20) > 0 {
					layouts = append(layouts, map[string]any{"focused_pane_id": front, "panes": placed, "tab_id": t, "workspace_id": w, "zoomed": m.IntN(10) == 0})
				}
			}
		}
		if m.IntN(15) == 0 {
			active = ""
		}
		one := map[string]any{"active_tab_id": active, "focused": false, "label": m.of("", "alpha", "beta", " ", "<w>"), "number": m.IntN(9), "workspace_id": w}
		if tree := m.worktree(); tree != nil || m.IntN(2) == 0 {
			one["worktree"] = tree
		}
		workspaces = append(workspaces, one)
	}
	m.spoil(workspaces, "active_tab_id", "label", "number", "workspace_id")
	m.spoil(tabs, "label", "number", "tab_id", "workspace_id", "pane_count")
	m.spoil(panes, "cwd", "label", "pane_id", "tab_id", "terminal_id", "workspace_id", "terminal_title")
	m.spoil(agents, "agent", "agent_status", "agent_session", "pane_id", "tab_id", "terminal_id", "workspace_id", "name", "revision")
	m.spoil(layouts, "focused_pane_id", "panes", "tab_id", "workspace_id", "zoomed")
	if len(agents) > 0 && m.rarely() {
		agents = append(agents, agents[0])
	}
	m.Shuffle(len(panes), func(a, b int) { panes[a], panes[b] = panes[b], panes[a] })
	m.Shuffle(len(tabs), func(a, b int) { tabs[a], tabs[b] = tabs[b], tabs[a] })
	s := map[string]any{"agents": agents, "focused_pane_id": nil, "focused_tab_id": "", "focused_workspace_id": "", "layouts": layouts, "panes": panes, "protocol": 22, "tabs": tabs, "version": "0.9.5", "workspaces": workspaces}
	if len(panes) > 0 && m.IntN(2) == 0 {
		p := panes[m.IntN(len(panes))].(map[string]any)
		s["focused_pane_id"], s["focused_tab_id"], s["focused_workspace_id"] = p["pane_id"], p["tab_id"], p["workspace_id"]
		if m.IntN(20) == 0 {
			s[m.of("focused_pane_id", "focused_tab_id", "focused_workspace_id")] = m.of("w1", "w1:t1", "w1:t2", "nowhere", "")
		}
	}
	if m.IntN(6) == 0 {
		s["version"] = m.of("0.9.0", "0.9.3", "0.8.2", "0.8.9", "0.9.6", "1.0.0", "0.9.5-beta.1", "0.9.5+build", "0.9", "v0.9.5", "", "0.09.5", "0.10.0-rc.1", "0.9.0-rc.1", "x", "0.9.5-", "0.9.99999999999999999999")
	}
	if m.IntN(60) == 0 {
		s["protocol"] = []any{21, 23, 0, "22", -1, 1 << 33}[m.IntN(6)]
	}
	if m.rarely() {
		s[m.of("agents", "layouts", "panes", "tabs", "workspaces", "version")] = m.odd()
	}
	kind := "session_snapshot"
	if m.IntN(300) == 0 {
		kind = m.of("", "other", "ok")
	}
	return map[string]any{"snapshot": s, "type": kind}
}

// tuiAnswer is what Client.Snapshot does with a result, and which actions there are.
func tuiAnswer(data []byte) string {
	var result snapshotResult
	if err := json.Unmarshal(data, &result); err != nil {
		return "error " + strconv.Quote(fmt.Errorf("decode Herdr snapshot: %w", err).Error())
	}
	if result.Type != "session_snapshot" {
		return "error " + strconv.Quote(fmt.Sprintf("Herdr returned unexpected snapshot response type %q", result.Type))
	}
	warning, err := checkCompatibility(result.Snapshot.Version, result.Snapshot.Protocol)
	if err != nil {
		return "error " + strconv.Quote(err.Error())
	}
	home, err := Project(result.Snapshot)
	if err != nil {
		return "error " + strconv.Quote(err.Error())
	}
	text, err := json.Marshal(home)
	if err != nil {
		return "error " + strconv.Quote(err.Error())
	}
	out := strconv.Quote(warning) + "\t" + string(text)
	for _, w := range result.Snapshot.Workspaces {
		for _, action := range []WorkspaceAction{WorkspaceActionCreateWorktree, WorkspaceActionCloseWorkspace, WorkspaceActionCloseGroup, WorkspaceActionDeleteCheckout} {
			if target, found, applies := ResolveWorkspaceAction(result.Snapshot, action, w.WorkspaceID); found && applies {
				out += "\t" + strconv.Quote(strings.Join(slices.Concat([]string{w.WorkspaceID, string(action), target.CheckoutPath, target.WorktreeSource.WorkspaceID, target.WorktreeSource.CWD}, target.ScopeWorkspaceIDs), "|"))
			}
		}
	}
	return out
}

func TestSideTUI(t *testing.T) {
	folder := os.Getenv("SIDE_CASES")
	if folder == "" {
		t.Skip("SIDE_CASES isn't set")
	}
	count, err := strconv.Atoi(os.Getenv("SIDE_COUNT"))
	if err != nil {
		t.Fatal(err)
	}
	seed, err := strconv.ParseUint(os.Getenv("SIDE_SEED"), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	m := tuiMaker{rand.New(rand.NewPCG(seed, 2))}
	files := []*bufio.Writer{}
	for _, name := range []string{"cases", "go"} {
		file, err := os.Create(folder + "/" + name)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		out := bufio.NewWriter(file)
		defer out.Flush()
		files = append(files, out)
	}
	errors := map[string]int{}
	failed := 0
	for range count {
		data, err := json.Marshal(m.result())
		if err != nil {
			t.Fatal(err)
		}
		result := tuiAnswer(data)
		if strings.HasPrefix(result, "error") {
			failed++
			errors[result[:min(len(result), 75)]]++
		}
		fmt.Fprintf(files[0], "%s\n", data)
		fmt.Fprintln(files[1], result)
	}
	t.Logf("%d cases, %d of them errors of %d kinds", count, failed, len(errors))
}
