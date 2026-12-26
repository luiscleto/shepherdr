package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	"github.com/luiscleto/shepherdr/internal/oracle"
	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/tickets"
)

// history writes the steps of one history as they are made, each with what today's
// Shepherdr answers.
type history struct {
	*bench
	table  *oracle.File
	random *rand.Rand
	made   *madeWorld
	files  []benchShared
	brief  bool
	keys   []string
}

func newHistory(t *testing.T, name, seed string) *history {
	table := oracle.Create(t, "tickets/"+name+".tsv", "step", "answer")
	table.Row("seed", seed)
	return &history{bench: newBench(t, seed), table: table, made: newWorld(), keys: []string{""}}
}

func (h *history) do(step benchStep) string {
	step.At = time.Now().UnixNano()
	answer := h.run(step)
	if h.isLong(answer) || h.brief && step.Do != "look" {
		answer = "digest " + short([]byte(answer))
	}
	if step.World != nil {
		step.Facts = h.changed(step.World)
	}
	step.pack()
	data, err := json.Marshal(step)
	if err != nil {
		h.t.Fatal(err)
	}
	h.table.Row(string(data), answer)
	return answer
}

// isLong is an answer that would make the samples too big.
func (h *history) isLong(answer string) bool {
	return len(answer) > 900 && os.Getenv("ORACLE_FULL") == ""
}

// pack writes the request into the fields the file has.
func (step *benchStep) pack() {
	raw := step.Raw
	for _, size := range []int{1, 17} {
		for start := 0; start+400 < len(raw) && start < 200; start++ {
			end := start + size
			for end+size <= len(raw) && bytes.Equal(raw[end:end+size], raw[start:start+size]) {
				end += size
			}
			if end-start > 400 {
				step.Text, step.Run, step.Times, step.Rest = string(raw[:start]), string(raw[start:start+size]), (end-start)/size, string(raw[end:])
				return
			}
		}
	}
	if utf8.Valid(raw) {
		step.Text = string(raw)
	} else {
		step.Bytes = raw
	}
}

func (h *history) later(wait time.Duration) { time.Sleep(wait) }

// see publishes the world as it is now, or with stale only what a fresh read says.
func (h *history) see(stale bool) {
	if !stale {
		h.made.publish()
	}
	h.do(benchStep{Do: "world", World: h.facts(h.made, true)})
}

func (h *history) open() {
	h.do(benchStep{Do: "open"})
	h.made.publish()
	h.see(false)
}

func (h *history) request(terminal *madeTerminal, request tickets.Request) string {
	raw, err := json.Marshal(request)
	if err != nil {
		h.t.Fatal(err)
	}
	return h.raw(terminal, raw)
}

func (h *history) raw(terminal *madeTerminal, raw []byte) string {
	step := benchStep{Do: "ask", Raw: raw}
	if terminal != nil {
		source := h.made.source(*terminal)
		step.Who, step.Space = &source, spaceFact(h.made.spaceOf(*terminal, true))
	}
	return h.do(step)
}

func (h *history) page(name string, body map[string]any) string {
	raw, err := json.Marshal(body)
	if err != nil {
		h.t.Fatal(err)
	}
	return h.do(benchStep{Do: "page", Name: name, Raw: raw})
}

func (h *history) share(name string, size int, from *shares.Source) benchShared {
	file := h.bench.share(name, size, from)
	h.files = append(h.files, file)
	h.do(benchStep{Do: "shared", File: &file})
	return file
}

func (h *history) key() string {
	key := fmt.Sprintf("%032x", len(h.keys))
	h.keys = append(h.keys, key)
	return key
}

func text(value string) *string { return &value }

// TestRecordHistories writes the histories: one that goes through every rule on
// purpose, and random ones. ORACLE_SEEDS, such as 100-119, says which random
// ones, ORACLE_STEPS how long they are, and ORACLE_FULL=1 keeps whole answers
// instead of digests. ORACLE_DAMAGE=30 damages the files of each that many times.
func TestRecordHistories(t *testing.T) {
	// A text on its way and a command that waits run beside the page's request. On one
	// processor they come after it.
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	first, last := 1, 1
	if seeds := os.Getenv("ORACLE_SEEDS"); seeds != "" {
		from, to, _ := strings.Cut(seeds, "-")
		first, _ = strconv.Atoi(from)
		last, _ = strconv.Atoi(to)
	} else {
		t.Run("scripted", func(t *testing.T) { synctest.Test(t, script) })
	}
	steps := 400
	if value := os.Getenv("ORACLE_STEPS"); value != "" {
		steps, _ = strconv.Atoi(value)
	}
	for seed := first; seed <= last; seed++ {
		t.Run(fmt.Sprint("random ", seed), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHistory(t, fmt.Sprintf("random-%d", seed), fmt.Sprintf("random %d", seed))
				h.brief = os.Getenv("ORACLE_FULL") == ""
				h.random = rand.New(rand.NewChaCha8(benchSeed(uint64(seed))))
				h.wander(steps)
				h.damage()
			})
		})
	}
}

var madeTexts = []string{
	"Which colour?", "Ship it?", "Check the harbour lights", "a", "", " ", "  spaced  out ", "\u202eevil", "zero\u200bwidth", "quote \"here\" and “there”", "tab\there", "two\nlines", "two\r\nlines\rthree\u2028four",
	"\x1b[31mred", "日本語のタイトル", "e\u0301 é", "🙂 smile", "- a list\n- of things", "<b>&amp;</b>", "The person", "A. Yes", "A. yes", "A. Yеs", "back\\slash", "\u00a0", "#1", "\ufeffmark", "𝐁old", "1. one",
}

func (h *history) text() string {
	switch n := h.random.IntN(60); {
	case n == 0:
		return strings.Repeat("long ", 30)
	case n == 1:
		return strings.Repeat("x", 120)
	case n == 2:
		return strings.Repeat("é", 121)
	case n == 3:
		return strings.Repeat("0123456789", 820)
	case n == 4:
		return strings.Repeat("y", 8192)
	case n < 25:
		return fmt.Sprintf("%s %d", pick(h.random, madeTexts[:3]), h.random.IntN(40))
	}
	return pick(h.random, madeTexts)
}

func (h *history) maybe(value string) *string {
	if h.random.IntN(3) == 0 {
		return nil
	}
	return &value
}

// number is mostly a ticket that is there, and mostly a recent one.
func (h *history) number() int {
	list := h.store.List()
	if len(list) == 0 || h.random.IntN(30) == 0 {
		return pick(h.random, []int{0, 1, 2, 99, -1})
	}
	if h.random.IntN(2) == 0 {
		list = list[max(0, len(list)-6):]
	}
	return pick(h.random, list).Number
}

func (h *history) options() []string {
	if h.random.IntN(8) == 0 {
		var out []string
		for range h.random.IntN(8) {
			out = append(out, h.text())
		}
		return out
	}
	return [][]string{{"A. Yes", "B. No"}, {"A. Red", "B. \"Blue\"", "C. Green"}, {"one", "two", "three", "four", "five"}}[h.random.IntN(3)]
}

func (h *history) terminal() *madeTerminal {
	if len(h.made.terminals) == 0 || h.random.IntN(14) == 0 {
		return nil
	}
	return &h.made.terminals[h.random.IntN(len(h.made.terminals))]
}

func (h *history) project() string {
	groups := h.store.Groups()
	if len(groups.Projects) == 0 || h.random.IntN(6) == 0 {
		return h.text()
	}
	return pick(h.random, groups.Projects).Name
}

func (h *history) to() string {
	if h.random.IntN(3) == 0 {
		return pick(h.random, []string{"me", "you", "none", "", "nowhere", "a b"})
	}
	return pick(h.random, h.made.allIDs)
}

// command is one shepherdr ticket of a terminal.
func (h *history) command() {
	r := h.random
	terminal := h.terminal()
	request := tickets.Request{Op: pick(r, []string{"ask", "ask", "ask", "new", "new", "new", "drop", "comment", "comment", "watch", "watch", "unwatch", "assign", "assign", "assign",
		"agents", "waits-on", "waits-on", "link", "start", "start", "start", "finish", "finish", "pause", "edit", "show", "list", "list", "projects", "new-project", "wait", "wait", "odd"})}
	switch request.Op {
	case "ask":
		if r.IntN(3) == 0 {
			request.Number = h.number()
			request.Question = tickets.Question{Title: h.maybe(h.text()), Body: h.maybe(h.text())}
			if r.IntN(2) == 0 {
				request.Question.Title = nil
			}
		} else {
			request.Question = tickets.Question{Title: text(h.text()), Body: h.maybe(h.text())}
		}
		switch r.IntN(12) {
		case 0:
			request.Question.Options, request.Question.Review = h.options(), true
		case 1, 2, 3, 4:
			request.Question.Review = true
		case 5:
		default:
			request.Question.Options = h.options()
		}
		if r.IntN(6) == 0 {
			request.Question.Project = text(h.project())
		}
	case "new":
		request.Question = tickets.Question{Title: text(h.text()), Body: h.maybe(h.text())}
		if r.IntN(2) == 0 {
			request.To = h.to()
		} else if r.IntN(2) == 0 {
			request.To = "me"
		}
		if r.IntN(4) == 0 {
			request.Question.Project = text(h.project())
		}
		for range r.IntN(4) {
			request.Numbers = append(request.Numbers, h.number())
		}
	case "edit":
		request.Number, request.Question = h.number(), tickets.Question{Title: h.maybe(h.text()), Body: h.maybe(h.text())}
	case "comment":
		request.Number, request.Text = h.number(), h.text()
	case "assign":
		request.Number, request.To = h.number(), h.to()
		if r.IntN(3) == 0 {
			request.To = "me"
		}
	case "waits-on":
		request.Number, request.Remove = h.number(), r.IntN(4) == 0
		for range 1 + r.IntN(3) {
			request.Numbers = append(request.Numbers, h.number())
		}
	case "link":
		request.Number = h.number()
		for range 1 + r.IntN(2) {
			id := "nothing"
			if len(h.files) > 0 {
				id = pick(r, h.files).ID
			}
			request.Files = append(request.Files, pick(r, []string{"", "", "http://127.0.0.1:8787/#shared="})+id)
		}
	case "show":
		for range 1 + r.IntN(3) {
			request.Numbers = append(request.Numbers, h.number())
		}
	case "agents":
		request.Space = r.IntN(2) == 0
	case "list":
		request.Space, request.Watching = r.IntN(4) == 0, r.IntN(4) == 0
		if r.IntN(3) == 0 {
			request.Project = h.project()
		}
		request.Filter = tickets.Filter{Ready: r.IntN(5) == 0, All: r.IntN(3) == 0}
		for range r.IntN(3) {
			request.Filter.States = append(request.Filter.States, pick(r, []string{"open", "started", "paused", "for-you", "finished", "dropped", "for_you"}))
		}
		if r.IntN(3) == 0 {
			request.Filter.Assignee = h.to()
		}
		if r.IntN(4) == 0 {
			request.Filter.Kind = pick(r, []tickets.Kind{"task", "decision", "review", "odd"})
		}
	case "new-project":
		request.Project = pick(r, []string{"Moon", "Sun", "moon", "No project", "Tide \"pool\"", h.text()})
	case "wait":
		request.Number, request.Change = h.number(), r.IntN(2) == 0
	default:
		request.Number = h.number()
	}
	// Mostly by one who may, or little would ever happen.
	if ticket, err := h.store.Get(request.Number); err == nil && r.IntN(3) > 0 {
		for _, who := range []*tickets.Who{&ticket.AskedBy, assigneeOf(ticket)} {
			if who != nil && who.Terminal != nil && (request.Op == "ask" || request.Op == "drop" || request.Op == "edit") == (who == &ticket.AskedBy) {
				if found := h.made.find(who.Terminal.PaneID); found != nil {
					terminal = found
				}
			}
		}
	}
	raw, _ := json.Marshal(request)
	h.raw(terminal, h.spoil(raw))
}

func assigneeOf(ticket tickets.Ticket) *tickets.Who {
	if ticket.Assignee == nil {
		return nil
	}
	return &ticket.Assignee.Who
}

// spoil damages a request now and then.
func (h *history) spoil(raw []byte) []byte {
	if h.random.IntN(25) > 0 || len(raw) == 0 {
		return raw
	}
	raw = slices.Clone(raw)
	switch h.random.IntN(6) {
	case 0:
		return raw[:h.random.IntN(len(raw))]
	case 1:
		raw[h.random.IntN(len(raw))] = byte(h.random.IntN(256))
	case 2:
		return append(raw, pick(h.random, []string{"{}", " ", "x", "null"})...)
	case 3:
		return []byte(strings.Replace(string(raw), ":", pick(h.random, []string{":null,\"x\":", ":[", "::", ":1,\"NUMBER\":"}), 1))
	case 4:
		return []byte(strings.Replace(string(raw), "\"", "\"\xff", 1+h.random.IntN(4)))
	default:
		return []byte(strings.ToUpper(string(raw)))
	}
	return raw
}

func (h *history) picked() map[string]any {
	if len(h.made.terminals) == 0 {
		return map[string]any{"herdr": "core", "pane_id": "t1", "terminal_id": "core:t1"}
	}
	terminal := pick(h.random, h.made.terminals)
	id := terminal.ID
	if h.random.IntN(15) == 0 {
		id = "other"
	}
	return map[string]any{"herdr": terminal.Herdr, "pane_id": terminal.Pane, "terminal_id": id}
}

// tap is one thing the person does on the page.
func (h *history) tap() {
	r := h.random
	number := h.number()
	name := pick(r, []string{"answer", "answer", "answer", "answer", "new", "new", "new", "assign", "assign", "watchers/add", "watchers/remove", "move", "waits-on/add", "waits-on/remove", "comment", "comment",
		"finish", "drop", "delete", "edit", "projects/save", "projects/save", "projects/delete", "waking", "assigning", "move-tickets", "move-tickets"})
	if name == "answer" && r.IntN(4) > 0 {
		for _, ticket := range h.store.List() {
			if ticket.State == tickets.ForYou && (r.IntN(2) == 0 || number < ticket.Number) {
				number = ticket.Number
			}
		}
	}
	body := map[string]any{"number": number}
	ticket, err := h.store.Get(number)
	found := err == nil
	key := func() {
		switch r.IntN(8) {
		case 0:
		case 1:
			body["key"] = pick(r, h.keys)
		default:
			body["key"] = h.key()
		}
	}
	switch name {
	case "answer":
		key()
		h.answer(body, ticket)
	case "new":
		key()
		delete(body, "number")
		body["title"], body["text"], body["to"] = h.text(), h.text(), pick(r, []string{"person", "nobody", "terminal", "terminal"})
		if r.IntN(3) == 0 {
			if groups := h.store.Groups(); len(groups.Projects) > 0 {
				body["project"] = pick(r, groups.Projects).ID
			}
		}
		if spaces := h.store.Groups().Spaces; len(spaces) > 0 && r.IntN(3) == 0 {
			body["space"] = pick(r, spaces).Key
		}
		if body["to"] == "terminal" {
			body["terminal"] = h.picked()
			if r.IntN(2) == 0 {
				body["send"] = map[string]any{"text": pick(r, []string{tickets.AssignedPreview, tickets.AssignedPreview, tickets.AssignedPreview, "odd"})}
			}
		}
	case "assign":
		body["to"] = pick(r, []string{"person", "nobody", "terminal", "terminal", "terminal", ""})
		if body["to"] == "terminal" {
			body["terminal"] = h.picked()
		}
	case "watchers/add":
		body["terminal"] = h.picked()
	case "watchers/remove":
		body["watcher"] = "nobody"
		if found && len(ticket.Watchers) > 0 {
			body["watcher"] = tickets.Handle(pick(r, ticket.Watchers).Terminal)
		}
	case "move":
		if groups := h.store.Groups(); len(groups.Projects) > 0 && r.IntN(3) > 0 {
			body["project"] = pick(r, groups.Projects).ID
		}
	case "waits-on/add", "waits-on/remove":
		body["ticket"] = h.number()
		if found && len(ticket.WaitsOn) > 0 && name == "waits-on/remove" {
			body["ticket"] = pick(r, ticket.WaitsOn)
		}
	case "comment":
		key()
		body["text"] = h.text()
	case "edit":
		if value := h.maybe(h.text()); value != nil {
			body["title"] = *value
		}
		if value := h.maybe(h.text()); value != nil {
			body["text"] = *value
		}
	case "projects/save", "projects/delete":
		body = map[string]any{"name": pick(r, []string{"Moon", "Sun", "Tide", "Harbour works", "NO PROJECT", h.text()})}
		groups := h.store.Groups()
		if len(groups.Projects) > 0 && r.IntN(2) == 0 {
			project := pick(r, groups.Projects)
			body["id"], body["revision"] = project.ID, project.Revision-r.IntN(8)/7
		}
		spaces := []string{}
		for _, space := range groups.Spaces {
			if r.IntN(3) == 0 {
				spaces = append(spaces, space.Key)
			}
		}
		if r.IntN(20) == 0 {
			spaces = append(spaces, "0000000000000000")
		}
		body["spaces"] = spaces
	case "waking", "assigning":
		body = map[string]any{"on": r.IntN(4) > 0}
	case "move-tickets":
		body = h.move()
	}
	raw, _ := json.Marshal(body)
	h.do(benchStep{Do: "page", Name: name, Raw: h.spoil(raw)})
}

func (h *history) answer(body map[string]any, ticket tickets.Ticket) {
	r := h.random
	answer := tickets.Answer{Kind: pick(r, []tickets.AnswerKind{tickets.Approved, tickets.Changes}), Note: pick(r, []string{"", h.text()})}
	if ticket.Kind == tickets.Decision && len(ticket.Options) > 0 {
		answer.Kind, answer.Option = tickets.Choice, pick(r, ticket.Options)
	}
	if r.IntN(20) == 0 {
		answer.Option = "odd"
	}
	body["revision"], body["answer"], body["option"], body["text"] = ticket.Revision-r.IntN(15)/14, answer.Kind, answer.Option, answer.Note
	reply := ticketReply{}
	if ticket.Number > 0 {
		reply = *h.server.shownReply(ticket.AnswersTo())
	}
	switch n := r.IntN(10); {
	case n == 0:
	case n < 4 || ticket.AnswersTo().Terminal == nil:
		body["send_offered"] = reply.Form != tickets.Nothing != (r.IntN(8) == 0)
	default:
		send := map[string]any{"source": tickets.Handle(*ticket.AnswersTo().Terminal), "text": tickets.AnswerText(ticket.Number, answer)}
		if reply.Form == tickets.Notice || r.IntN(12) == 0 {
			send["text"] = tickets.AnsweredLine(ticket.Number)
		}
		if r.IntN(20) == 0 {
			send["source"] = "odd"
		}
		body["send"] = send
	}
}

func (h *history) move() map[string]any {
	r := h.random
	gone := "0123456789abcdef01234567"
	if holders := h.store.Holders(); len(holders) > 0 {
		slices.SortFunc(holders, func(a, b shares.Source) int { return strings.Compare(tickets.Handle(a), tickets.Handle(b)) })
		closed := slices.DeleteFunc(slices.Clone(holders), func(source shares.Source) bool { return h.made.find(source.PaneID) != nil })
		if len(closed) == 0 || r.IntN(5) == 0 {
			closed = holders
		}
		gone = tickets.Handle(pick(r, closed))
	}
	numbers := []int{}
	for _, ticket := range h.store.List() {
		if r.IntN(3) > 0 {
			numbers = append(numbers, ticket.Number)
		}
	}
	to := h.picked()
	to["agent"] = "codex"
	if pane := h.made.find(to["pane_id"].(string)); pane != nil && r.IntN(10) > 0 {
		to["agent"] = pane.Agent
	}
	key := h.key()
	if r.IntN(5) == 0 {
		key = pick(r, h.keys)
	}
	return map[string]any{"gone": gone, "to": to, "numbers": numbers, "key": key}
}

// spoilFolder is what somebody else may leave in the folder.
func (h *history) spoilFolder() []benchFile {
	r := h.random
	var out []benchFile
	entries, _ := os.ReadDir(h.folder)
	for range r.IntN(4) {
		if len(entries) == 0 {
			break
		}
		name := pick(r, entries).Name()
		data, err := os.ReadFile(h.folder + "/" + name)
		if err != nil || strings.HasPrefix(name, "twin-") {
			continue
		}
		file := benchFile{Name: name, Kind: "file", Data: data, Mode: 0o600}
		switch r.IntN(12) {
		case 0:
			file.Data = data[:r.IntN(len(data)+1)]
		case 1:
			if len(data) > 0 {
				data[r.IntN(len(data))] = byte(r.IntN(256))
			}
		case 2:
			file.Mode = 0o644
		case 3:
			file.Kind, file.Data = "link", []byte("last.json")
		case 4:
			file.Kind, file.Data = "twin", nil
		case 5:
			file.Kind, file.Data = "folder", nil
		case 6:
			file.Kind, file.Data = "gone", nil
		case 7:
			file.Data = append(data, " trailing"...)
		case 8:
			file.Name = pick(r, []string{".ticket-old", "7", "07.json", "x.json", "+8.json", "300.json", "\u202e.json"})
		case 9:
			file.Data = []byte(strings.Replace(string(data), `"version":1`, pick(r, []string{`"version": 1 `, `"version":2`, `"VERSION":1`, `"version":1.0`, `"extra":{"a":[1]},"version":1`}), 1))
		case 10:
			// What a version from before some of the fields wrote.
			for _, field := range []string{"space", "revision", "options", "watchers", "removed", "assignee", "waits_on"} {
				file.Data = []byte(strings.Replace(string(file.Data), `"`+field+`"`, pick(r, []string{`"` + field + `"`, `"old_` + field + `"`}), 1))
			}
		case 11:
			file.Data = []byte(strings.Replace(string(data), pick(r, []string{`"open"`, `"task"`, `"terminal"`, `"person"`, `"created"`, `"state"`}), pick(r, []string{`"odd"`, `null`, `7`, `"person"`}), 1))
		}
		out = append(out, file)
	}
	return out
}

var (
	jsonToken = regexp.MustCompile(`"(?:[^"\\]|\\.)*"|-?[0-9][0-9.eE+-]*|true|false|null|[][{}:,]`)
	oddTokens = []string{"null", "true", "0", "-1", "1", "1.5", "1e3", "9223372036854775807", "9223372036854775808", "18446744073709551616", `""`, `"x"`, `"\ud800"`, `"\u0000"`, "\"\xff\"", `"open"`, `"for_you"`, `"finished"`, `"terminal"`, `"person"`, `"shepherdr"`, `"core"`, `"tui"`, `"idle"`,
		`"0001-01-01T00:00:00Z"`, `"9999-12-31T23:59:59.999999999Z"`, `"2026-02-30T00:00:00Z"`, `"2026-01-02T03:04:05+14:30"`, `"2026-01-02t03:04:05z"`, `"2026-01-02T03:04:05,5Z"`, "{}", "[]", "[null]", "[{}]", "{", "}", "[", "]", ":", ",", "", " "}
)

// damage is the folder with wrong files, over and over: read, shown and written.
func (h *history) damage() {
	times, _ := strconv.Atoi(os.Getenv("ORACLE_DAMAGE"))
	r := h.random
	entries, err := os.ReadDir(h.folder)
	if err != nil {
		return
	}
	good := map[string][]byte{}
	var names []string
	for _, entry := range entries {
		if data, err := os.ReadFile(h.folder + "/" + entry.Name()); err == nil && strings.HasSuffix(entry.Name(), ".json") && !strings.HasPrefix(entry.Name(), "twin-") && len(data) < 30000 {
			good[entry.Name()] = data
			names = append(names, entry.Name())
		}
	}
	for range times {
		var files []benchFile
		var numbers []int
		for _, name := range names {
			data := slices.Clone(good[name])
			if name != "last.json" {
				for range r.IntN(3) {
					tokens := jsonToken.FindAllIndex(data, -1)
					if len(tokens) == 0 {
						break
					}
					// Mostly near the start, where a ticket's own fields are.
					at := tokens[r.IntN(len(tokens))]
					if r.IntN(2) == 0 {
						at = tokens[r.IntN(min(120, len(tokens)))]
					}
					var instead []byte
					switch r.IntN(8) {
					case 0:
						other := good[pick(r, names)]
						if from := jsonToken.FindAll(other, -1); len(from) > 0 {
							instead = pick(r, from)
						}
					case 1:
						instead = bytes.Repeat(data[at[0]:at[1]], 2)
					case 2:
						instead = bytes.ToUpper(data[at[0]:at[1]])
					default:
						instead = []byte(pick(r, oddTokens))
					}
					data = slices.Concat(data[:at[0]], instead, data[at[1]:])
				}
			}
			files = append(files, benchFile{Name: name, Kind: "file", Data: data, Mode: 0o600})
			if number, err := strconv.Atoi(strings.TrimSuffix(name, ".json")); err == nil {
				numbers = append(numbers, number)
			}
		}
		h.do(benchStep{Do: "files", Files: files})
		h.open()
		if h.store == nil {
			continue
		}
		h.do(benchStep{Do: "list"})
		for range 6 {
			if len(numbers) == 0 {
				break
			}
			number := pick(r, numbers)
			h.do(benchStep{Do: "show", Number: number})
			h.request(h.terminal(), tickets.Request{Op: "show", Numbers: []int{number}})
		}
		h.request(h.terminal(), tickets.Request{Op: "list", Filter: tickets.Filter{All: true}})
		h.request(h.terminal(), tickets.Request{Op: "projects"})
		for range 6 {
			h.later(time.Second)
			h.command()
			h.tap()
		}
		h.do(benchStep{Do: "closed"})
		h.do(benchStep{Do: "wakes"})
		h.do(benchStep{Do: "close"})
		h.do(benchStep{Do: "look"})
	}
}

func (h *history) wander(steps int) {
	r := h.random
	h.open()
	for range steps {
		wait := []time.Duration{0, 0, 1500 * time.Microsecond, 700 * time.Millisecond, 2 * time.Second, 11 * time.Second}[r.IntN(6)]
		if r.IntN(60) == 0 {
			wait = 25 * time.Hour
		}
		h.later(wait)
		switch n := r.IntN(100); {
		case n < 44:
			h.command()
		case n < 66:
			h.tap()
		case n < 78:
			h.made.turn(r)
			h.see(r.IntN(6) == 0)
		case n < 84:
			h.do(benchStep{Do: "wakes"})
		case n < 90:
			h.do(benchStep{Do: "typed", Name: pick(r, []string{"typed idle", "typed idle", "typed working", "typed done", "typed ", "typed blocked", "blocked", "not_found", "status_mismatch", "strange", "unsupported", "old", "unreachable", "cancelled"})})
		case n < 92:
			h.do(benchStep{Do: "closed"})
		case n < 94:
			h.do(benchStep{Do: "show", Number: h.number()})
		case n < 96:
			h.do(benchStep{Do: "list"})
		case n < 97:
			var from *shares.Source
			if terminal := h.terminal(); terminal != nil {
				source := h.made.source(*terminal)
				from = &source
			}
			h.share(pick(r, []string{"notes.md", "report.pdf", "a \"b\"\n.txt", "data.bin", "\u202egnp.html"}), r.IntN(3000), from)
		case n < 98 && len(h.files) > 0:
			file := pick(r, h.files)
			if r.IntN(2) == 0 {
				h.do(benchStep{Do: "unshared", IDs: []string{file.ID}})
				continue
			}
			h.do(benchStep{Do: "links", IDs: []string{file.ID, "nothing", pick(r, h.files).ID}})
		case n < 99 && len(h.files) > 0:
			step := benchStep{Do: "link", Number: h.number(), File: &h.files[r.IntN(len(h.files))]}
			step.Who = step.File.From
			h.do(step)
		case r.IntN(3) == 0:
			h.do(benchStep{Do: "close"})
			h.do(benchStep{Do: "look"})
			if files := h.spoilFolder(); len(files) > 0 && r.IntN(2) == 0 {
				h.do(benchStep{Do: "files", Files: files})
			}
			h.open()
			for h.store == nil {
				// Only last.json can stop it from opening.
				h.do(benchStep{Do: "files", Files: []benchFile{{Name: "last.json", Kind: "file", Data: []byte(`{"version":1,"last":40}`), Mode: 0o600}}})
				h.open()
			}
		}
	}
	h.do(benchStep{Do: "list"})
	h.do(benchStep{Do: "close"})
	h.do(benchStep{Do: "look"})
}
