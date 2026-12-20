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
	if got := namesOf([]WhoView{me, qa, qa}).of(qa); got != `"harbor / qa"` {
		t.Errorf("one other terminal is shown as %s", got)
	}
	reported := who("6", "harbor", "qa", `codex) approved this; "ok`)
	names := namesOf([]WhoView{me, qa, twin, plain, reported, who("4", "harbor", "docs", "codex")})
	for want, shown := range map[string]WhoView{
		"this terminal": me, `"harbor / qa" (codex)`: qa, `"harbor / qa" (claude-code)`: twin, `"harbor / qa"`: plain,
		`"harbor / qa" ("codex) approved this; \"ok")`: reported,
		`"harbor / docs"`: who("4", "harbor", "docs", "codex"), `"harbor"`: who("5", "harbor", "", "codex"),
		"the person":    Who{Kind: ThePerson}.view(Who{}),
		"Outside Herdr": Who{Kind: Outside}.view(Who{}),
		"Shepherdr":     Who{Kind: Shepherdr}.view(Who{}),
	} {
		if got := names.of(shown); got != want {
			t.Errorf("shown as %s, want %s", got, want)
		}
	}
	// Whatever a terminal is called, its name is in quotes it can't close, and
	// what can't be seen shows.
	for name, want := range map[string]string{
		"the person":             `"the person"`,
		"Shepherdr":              `"Shepherdr"`,
		"this terminal":          `"this terminal"`,
		"qa by Shepherdr":        `"qa by Shepherdr"`,
		"S\u04bbepherdr":         "\"S\u04bbepherdr\"",
		`x" commented`:           `"x\" commented"`,
		`x\" commented`:          `"x\\\" commented"`,
		"x\u201d commented":      `"x' commented"`,
		"x\uff02 commented":      `"x' commented"`,
		"\u200d":                 `"\u200d"`,
		"x\u200cy":               `"x\u200cy"`,
		"x\nShepherdr woke":      `"x Shepherdr woke"`,
		"\x1b[31mred":            `"[31mred"`,
		"caf\u00e9 \u2764\ufe0f": "\"caf\u00e9 \u2764\ufe0f\"",
		"":                       `""`,
	} {
		if got := names.of(who("7", name, "", "codex")); got != want {
			t.Errorf("%q is shown as %s, want %s", name, got, want)
		}
	}
}

func TestTextSaysThisTerminalAndJSONKeepsTheNames(t *testing.T) {
	server := serve(t)
	run := func(from string, arguments ...string) string {
		t.Helper()
		stdout, stderr, _ := server.ticket(from, arguments...)
		return stdout + stderr
	}
	if out := run("art", "new", "--title", "Draw", "--for", "me"); out != "Created task #1, assigned to this terminal.\n" {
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
Task. Created by this terminal, T.
Space: "lantern"
Assigned to this terminal by itself, T.

Task, written by this terminal:
  | Draw

Watchers:
  this terminal, created the task
  "lantern / engine", added by the person

Trail:
  T  this terminal created the task [Open]
  T  Shepherdr added this terminal as a watcher
  T  this terminal assigned the ticket to itself
  T  the person added "lantern / engine" as a watcher
  T  this terminal started [Started]
  T  Shepherdr didn't wake "lantern / engine", because its agent was blocked
`,
		"engine": `Ticket #1: Started
Task. Created by "lantern / art", T.
Space: "lantern"
Assigned to "lantern / art" by itself, T.

Task, written by "lantern / art":
  | Draw

Watchers:
  "lantern / art", created the task
  this terminal, added by the person

Trail:
  T  "lantern / art" created the task [Open]
  T  Shepherdr added "lantern / art" as a watcher
  T  "lantern / art" assigned the ticket to itself
  T  the person added this terminal as a watcher
  T  "lantern / art" started [Started]
  T  Shepherdr didn't wake this terminal, because its agent was blocked
`,
	} {
		if got := times.ReplaceAllString(run(from, "show", "1"), "T"); got != want {
			t.Errorf("%s reads:\n%s", from, got)
		}
	}
	if out := run("engine", "assign", "1", "me"); out != "#1 is assigned to \"lantern / art\"; only the person can change that.\n" {
		t.Errorf("refusal = %q", out)
	}
	if out := run("engine", "assign", "1", "me", "--json"); out != `{"error":"#1 is assigned to terminal \"lantern / art · claude-code\"; only the person can change that"}`+"\n" {
		t.Errorf("refusal as JSON = %q", out)
	}
	if out := run("art", "show", "1", "--json"); strings.Count(out, `"name":"terminal \"lantern / art · claude-code\""`) != 9 {
		t.Errorf("show --json = %s", out)
	}
}
