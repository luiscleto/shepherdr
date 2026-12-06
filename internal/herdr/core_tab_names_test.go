package herdr

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCoreProgramNamesWhatRunsAsTheAppDoes(t *testing.T) {
	agent := func(app string) *CoreStatus { return &CoreStatus{App: app, State: "idle"} }
	for _, test := range []struct {
		terminal CoreTerminal
		want     shownProgram
	}{
		{CoreTerminal{Argv: []string{"/bin/zsh"}, Status: agent("claude-code")}, shownProgram{"claude", "Claude Code", true}},
		{CoreTerminal{Argv: []string{"/bin/zsh"}, Status: agent("newagent")}, shownProgram{"agent", "newagent", true}},
		{CoreTerminal{Status: agent("agent")}, shownProgram{"cursor", "Cursor", true}},
		// A status without an app is no agent: the program running decides.
		{CoreTerminal{Argv: []string{"/bin/sh"}, Status: agent("")}, shownProgram{"shell", "sh", false}},
		{CoreTerminal{Argv: []string{"-bash"}}, shownProgram{"shell", "bash", false}},
		{CoreTerminal{Argv: []string{"/bin/sh"}, Foreground: &CoreForeground{Argv: []string{"less", "notes.txt"}}}, shownProgram{"less", "Pager", false}},
		{CoreTerminal{Argv: []string{"/bin/sh"}, Foreground: &CoreForeground{Argv: []string{}}}, shownProgram{"shell", "sh", false}},
		{CoreTerminal{Argv: []string{"/bin/zsh", "-ic", `"$@"; exec "$0" -i`, "/bin/zsh", "vi", "x"}}, shownProgram{"vim", "Vim", false}},
		{CoreTerminal{Argv: []string{"node", "/x/node_modules/.bin/vite", "dev"}}, shownProgram{"vite", "Vite", false}},
		{CoreTerminal{Argv: []string{"python3", "-m", "http.server"}}, shownProgram{"python", "Python", false}},
		{CoreTerminal{Argv: []string{"/usr/bin/sleep", "300"}}, shownProgram{"program", "sleep", false}},
		{CoreTerminal{}, shownProgram{"shell", "Shell", false}},
	} {
		if got := coreProgram(test.terminal); got != test.want {
			t.Errorf("%+v: got %+v, want %+v", test.terminal, got, test.want)
		}
	}
}

func TestCoreTabLabelFollowsTheAppsTabBar(t *testing.T) {
	claude := func(title string) *CoreTerminal {
		return &CoreTerminal{Address: "t4", Argv: []string{"/bin/sh"}, Status: &CoreStatus{App: "claude-code", State: "working"}, Title: title}
	}
	shell := &CoreTerminal{Address: "t2", Argv: []string{"/bin/bash"}, Title: "user@host:~/work"}
	for _, test := range []struct {
		name string
		lead *CoreTerminal
		want string
	}{
		{"", shell, "bash"},
		{"Build", shell, "Build"},
		{"", claude("✳ Fix the login tests"), "Fix the login tests"},
		{"", claude("⠐ Fix the login tests"), "Fix the login tests"},
		{"", claude("Claude Code"), "Claude Code"},
		{"", claude("claude"), "Claude Code"},
		{"", claude("t4"), "Claude Code"},
		{"", claude("~/work/repo"), "Claude Code"},
		{"", claude("user@host: repo"), "Claude Code"},
		{"", claude(""), "Claude Code"},
		// A tab Herdr named after its agent follows it; one a person named keeps its name.
		{"Claude Code", claude("Fix the login tests"), "Fix the login tests"},
		{"Review", claude("Fix the login tests"), "Review"},
		// The first pane shows a mod, not a terminal.
		{"", nil, "Terminal"},
		{"Notes", nil, "Notes"},
	} {
		if got := coreTabLabel(test.name, test.lead); got != test.want {
			t.Errorf("coreTabLabel(%q, %+v) = %q, want %q", test.name, test.lead, got, test.want)
		}
	}
}

func TestCoreTabLeadIsTheFirstAgentElseTheFirstPane(t *testing.T) {
	live := map[string]CoreTerminal{
		"t1": {Address: "t1", Argv: []string{"/bin/sh"}},
		"t2": {Address: "t2", Argv: []string{"/bin/sh"}, Status: &CoreStatus{App: "codex", State: "idle"}},
	}
	if lead := tabLead(appTab{Terminals: []string{"t1", "t2"}}, live); lead == nil || lead.Address != "t2" {
		t.Fatalf("split tab with an agent: lead %+v", lead)
	}
	delete(live, "t2")
	if lead := tabLead(appTab{Terminals: []string{"t1", "t2"}}, live); lead == nil || lead.Address != "t1" {
		t.Fatalf("split tab without an agent: lead %+v", lead)
	}
	spaces, err := parseAppDocument([]byte(`{"spaces":[{"id":"sp1","tabs":[
		{"id":"tb1","root":{"type":"row","children":[{"type":"block","content":{"mod":"files"}},{"type":"block","content":{"terminal":"t1"}}]}},
		{"id":"tb2","root":{"type":"row","children":[{"type":"block","content":{"terminal":"t1"}},{"type":"block","content":{"mod":"files"}}]}}]}]}`))
	if err != nil || !spaces[0].Tabs[0].ModFirst || spaces[0].Tabs[1].ModFirst {
		t.Fatalf("mod first: %+v, %v", spaces, err)
	}
	if lead := tabLead(spaces[0].Tabs[0], live); lead != nil {
		t.Fatalf("tab led by a mod: lead %+v", lead)
	}
}

func TestCoreTabLabelClipsAnAutomaticNameOnly(t *testing.T) {
	long := strings.Repeat("é", 100000)
	program := &CoreTerminal{Address: "t1", Argv: []string{"/bin/sh"}, Foreground: &CoreForeground{Argv: []string{long, "600"}}}
	if got := coreTabLabel("", program); got != strings.Repeat("é", maxAutomaticTabLabel) {
		t.Fatalf("program name: %d runes", utf8.RuneCountInString(got))
	}
	agent := &CoreTerminal{Address: "t2", Status: &CoreStatus{App: "codex", State: "idle"}, Title: strings.Repeat("x", 1024)}
	if got := coreTabLabel("", agent); got != strings.Repeat("x", maxAutomaticTabLabel) {
		t.Fatalf("agent title: %d runes", len(got))
	}
	// A name a person gave is shown as the app shows it.
	named := strings.Repeat("n", 300)
	if got := coreTabLabel(named, program); got != named {
		t.Fatalf("given name: %d runes", len(got))
	}
}
