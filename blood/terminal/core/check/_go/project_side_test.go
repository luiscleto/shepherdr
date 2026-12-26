package herdr

// Makes up states of Herdr Core and writes what today's code answers, for
// `fuzz cases` in fuzz.blood to answer the same. project.sh lays this file over
// internal/herdr.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

type maker struct{ *rand.Rand }

func (m maker) of(values ...string) string { return values[m.IntN(len(values))] }

func (m maker) odd() any {
	return []any{nil, 1.5, -3, "text", true, []any{}, map[string]any{}, []any{"x"}, "1", ""}[m.IntN(10)]
}

var programNames = func() []string {
	names := append(slices.Collect(maps.Keys(appPrograms.Programs)), appPrograms.Shells...)
	names = append(names, appPrograms.Interpreters...)
	slices.Sort(names)
	return names
}()

func (m maker) words() []string {
	argv := []string{}
	for range m.IntN(5) {
		word := programNames[m.IntN(len(programNames))]
		switch m.IntN(9) {
		case 0:
			word = "/usr/bin/" + word
		case 1:
			word = m.of("-m", "-c", "--", "run", "-lc", "A=1", "FOO=bar", "x", "-", "exec", "--flag=1", "dlx", "") // options and arguments
		case 2:
			word = "/home/person/.local/" + word + m.of(".js", ".py", ".exe", "/cli.js", "/dist/index.js", ".sh", "")
		case 3:
			word = strings.ToUpper(word)
		case 4:
			word = "@scope/" + word + m.of("", "@latest", "@1.2.3")
		case 5:
			word = "-" + word
		}
		argv = append(argv, word)
	}
	return argv
}

func (m maker) folder() string {
	return m.of("", "/", "/home/person", "/home/person/", "/home/person/work", "/home/person/repo/a", "/home/personal", "/srv/repo", "/srv/repo/", "/srv//x/../y", "~", "relative/x", "/a b", "/über/ñ", ".", "/home/person/work/.")
}

func (m maker) title() string {
	return m.of("", " ", "Terminal", "claude", "⠙ Reading", "✳ Claude Code", "✳", "* x", "person@host:~", "person@host:/srv", "bash", "zsh", "repo", "a\u2028b", "<b>&", "\u202eabc", "vim file.go", "  padded  ", "tab\\there", "✻ Thinking…", "Claude Code", "\u0000x", "e\u0301", "codex", "/home/person/work", "~/work", "...", "|", "a | b", "a - b", "日本語")
}

func (m maker) terminal(index int) map[string]any {
	address := "t" + strconv.Itoa(index+1)
	switch m.IntN(60) {
	case 0:
		address = "vps/" + address
	case 1:
		address = ""
	case 2:
		if m.IntN(5) == 0 {
			address = "t1"
		}
	}
	t := map[string]any{"address": address, "argv": m.words(), "created_ms": m.IntN(6), "cwd": m.folder(), "title": m.title(), "turn": m.IntN(4), "die_with_parent": m.IntN(3) == 0}
	if m.IntN(3) > 0 {
		t["foreground"] = map[string]any{"argv": m.words(), "cwd": m.folder()}
	}
	labels := map[string]any{}
	if m.IntN(4) == 0 {
		labels["herdr.space"] = m.of("s1", "s2", "s3", "new", "new2", "other", "")
		if m.IntN(4) > 0 {
			labels["herdr.tab"] = m.of("b1", "b2", "b3", "bn", "other", "")
		}
	}
	if m.IntN(3) == 0 {
		labels["herdr.seen"] = m.of("0", "1", "2", "3", "+1", "01", "x", "", "18446744073709551615", "18446744073709551616", "-1", " 1")
	}
	if m.IntN(5) == 0 {
		labels["herdr.pinned"] = m.of("1", "true", "", "0", "x")
	}
	if m.IntN(6) == 0 {
		labels["where"] = m.of("Space / tab", " / ", "x", "a / b / c", "Workshop / ", "")
	}
	t["labels"] = labels
	if m.IntN(4) == 0 {
		t["name"] = m.of("named", "", " ", "<n>")
	}
	if m.IntN(3) == 0 {
		t["parent"] = "t" + strconv.Itoa(m.IntN(9)+1)
	}
	if m.IntN(2) == 0 {
		state := m.of("working", "blocked", "idle", "done", "error")
		if m.IntN(80) == 0 {
			state = m.of("", "Working", "other", "unknown")
		}
		t["status"] = map[string]any{"app": m.of("claude-code", "codex", "", "demo-agent", "pi", "Claude", "amp", "🤖"), "state": state}
	}
	if m.IntN(100) == 0 {
		names := slices.Sorted(maps.Keys(t))
		t[names[m.IntN(len(names))]] = m.odd()
	}
	return t
}

func (m maker) node(depth int) any {
	if m.IntN(30) == 0 {
		return m.odd()
	}
	if depth > 0 && m.IntN(2) == 0 {
		children := []any{}
		for range m.IntN(4) {
			children = append(children, m.node(depth-1))
		}
		return map[string]any{"type": m.of("row", "column", "stack", "stack", "future"), "id": "n", "children": children}
	}
	content := map[string]any{}
	if m.IntN(10) > 0 {
		content["terminal"] = m.of("t1", "t2", "t3", "t4", "t5", "t6", "t7", "t8", "t9", "vps/t1", "", "t10", "t11", "t12")
	} else {
		content["mod"] = "clock"
	}
	if m.IntN(40) == 0 {
		content["terminal"] = m.odd()
	}
	block := map[string]any{"type": "block", "id": m.of("p1", "p2", "p3", ""), "content": content}
	if m.IntN(40) == 0 {
		block[m.of("id", "type", "content")] = m.odd()
	}
	return block
}

func (m maker) document() any {
	switch m.IntN(25) {
	case 0:
		return nil
	case 1:
		return m.odd()
	}
	spaces := []any{}
	// Mostly without the same terminal twice, which nothing follows from.
	for index := range m.IntN(4) {
		id := "s" + strconv.Itoa(index+1)
		if m.IntN(50) == 0 {
			id = m.of("other", "", "s1")
		}
		tabs := []any{}
		for number := range m.IntN(4) {
			tab := map[string]any{"id": "b" + strconv.Itoa(index*3+number+1), "name": m.of("", "", "main", " ", "<t>", "2", "日本"), "root": m.node(3)}
			if m.IntN(60) == 0 {
				tab[m.of("id", "name", "root")] = m.odd()
			}
			tabs = append(tabs, tab)
		}
		space := map[string]any{"id": id, "name": m.of("", "", "alpha", " ", "<s>"), "folder": m.folder(), "tabs": tabs}
		if m.IntN(20) == 0 {
			space["machine"] = m.of("vps", "")
		}
		if m.IntN(60) == 0 {
			space[m.of("id", "name", "folder", "tabs", "machine")] = m.odd()
		}
		spaces = append(spaces, space)
	}
	return map[string]any{"version": 5, "spaces": spaces}
}

// once takes all but the first place of each terminal out of a layout.
func once(value any, seen map[string]bool) {
	switch value := value.(type) {
	case []any:
		for _, each := range value {
			once(each, seen)
		}
	case map[string]any:
		if address, ok := value["terminal"].(string); ok {
			if seen[address] {
				value["terminal"] = "gone" + strconv.Itoa(len(seen))
				seen[value["terminal"].(string)] = true
			}
			seen[address] = true
		}
		for _, name := range slices.Sorted(maps.Keys(value)) {
			once(value[name], seen)
		}
	}
}

func quoted(parts ...string) string {
	out := ""
	for _, part := range parts {
		out += " " + strconv.Quote(part)
	}
	return out
}

func answer(window string, since int64, list, document []byte) string {
	var reply struct {
		Terminals []CoreTerminal `json:"terminals"`
	}
	if err := json.Unmarshal(list, &reply); err != nil {
		return "error " + strconv.Quote(err.Error())
	}
	read := CoreRead{CoreID: "c", Version: "0.1.23", Terminals: reply.Terminals, Document: document}
	switch window {
	case "closed":
		read.AppWindow = AppWindowClosed
	case "open":
		read.AppWindow = AppWindowOpen
		if since > 0 {
			read.AppWindowOpened = time.UnixMilli(since)
		}
	}
	snapshot, home, err := projectCore(read, "/home/person", func(folder string) string {
		if strings.Contains(folder, "repo") {
			return "/r" + folder
		}
		return ""
	})
	if err != nil {
		return "error " + strconv.Quote(err.Error())
	}
	data, err := json.Marshal(home)
	if err != nil {
		return "error " + strconv.Quote(err.Error())
	}
	out := string(data)
	for _, s := range snapshot.Workspaces {
		out += "\tspace" + quoted(s.WorkspaceID, s.Label, fmt.Sprint(s.Number))
	}
	for _, t := range snapshot.Tabs {
		out += "\ttab" + quoted(t.WorkspaceID, t.TabID, t.Label, fmt.Sprint(t.Number), fmt.Sprint(t.PaneCount))
	}
	for _, p := range snapshot.Panes {
		out += "\tpane" + quoted(p.WorkspaceID, p.TabID, p.PaneID, p.TerminalID, p.CWD, p.TerminalTitle)
	}
	for _, a := range snapshot.Agents {
		status := string(a.AgentStatus)
		out += "\tagent" + quoted(a.WorkspaceID, a.TabID, a.PaneID, a.TerminalID, "Status."+strings.ToUpper(status[:1])+status[1:])
	}
	for _, t := range reply.Terminals {
		out += "\tends" + quoted(slices.Sorted(maps.Keys(CoreEndsWith(reply.Terminals, t.Address)))...)
	}
	return out
}

func TestSideProject(t *testing.T) {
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
	m := maker{rand.New(rand.NewPCG(seed, 1))}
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
	errors := 0
	for range count {
		terminals := []any{}
		for index := range m.IntN(12) {
			terminals = append(terminals, m.terminal(index))
		}
		document := m.document()
		if m.IntN(20) > 0 {
			once(document, map[string]bool{})
		}
		list, err := json.Marshal(map[string]any{"terminals": terminals})
		if err != nil {
			t.Fatal(err)
		}
		layout, err := json.Marshal(document)
		if err != nil {
			t.Fatal(err)
		}
		window, since := m.of("none", "closed", "open"), int64(m.IntN(3))*1700000000123
		result := answer(window, since, list, layout)
		if strings.HasPrefix(result, "error") {
			errors++
		}
		fmt.Fprintf(files[0], "%s\t%d\t%s\t%s\n", window, since, list, layout)
		fmt.Fprintln(files[1], result)
	}
	t.Logf("%d cases, %d of them errors", count, errors)
}
