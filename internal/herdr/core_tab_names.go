package herdr

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// appProgramsJSON is the Herdr app's built-in program table (its
// defaults/programs.json in app 0.1.20), with only what names a program: the
// shells, the interpreters, and each entry's name and other process names.
//
//go:embed app_programs.json
var appProgramsJSON []byte

type appProgramEntry struct {
	Name  string   `json:"name"`
	Match []string `json:"match"`
}

type appProgramTable struct {
	Shells       []string                   `json:"shells"`
	Interpreters []string                   `json:"interpreters"`
	Programs     map[string]appProgramEntry `json:"programs"`
	keys         []string
}

var appPrograms = func() appProgramTable {
	var table appProgramTable
	if err := json.Unmarshal(appProgramsJSON, &table); err != nil {
		panic("app_programs.json: " + err.Error())
	}
	for key := range table.Programs {
		table.keys = append(table.keys, key)
	}
	sort.Strings(table.keys)
	return table
}()

// shownProgram is what the app calls a terminal's program: its table key and
// name, and whether it came from the agent's own report.
type shownProgram struct {
	Key   string
	Name  string
	Agent bool
}

// coreProgram is the app's program for a terminal: from its OSC 7501 app,
// else what runs in front, else what it started with.
func coreProgram(terminal CoreTerminal) shownProgram {
	app := ""
	if terminal.Status != nil {
		app = terminal.Status.App
	}
	argv := terminal.Argv
	if terminal.Foreground != nil && len(terminal.Foreground.Argv) > 0 {
		argv = terminal.Foreground.Argv
	}
	return appPrograms.resolve(app, argv)
}

func (t appProgramTable) entry(key, name string) shownProgram {
	if name == "" {
		name = t.Programs[key].Name
	}
	if name == "" {
		name = key
	}
	return shownProgram{Key: key, Name: name}
}

// find is the app's lookup: a key, else another process name; the generic
// "agent" key yields to Cursor's "agent" process name.
func (t appProgramTable) find(name string) (string, bool) {
	byKey, byMatch := "", ""
	for _, key := range t.keys {
		if byKey == "" && strings.EqualFold(key, name) {
			byKey = key
		}
		if byMatch == "" && slices.ContainsFunc(t.Programs[key].Match, func(alias string) bool { return strings.EqualFold(alias, name) }) {
			byMatch = key
		}
	}
	switch {
	case byKey == "agent" && byMatch != "":
		return byMatch, true
	case byKey != "":
		return byKey, true
	case byMatch != "":
		return byMatch, true
	}
	return "", false
}

func (t appProgramTable) resolve(app string, argv []string) shownProgram {
	if app != "" {
		if key, ok := t.find(app); ok {
			program := t.entry(key, "")
			program.Agent = true
			return program
		}
		return shownProgram{Key: "agent", Name: app, Agent: true}
	}
	// The app starts commands in the person's shell, `zsh -ic '"$@"; exec "$0" -i' zsh <cmd>...`.
	if len(argv) > 4 && slices.Contains(t.Shells, programBase(argv[0])) &&
		strings.HasPrefix(argv[1], "-") && strings.HasSuffix(argv[1], "c") &&
		(strings.Contains(argv[2], `"$@"`) || argv[2] == "command $argv[2..]; exec $argv[1] -i" || argv[2] == "command $argv[2..]; exec $argv[1] -li") {
		return t.resolve("", argv[4:])
	}
	if len(argv) == 0 {
		return t.entry("shell", "")
	}
	first := programBase(argv[0])
	// `node .../vite.js dev`, `npx vite`: the program they run, when it's known.
	if slices.Contains(t.Interpreters, first) {
		for _, argument := range argv[1:] {
			if strings.HasPrefix(argument, "-") {
				continue
			}
			stem := programBase(argument)
			for _, extension := range []string{".js", ".mjs", ".cjs", ".ts", ".py", ".rb"} {
				if trimmed, found := strings.CutSuffix(stem, extension); found {
					stem = trimmed
					break
				}
			}
			if key, ok := t.find(stem); ok && !slices.Contains(t.Interpreters, key) {
				return t.entry(key, "")
			}
		}
	}
	if key, ok := t.find(first); ok {
		return t.entry(key, "")
	}
	if slices.Contains(t.Shells, first) {
		return t.entry("shell", first)
	}
	return t.entry("program", first)
}

// programBase is a command's file name: no folder, no login shell's leading
// dash, no ".exe".
func programBase(command string) string {
	if index := strings.LastIndexAny(command, `/\`); index >= 0 {
		command = command[index+1:]
	}
	command = strings.TrimLeft(command, "-")
	if len(command) >= 4 && strings.EqualFold(command[len(command)-4:], ".exe") {
		command = command[:len(command)-4]
	}
	return command
}

// shownTitle is a title as the app shows it, without an agent's spinner in
// front (braille dots, Claude Code's stars and half circles) or braille dots
// after a short prefix.
func shownTitle(title string) string {
	spinner := func(r rune) bool {
		return (r >= 0x2800 && r <= 0x28ff) || r == 0x00b7 || r == 0x2722 || r == 0x2733 || r == 0x2736 ||
			r == 0x273b || r == 0x273d || (r >= 0x25d0 && r <= 0x25d3)
	}
	rest := strings.TrimLeftFunc(title, func(r rune) bool { return spinner(r) || unicode.IsSpace(r) })
	led := title[:len(title)-len(rest)]
	if rest != "" && strings.ContainsFunc(led, spinner) {
		if last, _ := utf8.DecodeLastRuneInString(led); unicode.IsSpace(last) {
			return rest
		}
	}
	braille := func(word string) bool {
		return word != "" && !strings.ContainsFunc(word, func(r rune) bool { return r < 0x2800 || r > 0x28ff })
	}
	words := strings.SplitN(title, " ", 3)
	if len(words) >= 2 && words[0] != "" && utf8.RuneCountInString(words[0]) <= 3 && !braille(words[0]) && braille(words[1]) {
		if len(words) == 3 {
			if remainder := strings.TrimLeftFunc(words[2], unicode.IsSpace); remainder != "" {
				return words[0] + " " + remainder
			}
		}
		return words[0]
	}
	return title
}

var (
	titleLead     = regexp.MustCompile(`^[^\p{L}\p{N}\p{Ps}\p{Pi}]+`)
	titleMark     = regexp.MustCompile(`^\[ [!.] \] `)
	titlePathLead = regexp.MustCompile(`^[^\p{L}\p{N}~/]+`)
	titlePath     = regexp.MustCompile(`^[~/]|^[A-Za-z]:\\`)
)

// coreTabLabel is the name the Herdr app's tab bar gives a tab (its tabs mod),
// an automatic one held to maxAutomaticTabLabel runes:
// the name a person gave it; else its lead terminal's program. A tab that is
// unnamed or named after that program follows its agent's live title when the
// title says something of its own. lead is the tab's first terminal whose
// program reported as an agent, else its first terminal; none means the first
// pane isn't a terminal.
func coreTabLabel(name string, lead *CoreTerminal) string {
	label := automaticTabLabel(name, lead)
	if label == name {
		return name
	}
	return clipRunes(label, maxAutomaticTabLabel)
}

// maxAutomaticTabLabel bounds an automatic tab name: a program's name comes
// from its command line, which core doesn't shorten.
const maxAutomaticTabLabel = 256

func clipRunes(text string, limit int) string {
	count := 0
	for index := range text {
		if count == limit {
			return text[:index]
		}
		count++
	}
	return text
}

func automaticTabLabel(name string, lead *CoreTerminal) string {
	if lead == nil {
		if name != "" {
			return name
		}
		return "Terminal"
	}
	program := coreProgram(*lead)
	base := program.Name
	if name != "" {
		base = name
	}
	if !program.Agent || (name != "" && name != program.Name) {
		return base
	}
	title := shownTitle(lead.Title)
	live := strings.TrimSpace(titleMark.ReplaceAllString(titleLead.ReplaceAllString(title, ""), ""))
	path := titlePath.MatchString(titlePathLead.ReplaceAllString(title, ""))
	if live == "" || live == lead.Address || live == program.Name || path || strings.Contains(live, "@") || strings.ToLower(live) == program.Key {
		return base
	}
	return live
}
