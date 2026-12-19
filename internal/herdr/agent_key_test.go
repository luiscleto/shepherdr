package herdr

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestCoreAgentKeyPrefersTheReportThenTheRunningProgram(t *testing.T) {
	for _, test := range []struct {
		app  string
		argv []string
		want string
	}{
		{"claude-code", []string{"/bin/zsh"}, "claude"},
		{"codex", nil, "codex"},
		{"omp", nil, "omp"},
		{"antigravity", nil, "antigravity"},
		{"agy", nil, "antigravity"},
		{"droid", nil, "droid"},
		// The report wins over the program, even when it names no known agent.
		{"codex", []string{"gemini"}, "codex"},
		{"newagent", []string{"gemini"}, ""},
		{"claude\x1b[31m", nil, ""},
		{"vim", nil, ""},
		// No report: what runs decides.
		{"", []string{"/usr/bin/gemini"}, "gemini"},
		{"", []string{"node", "/usr/lib/node_modules/.bin/gemini"}, "gemini"},
		{"", []string{"grok"}, "grok"},
		{"", []string{"agy"}, "antigravity"},
		{"", []string{"qwen"}, "qwen"},
		{"", []string{"cat", "claude"}, ""},
		{"", []string{"-bash"}, ""},
		{"", nil, ""},
	} {
		terminal := CoreTerminal{Argv: []string{"/bin/bash"}}
		if test.argv != nil {
			terminal.Foreground = &CoreForeground{Argv: test.argv}
		}
		if test.app != "" {
			terminal.Status = &CoreStatus{App: test.app, State: "idle"}
		}
		if got := coreAgentKey(terminal); got != test.want {
			t.Errorf("app %q, argv %q: got %q, want %q", test.app, test.argv, got, test.want)
		}
	}
}

// The running program picks the row only: the terminal still has no agent.
func TestProjectCoreGivesAnUnreportedAgentAKeyButNoStatus(t *testing.T) {
	_, home, err := ProjectCore(CoreRead{CoreID: "core", Terminals: []CoreTerminal{
		{Address: "t1", Argv: []string{"/bin/bash"}, Foreground: &CoreForeground{Argv: []string{"gemini"}}},
	}}, "")
	if err != nil {
		t.Fatal(err)
	}
	terminal := home.Workspaces[0].Tabs[0].Terminals[0]
	if terminal.AgentKey != "gemini" || terminal.Agent != nil || home.Workspaces[0].AgentCounts != nil {
		t.Fatalf("terminal = %+v, counts = %+v", terminal, home.Workspaces[0].AgentCounts)
	}
}

func TestProjectTakesTheAgentKeyFromTheDetectedAgent(t *testing.T) {
	text := func(value string) *string { return &value }
	for _, test := range []struct{ agent, display, want string }{
		{"claude", "Codex", "claude"},
		{"agy", "", "antigravity"},
		{"qodercli", "", "qoder"},
		{"newagent", "claude", ""},
		{"", "claude", ""},
	} {
		info := AgentInfo{AgentStatus: StatusIdle, PaneID: "p", TabID: "t", TerminalID: "x", WorkspaceID: "w", DisplayAgent: text(test.display)}
		if test.agent != "" {
			info.Agent = text(test.agent)
		}
		home, err := Project(Snapshot{
			Version:    "0.9.5",
			Workspaces: []WorkspaceInfo{{WorkspaceID: "w", Label: "w", Number: 1}},
			Tabs:       []TabInfo{{TabID: "t", Label: "t", Number: 1, PaneCount: 1, WorkspaceID: "w"}},
			Panes:      []PaneInfo{{PaneID: "p", TabID: "t", TerminalID: "x", WorkspaceID: "w"}},
			Agents:     []AgentInfo{info},
		})
		if err != nil {
			t.Fatal(err)
		}
		if got := home.Workspaces[0].Tabs[0].Terminals[0].AgentKey; got != test.want {
			t.Errorf("agent %q shown as %q: got %q, want %q", test.agent, test.display, got, test.want)
		}
	}
}

// The browser knows an agent only by the keys in its data file.
func TestAgentKeysMatchTheBrowsersList(t *testing.T) {
	data, err := os.ReadFile("../../web/src/terminal/agent-shortcuts.json")
	if err != nil {
		t.Fatal(err)
	}
	var agents map[string]json.RawMessage
	if err := json.Unmarshal(data, &agents); err != nil {
		t.Fatal(err)
	}
	browser, server := slices.Sorted(maps.Keys(agents)), slices.Sorted(maps.Keys(agentKeyNames))
	if !slices.Equal(browser, server) {
		t.Fatalf("browser: %s\nserver:  %s", strings.Join(browser, " "), strings.Join(server, " "))
	}
}
