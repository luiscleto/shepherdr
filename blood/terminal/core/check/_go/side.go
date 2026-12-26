package main

// Runs today's Shepherdr and the Blood one on the same Herdr Core, through the
// same changes, and compares what each tells the page. side.sh lays this file
// beside the recorder in blood/oracle/_record, whose world and scenes it uses.

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/oracle"
)

func init() {
	if os.Getenv("SIDE") == "" {
		return
	}
	folder, err := os.MkdirTemp(os.TempDir(), "s-")
	check(err)
	w := newWorld(folder, os.Args[3], os.Args[2], "none", oracle.Port(0))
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
	failed := false
	for _, name := range strings.Fields(os.Getenv("SIDE")) {
		blood := w.startBlood(os.Getenv("SIDE_BLOOD"))
		both := &pair{w: w, blood: blood}
		go both.followGo()
		go both.compareHome()
		switch name {
		case "home":
			w.home()
		case "lost":
			w.lost()
		case "terminals":
			both.terminals()
		case "breaks":
			both.breaks()
		case "calls":
			both.calls()
		case "silence":
			both.silence()
		case "load":
			both.load()
		case "hostile":
			both.hostile()
		case "churn":
			both.churn()
		case "restart_control":
			both.restartControl()
		case "two_pages":
			both.twoPages()
		case "resize_output":
			both.resizeOutput()
		case "slow_and_pings":
			both.slowAndPings()
		case "long_lines":
			both.longLines()
		case "input_at_end":
			both.inputAtEnd()
		case "signout":
			both.signout()
		default:
			fail(fmt.Errorf("there is no scene %s", name))
		}
		both.stop()
		blood.stop()
		fmt.Printf("%s: %d settled Homes equal, %d different; %d terminal checks equal, %d different\n", name, both.equal, both.different, both.good, both.bad)
		failed = failed || both.different > 0 || both.bad > 0 || both.equal+both.good == 0
	}
	if failed {
		os.Exit(1)
	}
	os.Exit(0)
}

// blood is the Blood program with its pages.
type blood struct {
	process *exec.Cmd
	input   io.WriteCloser
	mu      sync.Mutex
	home    string
	changed time.Time
	pages   int
	seen    map[string][]string
	ended   map[string]bool
}

func (w *world) startBlood(program string) *blood {
	b := &blood{seen: map[string][]string{}, ended: map[string]bool{}, changed: time.Now()}
	b.process = exec.Command(program, w.folder+"/run/herdr-core/default.sock", w.folder+"/home")
	b.process.Env, b.process.Dir = w.env, w.folder+"/home"
	log, err := os.OpenFile(w.folder+"/blood.log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	check(err)
	b.process.Stderr = log
	b.input, err = b.process.StdinPipe()
	check(err)
	output, err := b.process.StdoutPipe()
	check(err)
	check(b.process.Start())
	go func() {
		reader := bufio.NewReaderSize(output, 1<<20)
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			who, text, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
			b.mu.Lock()
			switch {
			case who == "home":
				b.home, b.changed = text, time.Now()
			case text == "end":
				b.ended[who] = true
			default:
				b.seen[who] = append(b.seen[who], text)
			}
			b.mu.Unlock()
		}
	}()
	return b
}

func (b *blood) order(text string) {
	_, err := io.WriteString(b.input, text+"\n")
	check(err)
}

func (b *blood) stop() {
	b.input.Close()
	if err := b.process.Wait(); err != nil {
		fail(fmt.Errorf("the Blood program: %w", err))
	}
}

type pair struct {
	w         *world
	blood     *blood
	mu        sync.Mutex
	home      string
	changed   time.Time
	stopped   bool
	equal     int
	different int
	good, bad int
}

func (p *pair) stop() {
	p.mu.Lock()
	p.stopped = true
	p.mu.Unlock()
	time.Sleep(300 * time.Millisecond)
}

// followGo keeps the core part of today's Home, however often it is started.
func (p *pair) followGo() {
	for {
		p.mu.Lock()
		stopped := p.stopped
		p.mu.Unlock()
		if stopped {
			return
		}
		conn, _, err := websocket.DefaultDialer.Dial("ws://127.0.0.1:"+p.w.port+"/api/home", http.Header{"Origin": {"http://127.0.0.1:" + p.w.port}})
		if err != nil {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				break
			}
			var state struct{ Core json.RawMessage }
			check(json.Unmarshal(data, &state))
			p.mu.Lock()
			if len(state.Core) > 0 && p.home != string(state.Core) {
				p.home, p.changed = string(state.Core), time.Now()
			}
			p.mu.Unlock()
		}
		p.mu.Lock()
		p.home = ""
		p.mu.Unlock()
	}
}

// compareHome holds both against each other whenever neither changed for a
// while. Reads between two changes may differ, because each reads in its time.
func (p *pair) compareHome() {
	last := ""
	for {
		time.Sleep(20 * time.Millisecond)
		p.mu.Lock()
		home, changed, stopped := p.home, p.changed, p.stopped
		p.mu.Unlock()
		p.blood.mu.Lock()
		other, otherChanged := p.blood.home, p.blood.changed
		p.blood.mu.Unlock()
		if stopped {
			return
		}
		quiet := 900 * time.Millisecond
		if live := `"connection":"live"`; !strings.Contains(home, live) || !strings.Contains(other, live) {
			// Each tries again once a second, in its own time.
			quiet = 1200 * time.Millisecond
		}
		if home == "" || other == "" || time.Since(changed) < quiet || time.Since(otherChanged) < quiet || last == home+other {
			continue
		}
		last = home + other
		if home == other {
			p.equal++
			continue
		}
		p.different++
		fmt.Printf("    Home differs\n      Go    %s\n      Blood %s\n", home, other)
	}
}

func (p *pair) check(what string, one, other any) {
	if fmt.Sprint(one) == fmt.Sprint(other) {
		p.good++
		return
	}
	p.bad++
	a, b := fmt.Sprint(one), fmt.Sprint(other)
	at := 0
	for at < min(len(a), len(b)) && a[at] == b[at] {
		at++
	}
	at = max(0, at-80)
	fmt.Printf("    %s differs from byte %d of %d and %d\n      Go    %.400s\n      Blood %.400s\n", what, at, len(a), len(b), a[at:], b[at:])
}

// twin is one page of each.
type twin struct {
	p      *pair
	what   string
	page   *page
	number string
	names  [2]string
	// lost: Herdr Core goes away under it. The page's own connection and Home's
	// break together, and which one Shepherdr notices first decides the message.
	lost bool
}

func (p *pair) open(what, one, other, mode string, cols, rows int) *twin {
	query := func(terminal string) string {
		return fmt.Sprintf("herdr=core&pane=%s&terminal=%s%%3A%s&mode=%s&cols=%d&rows=%d", terminal, p.w.hosts, terminal, mode, cols, rows)
	}
	p.blood.pages++
	t := &twin{p: p, what: what, number: strconv.Itoa(p.blood.pages), names: [2]string{one, other}}
	t.page = p.w.open("/api/terminal?" + query(one))
	p.blood.order("open " + t.number + " " + query(other))
	return t
}

func (t *twin) send(text string) {
	t.page.send(text)
	t.p.blood.order("say " + t.number + " " + text)
}

func (t *twin) close() {
	t.page.close()
	t.p.blood.order("leave " + t.number)
}

// said are a page's messages without heartbeats, with the output in one piece
// for each screen size and complete frame: how Herdr Core cuts its output into
// pieces differs from one viewer to the next.
func said(messages []string) []string {
	out := []string{}
	open := ""
	for _, message := range messages {
		if message == "ping" || strings.Contains(message, `.heartbeat"`) {
			continue
		}
		var f struct {
			Type          string
			Bytes         string
			Full          bool
			Width, Height int
		}
		if json.Unmarshal([]byte(message), &f) == nil && f.Type == "terminal.frame" {
			data, err := base64.StdEncoding.DecodeString(f.Bytes)
			check(err)
			if f.Width == 0 || f.Height == 0 {
				fail(fmt.Errorf("a frame without a size: %.200s", message))
			}
			kind := fmt.Sprintf("frame %dx%d ", f.Width, f.Height)
			if f.Full || open != kind {
				open = kind
				out = append(out, fmt.Sprintf("full=%v %s", f.Full, kind))
			}
			out[len(out)-1] += strings.Trim(strconv.Quote(string(data)), `"`)
			continue
		}
		open = ""
		var fields map[string]any
		if json.Unmarshal([]byte(message), &fields) == nil && fields["handle"] != nil {
			message = fmt.Sprintf("handle of %d", len(fields["handle"].(string)))
		}
		out = append(out, strings.TrimSpace(message))
	}
	return out
}

func (t *twin) got() ([]string, []string) {
	t.page.mu.Lock()
	one := slices.Clone(t.page.seen)
	t.page.mu.Unlock()
	t.p.blood.mu.Lock()
	other := slices.Clone(t.p.blood.seen[t.number])
	t.p.blood.mu.Unlock()
	return said(one), said(other)
}

func (t *twin) compare() {
	one, other := t.got()
	for index := range other {
		other[index] = strings.ReplaceAll(other[index], p2(t.names[1]), p2(t.names[0]))
	}
	if t.lost {
		for _, messages := range [][]string{one, other} {
			for index := range messages {
				messages[index] = strings.Replace(messages[index], `"This terminal is no longer current"`, `"Herdr terminal stream exited"`, 1)
			}
		}
	}
	t.p.check(t.what, strings.Join(one, "\n        "), strings.Join(other, "\n        "))
}

func p2(terminal string) string { return ":" + terminal + `"` }

// ended compares whether both pages were ended by Shepherdr.
func (t *twin) ended(want bool) {
	one := false
	select {
	case <-t.page.closed:
		one = true
	default:
	}
	t.p.blood.mu.Lock()
	other := t.p.blood.ended[t.number]
	t.p.blood.mu.Unlock()
	t.p.check(t.what+": ended", fmt.Sprint(one, want), fmt.Sprint(other, want))
	if one != want {
		t.p.bad++
		fmt.Printf("    %s: ended is %v\n", t.what, one)
	}
}

func (p *pair) seenMark(terminal string) string {
	var found struct {
		Terminals []struct {
			Address string
			Labels  map[string]string
		}
	}
	check(json.Unmarshal(p.w.call("terminal.list", map[string]any{}), &found))
	for _, each := range found.Terminals {
		if each.Address == terminal {
			return each.Labels["herdr.seen"]
		}
	}
	return "gone"
}

func (p *pair) reader(one, other string, lines int) {
	query := func(terminal string) string {
		return fmt.Sprintf("herdr=core&pane=%s&terminal=%s:%s&lines=%d&source=recent", terminal, p.w.hosts, terminal, lines)
	}
	request, err := http.NewRequest(http.MethodGet, "http://127.0.0.1:"+p.w.port+"/api/terminal/read?"+query(one), nil)
	check(err)
	response, err := http.DefaultClient.Do(request)
	check(err)
	body, err := io.ReadAll(response.Body)
	check(err)
	response.Body.Close()
	p.blood.pages++
	number := strconv.Itoa(p.blood.pages)
	p.blood.order("read " + number + " " + query(other))
	got := ""
	for range 120 {
		time.Sleep(50 * time.Millisecond)
		p.blood.mu.Lock()
		if seen := p.blood.seen[number]; len(seen) > 0 {
			got = seen[0]
		}
		p.blood.mu.Unlock()
		if got != "" {
			break
		}
	}
	want := strings.TrimSpace(string(body))
	if response.StatusCode != http.StatusOK {
		want = fmt.Sprintf("refused %d %s", response.StatusCode, want)
	}
	p.check(fmt.Sprintf("Reader with %d lines", lines), want, strings.ReplaceAll(got, p2(other), p2(one)))
}

const enter = `"base":"enter","ctrl":false,"alt":false,"shift":false,"super":false`

func (p *pair) terminals() {
	w := p.w
	s := newScene("side")
	folder := w.folder + "/home/work/engine"
	check(os.MkdirAll(folder, 0o755))
	w.startCore()
	w.startBetween(s)
	size := object{"size": object{"cols": 60, "rows": 10}}
	// Where a page types or sets a size, each has a terminal of its own with
	// the same program. Both watch the same one otherwise.
	a := w.run(folder, nil, size, w.program("lines.sh"), "40")
	b := w.run(folder, nil, size, w.program("lines.sh"), "40")
	full := w.run(folder, nil, size, w.program("screen.sh"))
	agentA := w.run(folder, nil, size, w.program("agent.sh"), "claude-code", "working")
	agentB := w.run(folder, nil, size, w.program("agent.sh"), "claude-code", "working")
	soonA := w.run(folder, nil, nil, w.program("lines.sh"), "1")
	soonB := w.run(folder, nil, nil, w.program("lines.sh"), "1")
	all := func(name string) []any {
		blocks := []any{}
		for index, terminal := range []string{a, b, full, agentA, agentB, soonA, soonB} {
			blocks = append(blocks, block("pa-"+strconv.Itoa(index), terminal))
		}
		return []any{space("sp-engine", name, folder, tab("tb-1", "", blocks...))}
	}
	w.layout(all("engine"))
	s.step("Both start", func() { w.startServer() })

	var watch, screen, hold *twin
	s.step("Both watch", func() {
		watch = p.open("a watched terminal", a, a, "observe", 80, 24)
		screen = p.open("the alternate screen", full, full, "observe", 60, 10)
	})
	screen.compare()
	s.step("The program prints", func() { w.tell(a, "hello there"); w.tell(b, "hello there") })
	watch.compare()
	s.step("Each controls its own", func() { hold = p.open("a controlled terminal", a, b, "control", 50, 12) })
	s.step("In view, keeping the size", func() {
		hold.send(`{"type":"terminal.view","visible":true}`)
		hold.send(`{"type":"terminal.resize","cols":50,"rows":12,"keep":true}`)
	})
	s.step("Text, bytes, a batch", func() {
		// The program and the terminal's own echo both write each line, so
		// they get time to come in the same order everywhere.
		hold.send(`{"type":"terminal.input","request_id":1,"text":"héllo\r"}`)
		time.Sleep(200 * time.Millisecond)
		hold.send(`{"type":"terminal.input","request_id":2,"bytes":"` + base64.StdEncoding.EncodeToString([]byte("raw\x7fw\r")) + `"}`)
		time.Sleep(200 * time.Millisecond)
		hold.send(`{"type":"terminal.input-batch","request_id":3,"chunks":["one ","two","\r"]}`)
	})
	s.step("Keys", func() {
		hold.send(`{"type":"terminal.send-key","request_id":4,"key":{` + enter + `}}`)
		time.Sleep(time.Second)
		hold.send(`{"type":"terminal.send-key","request_id":5,"key":{"base":"plus","ctrl":false,"alt":false,"shift":false,"super":false}}`)
		hold.send(`{"type":"terminal.send-key","request_id":6,"key":{"base":"c","ctrl":true,"alt":false,"shift":false,"super":true}}`)
		time.Sleep(4 * time.Second)
	})
	s.step("Messages that aren't valid", func() {
		for _, text := range []string{`{`, `{"type":"terminal.input","request_id":7}`, `{"type":"terminal.input","request_id":7,"text":"x","extra":1}`, `{"type":"terminal.resize","cols":1,"rows":5}`, `{"type":"terminal.view"}`} {
			hold.send(text)
		}
	})
	hold.compare()
	s.step("A large paste", func() {
		hold.send(`{"type":"terminal.input","request_id":8,"text":"` + strings.Repeat("0123456789abcdef", 200) + `\r"}`)
	})
	hold.compare()
	s.step("Another size", func() { hold.send(`{"type":"terminal.resize","cols":44,"rows":11,"keep":true}`) })
	s.step("Another viewer takes the size", func() { w.resize(a, 64, 16); w.resize(b, 64, 16) })
	s.step("It takes it again", func() { w.resize(a, 65, 17); w.resize(b, 65, 17) })
	hold.compare()
	s.step("Reader", nil)
	p.reader(a, a, 200)
	p.reader(a, a, 5)
	p.reader(full, full, 100)
	var ghost, gone *twin
	s.step("A terminal that isn't there", func() { ghost = p.open("a terminal that isn't there", "t99", "t99", "observe", 80, 24) })
	p.check("no such terminal", ghost.page.conn == nil, len(p.blood.seen[ghost.number]) == 1)
	p.reader("t99", "t99", 5)

	var seen *twin
	s.step("Both look at a working agent", func() {
		seen = p.open("an agent", agentA, agentB, "observe", 60, 10)
		seen.send(`{"type":"terminal.view","visible":true}`)
	})
	s.step("It is done", func() { w.tell(agentA, "status done"); w.tell(agentB, "status done") })
	p.check("the mark of a turn that ended in view", p.seenMark(agentA), p.seenMark(agentB))
	s.step("It works again and is blocked, out of view", func() {
		seen.send(`{"type":"terminal.view","visible":false}`)
		time.Sleep(300 * time.Millisecond)
		for _, state := range []string{"working", "blocked"} {
			w.tell(agentA, "status "+state)
			w.tell(agentB, "status "+state)
			time.Sleep(300 * time.Millisecond)
		}
	})
	p.check("the mark of a turn that ended out of view", p.seenMark(agentA), p.seenMark(agentB))
	s.step("In view again", func() { seen.send(`{"type":"terminal.view","visible":true}`) })
	p.check("the mark on coming back", p.seenMark(agentA), p.seenMark(agentB))
	fmt.Println("    marks:", p.seenMark(agentA), p.seenMark(agentB))

	s.step("A program ends", func() {
		gone = p.open("a program that ends", soonA, soonB, "control", 40, 8)
		time.Sleep(500 * time.Millisecond)
		w.kill(soonA)
		w.kill(soonB)
	})
	gone.compare()
	gone.ended(true)
	s.step("The app renames the space", func() { w.layout(all("other place")) })
	watch.ended(false)
	s.step("Release", func() { hold.send(`{"type":"terminal.release"}`) })
	hold.compare()
	hold.ended(true)
	s.step("Input to a watched terminal, then a key", func() {
		watch.send(`{"type":"terminal.input","request_id":2,"text":"x"}`)
		time.Sleep(300 * time.Millisecond)
		watch.send(`{"type":"terminal.send-key","request_id":3,"key":{` + enter + `}}`)
	})
	watch.compare()
	watch.ended(false)
	w.finish()
}

// breaks loses Herdr Core under a page in every way.
func (p *pair) breaks() {
	w := p.w
	s := newScene("breaks")
	folder := w.folder + "/home"
	w.startCore()
	w.startBetween(s)
	a := w.run(folder, nil, object{"size": object{"cols": 60, "rows": 10}}, w.program("lines.sh"), "40")
	s.step("Both start", func() { w.startServer() })
	var watch *twin
	s.step("Both watch", func() { watch = p.open("before a break", a, a, "observe", 80, 24); watch.lost = true })
	for round := range 3 {
		s.repeats("The connection breaks", func() { w.between.stop() })
		watch.compare()
		watch.ended(true)
		p.reader(a, a, 5)
		s.step("It is back, and both watch again", func() { w.startBetween(s) })
		time.Sleep(1500 * time.Millisecond)
		watch = p.open(fmt.Sprintf("after break %d", round+1), a, a, "observe", 80, 24)
		watch.lost = true
		time.Sleep(time.Second)
		watch.compare()
	}
	s.repeats("Herdr Core restarts and its terminals live on", func() { w.hc("server", "restart") })
	watch.ended(true)
	watch.compare()
	time.Sleep(2 * time.Second)
	s.step("Both watch again", func() { watch = p.open("after a restart", a, a, "observe", 80, 24); watch.lost = true })
	watch.compare()
	s.repeats("Herdr Core stops", func() { w.stopCore() })
	watch.ended(true)
	watch.compare()
	s.step("Herdr Core starts", func() { w.startCore() })
	time.Sleep(2 * time.Second)
	s.step("Both watch a last time", func() { watch = p.open("after a stop", a, a, "observe", 80, 24); watch.lost = true })
	watch.compare()
	w.finish()
}

// pass lets everything through to Herdr Core without recording it, and nothing
// back while it is silent.
func (w *world) pass(silent *atomic.Bool) net.Listener {
	path := w.folder + "/run/herdr-core/default.sock"
	os.Remove(path)
	listener, err := net.Listen("unix", path)
	check(err)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			core, err := net.Dial("unix", w.folder+"/run/herdr-core/record.sock")
			check(err)
			go func() { io.Copy(core, conn); core.Close() }()
			go func() {
				defer conn.Close()
				buffer := make([]byte, 64<<10)
				for {
					n, err := core.Read(buffer)
					if err != nil {
						return
					}
					if !silent.Load() {
						conn.Write(buffer[:n])
					}
				}
			}()
		}
	}()
	return listener
}

// silence keeps every connection to Herdr Core open and lets nothing more
// through from it, so that only the time limits can end them.
func (p *pair) silence() {
	w := p.w
	newScene("silence")
	w.startCore()
	var silent atomic.Bool
	listener := w.pass(&silent)
	w.startServer()
	connection := regexp.MustCompile(`"connection":"(\w+)"`)
	states := func() [2]string {
		p.mu.Lock()
		one := p.home
		p.mu.Unlock()
		p.blood.mu.Lock()
		defer p.blood.mu.Unlock()
		var now [2]string
		for index, home := range []string{one, p.blood.home} {
			if found := connection.FindStringSubmatch(home); found != nil {
				now[index] = found[1]
			}
		}
		return now
	}
	time.Sleep(2 * time.Second)
	p.check("before the silence", "live", states()[0])
	silent.Store(true)
	start, last := time.Now(), states()
	var changes [2][]string
	var at [2][]time.Duration
	for time.Since(start) < 58*time.Second {
		time.Sleep(20 * time.Millisecond)
		now := states()
		for index := range now {
			if now[index] != last[index] {
				changes[index] = append(changes[index], now[index])
				at[index] = append(at[index], time.Since(start).Round(100*time.Millisecond))
			}
		}
		last = now
	}
	fmt.Println("    Go   ", changes[0], at[0])
	fmt.Println("    Blood", changes[1], at[1])
	p.check("what a silence does", changes[0], changes[1])
	near := len(at[0]) == len(at[1])
	for index := range min(len(at[0]), len(at[1])) {
		near = near && (at[0][index]-at[1][index]).Abs() < 1500*time.Millisecond
	}
	p.check("at the same time", true, near)
	silent.Store(false)
	time.Sleep(7 * time.Second)
	p.check("after the silence", "live live", strings.Join([]string{states()[0], states()[1]}, " "))
	time.Sleep(1200 * time.Millisecond)
	w.finish()
	listener.Close()
}

// ask gives the Blood program one question for Herdr Core and today's client
// the same one, each about its own terminal.
func (p *pair) ask(what, blood string, today func(*herdr.CoreClient) (any, error)) {
	p.blood.pages++
	number := strconv.Itoa(p.blood.pages)
	order, rest, _ := strings.Cut(blood, " ")
	p.blood.order(order + " " + number + " " + rest)
	got := ""
	for range 120 {
		time.Sleep(50 * time.Millisecond)
		p.blood.mu.Lock()
		if seen := p.blood.seen[number]; len(seen) > 0 {
			got = seen[0]
		}
		p.blood.mu.Unlock()
		if got != "" {
			break
		}
	}
	answer, err := today(herdr.NewCoreClient(p.w.folder+"/run/herdr-core/default.sock", nil))
	want := fmt.Sprint(answer)
	if err != nil {
		var not *herdr.MutationError
		sent := errors.As(err, &not) && not.Submitted
		if not != nil {
			err = not.Err
		}
		want = fmt.Sprintf("not done, sent %v: %v", sent, err)
	}
	number = regexp.MustCompile(`^t[0-9a-z]+$`).FindString(got)
	if other := regexp.MustCompile(`^t[0-9a-z]+$`).FindString(want); number != "" && other != "" {
		// Each started a terminal, so only the numbers differ.
		p.check(what+": labels", p.labels(other), p.labels(number))
		got = want
	}
	// The system's own words for why differ, and are only for the log.
	cut := func(text string) string {
		before, _, found := strings.Cut(text, "connect to Herdr Core: ")
		if found {
			return before + "connect to Herdr Core"
		}
		return text
	}
	p.check(what, cut(want), cut(got))
	fmt.Printf("    %s: %s\n", what, got)
}

func (p *pair) labels(terminal string) string {
	var found struct {
		Terminals []struct {
			Address string
			Cwd     string
			Keep    bool
			Labels  map[string]string
		}
	}
	check(json.Unmarshal(p.w.call("terminal.list", map[string]any{}), &found))
	for _, each := range found.Terminals {
		if each.Address == terminal {
			return fmt.Sprint(each.Cwd, each.Keep, each.Labels)
		}
	}
	return "gone"
}

// calls asks Herdr Core everything that isn't Home or a terminal's stream.
func (p *pair) calls() {
	w := p.w
	s := newScene("calls")
	folder := w.folder + "/home"
	w.startCore()
	w.startBetween(s)
	a := w.run(folder, nil, nil, w.program("lines.sh"), "1")
	b := w.run(folder, nil, nil, w.program("lines.sh"), "1")
	s.step("Both start", func() { w.startServer() })
	ctx := context.Background()
	label := func(terminal, name, value string) func(*herdr.CoreClient) (any, error) {
		return func(c *herdr.CoreClient) (any, error) {
			labels, err := c.Label(ctx, terminal, map[string]string{name: value})
			return string(encode(labels)), err
		}
	}
	kill := func(terminal string) func(*herdr.CoreClient) (any, error) {
		return func(c *herdr.CoreClient) (any, error) { return c.Kill(ctx, terminal) }
	}
	run := func(folder string) func(*herdr.CoreClient) (any, error) {
		return func(c *herdr.CoreClient) (any, error) { return c.Run(ctx, folder, "sp-new", "tb-new") }
	}
	p.ask("a label", "label "+b+" herdr.pinned 1", label(a, "herdr.pinned", "1"))
	p.ask("a label is taken away", "label "+b+" herdr.pinned ", label(a, "herdr.pinned", ""))
	p.ask("a label for no terminal", "label t99 x 1", label("t99", "x", "1"))
	p.ask("a label for another machine", "label vps/t1 x 1", label("vps/t1", "x", "1"))
	p.ask("a new terminal", "run "+folder+" sp-new tb-new", run(folder))
	p.ask("a new terminal in no folder", "run "+folder+"/none sp-new tb-new", run(folder+"/none"))
	p.ask("the end of a terminal", "kill "+b, kill(a))
	p.ask("the end of an ended terminal", "kill "+b, kill(a))
	p.ask("the end of no terminal", "kill t99", kill("t99"))
	p.ask("the end of nothing", "kill ", kill(""))
	// Only the Blood one is told about a window here.
	p.stop()
	for _, each := range [][2]string{{"closed", `"actions":["create_space"],"app_window":"closed"`}, {"open", `"home":{"actions":["create_space"],"blocked_count"`}} {
		p.blood.order("window " + each[0])
		time.Sleep(700 * time.Millisecond)
		p.blood.mu.Lock()
		p.check("Home with the app's window "+each[0], true, strings.Contains(p.blood.home, each[1]))
		p.blood.mu.Unlock()
	}
	s.step("Herdr Core is away", func() { w.between.stop() })
	p.ask("a label while it is away", "label "+b+" x 1", label(a, "x", "1"))
	w.finish()
}

// status is a line of a process that this program started.
func status(process *exec.Cmd, names ...string) string {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", process.Process.Pid))
	check(err)
	out := []string{}
	for line := range strings.Lines(string(data)) {
		name, value, _ := strings.Cut(line, ":")
		if slices.Contains(names, name) {
			out = append(out, name+" "+strings.Join(strings.Fields(value), " "))
		}
	}
	data, err = os.ReadFile(fmt.Sprintf("/proc/%d/stat", process.Process.Pid))
	check(err)
	fields := strings.Fields(string(data[strings.LastIndexByte(string(data), ')')+1:]))
	user, err := strconv.Atoi(fields[11])
	check(err)
	system, err := strconv.Atoi(fields[12])
	check(err)
	files, err := os.ReadDir(fmt.Sprintf("/proc/%d/fd", process.Process.Pid))
	check(err)
	return strings.Join(out, ", ") + fmt.Sprintf(", processor %d ms, %d files", (user+system)*10, len(files))
}

// load measures what open terminals cost, and tries a page that stops reading.
func (p *pair) load() {
	w := p.w
	s := newScene("load")
	folder := w.folder + "/home"
	w.startCore()
	w.startBetween(s)
	a := w.run(folder, nil, object{"size": object{"cols": 80, "rows": 24}}, w.program("lines.sh"), "3000")
	s.step("Both start", func() { w.startServer() })
	show := func(what string) {
		time.Sleep(1500 * time.Millisecond)
		fmt.Printf("    %-28s Go    %s\n    %-28s Blood %s\n", what, status(w.process, "Threads", "VmRSS", "RssAnon"), "", status(p.blood.process, "Threads", "VmRSS", "RssAnon"))
	}
	show("no terminal")
	pages := []*twin{}
	for _, count := range []int{1, 10, 50, 100} {
		for len(pages) < count {
			pages = append(pages, p.open("page", a, a, "observe", 80, 24))
			pages[len(pages)-1].send(`{"type":"terminal.view","visible":true}`)
			time.Sleep(30 * time.Millisecond)
		}
		show(fmt.Sprintf("%d terminals", count))
	}
	last := pages[99]
	last.compare()
	for _, page := range pages[1:] {
		page.close()
	}
	show("1 terminal again")
	time.Sleep(8 * time.Second)
	show("10 seconds later")
	for round := range 6 {
		some := []*twin{}
		for range 50 {
			some = append(some, p.open("page", a, a, "observe", 80, 24))
		}
		time.Sleep(700 * time.Millisecond)
		for _, page := range some {
			page.close()
		}
		if round%2 == 1 {
			show(fmt.Sprintf("after %d more", (round+1)*50))
		}
	}

	// A program that prints without end, and a page that doesn't read.
	check(os.WriteFile(w.program("flood.sh"), []byte("#!/bin/sh\nread -r line\ni=0\nwhile [ $i -lt 300000 ]; do i=$((i+1)); printf 'row %06d 0123456789012345678901234567890123456789\\r\\n' $i; done\nprintf 'the end\\r\\n'\nread -r line\n"), 0o755))
	flood := w.run(folder, nil, object{"size": object{"cols": 80, "rows": 24}}, w.program("flood.sh"))
	time.Sleep(2 * time.Second)
	slow := p.open("a slow page", flood, flood, "observe", 80, 24)
	time.Sleep(time.Second)
	p.blood.order("hold " + slow.number)
	w.call("terminal.keys", map[string]any{"terminal": flood, "keys": []string{"enter"}})
	time.Sleep(12 * time.Second)
	show("a page that doesn't read")
	p.blood.order("go " + slow.number)
	time.Sleep(3 * time.Second)
	one, other := slow.got()
	p.check("the slow page has the end", strings.Contains(strings.Join(one, ""), "the end"), strings.Contains(strings.Join(other, ""), "the end"))
	show("it reads again")
	w.finish()
}
