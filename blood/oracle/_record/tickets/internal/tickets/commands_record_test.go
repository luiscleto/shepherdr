package tickets

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/luiscleto/shepherdr/internal/oracle"
	"github.com/luiscleto/shepherdr/internal/shares"
)

// commander runs `shepherdr ticket` as a terminal does, over a real socket, and
// writes what it asked, was answered and printed.
type commander struct {
	t       *testing.T
	table   *oracle.File
	socket  string
	service Service
	brief   bool
	// said are the errors that were written already.
	said map[string]bool
}

func digest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return "digest " + hex.EncodeToString(sum[:8])
}

// run runs one command from this terminal, nil for Outside Herdr. answer is what
// Shepherdr answers, or empty for what the service does.
func (c *commander) run(from *shares.LiveAgent, answer string, arguments ...string) {
	listener, err := net.Listen("unix", c.socket)
	if err != nil {
		c.t.Fatal(err)
	}
	type heard struct{ request, line string }
	asked := make(chan heard, 1)
	go func() {
		connection, err := listener.Accept()
		if err != nil {
			asked <- heard{}
			return
		}
		defer connection.Close()
		reader := bufio.NewReader(connection)
		if _, err := reader.ReadBytes('\n'); err != nil {
			asked <- heard{}
			return
		}
		data, _ := reader.ReadBytes('\n')
		var header struct {
			Ticket json.RawMessage `json:"ticket"`
		}
		if err := json.Unmarshal(data, &header); err != nil {
			asked <- heard{line: err.Error()}
			return
		}
		line := answer
		if line == "" {
			var source *shares.Source
			var space *shares.Space
			if from != nil {
				source, space = &from.Source, from.Space
			}
			// One that would wait gets nothing.
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan any, 1)
			go func() { done <- c.service.Answer(ctx, source, space, header.Ticket) }()
			var response any
			if strings.Contains(string(header.Ticket), `"op":"wait"`) && !c.answers(header.Ticket) {
				cancel()
				<-done
			} else {
				response = <-done
			}
			cancel()
			if response != nil {
				encoded, err := json.Marshal(response)
				if err != nil {
					c.t.Error(err)
				}
				line = string(encoded) + "\n"
			}
		}
		_, _ = connection.Write([]byte(line))
		asked <- heard{string(header.Ticket), line}
	}()
	var stdout, stderr bytes.Buffer
	code, panicked := 0, false
	func() {
		defer func() { panicked = recover() != nil }()
		code = Run(slices.Clone(arguments), &stdout, &stderr, func(name string) string {
			if name == "XDG_RUNTIME_DIR" {
				return filepath.Dir(filepath.Dir(c.socket))
			}
			return ""
		})
	}()
	listener.Close()
	got := <-asked
	if panicked {
		return
	}
	words, err := json.Marshal(arguments)
	if err != nil {
		c.t.Fatal(err)
	}
	out := stdout.String()
	if len(out) > 1500 && (c.brief || slices.Contains(arguments, "--json")) {
		out = digest(out)
	}
	said := stderr.String()
	if c.said[said] && len(said) > 300 {
		// The help is there once as a whole.
		said = digest(said)
	}
	c.said[stderr.String()] = true
	c.table.Row(string(words), got.request, got.line, strconv.Itoa(code), out, said)
}

// answers reports a wait that has its answer already.
func (c *commander) answers(raw json.RawMessage) bool {
	var request Request
	if json.Unmarshal(raw, &request) != nil {
		return true
	}
	ticket, err := c.service.Store.Get(request.Number)
	return err != nil || !request.Change && (ticket.Answer != nil || ticket.State != ForYou)
}

func TestRecordCommands(t *testing.T) {
	seed := uint64(1)
	name := "commands"
	if value := os.Getenv("ORACLE_SEED"); value != "" {
		seed, _ = strconv.ParseUint(value, 10, 64)
		name += "-" + value
	}
	table := oracle.Create(t, "tickets/"+name+".tsv", "arguments", "request", "answer", "code", "out", "err")
	synctest.Test(t, func(t *testing.T) {
		local := time.Local
		time.Local = time.FixedZone("", -(3*3600 + 1800))
		defer func() { time.Local = local }()
		// A socket's address is short.
		folder, err := os.MkdirTemp(os.Getenv("ORACLE_SOCKETS"), "c")
		if err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(folder)
		if err := os.Mkdir(filepath.Join(folder, "shepherdr"), 0o700); err != nil {
			t.Fatal(err)
		}
		record(t, &commander{t: t, table: table, socket: filepath.Join(folder, "shepherdr", "share.sock"), brief: seed != 1, said: map[string]bool{}}, seed)
	})
}

func record(t *testing.T, c *commander, seed uint64) {
	folder := filepath.Join(t.TempDir(), "tickets")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	place := func(pane, tab, agent, name string, pid int) *shares.LiveAgent {
		return &shares.LiveAgent{Source: shares.Source{Herdr: "core", PaneID: pane, TerminalID: "core:" + pane, PID: pid, Start: uint64(pid), Place: name, Tab: tab, Agent: agent},
			Space: &shares.Space{Herdr: "core", ID: "s-" + name, Name: name}, Status: "idle", Name: tab}
	}
	codex := place("t1", "qa", "codex", "harbor", 1<<22+1)
	// These two have the same short name, and are told apart by their agents.
	claude := place("t2", "", "claude-code", "harbor / \"fix\"", 1<<22+2)
	odd := place("t3", "", "my \"own\"\u202e agent", "harbor / \"fix\"", 1<<22+3)
	tui := place("p1", "", "", "", 1<<22+4)
	tui.Source.Herdr, tui.Source.TerminalID, tui.Space = "tui", "term-1", nil
	all := []*shares.LiveAgent{codex, claude, odd}

	// A ticket with every line that a trail can have.
	at := time.Now().UTC().Truncate(time.Millisecond)
	who, other, person, itself, outside := terminalWho(codex.Source), terminalWho(claude.Source), Who{Kind: ThePerson}, Who{Kind: Shepherdr}, Who{Kind: Outside}
	every := Ticket{Version: version, Number: 1, Kind: Task, Title: "Every line of a \"trail\"", Body: "First\n\n  second", State: Started, AskedBy: who, Assignee: &Assignee{Who: other, By: person, At: at}, Revision: 1,
		Watchers: []Watcher{{Terminal: codex.Source, Why: WhyAsked, Since: at}, {Terminal: claude.Source, Why: WhyMoved, Since: at}, {Terminal: odd.Source, Why: "itself", Since: at}, {Terminal: tui.Source, Why: "person", Since: at}}}
	add := func(entry Entry) {
		at = at.Add(1234 * time.Second)
		entry.At = at
		every.Trail = append(every.Trail, entry)
	}
	add(Entry{Who: who, What: Created, To: Open})
	whats := []What{Asked, QuestionChanged, AskedAgain, ReviewAsked, ReviewWithdrawn, TaskChanged, Commented, Assigned, StartedIt, PausedIt, FinishedIt, DroppedIt, Watched, Unwatched, WatcherRemoved, WatcherClosed, Moved, TerminalMoved, Sent, NotSent, Unconfirmed, Woke, NotWoken, WakeUnconfirmed, WaitsOn, WaitsOnRemoved, Unblocked}
	whys := []Unsent{"", UnsentOutside, UnsentTUI, UnsentClosed, UnsentNoAgent, UnsentOtherAgent, UnsentBlocked, UnsentError, UnsentUnknown, UnsentChanged, UnsentUnreachable, UnsentUnsupported, UnsentOldCore, UnsentSignedOut, UnsentStopped, UnsentDropped, UnsentReassigned, UnsentUnwatched, UnsentOff, UnsentTooMany, UnsentRestarted, UnsentAssigningOff, "odd"}
	for _, what := range whats {
		texts := []string{"", "itself", "asked", "assigned", "person", "moved", "title", "title, details", "options", "details, review", "finished", "dropped", "Two\nlines \"quoted\""}
		if what != Watched && what != QuestionChanged && what != TaskChanged && what != Unblocked && what != Moved {
			texts = texts[10:]
			if what == TerminalMoved || what == Assigned || what == Woke || what == StartedIt {
				texts = append(texts, "", "itself", "closed")
			}
		}
		for index, text := range texts {
			entry := Entry{Who: []Who{who, other, person, itself, outside}[index%5], What: what, Text: text, Ticket: index}
			if index%3 > 0 {
				entry.Whom = []*Who{&who, &other, &person}[index/3%3]
			}
			if index%4 == 1 {
				entry.Was = &other
			}
			if index%2 == 1 {
				entry.From, entry.To = Paused, Started
			}
			add(entry)
		}
	}
	for _, why := range whys {
		for _, what := range []What{NotSent, Unconfirmed, NotWoken, WakeUnconfirmed, Assigned} {
			add(Entry{Who: itself, What: what, Whom: &other, Text: string(why), ByPerson: why == UnsentOff})
		}
	}
	for index, answer := range []Answer{{Kind: Choice, Option: "A. Yes", At: at}, {Kind: Approved, At: at, Note: "Good\nwork"}, {Kind: Changes, Note: "No", At: at}} {
		add(Entry{Who: person, What: Answered, Answer: &answer, From: ForYou, To: Open, Send: index == 0})
	}
	data, err := encode(every)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "1.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore(folder, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	files := map[string]shares.Record{"notes": {ID: "notes", Name: "notes \"x\".md", Size: 1234, Source: &claude.Source}, "movie": {ID: "movie", Name: "movie.mp4", Size: 1234567}}
	c.service = Service{Store: store, File: func(id string) (shares.Record, bool) { record, found := files[id]; return record, found },
		Terminal: func(_ context.Context, id string) (shares.LiveAgent, error) {
			for _, live := range all {
				if live.Source.PaneID == id {
					return *live, nil
				}
			}
			return shares.LiveAgent{}, shares.ErrNoTerminal
		},
		Terminals: func() ([]shares.LiveAgent, bool) { return []shares.LiveAgent{*codex, *claude, *odd}, true }}

	if seed == 1 {
		script(c, codex, claude, odd, tui)
		return
	}
	random := rand.New(rand.NewPCG(seed, 7))
	for step := range 400 {
		time.Sleep(time.Duration(random.IntN(90)) * time.Second)
		from := []*shares.LiveAgent{codex, codex, claude, odd, tui, nil}[random.IntN(6)]
		c.run(from, "", words(random, len(store.List()))...)
		if step%9 == 8 {
			for _, ticket := range store.List() {
				if ticket.State == ForYou && random.IntN(3) == 0 {
					answer := Answer{Kind: Approved, Note: "Fine"}
					if ticket.Kind == Decision {
						answer = Answer{Kind: Choice, Option: ticket.Options[0]}
					}
					_, _ = store.Person().Answer(ticket.Number, ticket.Revision, answer, "")
				}
			}
		}
	}
}

func script(c *commander, codex, claude, odd, tui *shares.LiveAgent) {
	run := func(from *shares.LiveAgent, arguments ...string) { c.run(from, "", arguments...) }
	for _, arguments := range [][]string{{}, {"help"}, {"--help"}, {"-help"}, {"-h"}, {"odd"}, {"a\"b\u202e\n"}, {""}} {
		run(codex, arguments...)
	}
	commands := []string{"new", "ask", "wait", "show", "list", "projects", "new-project", "comment", "drop", "watch", "unwatch", "link", "assign", "agents", "start", "pause", "finish", "edit", "waits-on"}
	for _, command := range commands {
		run(codex, command, "--help")
		run(codex, command)
		run(codex, command, "x")
		run(codex, command, "97", "98", "--json")
	}
	run(codex, "show", "1")
	run(codex, "new-project", "Moon", "--json")
	run(codex, "new-project", "Sun \"rise\"")
	run(codex, "projects")
	run(codex, "ask", "--title", "Which <colour> & why?", "--body", "Red\nor green", "--option", "A. Red", "--option", "B. \"Green\"", "--project", "moon")
	run(claude, "ask", "--title", "Ship it?", "--review", "--json")
	run(odd, "ask", "--title=From the odd one", "-review")
	run(tui, "ask", "--title", "From a TUI", "--review")
	run(nil, "ask", "--title", "From outside", "--review")
	run(codex, "wait", "2")
	run(codex, "wait", "99")
	run(codex, "drop", "3")
	run(claude, "new", "--title", "Paint", "--for", "me", "--waits-on", "2", "--waits-on", "3")
	run(claude, "new", "--title", "Paint", "--for", "me", "--waits-on", "2,3", "--body", "Twice")
	run(claude, "new", "--title", "For another", "--for", "t1")
	run(claude, "new", "--title", "For you", "--for", "you", "--json")
	run(claude, "new", "--title", "For nobody", "--for", "none")
	run(nil, "new", "--title", "Me?", "--for", "me")
	last := len(c.service.Store.List())
	number := strconv.Itoa(last - 1)
	run(codex, "start", number)
	run(claude, "start", number)
	run(codex, "assign", number, "t2")
	run(claude, "assign", number, "t3")
	run(claude, "assign", number, "none")
	run(claude, "watch", number)
	run(codex, "watch", number, "--json")
	run(codex, "unwatch", number)
	run(codex, "comment", number, "A \"comment\"", "of words")
	run(codex, "comment", number, "--", "--not-a-flag")
	run(codex, "link", number, "notes", "http://127.0.0.1:8787/#shared=movie")
	run(codex, "link", number, "gone")
	run(codex, "waits-on", number, "1", "2", "3")
	run(claude, "waits-on", number, "1", "2", "3")
	run(claude, "waits-on", number, "2", "--remove")
	run(codex, "pause", number)
	run(codex, "ask", number, "--body", "Look at it", "--review")
	run(codex, "edit", number, "--title", "Other")
	run(claude, "edit", number, "--title", "Other", "--body", "")
	store := c.service.Store
	for index, answer := range []Answer{{Kind: Choice, Option: "A. Red", Note: "Red is\n  nicer."}, {Kind: Approved}, {Kind: Changes, Note: "Not yet"}} {
		ticket, _ := store.Get(2 + index)
		_, _ = store.Person().Answer(ticket.Number, ticket.Revision, answer, "")
		run(codex, "wait", strconv.Itoa(2+index))
		run(claude, "wait", strconv.Itoa(2+index), "--json")
	}
	run(codex, "wait", number)
	run(codex, "show", "2", "3", "4", "5", number)
	run(claude, "show", "2", "3", "--json")
	for _, more := range [][]string{{}, {"--all"}, {"--json"}, {"--ready"}, {"--state", "for-you"}, {"--state", "open", "--state", "paused"}, {"--state", "open,finished"}, {"--state", "odd"}, {"--assignee", "me"}, {"--assignee", "you"}, {"--assignee", "none"}, {"--assignee", "t2"},
		{"--kind", "review"}, {"--kind", "odd"}, {"--project", "Moon"}, {"--project", "Venus"}, {"--project", ""}, {"--space"}, {"--watching"}, {"--watching=false"}, {"--all", "--ready"}, {"--state", "started", "--json"}} {
		run(codex, append([]string{"list"}, more...)...)
	}
	run(nil, "list", "--space")
	run(nil, "list", "--watching")
	for _, more := range [][]string{{}, {"--space"}, {"--json"}, {"--space", "--json"}, {"x"}} {
		run(codex, append([]string{"agents"}, more...)...)
		run(nil, append([]string{"agents"}, more...)...)
	}
	// Flags as Go reads them.
	for _, arguments := range [][]string{{"-title", "x"}, {"---title", "x"}, {"-=x"}, {"--=x"}, {"-"}, {"--"}, {"--", "x"}, {"-title"}, {"--title"}, {"--title", "--review"}, {"--title", "--", "x", "--review"}, {"--title", "--", "--review"}, {"--title", "x", "--", "--review"}, {"--title", "x", "-a b", "--review"}, {"--title", "x", "-a=b c", "--review"}, {"--title", "x", "-", "--review"}, {"--review=maybe", "--title", "x"}, {"--review=T", "--title", "x"}, {"--review=0", "--title", "x"}, {"--review", "false", "--title", "x"},
		{"--odd"}, {"--odd=\"x\""}, {"--json=x"}, {"--json", "--odd"}, {"--title", "x", "--title", "y", "--review"}, {"--title", ""}, {"--title", " ", "--review"}, {"--title", "two\nlines", "--review"}, {"--title", strings.Repeat("x", 121), "--review"}, {"--title", "x", "--option", "a"}, {"--title", "x", "--option", "a", "--option", "a"},
		{"--title", "x", "--option", "a", "--option", "b", "--review"}, {"--title", "x", "--body", strings.Repeat("y", 8193), "--review"}, {"--h"}, {"-h", "x"}, {"x", "-h"}, {"--title", "x", "extra", "--review"}, {"1", "2", "--review"}, {"0", "--review"}, {"#2", "--review"}, {"+2", "--review"}, {"99999999999999999999", "--review"}, {"-1"}, {"--title", "x", "--project", "", "--review"}} {
		run(codex, append([]string{"ask"}, arguments...)...)
	}
	for _, value := range []string{"1,2", "1,,2", "", ",", "x", "1, 2", "#1", "0", "-3", "1,1", "+1", "01"} {
		run(codex, "new", "--title", "x", "--waits-on", value)
		run(codex, "show", value)
	}
	for _, name := range []string{"Moon", " ", "a\nb", strings.Repeat("x", 41), "tab\there"} {
		run(codex, "new-project", name)
		run(codex, "list", "--project", name)
	}
	// The agents that Shepherdr knows are printed as they are, others in quotes.
	var agents []AgentView
	for _, agent := range []string{"claude", "claude-code", "codex", "gemini", "antigravity", "agy", "grok", "grok-build", "omp", "oh-my-pi", "opencode", "amp", "cline", "copilot", "github-copilot", "crush", "cursor", "cursor-agent", "devin", "droid", "goose", "hermes", "kilo", "kimi", "kimi-code", "kimicodecli", "kiro", "kiro-cli", "letta", "maki", "mastracode", "muse", "pi", "qoder", "qodercli", "qwen", "aider", "Codex", "", "codex ", "own"} {
		agents = append(agents, AgentView{ID: "t1", Name: "harbor", Agent: agent, Status: "idle"})
	}
	data, _ := json.Marshal(Response{Here: true, Agents: agents})
	c.run(codex, string(data)+"\n", "agents")
	// Answers that are another Shepherdr's, or none. Lists that one leaves out are
	// printed as null here and as empty ones by ours, so all are there.
	lists := `"projects":[],"watchers":[],"files":[],"waits_on":[],"unblocks":[]`
	for _, answer := range []string{"", "\n", "x\n", "{}\n", "null\n", "[]\n", `{"tickets":false}` + "\n", `{"tickets":1}` + "\n", `{"tickets":true}`, `{"tickets":true}` + "\n", `{"tickets":true} x` + "\n", `{"tickets":true,"ticket":7}` + "\n", `{"tickets":true,"ticket":{` + lists + `}}` + "\n", `{"tickets":true,"list":[{` + lists + `}]}` + "\n",
		`{"tickets":true,"error":"no \"way\""}` + "\n", `{"tickets":true,"more":{"a":1},"list":[{"number":3,"kind":"odd","state":"odd","title":"\u001b[31m","new":1,` + lists + `}],"hidden":2}` + "\n", `{"TICKETS":true,"projects":[{"name":"a"},{"name":"b"}]}` + "\n", `{"tickets":true,"list":[]}` + "\n" + `{"tickets":true}` + "\n"} {
		if answer == "" {
			answer = " "
		}
		for _, arguments := range [][]string{{"list"}, {"show", "1"}, {"wait", "1", "--change"}, {"projects"}, {"agents"}, {"start", "1", "--json"}, {"list", "--json"}, {"projects", "--json"}, {"agents", "--json"}} {
			c.run(codex, answer, arguments...)
		}
	}
}

func words(random *rand.Rand, tickets int) []string {
	one := func(from ...string) string { return from[random.IntN(len(from))] }
	number := func() string {
		if random.IntN(20) == 0 {
			return one("0", "-1", "x", "#1", "99", "01", "")
		}
		return strconv.Itoa(1 + random.IntN(tickets+1))
	}
	text := func() string {
		return one("Which colour?", "Ship it", "Paint the bow", "two\nlines", "\"quoted\" “words”", "日本語", "", " ", "\x1b[31mred", "a\u202eb", "tab\there", "<b>&", strings.Repeat("long ", 25), strings.Repeat("é", 120)) + one("", "", fmt.Sprintf(" %d", random.IntN(50)))
	}
	command := one("new", "new", "ask", "ask", "wait", "show", "show", "show", "list", "list", "list", "projects", "new-project", "comment", "drop", "watch", "unwatch", "link", "assign", "agents", "start", "pause", "finish", "edit", "waits-on")
	out := []string{command}
	add := func(more ...string) { out = append(out, more...) }
	flag := func(name, value string) {
		switch random.IntN(3) {
		case 0:
			add("--"+name, value)
		case 1:
			add("-" + name + "=" + value)
		default:
			add("--" + name + "=" + value)
		}
	}
	switch command {
	case "new":
		flag("title", text())
		if random.IntN(2) == 0 {
			flag("body", text())
		}
		if random.IntN(2) == 0 {
			flag("for", one("me", "me", "you", "t1", "t2", "t3", "t9", "none", ""))
		}
		if random.IntN(3) == 0 {
			flag("waits-on", number())
		}
	case "ask":
		if random.IntN(3) == 0 {
			add(number())
		}
		if random.IntN(4) > 0 {
			flag("title", text())
		}
		if random.IntN(2) == 0 {
			add("--review")
		} else {
			flag("option", one("A. Red", text()))
			flag("option", one("B. Green", text()))
		}
	case "show", "waits-on":
		for range 1 + random.IntN(3) {
			add(number())
		}
	case "list":
		for range random.IntN(3) {
			switch random.IntN(6) {
			case 0:
				add("--all")
			case 1:
				flag("state", one("open", "started", "for-you", "finished", "odd"))
			case 2:
				flag("assignee", one("me", "you", "none", "t1", "t2"))
			case 3:
				flag("kind", one("task", "decision", "review", "odd"))
			case 4:
				flag("project", one("Moon", "Sun", text()))
			default:
				add(one("--space", "--watching", "--ready"))
			}
		}
	case "new-project":
		add(one("Moon", "Sun", text()))
	case "comment":
		add(number(), text())
	case "link":
		add(number(), one("notes", "movie", "gone"))
	case "assign":
		add(number(), one("me", "you", "none", "t1", "t2", "t9"))
	case "agents", "projects":
	case "edit":
		add(number())
		flag(one("title", "body"), text())
	default:
		add(number())
	}
	if random.IntN(4) == 0 {
		add("--json")
	}
	if random.IntN(12) == 0 {
		out = slices.Insert(out, 1+random.IntN(len(out)), one("--odd", "--", "x", "-h", "--json=maybe", "--change", "-"))
	}
	return out
}
