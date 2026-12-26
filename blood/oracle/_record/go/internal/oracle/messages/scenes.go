package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/luiscleto/shepherdr/internal/oracle"
)

type object = map[string]any

func block(pane, terminal string) object {
	return object{"type": "block", "id": pane, "content": object{"terminal": terminal}}
}

func split(kind, id string, children ...any) object {
	return object{"type": kind, "id": id, "children": children}
}

func tab(id, name string, children ...any) object {
	return object{"id": id, "name": name, "root": split("row", id, children...)}
}

func space(id, name, folder string, tabs ...any) object {
	return object{"id": id, "name": name, "folder": folder, "tabs": append([]any{}, tabs...)}
}

func (w *world) program(name string) string { return w.folder + "/bin/" + name }

// home is Home's life: before Herdr Core runs, every kind of terminal and
// status, changes, and losing and finding Herdr Core again.
func (w *world) home() *scene {
	s := newScene("home")
	home, work := w.folder+"/home", w.folder+"/home/work"
	for _, folder := range []string{work + "/lantern/.git", work + "/lantern/web", work + "/engine", work + "/worktree"} {
		check(os.MkdirAll(folder, 0o755))
	}
	check(os.WriteFile(work+"/lantern/.git/HEAD", []byte("ref: refs/heads/main\n"), 0o644))
	check(os.WriteFile(work+"/worktree/.git", []byte("gitdir: elsewhere\n"), 0o644))
	agent := func(folder, app, state, title string, labels map[string]string, more object) string {
		argv := []string{w.program("agent.sh"), app}
		if state != "" {
			argv = append(argv, state)
		}
		if title != "" {
			argv = append(argv, title)
		}
		return w.run(folder, labels, more, argv...)
	}
	w.scene = s
	s.step("Shepherdr runs and Herdr Core doesn't. A page opens.", func() {
		w.startServer()
		w.open("/api/home?tickets=5")
	})
	s.step("Herdr Core starts with nothing in it", func() { w.startCore(); w.startBetween(s) })
	var plain, working, blocked, idle, done, broken, inHome string
	s.step("A program runs in no space", func() { plain = agent(home, "", "", "", nil, nil) })
	s.step("The Herdr app's layout has a named space with that terminal", func() {
		w.layout([]any{space("sp-lantern", "lantern", work+"/lantern", tab("tb-art", "art", block("pa-1", plain)))})
	})
	s.step("An agent works, one is blocked, one is idle, one is done and one has an error", func() {
		working = agent(work+"/lantern", "claude-code", "working", "Paint the lantern", nil, nil)
		blocked = agent(work+"/lantern/web", "codex", "blocked", "", nil, nil)
		idle = agent(work+"/engine", "opencode", "idle", "", nil, nil)
		done = agent(work+"/engine", "amp", "done", "", nil, nil)
		broken = agent(work+"/engine", "demo-agent", "error", "", nil, nil)
		inHome = agent(home, "pi", "idle", "notes", nil, nil)
	})
	lantern := func() object {
		return space("sp-lantern", "lantern", work+"/lantern", tab("tb-art", "art", block("pa-1", plain), block("pa-2", working)), tab("tb-web", "", block("pa-3", blocked)))
	}
	engine := func(children ...any) object {
		return space("sp-engine", "", work+"/engine", tab("tb-engine", "", append([]any{split("stack", "st-1", block("pa-4", idle), block("pa-5", done))}, children...)...))
	}
	other := func() object { return space("sp-home", "", home, tab("tb-home", "", block("pa-7", inHome))) }
	s.step("The layout places them in three spaces, two without a name", func() {
		w.layout([]any{lantern(), engine(block("pa-6", broken)), other()})
	})
	s.step("The working agent is blocked", func() { w.tell(working, "status blocked") })
	s.step("It works again", func() { w.tell(working, "status working") })
	s.step("It is done, which ends its turn", func() { w.tell(working, "status done") })
	s.step("Its turn is marked as seen", func() { w.label(working, map[string]string{"herdr.seen": "9"}) })
	s.step("The mark can't be read", func() { w.label(working, map[string]string{"herdr.seen": "soon"}) })
	s.step("The mark is gone", func() { w.label(working, map[string]string{"herdr.seen": ""}) })
	s.step("The agent is pinned", func() { w.label(working, map[string]string{"herdr.pinned": "1"}) })
	s.step("It isn't pinned any more", func() { w.label(working, map[string]string{"herdr.pinned": ""}) })
	s.step("A title has a spinner", func() { w.tell(blocked, "title ⠙ Reading the plan") })
	s.step("A title is hostile", func() { w.tell(blocked, "title <b>&\"\u2028\u202e</b>") })
	var child string
	s.step("An agent starts a helper", func() {
		child = agent(work+"/lantern", "codex", "working", "helper", nil, object{"parent": working})
	})
	var waiting, fresh string
	s.step("A terminal waits for a new tab in lantern", func() {
		waiting = agent(work+"/lantern", "claude-code", "idle", "", map[string]string{"herdr.space": "sp-lantern", "herdr.tab": "tb-new"}, nil)
	})
	s.step("A terminal waits for a new space", func() {
		fresh = agent(work+"/worktree", "claude-code", "idle", "", map[string]string{"herdr.space": "sp-new", "herdr.tab": "tb-first"}, nil)
	})
	s.step("The app places both, renames a space and a tab, and moves a tab to the front", func() {
		l := lantern()
		l["name"] = "Lantern <2>"
		l["tabs"] = []any{tab("tb-web", "site", block("pa-3", blocked)), tab("tb-art", "art", block("pa-1", plain), block("pa-2", working), block("pa-8", child)), tab("tb-new", "", block("pa-9", waiting))}
		w.layout([]any{l, engine(block("pa-6", broken)), other(), space("sp-new", "", work+"/worktree", tab("tb-first", "", block("pa-10", fresh)))})
	})
	s.step("The app tells a terminal of a space without a name where it is", func() { w.label(idle, map[string]string{"where": "Workshop / tools"}) })
	s.step("The layout has a mod, an unknown part, an empty space and another machine's space", func() {
		away := space("sp-away", "away", "/srv", tab("tb-away", "", block("pa-11", "vps/t1"), block("pa-12", fresh)))
		away["machine"] = "vps"
		mod := object{"type": "block", "id": "pa-13", "content": object{"mod": "clock"}}
		w.layout([]any{lantern(), engine(mod, object{"type": "future", "id": "x", "children": []any{block("pa-6", broken)}}), other(), space("sp-empty", "empty", work), away})
	})
	s.step("The helper ends", func() { w.kill(child) })
	s.step("The only terminal of a space ends", func() { w.kill(inHome) })
	w.finish()
	return s
}

// lost is Home while the layout or Herdr Core can't be used, and after.
func (w *world) lost() *scene {
	s := newScene("home-lost")
	folder := w.folder + "/home/work/engine"
	check(os.MkdirAll(folder, 0o755))
	w.startCore()
	w.startBetween(s)
	plain := w.run(folder, nil, nil, w.program("agent.sh"))
	agent := w.run(folder, nil, nil, w.program("agent.sh"), "claude-code", "idle")
	right := []any{space("sp-engine", "engine", folder, tab("tb-1", "", block("pa-1", plain), block("pa-2", agent)))}
	w.layout(right)
	var first *page
	s.step("Shepherdr starts and a page opens", func() { w.startServer(); first = w.open("/api/home") })
	s.step("A second page opens", func() { w.glance() })
	s.repeats("The layout can't be read", func() { w.document(object{"spaces": "none"}) })
	s.repeats("The layout places a terminal twice", func() {
		w.layout([]any{space("sp-a", "a", folder, tab("tb-a", "", block("pa-1", plain), block("pa-2", plain)))})
	})
	s.step("The layout is right again", func() { w.layout(right) })
	s.step("Herdr Core restarts and its terminals live on", func() { w.hc("server", "restart") })
	s.step("The connection to Herdr Core breaks", func() { w.between.stop() })
	s.step("A second page opens meanwhile", func() { w.glance() })
	s.step("Herdr Core is back", func() { w.startBetween(s) })
	s.step("Herdr Core stops", func() { w.stopCore() })
	s.step("Herdr Core starts again and its kept terminals come back as shells", func() { w.startCore() })
	s.step("The layout is deleted", func() { w.layout(nil) })
	s.step("The page sends something short, which is ignored", func() { first.send("hello") })
	s.step("The page sends more than 1024 bytes", func() { first.send(strings.Repeat("x", 1025)) })
	w.finish()
	return s
}

// finish ends the programs and stops both servers, so scenes don't mix.
func (w *world) finish() {
	w.stopServer()
	if w.between != nil {
		w.between.stop()
	}
	w.hc("server", "start")
	for line := range strings.Lines(w.hc("ls")) {
		if at := strings.Index(line, `"address":"`); at >= 0 {
			address, _, _ := strings.Cut(line[at+11:], `"`)
			w.kill(address)
		}
	}
	w.layout(nil)
	w.stopCore()
}

// app is Home with the Herdr app installed and its window closed.
func (w *world) homeApp() *scene {
	s := newScene("home-app-closed")
	check(os.MkdirAll(w.folder+"/app", 0o755))
	check(os.Symlink(w.app, w.folder+"/app/herdr-app"))
	before := w.env
	w.env = append(slices.Clone(before), "PATH="+w.folder+"/bin:"+w.folder+"/app")
	folder := w.folder + "/home/work/engine"
	check(os.MkdirAll(folder, 0o755))
	w.startCore()
	w.startBetween(s)
	one := w.run(folder, nil, nil, w.program("agent.sh"), "claude-code", "idle")
	two := w.run(folder, nil, nil, w.program("agent.sh"))
	loose := w.run(folder, nil, nil, w.program("agent.sh"), "codex", "idle")
	w.label(two, map[string]string{"herdr.pinned": "1"})
	w.label(one, map[string]string{"herdr.pinned": "1"})
	_ = loose
	s.step("A page opens. The Herdr app is installed and its window is closed.", func() {
		w.layout([]any{space("sp-engine", "engine", folder, tab("tb-1", "", block("pa-1", one)), tab("tb-2", "logs", block("pa-2", two)))})
		w.startServer()
		w.open("/api/home")
	})
	s.step("A terminal waits for a new space", func() {
		w.run(folder, map[string]string{"herdr.space": "sp-new", "herdr.tab": "tb-first"}, nil, w.program("agent.sh"), "codex", "idle")
	})
	w.finish()
	w.env = before
	return s
}

func (w *world) terminals() *scene {
	s := newScene("terminal")
	folder := w.folder + "/home/work/engine"
	check(os.MkdirAll(folder, 0o755))
	w.startCore()
	w.startBetween(s)
	shell := w.run(folder, nil, object{"size": object{"cols": 60, "rows": 10}}, w.program("lines.sh"), "15")
	full := w.run(folder, nil, object{"size": object{"cols": 60, "rows": 10}}, w.program("screen.sh"))
	agent := w.run(folder, nil, object{"size": object{"cols": 60, "rows": 10}}, w.program("agent.sh"), "claude-code", "working")
	soon := w.run(folder, nil, nil, w.program("lines.sh"), "1")
	placed := func(name string) []any {
		return []any{space("sp-engine", name, folder, tab("tb-1", "", block("pa-1", shell), block("pa-2", full)), tab("tb-2", "", block("pa-3", agent), block("pa-4", soon)))}
	}
	w.layout(placed("engine"))
	id := func(terminal string) string { return w.hosts + ":" + terminal }
	path := func(terminal, mode string, cols, rows int) string {
		return fmt.Sprintf("/api/terminal?herdr=core&pane=%s&terminal=%s&mode=%s&cols=%d&rows=%d", terminal, strings.ReplaceAll(id(terminal), ":", "%3A"), mode, cols, rows)
	}
	read := func(query string) string { return w.get("/api/terminal/read?" + query) }
	s.step("Shepherdr starts. Only the terminals' messages follow, not Home's.", func() { w.startServer() })

	var watch, hold *page
	s.step("A page watches a terminal", func() { watch = w.open(path(shell, "observe", 80, 24)) })
	s.step("It sends a key and a size, which a watching page may not", func() {
		watch.send(`{"type":"terminal.send-key","request_id":1,"key":{"base":"a","ctrl":false,"alt":false,"shift":false,"super":false}}`)
		watch.send(`{"type":"terminal.resize","cols":70,"rows":20}`)
	})
	s.step("It sends input. After that Shepherdr answers nothing it sends, not even a key.", func() {
		watch.send(`{"type":"terminal.input","request_id":2,"text":"x"}`)
		time.Sleep(300 * time.Millisecond)
		watch.send(`{"type":"terminal.send-key","request_id":3,"key":{"base":"a","ctrl":false,"alt":false,"shift":false,"super":false}}`)
		watch.send(`{"type":"terminal.input","request_id":4,"text":"x"}`)
	})
	s.step("Another page controls it, at its own size", func() { hold = w.open(path(shell, "control", 50, 12)) })
	s.step("It keeps its size, as a page in view does", func() {
		hold.send(`{"type":"terminal.view","visible":true}`)
		hold.send(`{"type":"terminal.resize","cols":50,"rows":12,"keep":true}`)
	})
	s.step("It types text, bytes and a batch", func() {
		hold.send(`{"type":"terminal.input","request_id":1,"text":"héllo\r"}`)
		hold.send(`{"type":"terminal.input","request_id":2,"bytes":"` + base64.StdEncoding.EncodeToString([]byte("raw\x7fw\r")) + `"}`)
		hold.send(`{"type":"terminal.input-batch","request_id":3,"chunks":["one ","two","\r"]}`)
	})
	s.step("It presses keys: one that Herdr Core takes, one that Shepherdr can't send, one that Herdr Core refuses", func() {
		hold.send(`{"type":"terminal.send-key","request_id":4,"key":{"base":"enter","ctrl":false,"alt":false,"shift":false,"super":false}}`)
		time.Sleep(time.Second)
		hold.send(`{"type":"terminal.send-key","request_id":5,"key":{"base":"plus","ctrl":false,"alt":false,"shift":false,"super":false}}`)
		hold.send(`{"type":"terminal.send-key","request_id":6,"key":{"base":"c","ctrl":true,"alt":false,"shift":false,"super":true}}`)
		time.Sleep(4 * time.Second)
	})
	s.step("It sends messages that are not valid, which are ignored", func() {
		for _, text := range []string{`{`, `{"type":"terminal.input","request_id":7}`, `{"type":"terminal.input","request_id":0,"text":"x"}`, `{"type":"terminal.input","request_id":7,"text":"x","extra":1}`, `{"type":"terminal.resize","cols":1,"rows":5}`, `{"type":"terminal.scroll","direction":"up","lines":3,"source":"wheel","column":1,"row":1,"modifiers":0}`, `{"type":"terminal.view"}`} {
			hold.send(text)
		}
		hold.sendBinary([]byte(`{"type":"terminal.input","request_id":8,"text":"x"}`))
	})
	s.step("It changes its size, and asks for the same size again", func() {
		hold.send(`{"type":"terminal.resize","cols":44,"rows":11,"keep":true}`)
		hold.send(`{"type":"terminal.resize","cols":44,"rows":11}`)
	})
	var second *page
	s.step("Another viewer takes the terminal's size, and the page takes it back once", func() { w.resize(shell, 64, 16) })
	s.step("The viewer takes it again", func() { w.resize(shell, 65, 17) })
	s.step("The page asks to keep its size again", func() { hold.send(`{"type":"terminal.resize","cols":44,"rows":11,"keep":true}`) })
	s.step("The page goes out of view", func() {
		hold.send(`{"type":"terminal.resize","cols":44,"rows":11,"keep":false}`)
		hold.send(`{"type":"terminal.view","visible":false}`)
	})
	s.step("A second page controls the same terminal", func() { second = w.open(path(shell, "control", 44, 11)); second.close() })
	s.step("The page releases the terminal", func() { hold.send(`{"type":"terminal.release"}`) })
	s.step("The watching page leaves", func() { watch.close() })

	var seen *page
	s.step("A page looks at a working agent", func() {
		seen = w.open(path(agent, "observe", 60, 10))
		seen.send(`{"type":"terminal.view","visible":true}`)
	})
	s.step("The agent is done while it is in view", func() { w.tell(agent, "status done") })
	s.step("It works again and is blocked, out of view", func() {
		seen.send(`{"type":"terminal.view","visible":false}`)
		time.Sleep(300 * time.Millisecond)
		w.tell(agent, "status working")
		time.Sleep(300 * time.Millisecond)
		w.tell(agent, "status blocked")
	})
	s.step("The page is in view again", func() { seen.send(`{"type":"terminal.view","visible":true}`) })
	seen.close()

	s.step("A page watches the alternate screen", func() { w.open(path(full, "observe", 60, 10)).close() })
	s.step("Reader's older output", func() {
		w.ask("lines 200", read("herdr=core&pane="+shell+"&terminal="+id(shell)+"&lines=200&source=recent"))
		w.ask("lines 5", read("herdr=core&pane="+shell+"&terminal="+id(shell)+"&lines=5&source=recent-unwrapped"))
		w.ask("alternate screen", read("herdr=core&pane="+full+"&terminal="+id(full)+"&lines=100&source=recent"))
	})

	var last, gone, moved *page
	s.step("A page watches while the app renames the space and moves the terminal to another tab", func() {
		moved = w.open(path(shell, "observe", 44, 11))
		time.Sleep(500 * time.Millisecond)
		w.layout([]any{space("sp-other", "other place", folder, tab("tb-9", "", block("pa-1", shell))), space("sp-engine", "engine", folder, tab("tb-2", "", block("pa-3", agent), block("pa-4", soon), block("pa-2", full)))})
	})
	s.step("The program of a terminal ends while a page controls it", func() {
		gone = w.open(path(soon, "control", 40, 8))
		time.Sleep(500 * time.Millisecond)
		w.kill(soon)
	})
	gone.close()
	s.step("A message of more than 1 MiB", func() {
		last = w.open(path(shell, "control", 40, 8))
		time.Sleep(500 * time.Millisecond)
		last.send(`{"type":"terminal.input","request_id":1,"text":"` + strings.Repeat("x", 1<<20) + `"}`)
	})
	last.close()
	s.step("Herdr Core's connection breaks under a page", func() { w.between.stop() })
	moved.close()
	s.step("A terminal is asked for while Herdr Core is away", func() {
		w.open(path(shell, "observe", 80, 24))
		w.ask("away", read("herdr=core&pane="+shell+"&terminal="+id(shell)+"&lines=5&source=recent"))
	})
	w.finish()
	return s
}

// resize is another viewer of Herdr Core that attaches with a size and leaves.
func (w *world) resize(terminal string, cols, rows int) {
	viewer := w.attach(terminal, cols, rows)
	time.Sleep(700 * time.Millisecond)
	viewer.Close()
}

// refusals are the plain answers of both addresses, and one whole WebSocket
// connection as bytes.
func (w *world) refusals() *scene {
	s := newScene("terminal-refusals")
	folder := w.folder + "/home"
	w.startCore()
	w.startBetween(s)
	shell := w.run(folder, nil, object{"size": object{"cols": 40, "rows": 5}}, w.program("lines.sh"), "3")
	good := "herdr=core&pane=" + shell + "&terminal=" + w.hosts + ":" + shell
	s.step("Shepherdr starts", func() { w.startServer() })
	upgrade := []string{"Connection: Upgrade", "Upgrade: websocket", "Sec-WebSocket-Version: 13", "Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ=="}
	s.step("Every refusal of the terminal and Reader addresses", func() {
		for _, each := range [][2]string{
			{"no herdr", "pane=t1"}, {"other herdr", "herdr=CORE&" + good[11:]}, {"no pane", "herdr=core"}, {"pane starts with a dash", "herdr=core&pane=-t1"}, {"pane with a slash", "herdr=core&pane=a/t1"}, {"pane of 257 bytes", "herdr=core&pane=" + strings.Repeat("a", 257)},
			{"no mode", good}, {"mode takeover", good + "&mode=takeover&cols=80&rows=24"}, {"other mode", good + "&mode=x&cols=80&rows=24"}, {"cols 1", good + "&mode=observe&cols=1&rows=24"}, {"cols 1001", good + "&mode=observe&cols=1001&rows=24"}, {"cols +80", good + "&mode=observe&cols=%2B80&rows=0"}, {"rows 0", good + "&mode=observe&cols=80&rows=0"}, {"rows 1001", good + "&mode=observe&cols=80&rows=1001"},
			{"another terminal", "herdr=core&pane=" + shell + "&terminal=x&mode=observe&cols=80&rows=24"}, {"no terminal", "herdr=core&pane=" + shell + "&mode=observe&cols=80&rows=24"}, {"an unknown pane", "herdr=core&pane=t99&terminal=" + w.hosts + ":t99&mode=observe&cols=80&rows=24"},
			{"Herdr TUI", "herdr=tui&pane=w1:p1&terminal=x&mode=observe&cols=80&rows=24"},
			{"not a WebSocket", good + "&mode=observe&cols=80&rows=24"},
		} {
			w.ask("terminal: "+each[0], w.get("/api/terminal?"+each[1]))
		}
		for _, each := range [][2]string{
			{"no lines", good}, {"lines 0", good + "&lines=0&source=recent"}, {"lines 20001", good + "&lines=20001&source=recent"}, {"no source", good + "&lines=5"}, {"other source", good + "&lines=5&source=visible"}, {"another terminal", "herdr=core&pane=" + shell + "&terminal=x&lines=5&source=recent"}, {"Herdr TUI", "herdr=tui&pane=w1:p1&terminal=x&lines=5&source=recent"},
		} {
			w.ask("read: "+each[0], w.get("/api/terminal/read?"+each[1]))
		}
		w.ask("read: POST", strings.Replace(w.get("/api/terminal/read?"+good+"&lines=5&source=recent"), "GET", "POST", 1))
	})
	s.step("WebSocket openings that are refused", func() {
		path := "/api/terminal?" + good + "&mode=observe&cols=40&rows=5"
		own := "Origin: http://127.0.0.1:" + w.port
		w.ask("no origin", w.upgrade(path, upgrade...))
		w.ask("another origin", w.upgrade(path, append([]string{"Origin: http://example.com"}, upgrade...)...))
		w.ask("version 12", w.upgrade(path, own, upgrade[0], upgrade[1], "Sec-WebSocket-Version: 12", upgrade[3]))
		w.ask("no key", w.upgrade(path, own, upgrade[0], upgrade[1], upgrade[2]))
		w.ask("a short key", w.upgrade(path, own, upgrade[0], upgrade[1], upgrade[2], "Sec-WebSocket-Key: abc"))
		w.ask("no upgrade header", w.upgrade(path, own, upgrade[0], upgrade[2], upgrade[3]))
		w.ask("Home without a WebSocket", w.get("/api/home"))
	})
	s.step("Whole WebSocket connections in bytes: the opening, the messages, and how each kind of frame is taken", func() {
		opening := w.upgrade("/api/home", append([]string{"Origin: http://127.0.0.1:" + w.port}, upgrade...)...)
		var wait sync.WaitGroup
		for _, each := range []struct {
			what   string
			frames [][]byte
		}{
			{"a ping, then a close with 1000", [][]byte{client(0x89, "hi"), client(0x88, "\x03\xe8bye")}},
			{"a close without a code", [][]byte{client(0x88, "")}},
			{"a close with 1005, which may not be sent", [][]byte{client(0x88, "\x03\xed")}},
			{"a close of one byte", [][]byte{client(0x88, "\x03")}},
			{"a close whose text isn't UTF-8", [][]byte{client(0x88, "\x03\xe8\xff")}},
			{"a frame without a mask", [][]byte{{0x81, 2, 'h', 'i'}}},
			{"a frame with a reserved bit", [][]byte{client(0xc1, "hi")}},
			{"a frame of an unknown kind", [][]byte{client(0x83, "hi")}},
			{"a ping of 126 bytes", [][]byte{client(0x89, strings.Repeat("x", 126))}},
			{"a ping in two parts", [][]byte{client(0x09, "hi")}},
			{"a part without a start", [][]byte{client(0x80, "hi")}},
			{"a new message inside another", [][]byte{client(0x01, "a"), client(0x81, "b")}},
			{"text that isn't UTF-8, in two parts with a ping between, then a close", [][]byte{client(0x01, "\xff"), client(0x89, "in"), client(0x80, "\xfe"), client(0x88, "\x03\xe8")}},
			{"1024 bytes in two parts, then a close", [][]byte{client(0x01, strings.Repeat("x", 512)), client(0x80, strings.Repeat("x", 512)), client(0x88, "\x03\xe8")}},
			{"1025 bytes in two parts", [][]byte{client(0x01, strings.Repeat("x", 512)), client(0x80, strings.Repeat("x", 513))}},
		} {
			wait.Go(func() { w.askBytes(each.what, opening, each.frames) })
		}
		wait.Wait()
	})
	w.finish()
	return s
}

// signedIn shows what ends with a sign-in. The devices and sessions are made
// up here; how real ones come about is in passkeys/.
func (w *world) signedIn() *scene {
	s := newScene("signed-in")
	const session = "__Host-shepherdr_session="
	folder := w.folder + "/home"
	w.startCore()
	w.startBetween(s)
	shell := w.run(folder, nil, object{"size": object{"cols": 40, "rows": 5}}, w.program("lines.sh"), "3")
	path := func(mode string) string {
		return "/api/terminal?herdr=core&pane=" + shell + "&terminal=" + w.hosts + "%3A" + shell + "&mode=" + mode + "&cols=40&rows=5"
	}
	w.signIn = "https://shepherdr.example"
	host := []string{"Host: shepherdr.example", "Connection: close"}
	send := func(what, method, path, token, body string) {
		lines := append([]string{method + " " + path + " HTTP/1.1"}, host...)
		if token != "" {
			lines = append(lines, "Cookie: "+session+token)
		}
		if method == "POST" {
			lines = append(lines, "Origin: "+w.signIn, "Content-Type: application/json", fmt.Sprintf("Content-Length: %d", len(body)))
		}
		request := strings.Join(lines, "\n")
		if body != "" {
			request += "\n\n" + body
			w.askWhole(what, strings.ReplaceAll(request, "\n", "\r\n"))
			return
		}
		w.ask(what, request)
	}
	token := func(letter string) string { return strings.Repeat(letter, 43) }
	now := time.Now().UTC()
	// This one ends by itself while the scene runs.
	ending := now.Add(14 * time.Second)
	trust := func(name string) string {
		return base64.RawURLEncoding.EncodeToString([]byte("sample-" + name + "-12345")[:16])
	}
	device := func(name string) object {
		made := now.AddDate(0, 0, -2)
		return object{"trust_id": trust(name), "label": name, "created_at": made, "last_used_at": made, "backup_observed_at": made, "credential": object{"id": []byte("id " + name), "publicKey": []byte("key " + name)}}
	}
	signedIn := func(letter, device string, at time.Time) object {
		digest := sha256.Sum256([]byte(token(letter)))
		record := object{"digest": base64.RawURLEncoding.EncodeToString(digest[:]), "trust_id": trust(device), "created_at": at, "lifetime": "none", "fresh_trust_id": trust(device), "fresh_at": at}
		if letter == "E" {
			record["lifetime"], record["expires_at"] = "1d", at.Add(24*time.Hour)
		}
		return record
	}
	state, err := json.MarshalIndent(object{
		"version": 1, "public_origin": w.signIn, "rp_id": "shepherdr.example", "session_lifetime": "none", "user_handle": base64.RawURLEncoding.EncodeToString(make([]byte, 64)),
		"credentials": []any{device("Phone"), device("Laptop")}, "invitations": []any{},
		"sessions": []any{signedIn("A", "Phone", now), signedIn("B", "Phone", now), signedIn("C", "Laptop", now), signedIn("E", "Phone", ending.Add(-24*time.Hour))},
	}, "", "  ")
	check(err)
	check(os.MkdirAll(w.folder+"/config/shepherdr", 0o700))
	check(os.WriteFile(w.folder+"/config/shepherdr/access.json", append(state, '\n'), 0o600))

	s.step("Shepherdr starts with sign-in on", func() { w.startServer() })
	s.step("Pages without a sign-in, or with one it doesn't know", func() {
		w.open("/api/home")
		w.open(path("observe"))
		w.cookie = session + token("X")
		w.open("/api/home")
		w.open(path("control"))
		send("Reader without a sign-in", "GET", strings.Replace(path("observe"), "/terminal?", "/terminal/read?", 1)+"&lines=5&source=recent", "", "")
		send("devices with an unknown sign-in", "GET", "/api/devices", token("X"), "")
	})
	s.step("The Phone opens Home and a terminal, twice, and the Laptop once", func() {
		for _, letter := range []string{"A", "B", "C", "E"} {
			w.cookie = session + token(letter)
			w.open("/api/home")
			w.open(path("observe"))
		}
	})
	s.step("The Phone's first sign-in signs out", func() { send("sign out", "POST", "/api/auth/sign-out", token("A"), "{}") })
	s.step("The Laptop is revoked from the Phone's second sign-in", func() {
		send("revoke", "POST", "/api/devices/revoke", token("B"), `{"trust_id":"`+trust("Laptop")+`"}`)
	})
	s.step("The Phone's last sign-in ends by itself", func() { time.Sleep(time.Until(ending) + 300*time.Millisecond) })
	w.finish()
	w.signIn, w.cookie = "", ""
	return s
}

func (w *world) get(path string, headers ...string) string {
	return strings.Join(append([]string{"GET " + path + " HTTP/1.1", "Host: 127.0.0.1:" + w.port, "Connection: close"}, headers...), "\n")
}

func (w *world) upgrade(path string, headers ...string) string {
	return strings.Join(append([]string{"GET " + path + " HTTP/1.1", "Host: 127.0.0.1:" + w.port}, headers...), "\n")
}

func main() {
	if len(os.Args) != 6 {
		fail(fmt.Errorf("want: output folder, shepherdr, herdr-core, herdr-app or none, programs folder"))
	}
	for _, name := range []string{"HC_TERMINAL_SOCKET", "HC_TERMINAL_ID", "HC_SCOPE"} {
		if os.Getenv(name) != "" {
			fail(fmt.Errorf("%s is set: record outside a Herdr terminal's own environment (env -i)", name))
		}
	}
	// A new folder each time, so nothing has to be deleted here. Its name is
	// short because sockets are in it, and their paths have a limit.
	folder, err := os.MkdirTemp(os.TempDir(), "o-")
	check(err)
	host, err := os.Hostname()
	check(err)
	hideText(folder, "/home/person/recorded")
	hideText(host, "recorder")
	w := newWorld(folder, os.Args[3], os.Args[2], os.Args[4], oracle.Port(0))
	programs, err := os.ReadDir(os.Args[5])
	check(err)
	for _, program := range programs {
		data, err := os.ReadFile(filepath.Join(os.Args[5], program.Name()))
		check(err)
		check(os.WriteFile(w.program(program.Name()), data, 0o755))
	}
	w.startCore()
	w.hosts = w.coreID()
	w.stopCore()
	want := os.Getenv("ORACLE_SCENE")
	defer func() {
		if problem := recover(); problem != nil {
			fail(fmt.Errorf("%v\n%s", problem, debug.Stack()))
		}
	}()
	if want == "xterm" {
		w.xterm(os.Args[1], os.Getenv("CHROMIUM"))
		return
	}
	for _, each := range []struct {
		name string
		run  func() *scene
	}{{"home", w.home}, {"home-lost", w.lost}, {"home-app-closed", w.homeApp}, {"terminal", w.terminals}, {"terminal-refusals", w.refusals}, {"signed-in", w.signedIn}} {
		if want != "" && want != each.name || each.name == "home-app-closed" && w.app == "none" {
			continue
		}
		each.run().save(os.Args[1])
	}
}
