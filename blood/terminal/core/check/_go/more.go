package main

// More scenes for side.go: names that nobody would choose, many things at
// once, slow pages, and ends at bad moments.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// start runs both on a Core whose traffic is recorded.
func (p *pair) start(name string) *scene {
	s := newScene(name)
	p.w.startCore()
	p.w.startBetween(s)
	return s
}

func (p *pair) script(name, text string) string {
	check(os.WriteFile(p.w.program(name), []byte("#!/bin/sh\n"+text), 0o755))
	return p.w.program(name)
}

// output is everything the terminal printed on both pages, without the sizes:
// when a size changes in the middle of output is a matter of luck.
func (t *twin) output() (string, string) {
	one, other := t.got()
	bytes := func(messages []string) string {
		out := ""
		for _, message := range messages {
			if strings.HasPrefix(message, "full=") {
				_, rest, _ := strings.Cut(message, "frame ")
				_, rest, _ = strings.Cut(rest, " ")
				out += rest
			}
		}
		return out
	}
	return bytes(one), bytes(other)
}

func (t *twin) wait(text string, limit time.Duration) {
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if one, other := t.output(); strings.Contains(one, text) && strings.Contains(other, text) {
			break
		}
	}
	one, other := t.output()
	t.p.check(t.what+": it has "+text, strings.Contains(one, text), strings.Contains(other, text))
	if !strings.Contains(one, text) {
		t.p.bad++
		fmt.Println("    Go's page never got", text)
	}
}

// show prints the start of what both say, to see that something was compared.
func (p *pair) show() {
	p.mu.Lock()
	defer p.mu.Unlock()
	fmt.Printf("    %.230s\n", p.home)
}

// compareApart compares the answers to input and the output each in its order.
// Rapid input is echoed while it is still being answered, and Herdr Core sends
// the echo in its own time, so where it falls between the answers is luck.
func (t *twin) compareApart() {
	one, other := t.got()
	if len(one) == 0 || len(other) == 0 {
		t.p.check(t.what+": anything", len(one), len(other))
		return
	}
	answers := func(messages []string) string {
		out := ""
		for _, message := range messages {
			if !strings.HasPrefix(message, "full=") {
				out += message + "\n        "
			}
		}
		return out
	}
	// The same words for the end as in compare.
	same := func(text string) string {
		if t.lost {
			return strings.Replace(text, `"This terminal is no longer current"`, `"Herdr terminal stream exited"`, 1)
		}
		return text
	}
	t.p.check(t.what+": answers", same(answers(one)), same(answers(other)))
	left, right := t.output()
	t.p.check(t.what+": output", left, right)
	t.p.check(t.what+": the last message", same(one[len(one)-1]), same(other[len(other)-1]))
	fmt.Printf("    %s: pieces of output between other messages: Go %d, Blood %d\n", t.what, strings.Count(strings.Join(one, "\n"), "full="), strings.Count(strings.Join(other, "\n"), "full="))
}

func (p *pair) hostile() {
	w := p.w
	s := p.start("hostile")
	folder := w.folder + "/home/a \"b\" <i>"
	check(os.MkdirAll(folder, 0o755))
	one := w.run(folder, map[string]string{"herdr.seen": "99999999999999999999", "<b>": "\u202e"}, nil, w.program("agent.sh"), "claude-code", "working", "<script>alert(1)</script>")
	two := w.run(folder, map[string]string{"herdr.seen": "+0", "herdr.pinned": "\x00"}, nil, w.program("agent.sh"), "codex", "done", "\u2028\u2029\u202e\"'&\\")
	three := w.run(folder, nil, nil, w.program("agent.sh"), "x\"y", "idle", strings.Repeat("é", 300))
	s.step("Both start", func() { w.startServer() })
	names := func(last string) func() {
		return func() {
			w.layout([]any{
				space("<img src=x>", "\u202eevil / name", folder, tab("tb-1", "\u00a0\u3000", block("pa-1", one)), tab("tb-2", strings.Repeat("ß", 400), block("pa-2", two))),
				space(last, "it isn't the other one", "/", tab("tb-3", "\"\\\n\t", block("pa-3", three))),
			})
		}
	}
	s.step("Names that are markup, spaces and signs that turn text around", names("sp-2"))
	p.show()
	s.step("Titles with everything in them", func() {
		w.tell(one, `title \0033[31m\0007\0377\0376</script>`)
		w.tell(two, `title \0342\0200\0250 / \0000`)
	})
	p.show()
	s.repeats("A space with the name of the one for the rest", names("other"))
	p.show()
	s.repeats("The same names twice", func() {
		w.layout([]any{space("sp-1", "", "", tab("tb-1", "", block("pa-1", one), block("pa-1", one))), space("sp-1", "", "", tab("tb-1", "", block("pa-1", two)))})
	})
	for index, document := range []any{
		object{"version": 5, "spaces": []any{object{"id": 7, "name": []any{}, "tabs": "x"}}},
		object{"version": 5, "spaces": object{}},
		object{"version": "5", "spaces": nil},
		[]any{1, 2}, "text", 1e300,
	} {
		s.repeats(fmt.Sprintf("A layout of another shape, %d", index+1), func() { w.document(document) })
		p.show()
	}
	s.step("A layout as it should be", func() { w.layout([]any{space("sp-1", "a space", folder, tab("tb-1", "", block("pa-1", one)))}) })
	page := p.open("a terminal with a hostile name", one, one, "observe", 80, 24)
	time.Sleep(time.Second)
	page.compare()
	w.finish()
}

func (p *pair) churn() {
	w := p.w
	s := p.start("churn")
	folder := w.folder + "/home"
	stays := w.run(folder, nil, nil, w.program("lines.sh"), "3")
	s.step("Both start", func() { w.startServer() })
	page := p.open("a terminal that stays", stays, stays, "observe", 80, 24)
	for round := range 3 {
		s.step("Many terminals start and end", func() {
			started := []string{}
			for index := range 25 {
				started = append(started, w.run(folder, nil, nil, w.program("agent.sh"), "claude-code", []string{"working", "idle", "done"}[index%3]))
				if index%2 == 1 {
					w.kill(started[index/2])
				}
			}
			if round == 2 {
				for _, terminal := range started[12:] {
					w.kill(terminal)
				}
			}
		})
	}
	page.compare()
	page.ended(false)
	w.finish()
}

func (p *pair) restartControl() {
	w := p.w
	s := p.start("restart_control")
	size := object{"size": object{"cols": 60, "rows": 10}}
	a := w.run(w.folder+"/home", nil, size, w.program("lines.sh"), "20")
	b := w.run(w.folder+"/home", nil, size, w.program("lines.sh"), "20")
	s.step("Both start", func() { w.startServer() })
	hold := p.open("a controlled terminal", a, b, "control", 70, 20)
	time.Sleep(500 * time.Millisecond)
	s.step("In view, with a size and input", func() {
		hold.send(`{"type":"terminal.view","visible":true}`)
		hold.send(`{"type":"terminal.resize","cols":70,"rows":20,"keep":true}`)
		hold.send(`{"type":"terminal.input","request_id":1,"text":"before\r"}`)
	})
	hold.compare()
	hold.lost = true
	s.repeats("Herdr Core restarts", func() { w.hc("server", "restart") })
	hold.ended(true)
	hold.compare()
	time.Sleep(2 * time.Second)
	s.step("Both control again", func() { hold = p.open("after the restart", a, b, "control", 70, 20) })
	s.step("And type", func() { hold.send(`{"type":"terminal.input","request_id":2,"text":"after\r"}`) })
	hold.compare()
	w.finish()
}

func (p *pair) twoPages() {
	w := p.w
	s := p.start("two_pages")
	size := object{"size": object{"cols": 60, "rows": 10}}
	a := w.run(w.folder+"/home", nil, size, w.program("lines.sh"), "5")
	b := w.run(w.folder+"/home", nil, size, w.program("lines.sh"), "5")
	s.step("Both start", func() { w.startServer() })
	var one, two *twin
	s.step("One page controls", func() { one = p.open("the first page", a, b, "control", 70, 20) })
	s.step("It keeps its size", func() { one.send(`{"type":"terminal.resize","cols":70,"rows":20,"keep":true}`) })
	s.step("Another page controls", func() { two = p.open("the second page", a, b, "control", 50, 15) })
	s.step("It keeps its size too", func() { two.send(`{"type":"terminal.resize","cols":50,"rows":15,"keep":true}`) })
	for index := range 6 {
		s.step("They take turns typing", func() {
			page := []*twin{one, two}[index%2]
			page.send(fmt.Sprintf(`{"type":"terminal.input","request_id":%d,"text":"turn %d\r"}`, index+1, index))
		})
	}
	s.step("Another viewer takes the size", func() { w.resize(a, 90, 30); w.resize(b, 90, 30) })
	s.step("And again", func() { w.resize(a, 95, 31); w.resize(b, 95, 31) })
	s.step("The second goes out of view", func() { two.send(`{"type":"terminal.resize","cols":50,"rows":15,"keep":false}`) })
	s.step("Another viewer takes the size", func() { w.resize(a, 91, 30); w.resize(b, 91, 30) })
	s.step("The first lets go", func() { one.send(`{"type":"terminal.release"}`) })
	one.ended(true)
	two.ended(false)
	s.step("The second types", func() { two.send(`{"type":"terminal.input","request_id":9,"text":"alone\r"}`) })
	one.compare()
	two.compare()
	w.finish()
}

func (p *pair) resizeOutput() {
	w := p.w
	s := p.start("resize_output")
	program := p.script("much.sh", "read -r line\ni=0\nwhile [ $i -lt 4000 ]; do i=$((i+1)); printf 'n%05d.' $i; [ $((i % 400)) = 0 ] && /usr/bin/sleep 0.3; done\nprintf 'the-end\\r\\n'\nread -r line\n")
	size := object{"size": object{"cols": 80, "rows": 24}}
	a := w.run(w.folder+"/home", nil, size, program)
	b := w.run(w.folder+"/home", nil, size, program)
	s.step("Both start", func() { w.startServer() })
	hold := p.open("sizes while it prints", a, b, "control", 80, 24)
	time.Sleep(time.Second)
	hold.send(`{"type":"terminal.input","request_id":1,"text":"\r"}`)
	for index := range 10 {
		time.Sleep(250 * time.Millisecond)
		hold.send(fmt.Sprintf(`{"type":"terminal.resize","cols":%d,"rows":%d,"keep":true}`, 60+index*3, 20+index))
	}
	hold.wait("the-end", 20*time.Second)
	time.Sleep(time.Second)
	one, other := hold.output()
	missing := func(text string) int {
		count := 0
		for index := 1; index <= 4000; index++ {
			if !strings.Contains(text, fmt.Sprintf("n%05d.", index)) {
				count++
			}
		}
		return count
	}
	p.check("no output is lost", missing(one), missing(other))
	sizes := func(messages []string) (all []string) {
		for _, message := range messages {
			if strings.HasPrefix(message, "full=") {
				all = append(all, strings.Fields(message)[2])
			}
		}
		return
	}
	left, right := hold.got()
	ours, theirs := sizes(left), sizes(right)
	fmt.Println("    missing", missing(one), "sizes", ours, theirs)
	p.check("the last size", ours[len(ours)-1], theirs[len(theirs)-1])
	p.check("the last size is the one that was asked for", "87x29", ours[len(ours)-1])
	w.finish()
}

// slowPage is a page of today's that reads so many bytes a second. The kernel
// keeps up to 16 MB between them, and a ping has to come through that and be
// answered within seven seconds, or today's Shepherdr ends the page. So it
// can't be as slow as 15 ms for each message.
type slowPage struct {
	beats, pings, frames atomic.Int64
	longest, bytes       atomic.Int64
	fast                 atomic.Bool
	ended                chan struct{}
	socket               *net.TCPConn
}

func (p *pair) openSlow(query string, bytes float64) *slowPage {
	page := &slowPage{ended: make(chan struct{})}
	dialer := websocket.Dialer{NetDialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, network, address)
		if err == nil {
			// So that the kernel doesn't read ahead for it.
			page.socket = conn.(*net.TCPConn)
			err = page.socket.SetReadBuffer(256 << 10)
		}
		return conn, err
	}}
	conn, _, err := dialer.Dial("ws://127.0.0.1:"+p.w.port+"/api/terminal?"+query, http.Header{"Origin": {"http://127.0.0.1:" + p.w.port}})
	check(err)
	start := time.Now()
	last := start
	conn.SetPingHandler(func(data string) error {
		page.pings.Add(1)
		return conn.WriteControl(websocket.PongMessage, []byte(data), time.Now().Add(time.Second))
	})
	go func() {
		defer close(page.ended)
		defer conn.Close()
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				fmt.Printf("    today's page ended after %.1f s and %d KiB with %d pings: %v\n", time.Since(start).Seconds(), page.bytes.Load()>>10, page.pings.Load(), err)
				return
			}
			page.bytes.Add(int64(len(data)))
			if strings.Contains(string(data), `.heartbeat"`) {
				page.beats.Add(1)
				page.longest.Store(max(page.longest.Load(), time.Since(last).Milliseconds()))
				last = time.Now()
			} else {
				page.frames.Add(1)
			}
			if ahead := time.Duration(float64(page.bytes.Load())/bytes*1e9) - time.Since(start); ahead > 0 && !page.fast.Load() {
				time.Sleep(ahead)
			}
		}
	}()
	return page
}

// slowAndPings lets a program print without end for a slow page, and counts
// the signs that all is well. The Blood one takes 15 ms for each message.
func (p *pair) slowAndPings() {
	w := p.w
	newScene("slow_and_pings")
	w.startCore()
	var silent atomic.Bool
	listener := w.pass(&silent)
	program := p.script("endless.sh", "while :; do printf 'steady output without any end 0123456789 0123456789 0123456789\\r\\n'; done\n")
	// They don't share a terminal, so that neither holds the other's back.
	a := w.run(w.folder+"/home", nil, nil, program)
	b := w.run(w.folder+"/home", nil, nil, program)
	w.startServer()
	time.Sleep(2 * time.Second)
	query := func(terminal string) string {
		return fmt.Sprintf("herdr=core&pane=%s&terminal=%s%%3A%s&mode=control&cols=80&rows=24", terminal, w.hosts, terminal)
	}
	p.blood.pages++
	number := strconv.Itoa(p.blood.pages)
	p.blood.order("slow " + number + " 15")
	p.blood.order("open " + number + " " + query(b))
	page := p.openSlow(query(a), 6<<20)
	start := time.Now()
	count := func() (beats, pings, frames, answers int) {
		p.blood.mu.Lock()
		defer p.blood.mu.Unlock()
		for _, message := range p.blood.seen[number] {
			switch {
			case message == "ping":
				pings++
			case strings.Contains(message, `.heartbeat"`):
				beats++
			case strings.Contains(message, "input-forwarded"):
				answers++
			default:
				frames++
			}
		}
		return
	}
	rounds := 14
	if text := os.Getenv("SIDE_ROUNDS"); text != "" {
		rounds, _ = strconv.Atoi(text)
	}
	for index := range rounds {
		time.Sleep(5 * time.Second)
		p.blood.order("say " + number + fmt.Sprintf(` {"type":"terminal.input","request_id":%d,"text":"x"}`, index+1))
	}
	time.Sleep(time.Second)
	passed := time.Since(start).Seconds()
	// Much of what today's wrote is still on its way to the page: the kernel
	// keeps some megabytes. So the program ends, and the page reads the rest.
	select {
	case <-page.ended:
		fail(errors.New("today's page ended early"))
	default:
	}
	fmt.Println("    today's page read", page.bytes.Load()>>20, "MiB")
	w.kill(a)
	page.fast.Store(true)
	check(page.socket.SetReadBuffer(4 << 20))
	for ended, second := false, 0; !ended; second++ {
		select {
		case <-page.ended:
			ended = true
		case <-time.After(time.Second):
			if second%10 == 9 {
				fmt.Println("    today's page still reads:", page.beats.Load(), page.pings.Load(), page.frames.Load(), page.bytes.Load()>>10, "KiB")
			}
			if second == 40 {
				fail(errors.New("today's page never came to its end"))
			}
		}
	}
	beats, pings, frames, answers := count()
	fmt.Printf("    in %.0f s: Go %d heartbeats, %d pings, %d frames, the longest gap %d ms; Blood %d heartbeats, %d pings, %d frames, %d of %d inputs answered\n",
		passed, page.beats.Load(), page.pings.Load(), page.frames.Load(), page.longest.Load(), beats, pings, frames, answers, rounds)
	enough := func(count int) bool { return count >= int(passed/2)-4 && count <= int(passed/2)+1 }
	p.check("a heartbeat every two seconds", enough(int(page.beats.Load())), enough(beats))
	p.check("a ping every two seconds", enough(int(page.pings.Load())), enough(pings))
	p.check("both had steady output", page.frames.Load() > 1000, frames > 1000)
	p.check("input goes through", true, answers >= rounds-1)
	p.blood.order("leave " + number)
	time.Sleep(time.Second)
	w.finish()
	listener.Close()
}

func (p *pair) longLines() {
	w := p.w
	s := p.start("long_lines")
	program := p.script("long.sh", "read -r line\ni=0\nwhile [ $i -lt 20480 ]; do i=$((i+1)); printf '%010d' $i; done\nprintf 'the-end\\r\\n'\ni=0\nwhile [ $i -lt 2500 ]; do i=$((i+1)); printf 'short %d\\r\\n' $i; done\nprintf 'all-done\\r\\n'\nread -r line\n")
	size := object{"size": object{"cols": 80, "rows": 24}}
	a := w.run(w.folder+"/home", nil, size, program)
	s.step("Both start", func() { w.startServer() })
	watch := p.open("a line of 200 KiB", a, a, "observe", 80, 24)
	time.Sleep(time.Second)
	w.call("terminal.keys", map[string]any{"terminal": a, "keys": []string{"enter"}})
	watch.wait("all-done", 15*time.Second)
	time.Sleep(time.Second)
	watch.compare()
	p.reader(a, a, 2000)
	p.reader(a, a, 20000)
	w.finish()
}

func (p *pair) inputAtEnd() {
	w := p.w
	s := p.start("input_at_end")
	size := object{"size": object{"cols": 60, "rows": 10}}
	run := func() string { return w.run(w.folder+"/home", nil, size, w.program("lines.sh"), "3") }
	a, b, c, d := run(), run(), run(), run()
	s.step("Both start", func() { w.startServer() })
	hold := p.open("input as it is killed", a, b, "control", 60, 10)
	other := p.open("input as the connection breaks", c, d, "control", 60, 10)
	other.lost = true
	time.Sleep(time.Second)
	say := func(t *twin, first int) {
		for index := range 5 {
			t.send(fmt.Sprintf(`{"type":"terminal.input","request_id":%d,"text":"x"}`, first+index))
		}
	}
	say(hold, 1)
	time.Sleep(300 * time.Millisecond)
	w.kill(a)
	w.kill(b)
	hold.send(`{"type":"terminal.send-key","request_id":9,"key":{` + enter + `}}`)
	time.Sleep(6 * time.Second)
	hold.compareApart()
	hold.ended(true)
	say(other, 1)
	time.Sleep(300 * time.Millisecond)
	s.repeats("The connection breaks", func() { w.between.stop() })
	other.ended(true)
	other.compareApart()
	w.startBetween(s)
	time.Sleep(2 * time.Second)
	w.finish()
}

// signout signs every page of the Blood one out, while each does something
// else. Today's needs a real device to sign in with, so this one is alone.
func (p *pair) signout() {
	w := p.w
	newScene("signout")
	w.startCore()
	var silent atomic.Bool
	listener := w.pass(&silent)
	endless := p.script("endless.sh", "while :; do printf 'steady output without any end\\r\\n'; done\n")
	deaf := p.script("deaf.sh", "/usr/bin/stty -echo raw\nwhile :; do /usr/bin/sleep 5; done\n")
	quiet := w.run(w.folder+"/home", nil, nil, w.program("lines.sh"), "3")
	floods := w.run(w.folder+"/home", nil, nil, endless)
	never := w.run(w.folder+"/home", nil, nil, deaf)
	w.startServer()
	time.Sleep(2 * time.Second)
	numbers := []string{}
	open := func(terminal string) string {
		p.blood.pages++
		number := strconv.Itoa(p.blood.pages)
		p.blood.order(fmt.Sprintf("open %s herdr=core&pane=%s&terminal=%s%%3A%s&mode=control&cols=80&rows=24", number, terminal, w.hosts, terminal))
		p.blood.order(fmt.Sprintf(`say %s {"type":"terminal.view","visible":true}`, number))
		numbers = append(numbers, number)
		return number
	}
	open(quiet)
	open(floods)
	held := open(floods)
	pastes := open(never)
	time.Sleep(time.Second)
	p.blood.order("hold " + held)
	for index := range 12 {
		p.blood.order(fmt.Sprintf(`say %s {"type":"terminal.input","request_id":%d,"text":"%s"}`, pastes, index+1, strings.Repeat("paste ", 80_000)))
	}
	time.Sleep(time.Second)
	p.blood.order("signout")
	time.Sleep(2 * time.Second)
	p.blood.mu.Lock()
	took, said := "", p.blood.seen["signout"]
	if len(said) > 0 {
		took = said[0]
	}
	ended := []bool{}
	for _, number := range numbers {
		ended = append(ended, p.blood.ended[number])
	}
	p.blood.mu.Unlock()
	ms, err := strconv.Atoi(took)
	fmt.Println("    the sign-out took", took, "ms; ended:", ended)
	p.check("it answers at once", true, err == nil && ms < 500)
	p.check("every page is ended", []bool{true, true, true, true}, ended)
	// Nobody controls the terminal any more, and it still works.
	w.tell(quiet, "still here")
	time.Sleep(time.Second)
	p.check("nothing more can be opened", true, p.refusedNow(quiet))
	w.finish()
	listener.Close()
}

// refusedNow opens one more page after the sign-out, which has to end without
// a single message.
func (p *pair) refusedNow(terminal string) bool {
	p.blood.pages++
	number := strconv.Itoa(p.blood.pages)
	p.blood.order(fmt.Sprintf("open %s herdr=core&pane=%s&terminal=%s%%3A%s&mode=control&cols=80&rows=24", number, terminal, p.w.hosts, terminal))
	time.Sleep(time.Second)
	p.blood.mu.Lock()
	defer p.blood.mu.Unlock()
	return p.blood.ended[number] && len(p.blood.seen[number]) == 0
}
