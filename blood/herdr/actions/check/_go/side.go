// Compares the actions of today's Shepherdr with the Blood ones. Each program
// goes alone through the same steps on isolated, real Herdrs of its own, and
// then what it answered, what it sent to a Herdr and to the Herdr app, and what
// the Herdrs have afterwards is compared.
//
//	side SHEPHERDR BLOOD_PROGRAM HERDR HERDR_CORE PORT
//
// Run it under env -i, with TMPDIR on disk (its path has to be short) and
// SIDE_TOOLS a folder with git and sh. Called as herdr-app, it plays the app.
// With SIDE_WHOLE=1, BLOOD_PROGRAM is all of the Blood Shepherdr, asked over HTTP.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type object = map[string]any

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func encoded(value any) string {
	data, err := json.Marshal(value)
	must(err)
	return string(data)
}

// call is one request to a Herdr on a connection of its own.
func call(socket string, core bool, method string, params any) (object, error) {
	conn, err := net.Dial("unix", socket)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	replies := json.NewDecoder(conn)
	asks := []object{{"id": "side", "method": method, "params": params}}
	if core {
		asks = []object{{"jsonrpc": "2.0", "id": 0, "method": "hello", "params": object{"generation": 1}}, {"jsonrpc": "2.0", "id": 1, "method": method, "params": params}}
	}
	var reply struct {
		Result object
		Error  any
	}
	for _, ask := range asks {
		if _, err := io.WriteString(conn, encoded(ask)+"\n"); err != nil {
			return nil, err
		}
		if err := replies.Decode(&reply); err != nil {
			return nil, err
		}
		if reply.Error != nil {
			return nil, fmt.Errorf("%s: %s", method, encoded(reply.Error))
		}
	}
	return reply.Result, nil
}

func in(value any, names ...string) string {
	for _, name := range names {
		value, _ = value.(object)[name]
	}
	text, _ := value.(string)
	return text
}

func list(value any) []object {
	out := []object{}
	items, _ := value.([]any)
	for _, item := range items {
		out = append(out, item.(object))
	}
	return out
}

// The Herdr app's layout.

func block(pane, terminal string) object {
	return object{"type": "block", "id": pane, "content": object{"terminal": terminal}}
}

func tab(id, name string, children ...any) object {
	return object{"id": id, "name": name, "root": object{"type": "row", "id": id, "children": children}}
}

func space(id, name, folder string, tabs ...any) object {
	return object{"id": id, "name": name, "folder": folder, "tabs": append([]any{}, tabs...)}
}

// change reads the layout and writes what do makes of its spaces.
func change(socket string, do func(spaces []object) []object) {
	saved, err := call(socket, true, "doc.get", object{"name": "herdr-app"})
	must(err)
	value, _ := saved["value"].(object)
	_, err = call(socket, true, "doc.set", object{"name": "herdr-app", "value": object{"version": 5, "spaces": do(list(value["spaces"]))}, "version": saved["version"]})
	must(err)
}

func start(socket, folder, space, tab string) string {
	made, err := call(socket, true, "terminal.run", object{"cwd": folder, "keep": true, "no_parent": true, "labels": object{"herdr.space": space, "herdr.tab": tab}})
	must(err)
	return in(made, "address")
}

// app plays the Herdr app. The file SIDE_APP/mode says how its window is.
func app() {
	folder, socket := os.Getenv("SIDE_APP"), os.Getenv("SIDE_APP_CORE")
	fail := func(text string, code int) { fmt.Fprintln(os.Stderr, text); os.Exit(code) }
	mode := func() string { data, _ := os.ReadFile(folder + "/mode"); return string(data) }
	switch os.Args[1] {
	case "--version":
		fmt.Println("herdr-app 0.1.21")
		return
	case "commands":
		all := []object{}
		for name, arguments := range map[string][]string{"space.new": {"folder", "name"}, "pane.split": {"pane", "direction"}, "space.rename": {"id", "name"}, "tab.rename": {"id", "name"}, "tab.new": {"space"}, "tab.move": {"id", "index"}} {
			named := []object{}
			for _, argument := range arguments {
				named = append(named, object{"name": argument})
			}
			all = append(all, object{"name": name, "args": named})
		}
		fmt.Println(encoded(all))
		return
	case "status":
		if mode() == "closed" {
			fail("no Herdr window at "+folder, 2)
		}
		return
	case "do":
	default:
		fail("this would open a window", 9)
	}
	log, err := os.OpenFile(folder+"/log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	must(err)
	fmt.Fprintln(log, "app", encoded(os.Args[2:]))
	switch mode() {
	case "refuses":
		fmt.Println(`{"error":"no <such> thing"}`)
		os.Exit(1)
	case "no answer":
		fmt.Println(`{"error":"the window did not answer"}`)
		os.Exit(1)
	case "no reason":
		os.Exit(1)
	case "gone":
		fail("herdr-app: no Herdr window at /x", 2)
	case "hung up":
		fail("herdr-app: the window hung up", 2)
	case "dies":
		must(syscall.Kill(os.Getpid(), syscall.SIGKILL))
	case "nonsense":
		fmt.Println("done!")
		return
	case "empty":
		fmt.Println("{}")
		return
	case "holds":
		// Something keeps its output open.
		child := exec.Command(os.Getenv("SIDE_TOOLS")+"/sleep", "3")
		child.Stdout = os.Stdout
		must(child.Start())
		fmt.Println(`{"ok":true}`)
		return
	}
	var args struct {
		Folder, Name, Space, ID, Pane, Direction string
		Index                                    int
	}
	must(json.Unmarshal([]byte(os.Args[3]), &args))
	stamp := fmt.Sprintf("%032x", time.Now().UnixNano())
	spaceID, tabID, paneID := "sp"+stamp, "tb"+stamp, "pa"+stamp
	made := object{"ok": true}
	switch os.Args[2] {
	case "space.new":
		terminal := start(socket, args.Folder, spaceID, tabID)
		made = object{"space": spaceID, "tab": tabID, "pane": paneID, "terminal": terminal}
		change(socket, func(all []object) []object {
			return append(all, space(spaceID, args.Name, args.Folder, tab(tabID, "", block(paneID, terminal))))
		})
	case "space.rename", "tab.rename", "tab.new", "tab.move", "pane.split":
		found := false
		change(socket, func(all []object) []object {
			for _, each := range all {
				tabs := list(each["tabs"])
				if each["id"] == args.ID && os.Args[2] == "space.rename" {
					each["name"], found = args.Name, true
				}
				if each["id"] == args.Space {
					terminal := start(socket, in(each, "folder"), args.Space, tabID)
					made, found = object{"space": args.Space, "tab": tabID, "pane": paneID, "terminal": terminal}, true
					each["tabs"] = append([]any{tab(tabID, "", block(paneID, terminal))}, each["tabs"].([]any)...)
				}
				for index, one := range tabs {
					if one["id"] == args.ID && os.Args[2] == "tab.rename" {
						one["name"], found = args.Name, true
					}
					if one["id"] == args.ID && os.Args[2] == "tab.move" {
						rest := []any{}
						for other, two := range tabs {
							if other != index {
								rest = append(rest, two)
							}
						}
						each["tabs"], found = append(rest, one), true
					}
					root := one["root"].(object)
					for _, pane := range list(root["children"]) {
						if args.Pane != "" && pane["id"] == args.Pane {
							terminal := start(socket, in(each, "folder"), in(each, "id"), in(one, "id"))
							made, found = object{"space": each["id"], "tab": one["id"], "pane": paneID, "terminal": terminal}, true
							root["children"] = append(root["children"].([]any), block(paneID, terminal))
						}
					}
				}
			}
			return all
		})
		if !found {
			fmt.Println(`{"error":"there is no such thing"}`)
			os.Exit(1)
		}
	}
	fmt.Println(encoded(made))
}

// between passes a program's connections on to a Herdr and writes down the
// changes that it asks for.
type between struct {
	path, real string
	core       bool
	mu         sync.Mutex
	changes    []string
	// answers says what becomes of a method: "silent", "hang up", "garbage", or
	// "refuse CODE". Others go to the Herdr.
	answers map[string]string
}

var changing = regexp.MustCompile(`"method":"(terminal\.(?:run|kill|label)|workspace\.\w+|worktree\.\w+|pane\.(?:split|rename|close))"`)
var methodText = regexp.MustCompile(`"method":"([a-z_.]+)"`)
var idText = regexp.MustCompile(`"id":(\d+|"[^"]*")`)

func (b *between) serve() {
	listener, err := net.Listen("unix", b.path)
	must(err)
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		go b.pass(conn)
	}
}

func (b *between) pass(conn net.Conn) {
	defer conn.Close()
	real, err := net.Dial("unix", b.real)
	if err != nil {
		return
	}
	defer real.Close()
	go func() {
		_, _ = io.Copy(conn, real)
		conn.Close()
	}()
	buffer := make([]byte, 1<<20)
	for {
		n, err := conn.Read(buffer)
		if err != nil {
			return
		}
		text := string(buffer[:n])
		answer := ""
		if method := methodText.FindStringSubmatch(text); method != nil {
			b.mu.Lock()
			answer = b.answers[method[1]]
			if changing.MatchString(text) {
				b.changes = append(b.changes, "sent "+idText.ReplaceAllString(strings.TrimSpace(text), `"id":N`))
			}
			b.mu.Unlock()
		}
		id := ""
		if found := idText.FindStringSubmatch(text); found != nil {
			id = found[1]
		}
		switch {
		case answer == "":
			if _, err := real.Write(buffer[:n]); err != nil {
				return
			}
		case answer == "silent":
		case answer == "hang up":
			return
		case answer == "garbage":
			_, _ = io.WriteString(conn, "{]\n")
		case b.core:
			_, _ = fmt.Fprintf(conn, `{"jsonrpc":"2.0","id":%s,"error":{"code":-32000,"message":"Herdr <says> no","data":{"kind":%q}}}`+"\n", id, strings.TrimPrefix(answer, "refuse "))
		default:
			_, _ = fmt.Fprintf(conn, `{"id":%s,"error":{"code":%q,"message":"Herdr <says> no"}}`+"\n", id, strings.TrimPrefix(answer, "refuse "))
		}
	}
}

// run is one program's way through all steps.
type run struct {
	folder, port string
	env          []string
	program      *exec.Cmd
	input        io.WriteCloser // of the Blood program
	tui, core    *between
	record       []string
	mu           *sync.Mutex
	waiting      map[string]chan string
	number       int
	appRead      int
	names        map[string]string
}

func (r *run) command(name string, arguments ...string) *exec.Cmd {
	command := exec.Command(name, arguments...)
	command.Env, command.Dir = r.env, r.folder+"/home"
	log, err := os.OpenFile(r.folder+"/"+filepath.Base(name)+".log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	must(err)
	command.Stderr, command.Stdout = log, log
	return command
}

func (r *run) hc(arguments ...string) {
	command := r.command(os.Args[4], arguments...)
	command.Args[0] = "hc"
	must(command.Run())
}

func (r *run) git(arguments ...string) {
	must(r.command(os.Getenv("SIDE_TOOLS")+"/git", append([]string{"-C", r.folder + "/home/engine", "-c", "user.name=side", "-c", "user.email=side@localhost", "-c", "init.defaultBranch=main"}, arguments...)...).Run())
}

func until(what string, is func() bool) {
	for range 400 {
		if is() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	panic("this doesn't happen: " + what)
}

func answers(network, address string) bool {
	conn, err := net.Dial(network, address)
	if err == nil {
		conn.Close()
	}
	return err == nil
}

var newIDs = []*regexp.Regexp{regexp.MustCompile(`\b(sp|tb|pa)[0-9a-f]{32}\b`), regexp.MustCompile(`"terminal_id":"([^"]+)"`), regexp.MustCompile(`\bterm_[0-9a-f]+\b`)}

// plain gives what differs from run to run the same name in both.
func (r *run) plain(text string) string {
	text = strings.ReplaceAll(text, r.folder, "FOLDER")
	for _, each := range newIDs {
		for _, found := range each.FindAllStringSubmatch(text, -1) {
			id := found[0]
			if strings.HasPrefix(id, `"terminal_id"`) {
				id = found[1]
			}
			if r.names[id] == "" && !strings.HasPrefix(id, "wrong") {
				r.names[id] = fmt.Sprintf("<%d>", len(r.names))
			}
		}
	}
	ids := []string{}
	for id := range r.names {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(a, b int) bool { return len(ids[a]) > len(ids[b]) || len(ids[a]) == len(ids[b]) && ids[a] < ids[b] })
	for _, id := range ids {
		text = strings.ReplaceAll(text, id, r.names[id])
	}
	return text
}

func (r *run) note(text string) { r.record = append(r.record, r.plain(text)) }

func (r *run) order(kind, address, body string) string {
	if r.input == nil {
		path := "http://127.0.0.1:" + r.port + "/api/" + address + "-actions"
		if kind == "prepare" {
			path += "/prepare"
		}
		request, err := http.NewRequest("POST", strings.Replace(path, "/space-", "/workspace-", 1), strings.NewReader(body))
		must(err)
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", "http://127.0.0.1:"+r.port)
		reply, err := http.DefaultClient.Do(request)
		must(err)
		defer reply.Body.Close()
		data, err := io.ReadAll(reply.Body)
		must(err)
		return fmt.Sprintf("%d %s", reply.StatusCode, strings.TrimSpace(string(data)))
	}
	r.mu.Lock()
	r.number++
	name, said := fmt.Sprint(r.number), make(chan string, 1)
	r.waiting[name] = said
	_, err := fmt.Fprintf(r.input, "%s %s %s %s\n", kind, name, address, body)
	r.mu.Unlock()
	must(err)
	select {
	case text := <-said:
		return text
	case <-time.After(30 * time.Second):
		return "no answer"
	}
}

// sent writes down what went to the Herdrs and to the app since the last time.
func (r *run) sent() {
	for _, b := range []*between{r.tui, r.core} {
		b.mu.Lock()
		all := b.changes
		b.changes = nil
		b.mu.Unlock()
		for _, text := range all {
			r.note("  " + text)
		}
	}
	data, _ := os.ReadFile(r.folder + "/app/log")
	for _, line := range strings.Split(strings.TrimSpace(string(data[r.appRead:])), "\n") {
		if line != "" {
			r.note("  " + line)
		}
	}
	r.appRead = len(data)
}

// do asks for something and writes down the answer.
func (r *run) do(what, kind, address string, body object) object {
	r.note("# " + what)
	said := r.order(kind, address, encoded(body))
	r.note("  " + said)
	r.sent()
	_, text, _ := strings.Cut(said, " ")
	reply := object{}
	_ = json.Unmarshal([]byte(text), &reply)
	return reply
}

func with(one object, more object) object {
	out := object{}
	for _, each := range []object{one, more} {
		for name, value := range each {
			out[name] = value
		}
	}
	return out
}

// closes prepares closing something and does it, with a mistake before.
func (r *run) closes(what, address string, body object) {
	reply := r.do(what+", prepared", "prepare", address, body)
	expected, ok := reply["expected"].(object)
	if !ok {
		return
	}
	rest := object{"herdr": body["herdr"], "action": body["action"], "expected": expected}
	if address == "space" {
		rest["workspace_id"] = body["workspace_id"]
	}
	r.do(what+", but the label was another", "run", address, with(rest, object{"expected": with(expected, object{"workspace_label": "wrong"})}))
	r.do(what, "run", address, rest)
}

func (r *run) snapshot() object {
	got, err := call(r.tui.real, false, "session.snapshot", object{})
	must(err)
	return got["snapshot"].(object)
}

// has writes down what the Herdr TUI has.
func (r *run) has() {
	s := r.snapshot()
	for _, w := range list(s["workspaces"]) {
		r.note("  has workspace " + encoded([]any{w["workspace_id"], w["label"]}))
	}
	for _, p := range list(s["panes"]) {
		r.note("  has pane " + encoded([]any{p["pane_id"], p["terminal_id"], p["tab_id"], p["cwd"], p["label"]}))
	}
}

// hasCore writes down what Herdr Core and the layout have.
func (r *run) hasCore() {
	got, err := call(r.core.real, true, "terminal.list", object{})
	must(err)
	for _, t := range list(got["terminals"]) {
		labels, _ := t["labels"].(object)
		r.note("  has terminal " + encoded([]any{t["address"], t["cwd"], labels["herdr.space"], labels["herdr.tab"], labels["herdr.pinned"]}))
	}
	saved, err := call(r.core.real, true, "doc.get", object{"name": "herdr-app"})
	must(err)
	value, _ := saved["value"].(object)
	r.note("  has layout " + encoded(value["spaces"]))
}

func (r *run) pane(label string) object {
	for _, p := range list(r.snapshot()["panes"]) {
		if p["label"] == label {
			return p
		}
	}
	panic("there is no pane " + label)
}

func (r *run) workspace(label string) string {
	for _, w := range list(r.snapshot()["workspaces"]) {
		if w["label"] == label {
			return in(w, "workspace_id")
		}
	}
	panic("there is no workspace " + label)
}

func targetOf(p object) object {
	return object{"workspace_id": p["workspace_id"], "tab_id": p["tab_id"], "pane_id": p["pane_id"], "terminal_id": p["terminal_id"]}
}

func (r *run) ask(method string, params object) object {
	got, err := call(r.tui.real, false, method, params)
	if err != nil {
		panic(err)
	}
	return got
}

func (b *between) set(answers map[string]string) {
	b.mu.Lock()
	b.answers = answers
	b.mu.Unlock()
}

func (r *run) stepsOfTUI() {
	tui := func(action string, more object) object { return with(object{"herdr": "tui", "action": action}, more) }
	r.do("a workspace in ~", "run", "space", tui("create_space", object{"working_directory": "~/engine", "label": "the <engine> é"}))
	r.do("one without a name", "run", "space", tui("create_space", object{"working_directory": "~"}))
	r.do("one with an empty name", "run", "space", tui("create_space", object{"working_directory": r.folder + "/home/plain", "label": ""}))
	r.do("one in no folder", "run", "space", tui("create_space", object{"working_directory": "~/none", "label": "none"}))
	r.do("one in a relative folder", "run", "space", tui("create_space", object{"working_directory": "plain", "label": "relative"}))
	r.do("one for ~somebody", "run", "space", tui("create_space", object{"working_directory": "~root", "label": "root"}))
	r.do("no request", "run", "space", tui("create_space", object{}))
	r.do("another Herdr's action", "run", "space", tui("new_tab", object{"workspace_id": "w1"}))
	r.has()

	engine := r.workspace("the <engine> é")
	r.do("a worktree", "run", "space", tui("create_worktree", object{"workspace_id": engine, "branch": "try"}))
	r.do("the same worktree again", "run", "space", tui("create_worktree", object{"workspace_id": engine, "branch": "try"}))
	r.do("another worktree", "run", "space", tui("create_worktree", object{"workspace_id": engine, "branch": "two"}))
	r.do("a worktree of nothing", "run", "space", tui("create_worktree", object{"workspace_id": "wrong", "branch": "x"}))
	plain := in(r.ask("workspace.create", object{"cwd": r.folder + "/home/plain", "label": "plain", "focus": false}), "workspace", "workspace_id")
	r.do("a worktree of a plain folder", "run", "space", tui("create_worktree", object{"workspace_id": plain}))
	r.has()

	var linked []object
	for _, w := range list(r.snapshot()["workspaces"]) {
		if tree, ok := w["worktree"].(object); ok && tree["is_linked_worktree"] == true {
			linked = append(linked, with(tree, object{"id": w["workspace_id"]}))
		}
	}
	if len(linked) != 2 {
		panic(fmt.Sprintf("%d linked worktrees", len(linked)))
	}
	root := r.ask("pane.list", object{"workspace_id": linked[1]["id"]})
	pane := list(root["panes"])[0]
	r.ask("pane.report_agent", object{"pane_id": pane["pane_id"], "source": "side", "agent": "claude", "state": "working"})
	must(os.WriteFile(in(linked[0], "checkout_path")+"/new", []byte("x"), 0o600))
	r.closes("a checkout with changes", "space", tui("delete_checkout", object{"workspace_id": linked[0]["id"]}))
	must(os.Rename(in(linked[0], "checkout_path")+"/new", r.folder+"/new"))
	r.closes("a clean checkout", "space", tui("delete_checkout", object{"workspace_id": linked[0]["id"]}))
	r.closes("a checkout that is no worktree", "space", tui("delete_checkout", object{"workspace_id": plain}))
	r.closes("a group that is none", "space", tui("close_group", object{"workspace_id": plain}))
	r.closes("a workspace that is a group", "space", tui("close_workspace", object{"workspace_id": engine}))
	r.closes("nothing", "space", tui("close_workspace", object{"workspace_id": "wrong"}))
	r.has()

	// Terminals.
	first := list(r.ask("pane.list", object{"workspace_id": plain})["panes"])[0]
	r.do("a split to the right", "run", "terminal", tui("split_terminal", with(targetOf(first), object{"direction": "right"})))
	down := r.do("a split down", "run", "terminal", tui("split_terminal", with(targetOf(first), object{"direction": "down"})))
	made, _ := down["terminal"].(object)
	r.do("a split in no direction", "run", "terminal", tui("split_terminal", with(targetOf(first), object{"direction": "up"})))
	for _, name := range []string{"workspace_id", "tab_id", "pane_id", "terminal_id"} {
		r.do("a split with a wrong "+name, "run", "terminal", tui("split_terminal", with(with(targetOf(first), object{"direction": "right"}), object{name: "wrong"})))
	}
	r.do("a name", "run", "terminal", tui("rename_terminal", with(made, object{"name": " the <second> "})))
	r.do("no name", "run", "terminal", tui("rename_terminal", with(made, object{"name": "  "})))
	r.do("a name with a zero", "run", "terminal", tui("rename_terminal", with(made, object{"name": "a\x00b"})))
	r.do("a name for nothing", "run", "terminal", tui("rename_terminal", with(made, object{"name": "x", "pane_id": "wrong"})))
	r.has()

	// What goes wrong at the Herdr.
	split := tui("split_terminal", with(targetOf(first), object{"direction": "right"}))
	name := tui("rename_terminal", with(made, object{"name": "n"}))
	create := tui("create_space", object{"working_directory": "~"})
	for _, answer := range []string{"refuse some_code", "hang up", "garbage"} {
		r.tui.set(map[string]string{"pane.split": answer, "pane.rename": answer, "workspace.create": answer, "worktree.create": answer})
		r.do("a split: "+answer, "run", "terminal", split)
		r.do("a name: "+answer, "run", "terminal", name)
		r.do("a workspace: "+answer, "run", "space", create)
		r.do("a worktree: "+answer, "run", "space", tui("create_worktree", object{"workspace_id": engine}))
	}
	r.tui.set(map[string]string{"session.snapshot": "hang up"})
	r.do("a split, and nothing can be read", "run", "terminal", split)
	r.do("a question, and nothing can be read", "prepare", "space", tui("close_workspace", object{"workspace_id": plain}))
	r.tui.set(map[string]string{"workspace.create": "silent"})
	done := make(chan string)
	go func() { done <- r.order("run", "space", encoded(create)) }()
	until("the change goes out", func() bool { r.tui.mu.Lock(); defer r.tui.mu.Unlock(); return len(r.tui.changes) > 0 })
	r.note("# a second change meanwhile")
	r.note("  " + r.order("run", "terminal", encoded(name)))
	r.note("  a question: " + r.order("prepare", "space", encoded(tui("close_group", object{"workspace_id": engine}))))
	r.note("  the first: " + <-done)
	r.sent()
	r.tui.set(nil)

	// Closing.
	other := in(r.ask("tab.create", object{"workspace_id": plain, "label": "logs", "cwd": r.folder + "/home", "focus": false}), "root_pane", "pane_id")
	for _, p := range list(r.snapshot()["panes"]) {
		if p["pane_id"] == other {
			r.closes("the only terminal of a tab", "terminal", tui("close_terminal", targetOf(p)))
		}
	}
	r.ask("pane.report_agent", object{"pane_id": first["pane_id"], "source": "side", "agent": "codex", "state": "blocked"})
	for _, p := range list(r.ask("pane.list", object{"workspace_id": plain})["panes"]) {
		r.closes("a terminal, down to the last", "terminal", tui("close_terminal", targetOf(p)))
	}
	for _, p := range list(r.ask("pane.list", object{"workspace_id": engine})["panes"]) {
		r.closes("the last terminal of a group", "terminal", tui("close_terminal", targetOf(p)))
	}
	r.do("closing something that is gone", "prepare", "terminal", tui("close_terminal", targetOf(first)))
	r.has()
}

func (r *run) agent(folder, app, state string, more object) string {
	params := with(object{"cwd": folder, "argv": []string{r.folder + "/bin/agent.sh", app, state}, "keep": true, "no_notify": true, "no_parent": true}, more)
	if params["parent"] != nil {
		delete(params, "no_parent")
	}
	got, err := call(r.core.real, true, "terminal.run", params)
	must(err)
	address := in(got, "address")
	until(app+" says "+state, func() bool {
		all, err := call(r.core.real, true, "terminal.list", object{})
		must(err)
		for _, t := range list(all["terminals"]) {
			status, _ := t["status"].(object)
			if t["address"] == address && status["state"] == state {
				return true
			}
		}
		return false
	})
	return address
}

func (r *run) mode(name string) { must(os.WriteFile(r.folder+"/app/mode", []byte(name), 0o600)) }

func (r *run) stepsOfCore() {
	core := func(action string, more object) object { return with(object{"herdr": "core", "action": action}, more) }
	home := r.folder + "/home"
	shell := func(folder string) string {
		got, err := call(r.core.real, true, "terminal.run", object{"cwd": folder, "argv": []string{r.folder + "/bin/agent.sh", "none"}, "keep": true, "no_notify": true, "no_parent": true})
		must(err)
		return in(got, "address")
	}
	one, two, loose := shell(home+"/engine"), shell(home+"/engine"), shell(home+"/plain")
	boss := r.agent(home+"/engine", "claude-code", "working", nil)
	helper := r.agent(home+"/engine", "codex", "blocked", object{"parent": boss, "die_with_parent": true})
	alone := r.agent(home+"/plain", "opencode", "error", object{"parent": boss})
	last := r.agent(home+"/plain", "amp", "idle", nil)
	change(r.core.real, func([]object) []object {
		return []object{
			space("sp-engine", "the <engine>", home+"/engine", tab("tb-1", "one", block("pa-1", one), block("pa-2", two)), tab("tb-2", "", block("pa-3", boss)), tab("tb-3", "help", block("pa-4", helper))),
			space("sp-plain", "", home+"/plain", tab("tb-4", "", block("pa-5", alone), block("pa-6", last))),
		}
	})
	reply := r.order("prepare", "space", encoded(core("close_workspace", object{"workspace_id": "sp-engine"})))
	r.note("# the first question")
	r.note("  " + reply)
	at := func(space, tab, address string) object {
		return object{"workspace_id": space, "tab_id": tab, "pane_id": address, "terminal_id": r.terminalID(address)}
	}

	r.mode("open")
	r.do("a space", "run", "space", core("create_space", object{"working_directory": "~/plain", "label": "new <é>"}))
	r.do("a space with a blank name", "run", "space", core("create_space", object{"working_directory": home + "/plain", "label": " "}))
	r.do("a space in no folder", "run", "space", core("create_space", object{"working_directory": "~/none"}))
	r.do("a space in a file", "run", "space", core("create_space", object{"working_directory": "~/file"}))
	r.do("a space below a file", "run", "space", core("create_space", object{"working_directory": "~/file/x"}))
	r.do("a space in a relative folder", "run", "space", core("create_space", object{"working_directory": "plain"}))
	r.do("a space without the window", "run", "space", core("create_space", object{"working_directory": "~/plain", "best_effort": true}))
	r.do("the same in no folder", "run", "space", core("create_space", object{"working_directory": "~/none", "best_effort": true}))
	r.do("a new name", "run", "space", core("rename_space", object{"workspace_id": "sp-engine", "name": " Engine "}))
	r.do("no name", "run", "space", core("rename_space", object{"workspace_id": "sp-plain", "name": " "}))
	r.do("a name for nothing", "run", "space", core("rename_space", object{"workspace_id": "wrong", "name": "x"}))
	r.do("a name for the other terminals", "run", "space", core("rename_space", object{"workspace_id": "other", "name": "x"}))
	r.do("a tab's name", "run", "space", core("rename_tab", object{"workspace_id": "sp-engine", "tab_id": "tb-2", "name": "boss"}))
	r.do("a tab's name in another space", "run", "space", core("rename_tab", object{"workspace_id": "sp-plain", "tab_id": "tb-2", "name": "boss"}))
	r.do("a name for the other terminals' tab", "run", "space", core("rename_tab", object{"workspace_id": "sp-plain", "tab_id": "other", "name": "boss"}))
	r.do("a new tab", "run", "space", core("new_tab", object{"workspace_id": "sp-plain"}))
	r.do("a new tab without the window", "run", "space", core("new_tab", object{"workspace_id": "sp-plain", "best_effort": true}))
	r.do("a new tab of nothing", "run", "space", core("new_tab", object{"workspace_id": "wrong"}))
	r.do("a new tab of the other terminals", "run", "space", core("new_tab", object{"workspace_id": "other"}))
	r.do("a split", "run", "terminal", core("split_terminal", with(at("sp-engine", "tb-1", two), object{"direction": "down"})))
	r.do("a split without the window", "run", "terminal", core("split_terminal", with(at("sp-engine", "tb-1", one), object{"best_effort": true})))
	r.do("a split in another tab", "run", "terminal", core("split_terminal", with(at("sp-engine", "tb-2", one), object{"direction": "right"})))
	r.do("a split of another terminal's id", "run", "terminal", core("split_terminal", with(at("sp-engine", "tb-1", one), object{"direction": "right", "terminal_id": "wrong"})))
	r.do("a split among the other terminals", "run", "terminal", core("split_terminal", with(at("other", "other", loose), object{"direction": "right"})))
	r.do("a pin", "run", "terminal", core("pin_agent", at("sp-engine", "tb-2", boss)))
	r.do("the same pin", "run", "terminal", core("pin_agent", at("sp-engine", "tb-2", boss)))
	r.do("a pin for a shell", "run", "terminal", core("pin_agent", at("sp-engine", "tb-1", one)))
	r.hasCore()

	// What goes wrong at the app.
	space1, split := core("create_space", object{"working_directory": "~/plain"}), core("split_terminal", with(at("sp-engine", "tb-1", one), object{"direction": "right"}))
	rename, more := core("rename_tab", object{"workspace_id": "sp-engine", "tab_id": "tb-1", "name": "n"}), core("new_tab", object{"workspace_id": "sp-plain"})
	for _, mode := range []string{"closed", "refuses", "no answer", "no reason", "gone", "hung up", "dies", "nonsense", "empty"} {
		r.mode(mode)
		r.do("a space, the app: "+mode, "run", "space", space1)
		r.do("a split, the app: "+mode, "run", "terminal", split)
		r.do("a tab's name, the app: "+mode, "run", "space", rename)
		r.do("a new tab, the app: "+mode, "run", "space", more)
	}
	r.mode("holds")
	r.do("a tab's name, the app: holds", "run", "space", rename)
	r.mode("closed")

	// What goes wrong at Herdr Core.
	pin := core("unpin_agent", at("sp-engine", "tb-2", boss))
	begin := core("new_tab", object{"workspace_id": "sp-plain", "best_effort": true})
	for _, answer := range []string{"refuse not_found", "refuse some_code", "hang up", "garbage"} {
		r.core.set(map[string]string{"terminal.label": answer, "terminal.run": answer})
		r.do("an unpin: "+answer, "run", "terminal", pin)
		r.do("a tab: "+answer, "run", "space", begin)
	}
	r.core.set(map[string]string{"terminal.list": "hang up"})
	r.do("an unpin, and nothing can be read", "run", "terminal", pin)
	r.core.set(map[string]string{"terminal.label": "silent"})
	done := make(chan string)
	go func() { done <- r.order("run", "terminal", encoded(pin)) }()
	until("the change goes out", func() bool { r.core.mu.Lock(); defer r.core.mu.Unlock(); return len(r.core.changes) > 0 })
	r.note("# a second change meanwhile")
	r.note("  " + r.order("run", "space", encoded(begin)))
	r.note("  the first: " + <-done)
	r.sent()
	r.core.set(nil)
	r.do("an unpin", "run", "terminal", pin)

	// Closing.
	for _, answer := range []string{"refuse not_found", "hang up"} {
		r.core.set(map[string]string{"terminal.kill": answer})
		r.closes("a terminal: "+answer, "terminal", core("close_terminal", at("sp-engine", "tb-1", one)))
	}
	r.core.set(nil)
	r.closes("one of two terminals", "terminal", core("close_terminal", at("sp-engine", "tb-1", two)))
	r.closes("a terminal of no space", "terminal", core("close_terminal", at("other", "other", loose)))
	r.closes("an agent with helpers", "terminal", core("close_terminal", at("sp-engine", "tb-2", boss)))
	r.closes("the other terminals", "space", core("close_workspace", object{"workspace_id": "other"}))
	r.closes("a space", "space", core("close_workspace", object{"workspace_id": "sp-plain"}))
	r.closes("what is gone", "space", core("close_workspace", object{"workspace_id": "sp-plain"}))
	r.hasCore()
	again := r.agent(home+"/engine", "claude-code", "idle", object{"labels": object{"herdr.space": "sp-last", "herdr.tab": "tb-last"}})
	r.closes("the last terminal of a space", "terminal", core("close_terminal", at("sp-last", "tb-last", again)))
	above := r.agent(home+"/engine", "claude-code", "idle", object{"labels": object{"herdr.space": "sp-last", "herdr.tab": "tb-last"}})
	below := r.agent(home+"/engine", "codex", "idle", object{"parent": above, "labels": object{"herdr.space": "sp-last", "herdr.tab": "tb-last"}})
	r.agent(home+"/engine", "amp", "idle", object{"parent": below, "die_with_parent": true, "labels": object{"herdr.space": "sp-last", "herdr.tab": "tb-more"}})
	r.closes("agents that have started each other", "space", core("close_workspace", object{"workspace_id": "sp-last"}))
	r.hasCore()
}

// terminalID is Home's id of a terminal: Herdr Core's own, and the address.
func (r *run) terminalID(address string) string {
	status, err := call(r.core.real, true, "server.status", object{})
	must(err)
	return in(status, "core", "id") + ":" + address
}

func (r *run) all(blood bool) (record []string, problem error) {
	defer func() {
		record = r.record
		if e := recover(); e != nil {
			problem = fmt.Errorf("%v", e)
		}
	}()
	for _, name := range []string{"home/engine", "home/plain", "run/herdr-core", "config/herdr", "data", "state", "cache", "bin", "app", "other"} {
		must(os.MkdirAll(r.folder+"/"+name, 0o700))
	}
	must(os.WriteFile(r.folder+"/home/file", nil, 0o600))
	self, err := os.Executable()
	must(err)
	must(os.Symlink(self, r.folder+"/bin/herdr-app"))
	script, err := os.ReadFile(os.Getenv("SIDE_AGENT"))
	must(err)
	must(os.WriteFile(r.folder+"/bin/agent.sh", script, 0o700))
	r.env = []string{
		"HOME=" + r.folder + "/home", "XDG_RUNTIME_DIR=" + r.folder + "/run", "XDG_CONFIG_HOME=" + r.folder + "/config", "XDG_DATA_HOME=" + r.folder + "/data",
		"XDG_STATE_HOME=" + r.folder + "/state", "XDG_CACHE_HOME=" + r.folder + "/cache", "TMPDIR=" + os.Getenv("TMPDIR"), "PATH=" + r.folder + "/bin:" + os.Getenv("SIDE_TOOLS"),
		"HERDR_RELEASES_URL=http://127.0.0.1:9", "HC_SESSION=side", "LANG=C.UTF-8", "TERM=xterm-256color", "SHELL=" + os.Getenv("SIDE_TOOLS") + "/sh", "TZ=UTC", "PS1=$ ",
		"SIDE_APP=" + r.folder + "/app", "SIDE_APP_CORE=" + r.folder + "/run/herdr-core/side.sock", "SIDE_TOOLS=" + os.Getenv("SIDE_TOOLS"),
	}
	r.mode("open")
	r.git("init", "-q")
	r.git("commit", "-q", "--allow-empty", "-m", "one")
	r.tui = &between{path: r.folder + "/other/tui.sock", real: r.folder + "/config/herdr/herdr.sock"}
	r.core = &between{path: r.folder + "/run/herdr-core/default.sock", real: r.folder + "/run/herdr-core/side.sock", core: true}
	go r.tui.serve()
	go r.core.serve()
	r.hc("server", "start")
	defer r.hc("server", "stop")
	herdr := r.command(os.Args[3], "server")
	must(herdr.Start())
	defer func() { _ = herdr.Process.Signal(syscall.SIGTERM); _ = herdr.Wait() }()
	until("the Herdr TUI runs", func() bool { return answers("unix", r.tui.real) })
	until("Herdr Core runs", func() bool { return answers("unix", r.core.real) })

	if blood && os.Getenv("SIDE_WHOLE") == "" {
		r.startBlood()
		time.Sleep(time.Second)
		defer func() {
			r.input.Close()
			if err := r.program.Wait(); err != nil {
				r.note("the program ended with " + err.Error())
			}
		}()
	} else {
		if answers("tcp", "127.0.0.1:"+r.port) {
			panic("the port is taken")
		}
		shepherdr := os.Args[1]
		if blood {
			shepherdr = os.Args[2]
		}
		r.program = r.command(shepherdr, "-listen", "127.0.0.1:"+r.port, "-no-sign-in", "-herdr-socket", r.tui.path)
		must(r.program.Start())
		defer func() {
			_ = r.program.Process.Signal(syscall.SIGTERM)
			if err := r.program.Wait(); err != nil {
				r.note("the program ended with " + err.Error())
			}
		}()
		until("Shepherdr runs", func() bool { return answers("tcp", "127.0.0.1:"+r.port) })
		time.Sleep(time.Second)
	}
	if seconds, _ := strconv.Atoi(os.Getenv("SIDE_REQUESTS")); seconds > 0 && !blood {
		_ = herdr.Process.Signal(syscall.SIGTERM)
		_ = herdr.Wait()
		r.hc("server", "stop")
		until("Herdr Core stops", func() bool { return !answers("unix", r.core.real) })
		r.mode("closed")
		other := *r
		other.waiting = map[string]chan string{}
		other.startBlood()
		requests(r, &other, seconds)
		other.input.Close()
		must(other.program.Wait())
		r.hc("server", "start")
		return
	}
	if blood && os.Getenv("SIDE_SIGN_OUT") != "" {
		r.signOut()
		return
	}
	r.stepsOfTUI()
	r.stepsOfCore()
	return
}

var hungUp = regexp.MustCompile(`("detail":")(?:read|write) Herdr.*`)

// requests sends both programs the same damaged requests while neither Herdr
// runs, so that nothing can be done, and compares every answer.
func requests(goes, runs *run, seconds int) {
	dice := rand.New(rand.NewPCG(uint64(seconds), 1))
	target := object{"workspace_id": "w1", "tab_id": "t1", "pane_id": "p1", "terminal_id": "x1"}
	space := object{"workspace_label": "A \"é", "scope_workspace_ids": []any{"w1", "w2"}, "agent_total": 2, "interruption_counts": object{"working": 1, "blocked": 0, "error": 0, "unknown": 1}}
	terminal := object{"target": target, "workspace_label": "A", "tab_label": "", "terminal_title": "sh", "closes_tab": true}
	last := with(terminal, object{"closes_tab": false, "agent": object{"kind": "claude", "name": "", "status": "blocked"}, "closes_workers": 2, "workspace_action": "close_group", "workspace_expected": space})
	seeds := []object{
		{"action": "create_space", "working_directory": "/x", "label": "n"}, {"action": "create_space", "working_directory": "~/x", "best_effort": true}, {"action": "create_worktree", "workspace_id": "w1", "branch": "b"},
		{"action": "rename_space", "workspace_id": "w1", "name": ""}, {"action": "rename_tab", "workspace_id": "w1", "tab_id": "t1", "name": "n"}, {"action": "new_tab", "workspace_id": "w1", "best_effort": true},
		{"action": "close_workspace", "workspace_id": "w1", "expected": space}, {"action": "close_group", "workspace_id": "w1", "expected": space}, {"action": "delete_checkout", "workspace_id": "w1", "expected": with(space, object{"checkout_path": "/c"})},
		{"action": "close_workspace", "workspace_id": "w1"}, with(target, object{"action": "close_terminal"}), {"action": "close_terminal", "expected": terminal}, {"action": "close_terminal", "expected": last},
		with(target, object{"action": "split_terminal", "direction": "right"}), with(target, object{"action": "split_terminal", "best_effort": true}), with(target, object{"action": "rename_terminal", "name": "n"}), with(target, object{"action": "pin_agent"}),
	}
	odd := []any{nil, true, false, 0, 1, -1, 1.5, 1e30, json.Number("9223372036854775808"), json.Number("1.0"), json.Number("1e2"), "", " ", "null", "close_group", "error", "done", "down", "tui", "core", "other", "\u0000", "\ufffd", []any{}, []any{""}, []any{nil}, object{}, object{"a": 1}}
	// damage changes one value somewhere, or a name.
	var damage func(value any) any
	damage = func(value any) any {
		each, is := value.(object)
		if !is || len(each) == 0 {
			return odd[dice.IntN(len(odd))]
		}
		out, names := with(each, nil), []string{}
		for name := range each {
			names = append(names, name)
		}
		sort.Strings(names)
		name := names[dice.IntN(len(names))]
		switch dice.IntN(8) {
		case 0:
			delete(out, name)
		case 1:
			out[[]string{"force", "best_effort", "direction", "name", "agent", "closes_workers", "checkout_path", "expected", ""}[dice.IntN(9)]] = odd[dice.IntN(len(odd))]
		case 2:
			out[strings.ToUpper(name[:min(1, len(name))])+name[min(1, len(name)):]] = out[name]
			if name != "" && dice.IntN(2) == 0 {
				delete(out, name)
			}
		default:
			out[name] = damage(out[name])
		}
		return out
	}
	statuses, count, bad := map[string]int{}, 0, 0
	for end := time.Now().Add(time.Duration(seconds) * time.Second); time.Now().Before(end) && bad < 20; count++ {
		var value any = with(seeds[dice.IntN(len(seeds))], object{"herdr": []string{"tui", "core"}[dice.IntN(2)]})
		for range dice.IntN(3) {
			value = damage(value)
		}
		body := []byte(encoded(value))
		if dice.IntN(3) == 0 {
			for range 1 + dice.IntN(2) {
				at := dice.IntN(len(body) + 1)
				piece := []string{"", " ", "\"", "{", "}", "[", "]", ",", ":", "\\", "\\u0061", "\\ud800", "\xff", "\x00", "\t", "null", "0", "-", `"action":"new_tab",`, `"herdr":"core",`, "é"}[dice.IntN(21)]
				body = append(append(append([]byte{}, body[:at]...), piece...), body[min(len(body), at+dice.IntN(3)):]...)
			}
		}
		kind, address := []string{"prepare", "run"}[dice.IntN(2)], []string{"space", "terminal"}[dice.IntN(2)]
		// Mostly the address that the action has.
		if dice.IntN(8) > 0 {
			address = "space"
			if text := string(body); strings.Contains(text, `_terminal"`) || strings.Contains(text, `pin_agent"`) {
				address = "terminal"
			}
			if kind == "prepare" && strings.Contains(string(body), "expected") {
				kind = "run"
			}
		}
		// Go says which socket hung up, and both can notice it in two ways.
		one := hungUp.ReplaceAllString(goes.plain(goes.order(kind, address, string(body))), "$1")
		other := hungUp.ReplaceAllString(runs.plain(runs.order(kind, address, string(body))), "$1")
		if one != other {
			bad++
			fmt.Printf("%s %s %q\n  go:    %s\n  blood: %s\n", kind, address, body, one, other)
		}
		statuses[one[:3]]++
	}
	fmt.Printf("%d requests, %d different, statuses %v\n", count, bad, statuses)
}

// signOut signs the person out while a space with six terminals closes, and
// then asks the app for a new name. Nothing may reach Herdr Core or the app after.
func (r *run) signOut() {
	core := func(action string, more object) object { return with(object{"herdr": "core", "action": action}, more) }
	home := r.folder + "/home"
	parts := map[int]int{}
	for try := range 40 {
		name := fmt.Sprintf("sp-%d", try)
		blocks := []any{}
		for index := range 6 {
			blocks = append(blocks, block(fmt.Sprintf("pa-%d", index), start(r.core.real, home+"/plain", name, "tb-1")))
		}
		change(r.core.real, func([]object) []object { return []object{space(name, "", home+"/plain", tab("tb-1", "", blocks...))} })
		reply := object{}
		_, text, _ := strings.Cut(r.order("prepare", "space", encoded(core("close_workspace", object{"workspace_id": name}))), " ")
		must(json.Unmarshal([]byte(text), &reply))
		if reply["expected"] == nil {
			panic("nothing to close: " + text)
		}
		closing := make(chan string, 1)
		go func() {
			closing <- r.order("run", "space", encoded(core("close_workspace", object{"workspace_id": name, "expected": reply["expected"]})))
		}()
		time.Sleep(time.Duration(try) * 15 * time.Millisecond)
		signedOut := make(chan string, 1)
		r.mu.Lock()
		r.waiting["signout"] = signedOut
		_, err := io.WriteString(r.input, "signout\n")
		r.mu.Unlock()
		must(err)
		<-signedOut
		time.Sleep(10 * time.Millisecond)
		count := func() int { r.core.mu.Lock(); defer r.core.mu.Unlock(); return len(r.core.changes) }
		before := count()
		said := <-closing
		late := r.order("run", "space", encoded(core("rename_space", object{"workspace_id": name, "name": "late"})))
		time.Sleep(50 * time.Millisecond)
		log, _ := os.ReadFile(r.folder + "/app/log")
		switch {
		case count() != before:
			panic(fmt.Sprintf("%d changes after the sign-out", count()-before))
		case len(log) > 0:
			panic("the app was asked after the sign-out")
		case strings.TrimSpace(late) != "401", before < 6 && strings.TrimSpace(said) != "401":
			panic("wrong answers: " + said + " and " + late)
		}
		parts[before]++
		r.core.mu.Lock()
		r.core.changes = nil
		r.core.mu.Unlock()
		r.input.Close()
		must(r.program.Wait())
		r.startBlood()
	}
	fmt.Println("terminals ended before the sign-out, and how often:", parts)
}

func (r *run) startBlood() {
	r.program = r.command(os.Args[2], r.tui.path, r.core.path, r.folder+"/home")
	r.program.Stdout = nil
	var err error
	r.input, err = r.program.StdinPipe()
	must(err)
	output, err := r.program.StdoutPipe()
	must(err)
	must(r.program.Start())
	go func() {
		reader := bufio.NewReaderSize(output, 1<<20)
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			number, text, _ := strings.Cut(strings.TrimSpace(line), " ")
			r.mu.Lock()
			if waits := r.waiting[number]; waits != nil {
				waits <- text
			}
			r.mu.Unlock()
		}
	}()
}

func main() {
	if filepath.Base(os.Args[0]) == "herdr-app" {
		app()
		return
	}
	if len(os.Args) != 6 {
		must(errors.New("side SHEPHERDR BLOOD_PROGRAM HERDR HERDR_CORE PORT"))
	}
	var records [2][]string
	for index, name := range []string{"go", "blood"} {
		if index == 0 && os.Getenv("SIDE_BLOOD_ONLY") != "" || index == 1 && os.Getenv("SIDE_REQUESTS") != "" {
			continue
		}
		folder, err := os.MkdirTemp(os.Getenv("TMPDIR"), name[:1]+"-")
		must(err)
		r := &run{folder: folder, port: os.Args[5], mu: &sync.Mutex{}, waiting: map[string]chan string{}, names: map[string]string{}}
		began := time.Now()
		records[index], err = r.all(index == 1)
		must(os.WriteFile(os.Getenv("TMPDIR")+"/record-"+name+".txt", []byte(strings.Join(records[index], "\n")+"\n"), 0o600))
		fmt.Printf("%s: %d lines in %.0f s, %v\n", name, len(records[index]), time.Since(began).Seconds(), err)
	}
}
