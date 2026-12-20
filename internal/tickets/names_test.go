package tickets

import (
	"regexp"
	"strings"
	"testing"

	"github.com/luiscleto/shepherdr/internal/shares"
)

func TestNamesInText(t *testing.T) {
	who := func(id, place, tab, agent string) WhoView {
		return terminalWho(shares.Source{TerminalID: id, Place: place, Tab: tab, Agent: agent}).view(Who{Kind: Outside})
	}
	me := who("me", "harbor", "qa", "codex")
	me.Me = true
	qa, twin, plain := who("1", "harbor", "qa", "codex"), who("2", "harbor", "qa", "claude-code"), who("3", "harbor", "qa", "")
	// Only another terminal's equal name counts.
	if got := namesOf([]WhoView{me, qa, qa}).of(qa); got != "harbor / qa" {
		t.Errorf("one other terminal is shown as %s", got)
	}
	names := namesOf([]WhoView{me, qa, twin, plain, who("4", "harbor", "docs", "codex")})
	for want, shown := range map[string]WhoView{
		"you": me, "harbor / qa (codex)": qa, "harbor / qa (claude-code)": twin, "harbor / qa": plain,
		"harbor / docs": who("4", "harbor", "docs", "codex"), "harbor": who("5", "harbor", "", "codex"),
		"shepherdr / Shepherdr Orchestrator": who("6", "shepherdr", "Shepherdr Orchestrator", "claude-code"),
		"the person":                         Who{Kind: ThePerson}.view(Who{}),
		"Outside Herdr":                      Who{Kind: Outside}.view(Who{}),
	} {
		if got := names.of(shown); got != want {
			t.Errorf("shown as %s, want %s", got, want)
		}
	}
	// A name that could pass for Shepherdr's own words keeps its quotes.
	for _, name := range []string{"you", "You", "y\u043eu", "the person", "THE PERSON", "the p\u0435rson answered", "nobody", "Outside Herdr", "Shepherdr",
		"Shepherdr added you", "Shepherdr woke", "x; assigned to y", "x [Finished]", "x\u201d", ""} {
		for _, shown := range []WhoView{who("7", name, "", ""), who("7", name, "", "codex")} {
			if got := names.of(shown); got != shown.Name || !strings.HasPrefix(got, `terminal "`) {
				t.Errorf("%q is shown as %s", name, got)
			}
		}
	}
}

func TestTextSaysYouAndJSONKeepsTheNames(t *testing.T) {
	server := serve(t)
	run := func(from string, arguments ...string) string {
		t.Helper()
		stdout, stderr, _ := server.ticket(from, arguments...)
		return stdout + stderr
	}
	if out := run("art", "new", "--title", "Draw", "--for", "me"); out != "Created task #1, assigned to you.\n" {
		t.Errorf("new = %q", out)
	}
	must(t)(server.store.Person().AddWatcher(1, *terminal("engine")))
	run("art", "start", "1")
	server.store.mu.Lock()
	ticket := server.store.tickets[1].clone()
	engine := terminalWho(*terminal("engine"))
	ticket.add(Entry{Who: Who{Kind: Shepherdr}, What: NotWoken, Whom: &engine, Text: string(UnsentBlocked)})
	server.store.tickets[1] = ticket
	server.store.mu.Unlock()
	times := regexp.MustCompile(`\d{4}-\d\d-\d\d \d\d:\d\d:\d\d`)
	for from, want := range map[string]string{
		"art": `Ticket #1: Started
Task. Created by you, T.
Space: "lantern"
Assigned to you by yourself, T.

Task, written by you:
  | Draw

Watchers:
  you, created the task
  lantern / engine, added by the person

Trail:
  T  you created the task [Open]
  T  Shepherdr added you as a watcher
  T  you assigned the ticket to yourself
  T  the person added lantern / engine as a watcher
  T  you started [Started]
  T  Shepherdr didn't wake lantern / engine, because its agent was blocked
`,
		"engine": `Ticket #1: Started
Task. Created by lantern / art, T.
Space: "lantern"
Assigned to lantern / art by itself, T.

Task, written by lantern / art:
  | Draw

Watchers:
  lantern / art, created the task
  you, added by the person

Trail:
  T  lantern / art created the task [Open]
  T  Shepherdr added lantern / art as a watcher
  T  lantern / art assigned the ticket to itself
  T  the person added you as a watcher
  T  lantern / art started [Started]
  T  Shepherdr didn't wake you, because your agent was blocked
`,
	} {
		if got := times.ReplaceAllString(run(from, "show", "1"), "T"); got != want {
			t.Errorf("%s reads:\n%s", from, got)
		}
	}
	if out := run("engine", "assign", "1", "me"); out != "#1 is assigned to lantern / art; only the person can change that.\n" {
		t.Errorf("refusal = %q", out)
	}
	if out := run("engine", "assign", "1", "me", "--json"); out != `{"error":"#1 is assigned to terminal \"lantern / art · claude-code\"; only the person can change that"}`+"\n" {
		t.Errorf("refusal as JSON = %q", out)
	}
	if out := run("art", "show", "1", "--json"); strings.Count(out, `"name":"terminal \"lantern / art · claude-code\""`) != 9 {
		t.Errorf("show --json = %s", out)
	}
}
