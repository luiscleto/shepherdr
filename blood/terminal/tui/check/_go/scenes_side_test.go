package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"syscall"

	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/gorilla/websocket"
	"github.com/luiscleto/shepherdr/internal/herdr"
	"os"
	"strings"
	"testing"
	"time"
)

type object = map[string]any

const (
	sideKey   = `{"type":"terminal.send-key","request_id":%d,"key":{"base":"%s","ctrl":%v,"alt":false,"shift":false,"super":false}}`
	sideInput = `{"type":"terminal.input","request_id":%d,"text":"%s"}`
)

// frame is a line as Herdr writes it.
func frame(seq int, full bool, text string) string {
	return encoded(object{"bytes": base64.StdEncoding.EncodeToString([]byte(text)), "encoding": "ansi", "full": full, "height": 10, "seq": seq, "type": "terminal.frame", "width": 40})
}

// played is a Herdr TUI with two terminals that is only a socket.
func played(version string, second bool) object {
	pane := func(n string) object {
		return object{"cwd": "/srv", "focused": n == "1", "pane_id": "w1:p" + n, "tab_id": "w1:t1", "terminal_id": "term_" + n, "terminal_title": "sh", "terminal_title_stripped": "sh", "workspace_id": "w1", "revision": 1}
	}
	place := func(n string, x int) object {
		return object{"focused": n == "1", "pane_id": "w1:p" + n, "rect": object{"height": 10, "width": 40, "x": x, "y": 0}}
	}
	panes, places := []any{pane("1")}, []any{place("1", 0)}
	if second {
		panes, places = append(panes, pane("2")), append(places, place("2", 40))
	}
	return object{
		"agents": []any{}, "focused_pane_id": "w1:p1", "focused_tab_id": "w1:t1", "focused_workspace_id": "w1", "panes": panes, "protocol": 22, "version": version,
		"layouts":    []any{object{"focused_pane_id": "w1:p1", "panes": places, "tab_id": "w1:t1", "workspace_id": "w1", "zoomed": false}},
		"tabs":       []any{object{"focused": true, "label": "1", "number": 1, "pane_count": len(panes), "tab_id": "w1:t1", "workspace_id": "w1"}},
		"workspaces": []any{object{"active_tab_id": "w1:t1", "focused": true, "label": "one", "number": 1, "workspace_id": "w1"}},
	}
}

func result(id string, value any) string { return encoded(object{"id": id, "result": value}) + "\n" }

func snapshotReply(id string, snapshot object) string {
	return result(id, object{"snapshot": snapshot, "type": "session_snapshot"})
}

// plays answers for both programs from now on.
func (w *world) plays(answer func(method, id string) string) {
	for _, b := range []*between{w.goes, w.runs} {
		b.mu.Lock()
		b.answer = answer
		b.mu.Unlock()
	}
}

func good(method, id string) string {
	switch method {
	case "session.snapshot":
		return snapshotReply(id, played("0.9.5", true))
	case "events.subscribe":
		return result(id, object{"type": "subscription_started"})
	}
	return result(id, object{"type": "ok"})
}

func (w *world) both(do func(*between)) {
	do(w.goes)
	do(w.runs)
}

var sameTerminal = [2][2]string{{"w1:p1", "term_1"}, {"w1:p1", "term_1"}}

func (w *world) play(lines ...string) {
	must(os.WriteFile(w.folder+"/plays/term_1.play", []byte(strings.Join(lines, "\n")+"\n"), 0o600))
	must(os.WriteFile(w.folder+"/plays/w1-p1.play", []byte(strings.Join(lines, "\n")+"\n"), 0o600))
}

func pause(ms int) { time.Sleep(time.Duration(ms) * time.Millisecond) }

// standInWorld has both programs with a played Herdr and the stand-in.
func standInWorld(t *testing.T) *world {
	self, err := os.Executable()
	must(err)
	w := newWorld(t, self)
	w.plays(good)
	w.start()
	w.homes("Home")
	return w
}

// scene opens a page in a mode, does something, and compares everything.
func (w *world) scene(what, mode string, play []string, do func(*twin)) {
	w.t.Helper()
	w.play(play...)
	p := w.open(what, sameTerminal, "mode="+mode+"&cols=40&rows=10")
	do(p)
	p.compare(false)
	p.leave()
	pause(150)
	for range 30 {
		one, other := w.quiet()
		if one && other {
			break
		}
		pause(100)
	}
	w.logs(what)
}

// quiet says for each whether its stand-in has ended.
func (w *world) quiet() (bool, bool) {
	is := func(who string) bool {
		data, _ := os.ReadFile(w.folder + "/plays/" + who + ".log")
		return strings.Contains(string(data), "\nexit") || strings.Count(string(data), "still there") > 6
	}
	return is("go"), is("blood")
}

func TestSideEnds(t *testing.T) {
	w := standInWorld(t)
	first := "out " + frame(1, true, "hello")
	ended := func(p *twin) { p.until("") }
	stays := func(p *twin) { p.until("terminal.frame"); pause(300) }
	for _, each := range []struct {
		what string
		play []string
		do   func(*twin)
	}{
		{"it ends well at once", []string{"exit 0"}, ended},
		{"it ends well", []string{first, "exit 0"}, ended},
		{"it fails without a word", []string{first, "exit 3"}, ended},
		{"it fails", []string{first, `err "  no such terminal\n\n"`, "exit 3"}, ended},
		{"it fails at once", []string{`err "herdr: failed to connect\nIs it running?\n"`, "exit 1"}, ended},
		{"it complains and ends well", []string{first, `err "careful"`, "exit 0"}, ended},
		{"it complains with blanks", []string{first, `err " \n\t "`, "exit 0"}, ended},
		{"it complains at length", []string{first, "err " + fmt.Sprintf("%q", strings.Repeat("0123456789", 900)), "exit 1"}, ended},
		{"it complains with broken text", []string{first, `err "a\xff\xfeb\u2028<c>&"`, "exit 1"}, ended},
		{"it is killed", []string{first, "die"}, ended},
		{"it closes its output and ends later", []string{first, "shut", "wait 400", `err "late"`, "exit 0"}, ended},
		{"the terminal is closed", []string{first, `out {"reason":"terminal exited","type":"terminal.closed"}`}, ended},
		{"the terminal is closed at once", []string{`out {"type":"terminal.closed","reason":"already has an attached client"}`}, ended},
		{"closed without a reason", []string{first, `out {"reason":"","type":"terminal.closed"}`}, ended},
		{"closed with too much", []string{first, `out {"reason":"x","type":"terminal.closed","code":1}`}, ended},
		{"closed with a long reason", []string{first, `out {"reason":"` + strings.Repeat("r", 8193) + `","type":"terminal.closed"}`}, ended},
		{"an empty line", []string{first, "out "}, ended},
		{"no JSON", []string{first, "out herdr"}, ended},
		{"a list", []string{first, "out []"}, ended},
		{"another type", []string{first, `out {"type":"terminal.other"}`}, ended},
		{"a type that is a number", []string{first, `out {"type":1}`}, ended},
		{"first not full", []string{"out " + frame(1, false, "x")}, ended},
		{"a gap", []string{first, "out " + frame(3, false, "x")}, ended},
		{"a full one after a gap", []string{first, "out " + frame(9, true, "x"), "out " + frame(10, false, "y"), "wait 300", "exit 0"}, ended},
		{"twice the same", []string{first, "out " + frame(1, true, "x")}, ended},
		{"no bytes", []string{first, strings.Replace("out "+frame(2, false, "x"), `"bytes":"eA==",`, "", 1)}, ended},
		{"wrong bytes", []string{first, strings.Replace("out "+frame(2, false, "x"), "eA==", "eA=", 1)}, ended},
		{"bytes with a line break", []string{first, strings.Replace("out "+frame(2, false, "x"), "eA==", `eA\n==`, 1), "wait 200", "exit 0"}, ended},
		{"no width", []string{first, strings.Replace("out "+frame(2, false, "x"), `"width":40`, `"width":0`, 1)}, ended},
		{"too wide", []string{first, strings.Replace("out "+frame(2, false, "x"), `"width":40`, `"width":1001`, 1)}, ended},
		{"another name", []string{first, strings.Replace("out "+frame(2, false, "x"), `"width":40`, `"width":40,"x":1`, 1)}, ended},
		{"names in capitals", []string{first, strings.Replace("out "+frame(2, false, "x"), `"width"`, `"Width"`, 1), "wait 200", "exit 0"}, ended},
		{"more after the value", []string{first, "out " + frame(2, false, "x") + " {}"}, ended},
		{"blanks around", []string{"out  " + frame(1, true, "x") + "  ", "wait 200", "exit 0"}, ended},
		{"lines that end with CR", []string{fmt.Sprintf("raw %q", frame(1, true, "x")+"\r\n"+frame(2, false, "y")+"\r\n"), "wait 200", "exit 0"}, ended},
		{"a last line without an end", []string{fmt.Sprintf("raw %q", frame(1, true, "x")+"\n"+frame(2, false, "y")), "exit 0"}, ended},
		{"two lines at once and an end", []string{fmt.Sprintf("raw %q", frame(1, true, "x")+"\n"+frame(2, false, "y")+"\n"), "exit 4"}, ended},
		{"it goes on", []string{first, "wait 50", "out " + frame(2, false, "x"), "wait 50", "out " + frame(3, false, "y")}, stays},
	} {
		w.scene(each.what, "control", each.play, each.do)
	}
	w.scene("it goes on while it is only watched", "observe", []string{first, "wait 50", "out " + frame(2, false, "x")}, stays)
	w.scene("it is taken over", "takeover", []string{first}, stays)
}

func TestSideInput(t *testing.T) {
	w := standInWorld(t)
	first := "out " + frame(1, true, "hello")
	begun := func(more func(*twin)) func(*twin) {
		return func(p *twin) { p.until("terminal.frame"); more(p) }
	}
	say := func(messages ...string) func(*twin) {
		return begun(func(p *twin) {
			for _, message := range messages {
				p.send(message)
				pause(60)
			}
			pause(100)
		})
	}
	every := []string{
		fmt.Sprintf(sideInput, 1, "a\\r\\u0000<é>\\u2028"), `{"type":"terminal.input","request_id":2,"bytes":"AAH/"}`, `{"type":"terminal.input-batch","request_id":3,"chunks":["one","<two>&","é"]}`,
		`{"type":"terminal.resize","cols":100,"rows":30}`, `{"type":"terminal.resize","cols":101,"rows":31,"keep":true}`, `{"type":"terminal.scroll","direction":"up","lines":3,"source":"wheel","column":4,"row":5,"modifiers":13}`,
		fmt.Sprintf(sideInput, 9007199254740991, ""),
	}
	w.scene("every kind of input", "control", []string{first}, say(every...))
	w.scene("release", "control", []string{first}, begun(func(p *twin) { p.send(every[0]); p.send(`{"type":"terminal.release"}`); p.until("") }))
	w.scene("release at once", "control", []string{first}, begun(func(p *twin) { p.send(`{"type":"terminal.release"}`); p.until("") }))
	w.scene("release, but it stays", "control", []string{first, "stay"}, begun(func(p *twin) { p.send(`{"type":"terminal.release"}`); p.until("") }))
	w.scene("it stays when the page leaves", "control", []string{first, "stay"}, begun(func(*twin) {}))
	w.scene("it stays when a watching page leaves", "observe", []string{first, "stay"}, begun(func(*twin) {}))
	w.scene("input before there is output", "control", []string{"wait 600", first}, func(p *twin) { pause(150); p.send(every[0]); p.until("") })
	w.scene("release before there is output", "control", []string{"wait 600", first}, func(p *twin) { pause(150); p.send(`{"type":"terminal.release"}`); p.until("") })
	w.scene("a key before there is output", "control", []string{"wait 600", first}, func(p *twin) {
		pause(150)
		p.send(fmt.Sprintf(sideKey, 5, "enter", false))
		p.until("terminal.frame")
		pause(100)
	})
	for _, wrong := range []string{
		"no JSON", `{}`, `{"type":"terminal.other"}`, `{"type":"terminal.view","visible":true}`, `{"type":"terminal.input","text":"a"}`, `{"type":"terminal.input","request_id":0,"text":"a"}`,
		`{"type":"terminal.input","request_id":1}`, `{"type":"terminal.input","request_id":1,"bytes":"?"}`, `{"type":"terminal.input-batch","request_id":1,"chunks":[""]}`, `{"type":"terminal.resize","cols":1,"rows":5}`,
		`{"type":"terminal.resize","cols":50,"rows":5,"request_id":1}`, `{"type":"terminal.scroll","direction":"up","lines":0,"source":"wheel","column":0,"row":0,"modifiers":0}`, `{"type":"terminal.release","x":1}`,
	} {
		w.scene("wrong input "+wrong, "control", []string{first}, begun(func(p *twin) { p.send(wrong); p.until("") }))
	}
	w.scene("wrong keys", "control", []string{first}, say(`{"type":"terminal.send-key","request_id":1}`, `{"type":"terminal.send-key","request_id":2,"key":{"base":"nokey"}}`, `{"type":"terminal.send-key","request_id":3,"key":{"base":null}}`, every[0]))
	w.scene("a watching page sends", "observe", []string{first, "wait 900", "out " + frame(2, false, "later")}, func(p *twin) {
		p.until("terminal.frame")
		p.send(fmt.Sprintf(sideKey, 5, "enter", false))
		pause(100)
		p.send(every[0])
		pause(100)
		p.send(every[0])
		p.send(fmt.Sprintf(sideKey, 6, "enter", false))
		p.until(`"seq":2`)
		pause(50)
	})
	w.scene("a watching page releases", "observe", []string{first}, say(`{"type":"terminal.release"}`, every[0]))
	w.scene("a page leaves soon after input", "control", []string{first}, say(every[0]))
	w.scene("a page leaves long after input (ODD-11)", "control", []string{first}, begun(func(p *twin) { p.send(every[0]); pause(1400) }))
	w.scene("long after a key", "control", []string{first}, begun(func(p *twin) { p.send(fmt.Sprintf(sideKey, 5, "enter", false)); pause(1400) }))
	w.scene("input after it closed its input", "control", []string{first, "read 1", "wait 200", "exit 0"}, begun(func(p *twin) { p.send(every[0]); p.until("") }))
	long := strings.Repeat("x", 30000)
	w.scene("long input", "control", []string{first}, say(fmt.Sprintf(`{"type":"terminal.input-batch","request_id":1,"chunks":["%s","%s","%s","end"]}`, long, long, long)))
	w.scene("it reads nothing", "control", []string{first, "deaf"}, begun(func(p *twin) {
		p.send(fmt.Sprintf(`{"type":"terminal.input-batch","request_id":1,"chunks":["%s","%s","%s","end"]}`, long, long, long))
		p.until("")
	}))
}

func TestSideKeys(t *testing.T) {
	w := standInWorld(t)
	first := "out " + frame(1, true, "hello")
	key := func(p *twin) {
		p.until("terminal.frame")
		p.send(fmt.Sprintf(sideKey, 7, "c", true))
		p.until("terminal.key-result")
		pause(60)
	}
	for _, each := range []struct {
		what   string
		answer func(method, id string) string
	}{
		{"accepted", good},
		{"refused", func(_, id string) string {
			return encoded(object{"id": id, "error": object{"code": "no", "message": "no"}}) + "\n"
		}},
		{"another result", func(_, id string) string { return result(id, object{"type": "other"}) }},
		{"another id", func(_, _ string) string { return result("x", object{"type": "ok"}) }},
		{"no JSON", func(_, _ string) string { return "nothing\n" }},
		{"no result", func(_, id string) string { return encoded(object{"id": id}) + "\n" }},
		{"hung up", func(_, _ string) string { return "hang up" }},
		{"silence", func(_, _ string) string { return "silent" }},
	} {
		w.plays(func(method, id string) string {
			if method == "pane.send_keys" {
				return each.answer(method, id)
			}
			return good(method, id)
		})
		w.scene("a key: "+each.what, "control", []string{first}, key)
		if each.what == "silence" {
			continue
		}
		w.plays(func(method, id string) string {
			// Home has its snapshot already.
			if method == "session.snapshot" {
				return each.answer(method, id)
			}
			return good(method, id)
		})
		w.scene("the look before a key: "+each.what, "control", []string{first}, key)
	}
	for _, change := range []struct {
		what   string
		change func(object)
	}{
		{"the terminal is another one", func(s object) { s["panes"].([]any)[0].(object)["terminal_id"] = "term_9" }},
		{"it has no place", func(s object) { s["layouts"] = []any{} }},
		{"it has one column", func(s object) {
			s["layouts"].([]any)[0].(object)["panes"].([]any)[0].(object)["rect"].(object)["width"] = 1
		}},
		{"it has another size", func(s object) {
			s["layouts"].([]any)[0].(object)["panes"].([]any)[0].(object)["rect"].(object)["width"] = 99
		}},
		{"an old version", func(s object) { s["version"] = "0.8.9" }},
	} {
		w.plays(func(method, id string) string {
			if method == "session.snapshot" {
				s := played("0.9.5", true)
				var copied object
				must(json.Unmarshal([]byte(encoded(s)), &copied))
				change.change(copied)
				return snapshotReply(id, copied)
			}
			return good(method, id)
		})
		w.scene("the look before a key: "+change.what, "control", []string{first}, key)
	}
	w.plays(good)
	for _, base := range []string{"enter", "Up", "f12", "é", "+", " ", "A", "double_quote"} {
		w.scene("the key "+base, "control", []string{first}, func(p *twin) {
			p.until("terminal.frame")
			p.send(fmt.Sprintf(sideKey, 7, base, false))
			p.until("terminal.key-result")
		})
	}
	asked := func(b *between) string {
		out := []string{}
		for _, request := range b.asked() {
			if strings.Contains(request, "send_keys") {
				out = append(out, request)
			}
		}
		return strings.Join(out, "\n")
	}
	w.same("the requests for keys", asked(w.goes), asked(w.runs))
}

func TestSideLong(t *testing.T) {
	w := standInWorld(t)
	first := "out " + frame(1, true, "hello")
	t.Run("silent", func(t *testing.T) {
		w.scene("no output for a while", "control", []string{"wait 4700", first}, func(p *twin) { p.until("terminal.frame") })
	})
	// The longest line there may be, with its end, and one byte more.
	line := frame(2, true, "")
	fill := func(length int) string {
		bytes := (length - len(line)) / 4 * 4
		pad := length - len(line) - bytes
		return strings.Replace(line, `"bytes":""`, `"bytes":"`+strings.Repeat("A", bytes)+`"`, 1) + strings.Repeat(" ", pad)
	}
	w.scene("the longest line", "control", []string{first, "out " + fill(4<<20-1), "wait 300", "exit 0"}, func(p *twin) { p.until("") })
	w.scene("a line that is too long", "control", []string{first, "out " + fill(4<<20)}, func(p *twin) {
		p.until("terminal.frame")
		pause(700)
		p.send(fmt.Sprintf(sideKey, 7, "enter", false))
		pause(200)
		p.send(fmt.Sprintf(sideInput, 8, "still"))
		pause(300)
	})
	w.scene("too long, and then it ends", "control", []string{first, "out " + fill(4<<20), "exit 0"}, func(p *twin) { p.until("") })
}

func TestSideGone(t *testing.T) {
	w := standInWorld(t)
	first := "out " + frame(1, true, "hello")
	event := encoded(object{"data": object{}, "event": "pane_closed"}) + "\n"
	for _, each := range []struct {
		what   string
		change func(object)
		ends   bool
	}{
		{"only its size changes", func(s object) {
			s["layouts"].([]any)[0].(object)["panes"].([]any)[0].(object)["rect"].(object)["width"] = 77
		}, false},
		{"another terminal is in its pane", func(s object) { s["panes"].([]any)[0].(object)["terminal_id"] = "term_9" }, true},
		{"it has no place any more", func(s object) { s["layouts"] = []any{} }, true},
	} {
		w.play(first, "wait 300", "out "+frame(2, false, "more"))
		p := w.open(each.what, sameTerminal, "mode=control&cols=40&rows=10")
		p.until("terminal.frame")
		w.plays(func(method, id string) string {
			if method == "session.snapshot" {
				var copied object
				must(json.Unmarshal([]byte(encoded(played("0.9.5", true))), &copied))
				each.change(copied)
				return snapshotReply(id, copied)
			}
			return good(method, id)
		})
		w.both(func(b *between) { b.say(event) })
		if each.ends {
			p.until("")
		} else {
			pause(700)
		}
		p.compare(true)
		p.leave()
		w.homes(each.what + ": Home")
		w.logs(each.what)
		w.plays(good)
		w.both(func(b *between) { b.say(event) })
		w.homes(each.what + ": Home again")
	}
	w.play(first)
	p := w.open("the subscription breaks", sameTerminal, "mode=control&cols=40&rows=10")
	p.until("terminal.frame")
	w.both((*between).cut)
	p.until("")
	p.compare(true)
	w.homes("after a break")
	w.logs("the subscription breaks")
	w.open("a terminal that isn't there", [2][2]string{{"w1:p9", "term_1"}, {"w1:p9", "term_1"}}, "mode=control&cols=40&rows=10").after(300)
	for _, wrong := range []string{"mode=other&cols=40&rows=10", "cols=40&rows=10", "mode=control&cols=1&rows=10", "mode=control&cols=40&rows=1001", "mode=control&cols=x&rows=1"} {
		w.open("refused "+wrong, sameTerminal, wrong).after(200)
	}
	// The program is gone.
	must(os.Remove(w.folder + "/bin/herdr"))
	w.open("herdr is gone", sameTerminal, "mode=control&cols=40&rows=10").after(400)
	w.read("Reader when herdr is gone", sameTerminal, "lines=10&source=recent")
}

func (t *twin) after(ms int) {
	pause(ms)
	t.compare(false)
	t.leave()
}

func TestSideReader(t *testing.T) {
	w := standInWorld(t)
	read := func(what string, play ...string) {
		w.play(play...)
		w.read(what, sameTerminal, "lines=50&source=recent-unwrapped")
		w.logs(what)
	}
	read("output", `raw "\u001b[1mone\u001b[0m\r\ntwo <&> \u2028 é\r\n"`, "exit 0")
	read("nothing", "exit 0")
	read("broken text", `raw "a\xffb\xe2\x82"`, "exit 0")
	read("a complaint", `raw "x"`, `err "careful"`, "exit 0")
	read("a failure", `raw "x"`, `err "no such pane"`, "exit 2")
	read("killed", `raw "x"`, "die")
	read("slowly", `raw "x"`, "wait 400", `raw "y"`, "exit 0")
	read("as much as there may be", fmt.Sprintf("many %d", 16<<20), "exit 0")
	read("too much", fmt.Sprintf("many %d", 16<<20+1), "wait 500", "exit 0")
	for _, wrong := range []string{"lines=0&source=recent", "lines=20001&source=recent", "lines=5&source=all", "source=recent"} {
		w.read("refused "+wrong, sameTerminal, wrong)
	}
	w.read("no such terminal", [2][2]string{{"w1:p1", "term_2"}, {"w1:p1", "term_2"}}, "lines=5&source=recent")
}

// TestSideReplies has a Herdr that answers wrongly, again and again.
func TestSideReplies(t *testing.T) {
	w := standInWorld(t)
	for _, version := range []string{"0.8.9", "0.9.0", "0.9.6", "1.0.0", "0.9.5-beta.1", "x", ""} {
		w.plays(func(method, id string) string {
			if method == "session.snapshot" {
				return snapshotReply(id, played(version, false))
			}
			return good(method, id)
		})
		w.both((*between).cut)
		w.homes("version " + version)
	}
	broken := func(name, reply string) {
		for _, method := range []string{"session.snapshot", "events.subscribe"} {
			w.plays(good)
			w.both((*between).cut)
			w.homes("well before " + name)
			w.plays(func(asked, id string) string {
				if asked == method {
					return strings.ReplaceAll(reply, "ID", id)
				}
				return good(asked, id)
			})
			w.both((*between).cut)
			w.homes(method + ": " + name)
		}
	}
	broken("no JSON", "what?\n")
	broken("half", `{"id":"ID","result":`)
	broken("another id", `{"id":"x","result":{"type":"ok"}}`+"\n")
	broken("an error", `{"id":"ID","error":{"code":"busy","message":"try <later>"}}`+"\n")
	broken("another type", `{"id":"ID","result":{"type":"other"}}`+"\n")
	broken("null", `{"id":"ID","result":null}`+"\n")
	broken("hung up", "hang up")
	w.plays(good)
	w.both((*between).cut)
	w.homes("well again")
	for _, event := range []string{`{"data":{},"event":"other"}`, `{"data":{}}`, "nonsense", `{"id":"x","result":{}}`, `{"data":{"x":1},"event":"pane_updated"}`, `{"data":{},"event":"pane.agent_status_changed"}`, `{"data":{},"event":"pane.updated"}`} {
		w.both(func(b *between) { b.say(event + "\n") })
		w.homes("the event " + event)
	}
	w.both((*between).stop)
	w.homes("gone")
	w.both((*between).start)
	w.homes("back")
}

// inside is today's bridge in this process, for what has no route of its own.
func (w *world) inside() (*TerminalBridge, *herdr.Client) {
	for _, each := range w.env {
		name, value, _ := strings.Cut(each, "=")
		os.Setenv(name, value)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	client := herdr.NewClient(w.goes.path, logger)
	projector := herdr.NewProjector(client)
	ctx, cancel := context.WithCancel(context.Background())
	go projector.Run(ctx)
	bridge := NewTerminalBridge(w.folder+"/bin/herdr", w.goes.path, logger, projector)
	w.t.Cleanup(func() { bridge.Close(); cancel() })
	for range 200 {
		if projector.Current().Connection == herdr.ConnectionLive {
			return bridge, client
		}
		pause(20)
	}
	panic("today's bridge has no Home")
}

func (w *world) ordered(order string, value any) string {
	w.pages++
	w.order(fmt.Sprintf("%s %d %s", order, w.pages, encoded(value)))
	return w.answer(fmt.Sprint(w.pages))
}

func batchText(outcome terminalBatchOutcome, err error) string {
	if err == nil {
		err = errors.New("")
	}
	// Go names the pipe that it couldn't write to. That is only logged.
	return strings.TrimSpace([]string{"not_sent", "forwarded", "occupied", "unknown"}[outcome] + " " + strings.TrimPrefix(err.Error(), "write |1: "))
}

func TestSideBatch(t *testing.T) {
	w := standInWorld(t)
	bridge, _ := w.inside()
	first := "out " + frame(1, true, "hello")
	request := httptest.NewRequest(http.MethodPost, "/", nil)
	paste := []string{"\x1b[200~a <file>\rb\x1b[201~", "\r"}
	send := func(what, terminal string, takeover bool, refuse string, chunks []string, play ...string) {
		w.play(play...)
		validate := func() error {
			if refuse != "" {
				return errors.New(refuse)
			}
			return nil
		}
		other := make(chan string, 1)
		go func() {
			other <- w.ordered("batch", object{"pane": "w1:p1", "terminal": terminal, "takeover": takeover, "handle": "", "who": "", "refuse": refuse, "chunks": chunks})
		}()
		outcome, err := bridge.SendBatch(request, "w1:p1", terminal, takeover, validate, chunks)
		w.same(what, batchText(outcome, err), <-other)
		pause(100)
		w.logs(what)
	}
	send("a file", "term_1", false, "", paste, first)
	send("a file with take over", "term_1", true, "", paste, first)
	send("not any more", "term_1", false, "this terminal no longer has a recognized agent", paste, first)
	send("nothing", "term_1", false, "", []string{}, first)
	send("an empty piece", "term_1", false, "", []string{"a", ""}, first)
	send("another terminal", "term_2", false, "", paste, first)
	send("occupied", "term_1", false, "", paste, `out {"type":"terminal.closed","reason":"terminal already has an attached client"}`)
	send("occupied, said beside", "term_1", false, "", paste, `err "terminal already has an attached client\n"`, "exit 1")
	send("closed", "term_1", false, "", paste, `out {"type":"terminal.closed","reason":"gone"}`)
	send("ended", "term_1", false, "", paste, "exit 0")
	send("ended with a word", "term_1", false, "", paste, `err " no \n"`, "exit 1")
	send("nonsense", "term_1", false, "", paste, "out nonsense")
	send("not full", "term_1", false, "", paste, "out "+frame(1, false, "x"))
	send("slow", "term_1", false, "", paste, "wait 700", first)
	send("it reads nothing, but it fits", "term_1", false, "", paste, first, "deaf")
	send("it stays", "term_1", false, "", paste, first, "stay")
	long := []string{}
	for range 6 {
		long = append(long, strings.Repeat("y", 60000))
	}
	send("a long one", "term_1", false, "", long, first)

	// Through the connection of a page that controls the terminal.
	server := httptest.NewServer(http.HandlerFunc(bridge.productionSocket))
	defer server.Close()
	through := func(what, mode string, before func(*websocket.Conn, string), pane, refuse string, chunks []string, play ...string) {
		w.play(play...)
		path := "pane=w1:p1&terminal=term_1&cols=40&rows=10&mode=" + mode
		conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/?"+path, nil)
		must(err)
		w.pages++
		number := fmt.Sprint(w.pages)
		w.order("open " + number + " " + path)
		handle := [2]string{"none", "none"}
		// The handle comes before the first frame.
		for handle[0] == "none" {
			var message struct{ Type, Handle string }
			must(conn.ReadJSON(&message))
			if message.Type == "terminal.frame" {
				break
			}
			if message.Handle != "" {
				handle[0] = message.Handle
			}
		}
		pause(150)
		w.mu.Lock()
		for _, message := range w.seen[number] {
			var got struct{ Type, Handle string }
			if json.Unmarshal([]byte(strings.TrimSuffix(message, "<LF>")), &got) == nil && got.Handle != "" {
				handle[1] = got.Handle
			}
		}
		w.mu.Unlock()
		if before != nil {
			before(conn, number)
		}
		validate := func() error {
			if refuse != "" {
				return errors.New(refuse)
			}
			return nil
		}
		other := make(chan string, 1)
		go func() {
			other <- w.ordered("batch", object{"pane": pane, "terminal": "term_1", "takeover": false, "handle": handle[1], "who": "", "refuse": refuse, "chunks": chunks})
		}()
		outcome, err := bridge.sendControllerBatch(request, handle[0], pane, "term_1", validate, chunks)
		w.same(what, batchText(outcome, err), <-other)
		conn.Close()
		w.order("leave " + number)
		pause(400)
		w.logs(what)
	}
	through("through a page", "control", nil, "w1:p1", "", paste, first)
	through("through a page that took over", "takeover", nil, "w1:p1", "", paste, first)
	through("through a page that watches", "observe", nil, "w1:p1", "", paste, first)
	through("through a page of another pane", "control", nil, "w1:p2", "", paste, first)
	through("through a page, not any more", "control", nil, "w1:p1", "no agent", paste, first)
	through("through a page, an empty piece", "control", nil, "w1:p1", "", []string{""}, first)
	through("through a page, a long one", "control", nil, "w1:p1", "", long, first)
	through("through a page after input", "control", func(conn *websocket.Conn, number string) {
		text := fmt.Sprintf(sideInput, 1, "typed")
		must(conn.WriteMessage(websocket.TextMessage, []byte(text)))
		w.order("say " + number + " " + text)
		pause(100)
	}, "w1:p1", "", paste, first)
	through("through a page that is over", "control", func(conn *websocket.Conn, number string) {
		conn.Close()
		w.order("leave " + number)
		pause(500)
	}, "w1:p1", "", paste, first)
	through("through a page whose herdr ended", "control", func(*websocket.Conn, string) { pause(300) }, "w1:p1", "", paste, first, "exit 0")
	through("through a page whose herdr reads nothing", "control", nil, "w1:p1", "", long, first, "deaf")
}

var changeText = regexp.MustCompile(`(connect to Herdr: ).*|(?:(request "shepherdr:[a-z-]+:)\d+)`)

func TestSideChange(t *testing.T) {
	w := standInWorld(t)
	_, client := w.inside()
	ctx, label := context.Background(), "a <name>"
	type change = func() (string, error)
	ok := func(err error) (string, error) { return "ok", err }
	compare := func(what string, blood object, do change) {
		for _, name := range []string{"id", "folder"} {
			if blood[name] == nil {
				blood[name] = ""
			}
		}
		if blood["flag"] == nil {
			blood["flag"] = false
		}
		other := make(chan string, 1)
		go func() { other <- w.ordered("change", blood) }()
		one, err := do()
		var refused *herdr.APIError
		switch {
		case err == nil:
		case errors.As(err, &refused):
			one = "refused " + err.Error()
		case herdr.MutationMayHaveRun(err):
			one = "unknown " + err.Error()
		default:
			one = "not_sent " + err.Error()
		}
		// The two count their requests from different points here, and each says
		// in its system's words why it can't connect. That text is only logged.
		w.same(what, changeText.ReplaceAllString(one, "$1$2"), changeText.ReplaceAllString(<-other, "$1$2"))
	}
	all := func(answer string) {
		compare("create a workspace: "+answer, object{"what": "create_workspace", "folder": "/srv/é", "label": label}, func() (string, error) { return ok(client.CreateWorkspace(ctx, "/srv/é", &label)) })
		compare("without a name: "+answer, object{"what": "create_workspace", "folder": "/srv"}, func() (string, error) { return ok(client.CreateWorkspace(ctx, "/srv", nil)) })
		compare("a worktree of a workspace: "+answer, object{"what": "create_worktree", "id": "w1", "label": label}, func() (string, error) {
			return ok(client.CreateWorktree(ctx, herdr.CreateWorktreeSource{WorkspaceID: "w1"}, &label))
		})
		compare("a worktree of a folder: "+answer, object{"what": "create_worktree", "folder": "/srv"}, func() (string, error) {
			return ok(client.CreateWorktree(ctx, herdr.CreateWorktreeSource{CWD: "/srv"}, nil))
		})
		compare("a worktree of a short path: "+answer, object{"what": "create_worktree", "folder": "srv"}, func() (string, error) {
			return ok(client.CreateWorktree(ctx, herdr.CreateWorktreeSource{CWD: "srv"}, nil))
		})
		for _, group := range []bool{false, true} {
			compare(fmt.Sprintf("close a workspace, group %v: %s", group, answer), object{"what": "close_workspace", "id": "w1", "flag": group}, func() (string, error) { return ok(client.CloseWorkspace(ctx, "w1", group)) })
		}
		compare("remove a worktree: "+answer, object{"what": "remove_worktree", "id": "w1"}, func() (string, error) { return ok(client.RemoveWorktree(ctx, "w1")) })
		for _, down := range []bool{false, true} {
			compare(fmt.Sprintf("split, down %v: %s", down, answer), object{"what": "split_terminal", "id": "w1:p1", "folder": "/srv", "flag": down}, func() (string, error) {
				pane, err := client.SplitTerminal(ctx, "w1:p1", "/srv", map[bool]herdr.SplitDirection{false: herdr.SplitRight, true: herdr.SplitDown}[down])
				return pane.PaneID, err
			})
		}
		compare("split nothing: "+answer, object{"what": "split_terminal"}, func() (string, error) {
			pane, err := client.SplitTerminal(ctx, "", "", herdr.SplitRight)
			return pane.PaneID, err
		})
		for _, name := range []*string{&label, nil} {
			compare("rename: "+answer, object{"what": "rename_terminal", "id": "w1:p1", "label": name}, func() (string, error) {
				pane, err := client.RenameTerminal(ctx, "w1:p1", name)
				return pane.PaneID, err
			})
		}
		compare("close a terminal: "+answer, object{"what": "close_terminal", "id": "w1:p1"}, func() (string, error) { return ok(client.CloseTerminal(ctx, "w1:p1")) })
		compare("close nothing: "+answer, object{"what": "close_terminal"}, func() (string, error) { return ok(client.CloseTerminal(ctx, "")) })
		compare("the shell: "+answer, object{"what": "shell_pid", "id": "w1:p1"}, func() (string, error) {
			pid, err := client.ShellPID(ctx, "w1:p1")
			return fmt.Sprint(pid), err
		})
	}
	pane := `"pane":{"pane_id":"w1:p7","terminal_id":"t","workspace_id":"w1","tab_id":"w1:t1"}`
	for _, answer := range []string{
		`{"type":"ok"}`, `{"type":"workspace_created","workspace":{},"tab":{},"root_pane":{}}`, `{"type":"workspace_created","workspace":{},"tab":null,"root_pane":{}}`, `{"type":"workspace_created","workspace":{}}`,
		`{"type":"worktree_created","workspace":{},"tab":{},"root_pane":{},"worktree":{}}`, `{"type":"worktree_removed","workspace_id":"w1","path":"/x","forced":false}`, `{"type":"worktree_removed","workspace_id":"w1","path":"/x","forced":true}`,
		`{"type":"worktree_removed","workspace_id":"w2","path":"/x","forced":false}`, `{"type":"pane_info",` + pane + `}`, `{"type":"pane_info","pane":{"pane_id":"w1:p7"}}`, `{"type":"pane_other",` + pane + `}`,
		`{"type":"pane_process_info","process_info":{"pane_id":"w1:p1","shell_pid":77}}`, `{"type":"pane_process_info","process_info":{"pane_id":"w1:p2","shell_pid":77}}`, `{"type":"pane_process_info","process_info":{"pane_id":"w1:p1"}}`,
		`null`, `[]`, `"ok"`, `{}`,
	} {
		w.plays(func(method, id string) string {
			if method == "session.snapshot" || method == "events.subscribe" {
				return good(method, id)
			}
			return `{"id":"` + id + `","result":` + answer + "}\n"
		})
		all(answer)
	}
	for name, reply := range map[string]string{
		"refused": `{"id":"ID","error":{"code":"not_found","message":"no <such> thing"}}` + "\n", "both": `{"id":"ID","result":{"type":"ok"},"error":{"code":"c","message":""}}` + "\n", "another id": `{"id":"x","result":{"type":"ok"}}` + "\n",
		"no result": `{"id":"ID"}` + "\n", "no JSON": "x\n", "hung up": "hang up",
	} {
		w.plays(func(method, id string) string {
			if method == "session.snapshot" || method == "events.subscribe" {
				return good(method, id)
			}
			return strings.ReplaceAll(reply, "ID", id)
		})
		all(name)
	}
	asked := func(b *between) string {
		out := []string{}
		for _, request := range b.asked() {
			if !strings.Contains(request, "session.snapshot") && !strings.Contains(request, "events.subscribe") {
				out = append(out, request)
			}
		}
		return strings.Join(out, "\n")
	}
	w.same("the requests", asked(w.goes), asked(w.runs))
	subscription := func(b *between) string {
		for _, request := range b.asked() {
			if strings.Contains(request, "events.subscribe") {
				return request
			}
		}
		return ""
	}
	w.same("the subscription", subscription(w.goes), subscription(w.runs))
	w.both((*between).stop)
	pause(1500)
	compare("Herdr is gone", object{"what": "close_terminal", "id": "w1:p1"}, func() (string, error) { return ok(client.CloseTerminal(ctx, "w1:p1")) })
}

// The rest needs a real Herdr TUI. It gets its own folders and socket.

func (w *world) startHerdr() *exec.Cmd {
	command := w.command(os.Getenv("SIDE_HERDR"), "server")
	must(command.Start())
	for range 200 {
		if conn, err := net.Dial("unix", w.real); err == nil {
			conn.Close()
			return command
		}
		pause(25)
	}
	panic("Herdr doesn't start")
}

func end(command *exec.Cmd) {
	_ = command.Process.Signal(syscall.SIGTERM)
	_ = command.Wait()
}

func (w *world) ask(method string, params object) object {
	conn, err := net.Dial("unix", w.real)
	must(err)
	defer conn.Close()
	_, err = io.WriteString(conn, encoded(object{"id": "side", "method": method, "params": params})+"\n")
	must(err)
	var reply struct {
		Result object
		Error  any
	}
	must(json.NewDecoder(conn).Decode(&reply))
	if reply.Error != nil {
		w.t.Logf("%s: Herdr refuses: %v", method, reply.Error)
	}
	return reply.Result
}

func (w *world) clear() {
	for _, who := range []string{"go", "blood"} {
		_ = os.Truncate(w.folder+"/plays/"+who+".log", 0)
	}
}

func in(value any, names ...string) string {
	for _, name := range names {
		value, _ = value.(object)[name]
	}
	text, _ := value.(string)
	return text
}

// TestSideRealGone closes many panes. Whether the page hears first from herdr
// or from Home that its terminal is gone is a race in both programs.
func TestSideRealGone(t *testing.T) {
	w := newWorld(t, os.Getenv("SIDE_HERDR"))
	server := w.startHerdr()
	defer func() { end(server) }()
	w.ask("workspace.create", object{"cwd": w.folder + "/home", "label": "stays", "focus": true})
	w.start()
	said := [2]map[string]int{{}, {}}
	for range 12 {
		names := [2][2]string{}
		for index := range names {
			one := w.ask("workspace.create", object{"cwd": w.folder + "/home", "label": "goes", "focus": false})
			names[index] = [2]string{in(one, "root_pane", "pane_id"), in(one, "root_pane", "terminal_id")}
		}
		w.homes("Home")
		p := w.open("a pane closes", names, "mode=control&cols=40&rows=10")
		p.until("terminal.frame")
		pause(200)
		w.ask("pane.close", object{"pane_id": names[0][0]})
		w.ask("pane.close", object{"pane_id": names[1][0]})
		p.until("")
		one, other, _ := p.got()
		for index, messages := range [][]string{one, other} {
			said[index][strings.ReplaceAll(messages[len(messages)-1], names[index][1], "X")]++
		}
		p.leave()
	}
	t.Logf("Go %s\nBlood %s", encoded(said[0]), encoded(said[1]))
}

func realWorld(t *testing.T) (*world, *exec.Cmd) {
	self, err := os.Executable()
	must(err)
	w := newWorld(t, self)
	w.env = append(w.env, "SIDE_PASS="+os.Getenv("SIDE_HERDR"))
	server := w.startHerdr()
	return w, server
}

func (w *world) git(folder string, arguments ...string) {
	command := w.command(filepath.Join(os.Getenv("SIDE_TOOLS"), "git"), append([]string{"-C", folder, "-c", "user.name=side", "-c", "user.email=side@localhost", "-c", "init.defaultBranch=main"}, arguments...)...)
	must(command.Run())
}

// runInCore starts a program in a new terminal of Herdr Core.
func (w *world) runInCore(folder string, argv ...string) {
	conn, err := net.Dial("unix", w.folder+"/run/herdr-core/side.sock")
	must(err)
	defer conn.Close()
	replies := json.NewDecoder(conn)
	for index, each := range []object{{"method": "hello", "params": object{"generation": 1}}, {"method": "terminal.run", "params": object{"cwd": folder, "argv": argv, "keep": true, "no_notify": true, "no_parent": true}}} {
		each["jsonrpc"], each["id"] = "2.0", index
		_, err := io.WriteString(conn, encoded(each)+"\n")
		must(err)
		var reply struct{ Error any }
		must(replies.Decode(&reply))
		if reply.Error != nil {
			w.t.Fatalf("Herdr Core refuses: %v", reply.Error)
		}
	}
}

func TestSideRealHome(t *testing.T) {
	w, server := realWorld(t)
	core := func(arguments ...string) {
		command := w.command(os.Getenv("SIDE_CORE"), arguments...)
		command.Args[0] = "hc"
		must(command.Run())
	}
	w.start()
	defer func() { end(server) }()
	w.homes("an empty Herdr")
	folder := w.folder + "/home/engine"
	must(os.MkdirAll(folder, 0o755))
	w.git(folder, "init", "-q")
	w.git(folder, "commit", "-q", "--allow-empty", "-m", "one")
	one := w.ask("workspace.create", object{"cwd": folder, "label": "engine", "focus": true})
	w.homes("a repository")
	id, pane := in(one, "workspace", "workspace_id"), in(one, "root_pane", "pane_id")
	plain := w.ask("workspace.create", object{"cwd": w.folder + "/home", "focus": false})
	w.homes("a plain workspace")
	second := w.ask("pane.split", object{"target_pane_id": pane, "direction": "right", "cwd": folder, "focus": false})
	w.homes("a split")
	third := w.ask("pane.split", object{"target_pane_id": pane, "direction": "down", "focus": true})
	w.homes("another split")
	w.ask("pane.rename", object{"pane_id": in(second, "pane", "pane_id"), "label": "the <second>"})
	w.homes("a name")
	for _, status := range []string{"working", "blocked", "idle", "unknown", "working"} {
		w.ask("pane.report_agent", object{"pane_id": pane, "source": "side", "agent": "claude", "state": status, "message": "m"})
		w.homes("an agent that is " + status)
	}
	w.ask("pane.report_agent", object{"pane_id": in(third, "pane", "pane_id"), "source": "side", "agent": "codex", "state": "blocked"})
	w.homes("another agent")
	w.ask("pane.report_metadata", object{"pane_id": pane, "source": "side", "title": "Fix é", "display_agent": "Claude <Code>"})
	w.homes("its title")
	w.ask("pane.zoom", object{"pane_id": pane})
	w.homes("zoomed")
	w.ask("pane.zoom", object{"pane_id": pane})
	w.homes("not zoomed")
	w.ask("pane.swap", object{"source_pane_id": pane, "target_pane_id": in(second, "pane", "pane_id")})
	w.homes("swapped")
	tab := w.ask("tab.create", object{"workspace_id": id, "label": "logs", "cwd": folder, "focus": true})
	w.homes("a tab")
	w.ask("tab.move", object{"tab_id": in(tab, "tab", "tab_id"), "insert_index": 0})
	w.homes("a tab moved")
	w.ask("tab.rename", object{"tab_id": in(tab, "tab", "tab_id"), "label": "more"})
	w.homes("a tab renamed")
	linked := w.ask("worktree.create", object{"workspace_id": id, "branch": "try", "focus": false, "trust_repository": true})
	w.homes("a worktree")
	w.ask("worktree.create", object{"workspace_id": id, "branch": "try-two", "focus": true, "trust_repository": true})
	w.homes("two worktrees")
	w.ask("workspace.rename", object{"workspace_id": in(plain, "workspace", "workspace_id"), "label": ""})
	w.homes("no name")
	w.ask("workspace.move", object{"workspace_id": in(plain, "workspace", "workspace_id"), "insert_index": 0})
	w.homes("moved")
	core("server", "start")
	w.homes("Herdr Core as well")
	w.runInCore(folder, os.Getenv("SIDE_TOOLS")+"/sh")
	w.homes("a terminal in Herdr Core")
	w.ask("pane.close", object{"pane_id": in(third, "pane", "pane_id")})
	w.homes("a pane closed")
	end(server)
	w.homes("the Herdr TUI goes")
	server = w.startHerdr()
	w.homes("the Herdr TUI is back")
	core("server", "stop")
	w.homes("Herdr Core goes")
	core("server", "start")
	w.homes("Herdr Core is back")
	w.ask("worktree.remove", object{"workspace_id": in(linked, "workspace", "workspace_id"), "force": false})
	w.homes("a worktree removed")
	w.ask("workspace.close", object{"workspace_id": id, "close_group": true})
	w.homes("a group closed")
	end(server)
	core("server", "stop")
	w.homes("both go")
	server = w.startHerdr()
	w.homes("the TUI alone again")
}

func TestSideRealTerminals(t *testing.T) {
	w, server := realWorld(t)
	defer func() { end(server) }()
	programs := os.Getenv("SIDE_PROGRAMS")
	made := func(name string, argv string) [2][2]string {
		names := [2][2]string{}
		for index := range names {
			one := w.ask("workspace.create", object{"cwd": w.folder + "/home", "label": fmt.Sprint(name, index), "focus": index == 0})
			names[index] = [2]string{in(one, "root_pane", "pane_id"), in(one, "root_pane", "terminal_id")}
			if argv != "" {
				pause(300)
				w.ask("pane.send_text", object{"pane_id": names[index][0], "text": "exec sh " + argv + "\r"})
			}
		}
		return names
	}
	lines, screen, shell := made("lines", programs+"/lines.sh 60"), made("screen", programs+"/screen.sh"), made("shell", "")
	same := func(names [2][2]string) [2][2]string { return [2][2]string{names[0], names[0]} }
	pause(800)
	w.start()
	w.homes("Home")
	view := "&cols=70&rows=20"
	see := func(what string, names [2][2]string, mode string, do func(*twin)) {
		p := w.open(what, names, "mode="+mode+view)
		p.until("terminal.frame")
		pause(200)
		do(p)
		pause(300)
		p.passed(false)
		p.leave()
		pause(300)
		w.clear()
	}
	see("watching lines", same(lines), "observe", func(*twin) {})
	see("watching a full screen", same(screen), "observe", func(*twin) {})
	see("lines", lines, "control", func(p *twin) {
		p.send(`{"type":"terminal.scroll","direction":"up","lines":3,"source":"wheel","column":4,"row":5,"modifiers":0}`)
		pause(300)
		p.send(`{"type":"terminal.scroll","direction":"down","lines":2,"source":"wheel","column":4,"row":5,"modifiers":0}`)
		pause(300)
		p.send(`{"type":"terminal.resize","cols":50,"rows":12}`)
	})
	see("a full screen", screen, "control", func(p *twin) { p.send(`{"type":"terminal.resize","cols":90,"rows":30}`) })
	see("a shell", shell, "control", func(p *twin) {
		request := 0
		for _, text := range []string{"echo 'é <&>'", "\\r", "printf '\\u001b[31mred'", "\\r"} {
			request++
			p.send(fmt.Sprintf(sideInput, request, text))
			pause(250)
		}
		for _, base := range []string{"up", "home", "end", "enter"} {
			request++
			p.send(fmt.Sprintf(sideKey, request, base, false))
			pause(250)
		}
		p.send(`{"type":"terminal.input-batch","request_id":90,"chunks":["echo a","; echo b","\r"]}`)
		pause(300)
		p.send(`{"type":"terminal.release"}`)
		p.until("")
	})
	w.read("Reader of a shell", shell, "lines=500&source=recent")
	w.read("Reader of lines", same(lines), "lines=30&source=recent-unwrapped")
	w.read("Reader of a full screen", same(screen), "lines=30&source=visible")

	// Two pages want the same terminal. Each program gets its own.
	holder := w.open("the first page", lines, "mode=control"+view)
	holder.until("terminal.frame")
	pause(300)
	refused := w.open("the second page is refused", lines, "mode=control"+view)
	refused.until("")
	refused.compare(false)
	taker := w.open("the second page takes over", lines, "mode=takeover"+view)
	taker.until("terminal.frame")
	holder.until("")
	pause(300)
	holder.compare(false)
	taker.compare(false)
	taker.leave()
	pause(300)
	w.clear()

	ends := func(what string, names [2][2]string, do func(names [2]string)) {
		p := w.open(what, names, "mode=control"+view)
		p.until("terminal.frame")
		pause(300)
		do(names[0])
		do(names[1])
		p.until("")
		p.passed(true)
		p.leave()
		w.homes(what + ": Home")
		w.clear()
	}
	ends("the program ends", shell, func(names [2]string) { w.ask("pane.send_text", object{"pane_id": names[0], "text": "exit\r"}) })
	ends("the pane is closed", screen, func(names [2]string) { w.ask("pane.close", object{"pane_id": names[0]}) })
	p := w.open("Herdr ends", lines, "mode=control"+view)
	p.until("terminal.frame")
	end(server)
	p.until("")
	p.compare(true)
	w.homes("Herdr ends: Home")
	server = w.startHerdr()
	w.homes("Herdr is back: Home")
}

// cost is what a program uses at the moment.
type cost struct {
	threads, files, children  int
	kilobytes, childKilobytes int
	ticks                     int
}

func costOf(pid int) (c cost) {
	number := func(pid int, name string) (n int) {
		data, _ := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
		for line := range strings.Lines(string(data)) {
			if rest, ok := strings.CutPrefix(line, name+":"); ok {
				fmt.Sscan(rest, &n)
			}
		}
		return n
	}
	c.threads, c.kilobytes = number(pid, "Threads"), number(pid, "VmRSS")
	files, _ := os.ReadDir(fmt.Sprintf("/proc/%d/fd", pid))
	c.files = len(files)
	tasks, _ := os.ReadDir(fmt.Sprintf("/proc/%d/task", pid))
	for _, task := range tasks {
		data, _ := os.ReadFile(fmt.Sprintf("/proc/%d/task/%s/children", pid, task.Name()))
		for _, child := range strings.Fields(string(data)) {
			var n int
			fmt.Sscan(child, &n)
			c.children++
			c.childKilobytes += number(n, "VmRSS")
		}
	}
	data, _ := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	_, rest, _ := strings.Cut(string(data), ") ")
	fields := strings.Fields(rest)
	var user, system int
	fmt.Sscan(fields[11], &user)
	fmt.Sscan(fields[12], &system)
	c.ticks = user + system
	return c
}

// TestSideRealCost doesn't compare, it measures.
func TestSideRealCost(t *testing.T) {
	w := newWorld(t, os.Getenv("SIDE_HERDR"))
	server := w.startHerdr()
	defer func() { end(server) }()
	const many = 20
	panes := [][2]string{}
	for range many + 1 {
		one := w.ask("workspace.create", object{"cwd": w.folder + "/home", "focus": false})
		panes = append(panes, [2]string{in(one, "root_pane", "pane_id"), in(one, "root_pane", "terminal_id")})
	}
	w.start()
	w.homes("Home")
	pids := [2]int{w.server.Process.Pid, w.program.Process.Pid}
	names := [2]string{"Go", "Blood"}
	before := [2]cost{costOf(pids[0]), costOf(pids[1])}
	pages := []*twin{}
	for _, pane := range panes[:many] {
		p := w.open("a page", [2][2]string{pane, pane}, "mode=observe&cols=80&rows=24")
		p.until("terminal.frame")
		pages = append(pages, p)
	}
	// Longer than typing counts as such.
	pause(11000)
	after := [2]cost{costOf(pids[0]), costOf(pids[1])}
	pause(10000)
	later := [2]cost{costOf(pids[0]), costOf(pids[1])}
	for index, name := range names {
		a, b := before[index], after[index]
		each := func(x, y int) float64 { return float64(y-x) / many }
		t.Logf("%s: a terminal costs %.2f threads, %.2f files, %.2f processes, %.0f KB here and %.0f KB in herdr; %d of them take %.2f%% of a processor when nothing happens (before: %d threads, %d files, %d KB)",
			name, each(a.threads, b.threads), each(a.files, b.files), each(a.children, b.children), each(a.kilobytes, b.kilobytes), each(a.childKilobytes, b.childKilobytes), many, float64(later[index].ticks-b.ticks)/10, a.threads, a.files, a.kilobytes)
	}
	for _, p := range pages {
		p.leave()
	}
	pause(1500)
	for index, name := range names {
		c := costOf(pids[index])
		t.Logf("%s: afterwards %d threads, %d files, %d processes", name, c.threads, c.files, c.children)
	}

	// How long until what is typed is on the page, one program after the other.
	pane := panes[many]
	for index, name := range names {
		p := w.open("typing", [2][2]string{pane, pane}, "mode=observe&cols=80&rows=24")
		_ = p
		p.leave()
		pause(1200)
		w.pages++
		number := fmt.Sprint(w.pages)
		var conn *websocket.Conn
		come := make(chan string, 1000)
		if index == 0 {
			var err error
			conn, _, err = websocket.DefaultDialer.Dial("ws://127.0.0.1:"+w.port+"/api/terminal?herdr=tui&"+query(pane, "mode=control&cols=80&rows=24"), http.Header{"Origin": {"http://127.0.0.1:" + w.port}})
			must(err)
			go func() {
				for {
					_, data, err := conn.ReadMessage()
					if err != nil {
						return
					}
					come <- string(data)
				}
			}()
		} else {
			w.order("open " + number + " " + query(pane, "mode=control&cols=80&rows=24"))
			go func() {
				for seen := 0; ; time.Sleep(50 * time.Microsecond) {
					w.mu.Lock()
					new := append([]string{}, w.seen[number][seen:]...)
					ended := w.ended[number]
					w.mu.Unlock()
					seen += len(new)
					for _, each := range new {
						come <- each
					}
					if ended {
						return
					}
				}
			}()
		}
		wait := func(text string) {
			for message := range come {
				if strings.Contains(message, text) {
					return
				}
			}
		}
		wait("terminal.frame")
		pause(500)
		press := func(n int) (done, shown time.Duration) {
			for len(come) > 0 {
				<-come
			}
			start := time.Now()
			message := fmt.Sprintf(sideInput, n+1, string(rune('a'+n%26)))
			if index == 0 {
				must(conn.WriteMessage(websocket.TextMessage, []byte(message)))
			} else {
				w.order("say " + number + " " + message)
			}
			frame, answer := false, false
			for message := range come {
				if strings.Contains(message, "input-forwarded") {
					answer, done = true, time.Since(start)
				}
				if strings.Contains(message, "terminal.frame") {
					frame, shown = true, time.Since(start)
				}
				if frame && answer {
					break
				}
			}
			return done, shown
		}
		dones, showns := []time.Duration{}, []time.Duration{}
		for n := range 60 {
			done, shown := press(n)
			dones, showns = append(dones, done), append(showns, shown)
			pause(20 + n%7)
		}
		slices.Sort(dones)
		slices.Sort(showns)
		pause(10500)
		done, shown := press(1)
		t.Logf("%s: typed input is on its way after %v (the slowest of 60: %v) and on the page after %v (%v); after a pause of ten seconds %v and %v", name, dones[30], dones[59], showns[30], showns[59], done, shown)
		if index == 0 {
			conn.Close()
		} else {
			w.order("leave " + number)
		}
		pause(500)
	}
}

// reads are the requests that keep Home current.
func (b *between) reads() (n int) {
	for _, line := range b.asked() {
		if strings.Contains(line, "session.snapshot") || strings.Contains(line, "events.subscribe") {
			n++
		}
	}
	return n
}

// A snapshot that can't be shown doesn't end the subscription: the next event
// may bring a better one. Silence and a reply that is too large do.
func TestSideRefused(t *testing.T) {
	w := standInWorld(t)
	refused := func(method, id string) string {
		if method == "session.snapshot" {
			snapshot := played("0.9.5", true)
			snapshot["focused_pane_id"] = "nobody"
			return snapshotReply(id, snapshot)
		}
		return good(method, id)
	}
	w.plays(good)
	w.both((*between).cut)
	w.homes("well")
	event := func(b *between) { b.say(`{"data":{},"event":"pane_updated"}` + "\n") }
	count := func(what string, do func()) {
		before := [2]int{w.goes.reads(), w.runs.reads()}
		do()
		pause(3200)
		w.same(what, fmt.Sprint(w.goes.reads()-before[0]), fmt.Sprint(w.runs.reads()-before[1]))
		w.homes(what)
	}
	count("refused after an event", func() { w.plays(refused); w.both(event) })
	count("well, but nothing told", func() { w.plays(good) })
	count("told", func() { w.both(event) })
	count("refused from the start", func() { w.plays(refused); w.both((*between).cut) })
	count("refused again", func() { w.both(event) })
	count("told again", func() { w.plays(good); w.both(event) })
	for _, method := range []string{"session.snapshot", "events.subscribe"} {
		w.plays(func(asked, id string) string {
			if asked == method {
				return "silent"
			}
			return good(asked, id)
		})
		w.both((*between).cut)
		pause(6800)
		w.homes("silent " + method)
		w.plays(good)
		pause(6500)
		w.homes("heard again")
	}
	large := strings.Repeat("x", 64<<20)
	for _, b := range []*between{w.goes, w.runs} {
		said := false
		b.mu.Lock()
		// Once is enough.
		b.answer = func(asked, id string) string {
			b.mu.Lock()
			defer b.mu.Unlock()
			if asked != "session.snapshot" {
				return good(asked, id)
			}
			if said {
				return "silent"
			}
			said = true
			return snapshotReply(id, object{"version": "0.9.5", "protocol": 22, "more": large})
		}
		b.mu.Unlock()
	}
	w.both((*between).cut)
	pause(4000)
	w.homes("too large")
}

// Without herdr on PATH, Home works and says that its terminals can't open.
func TestSideNoProgram(t *testing.T) {
	self, err := os.Executable()
	must(err)
	w := newWorld(t, self)
	must(os.Remove(w.folder + "/bin/herdr"))
	w.plays(good)
	w.start()
	w.homes("Home")
	w.mu.Lock()
	defer w.mu.Unlock()
	if !strings.Contains(w.home[1], `"can_open_terminals":false`) {
		t.Errorf("Home says that terminals can open: %.300s", w.home[1])
	}
}
