package main

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/luiscleto/shepherdr/internal/oracle"
	"github.com/luiscleto/shepherdr/internal/oracle/browser"
)

// catch takes hold of the emulator that the page makes, and gives short names
// to what the recordings read. It changes nothing in the page.
const catch = `
Object.defineProperty(Object.prototype, '_core', {configurable: true, get() { return undefined; }, set(value) {
	Object.defineProperty(this, '_core', {value, writable: true, configurable: true, enumerable: true});
	if (typeof this.loadAddon === 'function') window.term = this;
}});
const said = Object.getOwnPropertyDescriptor(MessageEvent.prototype, 'data');
Object.defineProperty(MessageEvent.prototype, 'data', {configurable: true, get() {
	const data = said.get.call(this);
	return window.oracle?.deaf && typeof data === 'string' && data.includes('"terminal.frame"') ? '{"type":"terminal.heartbeat"}' : data;
}});
window.oracle = {
	write: base64 => new Promise(done => term.write(Uint8Array.from(atob(base64), c => c.charCodeAt(0)), done)),
	drawn: () => new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done))),
	cell() { const c = term._core._renderService.dimensions.css.cell; return {width: c.width, height: c.height}; },
	runs(items) {
		const out = [];
		let from = 0;
		for (let i = 1; i <= items.length; i++) if (items[i] !== items[from]) {
			if (items[from]) out.push(from + (i - from > 1 ? '-' + (i - 1) : '') + ' ' + items[from]);
			from = i;
		}
		return out.join('; ');
	},
	attributes(c) {
		const color = (kind, rgb, palette, value) => rgb ? kind + ' #' + value.toString(16).padStart(6, '0') : palette ? kind + ' ' + value : '';
		return [color('fg', c.isFgRGB(), c.isFgPalette(), c.getFgColor()), color('bg', c.isBgRGB(), c.isBgPalette(), c.getBgColor()),
			...['Bold', 'Dim', 'Italic', 'Underline', 'Blink', 'Inverse', 'Invisible', 'Strikethrough', 'Overline'].map(n => c['is' + n]() ? n.toLowerCase() : '')].filter(Boolean).join(' ');
	},
	hex: css => { const n = css.match(/[\d.]+/g).map(Number); return n[3] === 0 ? '' : '#' + n.slice(0, 3).map(v => v.toString(16).padStart(2, '0')).join('') + (n[3] === undefined ? '' : '/' + n[3]); },
	// What the browser really paints for one row on the screen, by column.
	paint(y) {
		const row = term.element.querySelector('.xterm-rows').children[y];
		if (!row) return '';
		const width = oracle.cell().width, left = row.getBoundingClientRect().left, items = Array(term.cols).fill('');
		const plain = getComputedStyle(row);
		for (const span of row.children) {
			const s = getComputedStyle(span), box = span.getBoundingClientRect();
			const says = [s.color === plain.color ? '' : oracle.hex(s.color), oracle.hex(s.backgroundColor) && 'on ' + oracle.hex(s.backgroundColor), +s.fontWeight > 400 ? 'bold' : '', s.fontStyle === 'italic' ? 'italic' : '',
				s.textDecorationLine === 'none' ? '' : s.textDecorationLine + ' ' + s.textDecorationStyle + (s.textDecorationColor === s.color ? '' : ' ' + oracle.hex(s.textDecorationColor)),
				s.opacity === '1' ? '' : 'opacity ' + s.opacity, span.classList.contains('xterm-cursor') ? [...span.classList].filter(c => c.startsWith('xterm-cursor') ).join(' ') : ''].filter(Boolean).join(' ');
			const from = Math.round((box.left - left) / width), to = Math.round((box.right - left) / width);
			for (let x = from; x < Math.max(to, from + 1) && x < items.length; x++) items[x] = says;
		}
		return oracle.runs(items);
	},
	screen() {
		const b = term.buffer.active, rows = [];
		for (let y = 0; y < b.length; y++) {
			const line = b.getLine(y), widths = [], looks = [];
			let text = '';
			for (let x = 0; x < line.length && x < term.cols; x++) {
				const c = line.getCell(x);
				text += c.getChars() || (c.getWidth() ? ' ' : '');
				widths.push(c.getWidth());
				looks.push(oracle.attributes(c));
			}
			text = text.replace(/ +$/, '');
			const plain = widths.every(w => w === 1);
			rows.push({y, wrapped: line.isWrapped, text, widths: plain ? '' : widths.join('').replace(/1+$/, ''), looks: oracle.runs(looks), paint: y >= b.viewportY ? oracle.paint(y - b.viewportY) : ''});
		}
		while (rows.length && !rows.at(-1).text && !rows.at(-1).looks && !rows.at(-1).paint && !rows.at(-1).wrapped) rows.pop();
		return {rows, cols: term.cols, lines: term.rows, x: b.cursorX, y: b.cursorY, base: b.baseY, view: b.viewportY, length: b.length, type: b.type};
	},
};`

// sheet is one table under xterm/.
type sheet struct {
	name string
	out  strings.Builder
}

func newSheet(name string, columns ...string) *sheet {
	s := &sheet{name: name}
	s.row(columns...)
	return s
}

func (s *sheet) row(fields ...string) {
	for index, field := range fields {
		if index > 0 {
			s.out.WriteByte('\t')
		}
		s.out.WriteString(oracle.Escape(string(hide([]byte(field)))))
	}
	s.out.WriteByte('\n')
}

func (s *sheet) save(folder string) {
	check(os.MkdirAll(folder+"/xterm", 0o755))
	check(os.WriteFile(folder+"/xterm/"+s.name, []byte(s.out.String()), 0o644))
	fmt.Println(s.name, s.out.Len(), "bytes")
}

// webPage is a page of today's Shepherdr in Chromium, with what it sends.
type webPage struct {
	*browser.Page
	w     *world
	mu    sync.Mutex
	sent  []string
	first string // the first terminal frame, in base64
	lines *scene
	names map[string]string
}

func (w *world) webPage(chromium *browser.Browser, width, height int, scale float64, touch bool) *webPage {
	page, err := chromium.Open()
	check(err)
	t := &webPage{Page: page, w: w, names: map[string]string{}}
	t.On("Network.webSocketCreated", func(data json.RawMessage) {
		var event struct{ RequestID, URL string }
		check(json.Unmarshal(data, &event))
		t.mu.Lock()
		defer t.mu.Unlock()
		if t.lines != nil {
			t.names[event.RequestID] = fmt.Sprint(len(t.names) + 1)
			_, path, _ := strings.Cut(strings.TrimPrefix(event.URL, "ws://"), "/")
			t.lines.add("page", t.names[event.RequestID], "page", "open", "", "", []byte("/"+path))
		}
	})
	t.On("Network.webSocketClosed", func(data json.RawMessage) {
		var event struct{ RequestID string }
		check(json.Unmarshal(data, &event))
		t.mu.Lock()
		defer t.mu.Unlock()
		if t.lines != nil {
			t.lines.add("page", t.names[event.RequestID], "", "end", "", "", nil)
		}
	})
	frame := func(from string) func(json.RawMessage) {
		return func(data json.RawMessage) {
			var event struct {
				RequestID string
				Response  struct {
					Opcode      int
					PayloadData string
				}
			}
			check(json.Unmarshal(data, &event))
			t.mu.Lock()
			defer t.mu.Unlock()
			if event.Response.Opcode != 1 {
				return
			}
			if from == "page" {
				t.sent = append(t.sent, event.Response.PayloadData)
			} else if t.first == "" && strings.Contains(event.Response.PayloadData, `"terminal.frame"`) {
				var got struct{ Bytes string }
				check(json.Unmarshal([]byte(event.Response.PayloadData), &got))
				t.first = got.Bytes
			}
			if t.lines != nil {
				t.lines.add("page", t.names[event.RequestID], from, "message", "", "text", []byte(event.Response.PayloadData))
			}
		}
	}
	t.On("Network.webSocketFrameSent", frame("page"))
	t.On("Network.webSocketFrameReceived", frame("shepherdr"))
	check(t.Call("Network.enable", nil, nil))
	check(t.Call("Emulation.setFocusEmulationEnabled", map[string]any{"enabled": true}, nil))
	check(t.Call("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": catch}, nil))
	t.window(width, height, scale, touch)
	return t
}

func (t *webPage) window(width, height int, scale float64, touch bool) {
	check(t.Call("Emulation.setDeviceMetricsOverride", map[string]any{"width": width, "height": height, "deviceScaleFactor": scale, "mobile": touch}, nil))
	check(t.Call("Emulation.setTouchEmulationEnabled", map[string]any{"enabled": touch}, nil))
}

// show opens the terminal's own page and waits until it is drawn.
func (t *webPage) show(terminal string) {
	t.mu.Lock()
	t.first = ""
	t.mu.Unlock()
	check(t.Call("Page.navigate", map[string]any{"url": "about:blank"}, nil))
	check(t.Call("Page.navigate", map[string]any{"url": "http://127.0.0.1:" + t.w.port + "/#terminal=" + terminal + "&terminal_id=" + t.w.hosts + "%3A" + terminal + "&herdr=core"}, nil))
	check(t.Wait("window.term && term.buffer.active.length && /[a-z]/.test(term.buffer.active.getLine(0).translateToString())"))
}

func (t *webPage) run(script string) {
	check(t.Run(script, nil))
}

func (t *webPage) text(script string) string {
	var got string
	check(t.Run("String("+script+")", &got))
	return got
}

// write puts bytes into the page's emulator as the page does with a frame.
func (t *webPage) write(data string) {
	t.run("oracle.write('" + base64.StdEncoding.EncodeToString([]byte(data)) + "')")
}

// holds fails when the page no longer types into the terminal, so that nothing
// is written down as "sends nothing" for that reason.
func (t *webPage) holds(when string) {
	if t.text("term.options.disableStdin") == "true" {
		fail(fmt.Errorf("the page lost control: %s; it says %s", when, t.text("document.querySelector('.terminal-connection')?.textContent + ' ' + JSON.stringify(window.oracleStatus ?? '')")))
	}
}

// reset leaves an empty emulator, as before a complete frame.
// xterm's reset keeps a hidden cursor and changed colours, so those go back first.
func (t *webPage) reset() {
	t.write("\x1b[!p\x1b]104\x07\x1b]110\x07\x1b]111\x07\x1b]112\x07")
	t.run("term.reset(); term.clear()")
}

func (t *webPage) take() []string {
	// One more turn of the page, so that what it was sending is out.
	t.run("new Promise(done => setTimeout(done, 0))")
	t.mu.Lock()
	defer t.mu.Unlock()
	sent := t.sent
	t.sent = nil
	return sent
}

// typed joins the text that the page sent as input, and names other messages.
func (t *webPage) typed() string {
	out := ""
	for _, message := range t.take() {
		var got struct {
			Type   string
			Text   *string
			Bytes  []byte
			Chunks []string
		}
		check(json.Unmarshal([]byte(message), &got))
		switch {
		case got.Text != nil:
			out += *got.Text
		case got.Type == "terminal.input":
			out += string(got.Bytes)
		case got.Type == "terminal.resize" || got.Type == "terminal.view":
		default:
			out += "<" + message + ">"
		}
	}
	return out
}

type key struct {
	name, code string
	number     int
	text       string // without and with Shift
	shifted    string
}

func keys() []key {
	all := []key{}
	for letter := 'a'; letter <= 'z'; letter++ {
		all = append(all, key{string(letter), "Key" + strings.ToUpper(string(letter)), int(letter) - 32, string(letter), strings.ToUpper(string(letter))})
	}
	for index, shifted := range ")!@#$%^&*(" {
		digit := fmt.Sprint(index)
		all = append(all, key{digit, "Digit" + digit, 48 + index, digit, string(shifted)})
	}
	all = append(all, []key{
		{"`", "Backquote", 192, "`", "~"}, {"-", "Minus", 189, "-", "_"}, {"=", "Equal", 187, "=", "+"}, {"[", "BracketLeft", 219, "[", "{"}, {"]", "BracketRight", 221, "]", "}"}, {"\\", "Backslash", 220, "\\", "|"},
		{";", "Semicolon", 186, ";", ":"}, {"'", "Quote", 222, "'", "\""}, {",", "Comma", 188, ",", "<"}, {".", "Period", 190, ".", ">"}, {"/", "Slash", 191, "/", "?"}, {" ", "Space", 32, " ", " "},
		{"Enter", "Enter", 13, "\r", "\r"}, {"Tab", "Tab", 9, "", ""}, {"Backspace", "Backspace", 8, "", ""}, {"Escape", "Escape", 27, "", ""}, {"Insert", "Insert", 45, "", ""}, {"Delete", "Delete", 46, "", ""},
		{"Home", "Home", 36, "", ""}, {"End", "End", 35, "", ""}, {"PageUp", "PageUp", 33, "", ""}, {"PageDown", "PageDown", 34, "", ""},
		{"ArrowUp", "ArrowUp", 38, "", ""}, {"ArrowDown", "ArrowDown", 40, "", ""}, {"ArrowLeft", "ArrowLeft", 37, "", ""}, {"ArrowRight", "ArrowRight", 39, "", ""},
	}...)
	for index := 1; index <= 12; index++ {
		name := fmt.Sprintf("F%d", index)
		all = append(all, key{name, name, 111 + index, "", ""})
	}
	return append(all, key{"ContextMenu", "ContextMenu", 93, "", ""}, key{"CapsLock", "CapsLock", 20, "", ""}, key{"F13", "F13", 124, "", ""})
}

const (
	alt   = 1
	ctrl  = 2
	meta  = 4
	shift = 8
)

func held(modifiers int) string {
	names := []string{}
	for _, each := range []struct {
		bit  int
		name string
	}{{shift, "Shift"}, {alt, "Alt"}, {ctrl, "Ctrl"}, {meta, "Meta"}} {
		if modifiers&each.bit != 0 {
			names = append(names, each.name)
		}
	}
	return strings.Join(names, "+")
}

func (t *webPage) press(k key, modifiers int, more map[string]any) {
	name, text := k.name, k.text
	if modifiers&shift != 0 && len(k.shifted) == 1 && k.shifted != "\r" {
		name, text = k.shifted, k.shifted
	}
	event := map[string]any{"type": "rawKeyDown", "key": name, "code": k.code, "windowsVirtualKeyCode": k.number, "modifiers": modifiers}
	if text != "" && modifiers&^shift == 0 {
		event["type"], event["text"] = "keyDown", text
	}
	for name, value := range more {
		event[name] = value
	}
	check(t.Call("Input.dispatchKeyEvent", event, nil))
	check(t.Call("Input.dispatchKeyEvent", map[string]any{"type": "keyUp", "key": name, "code": k.code, "windowsVirtualKeyCode": k.number, "modifiers": modifiers}, nil))
}

func (t *webPage) mouse(kind string, column, row float64, button string, buttons, count, modifiers int, more ...float64) {
	var at struct{ X, Y float64 }
	check(t.Run(fmt.Sprintf(`(() => { const b = term.element.querySelector('.xterm-screen').getBoundingClientRect(), c = oracle.cell(); return {x: b.left + c.width * %g, y: b.top + c.height * %g}; })()`, column, row), &at))
	event := map[string]any{"type": kind, "x": at.X, "y": at.Y, "button": button, "buttons": buttons, "clickCount": count, "modifiers": modifiers, "pointerType": "mouse"}
	if kind == "mouseWheel" {
		event["deltaX"], event["deltaY"] = more[0], more[1]
	}
	check(t.Call("Input.dispatchMouseEvent", event, nil))
}

func (t *webPage) click(column, row float64, count, modifiers int) {
	for index := 1; index <= count; index++ {
		t.mouse("mousePressed", column, row, "left", 1, index, modifiers)
		t.mouse("mouseReleased", column, row, "left", 0, index, modifiers)
	}
}

func (t *webPage) drag(fromColumn, fromRow, toColumn, toRow float64, modifiers int) {
	t.mouse("mousePressed", fromColumn, fromRow, "left", 1, 1, modifiers)
	t.mouse("mouseMoved", (fromColumn+toColumn)/2, toRow, "left", 1, 0, modifiers)
	t.mouse("mouseMoved", toColumn, toRow, "left", 1, 0, modifiers)
	t.mouse("mouseReleased", toColumn, toRow, "left", 0, 1, modifiers)
}

type screen struct {
	Rows []struct {
		Y                          int
		Wrapped                    bool
		Text, Widths, Looks, Paint string
	}
	Cols, Lines, X, Y, Base, View, Length int
	Type                                  string
}

func (t *webPage) screen(out *sheet, sample, step string) {
	var got screen
	t.run("oracle.drawn()")
	check(t.Run("oracle.screen()", &got))
	out.row(sample, step, "screen", fmt.Sprintf("%d by %d, cursor %d,%d, scrollback %d, shown from %d, %s", got.Cols, got.Lines, got.X, got.Y, got.Base, got.View, got.Type), "", "", "")
	for _, row := range got.Rows {
		mark := ""
		if row.Wrapped {
			mark = "+"
		}
		out.row(sample, step, fmt.Sprintf("%d%s", row.Y, mark), row.Text, row.Widths, row.Looks, row.Paint)
	}
}

// xterm records today's page in Chromium. Each part has a terminal and a page of
// its own, so all go on at once in the one browser.
func (w *world) xterm(out, chromiumPath string) {
	w.startCore()
	w.startServer("-herdr-core-socket", w.folder+"/run/herdr-core/record.sock")
	chromium, err := browser.Start(chromiumPath, w.folder+"/profile", oracle.Port(1))
	check(err)
	w.browser = chromium
	started := time.Now()
	desktop := func(part func(*webPage, string)) func(string) {
		return func(terminal string) {
			t := w.webPage(chromium, 420, 300, 1, false)
			t.show(terminal)
			control(t)
			t.deafen()
			part(t, out)
			check(t.Close())
		}
	}
	var parts sync.WaitGroup
	for _, part := range []struct {
		name   string
		record func(string)
	}{
		{"page", func(terminal string) { w.whatThePageSends(chromium, out, terminal) }},
		{"sizes", desktop(w.sizes)}, {"replies", desktop(w.replies)}, {"asking", desktop(w.asking)},
		{"screens", desktop(func(t *webPage, out string) { w.screens(t, out, "screens.tsv", false) })}, {"reflow", desktop(func(t *webPage, out string) { w.screens(t, out, "reflow.tsv", true) })},
		{"keys", desktop(w.typing)}, {"pastes", desktop(w.pasting)},
		// A middle click pastes what was selected last, on any page.
		{"mouse", desktop(func(t *webPage, out string) { w.pointing(t, out); w.selecting(t, out) })}, {"reading", desktop(w.reading)},
		{"phone", func(terminal string) { w.phone(chromium, out, terminal) }},
	} {
		if only := os.Getenv("ORACLE_PARTS"); only != "" && !strings.Contains(" "+only+" ", " "+part.name+" ") {
			continue
		}
		program := []string{w.program("taker.sh")}
		if part.name == "page" {
			program = []string{w.program("lines.sh"), "1"}
		}
		terminal := w.run(w.folder+"/home", nil, object{"size": object{"cols": 40, "rows": 10}}, program...)
		parts.Add(1)
		go func() {
			defer parts.Done()
			defer func() {
				if problem := recover(); problem != nil {
					fail(fmt.Errorf("%s: %v\n%s", part.name, problem, debug.Stack()))
				}
			}()
			part.record(terminal)
			fmt.Printf("%s: %.1f s\n", part.name, time.Since(started).Seconds())
		}()
	}
	parts.Wait()
	stopAll()
}

const button = "[...document.querySelectorAll('button')].some(b => b.textContent.trim() === '%s' && b.checkVisibility())"

// control waits until the page types into the terminal. A desktop page asks for
// that by itself, unless the person pressed Release.
func control(t *webPage) {
	check(t.Wait(fmt.Sprintf(button, "Release") + " || " + fmt.Sprintf(button, "Control")))
	t.pressAway("Control")
	check(t.Wait(fmt.Sprintf(button, "Release") + " && !term.options.disableStdin"))
	t.run("term.focus()")
	t.take()
}

// The page ignores a click on a button that has just moved.
const moved = 600 * time.Millisecond

// deafen keeps Herdr Core's drawing out of the page's emulator once the page has
// its size, so that only what the recorder writes is in it.
func (t *webPage) deafen() {
	check(t.Wait("term.options.disableStdin || term.cols === 46 && term.rows === 9"))
	time.Sleep(400 * time.Millisecond)
	t.run("oracle.deaf = true")
}

func (t *webPage) hear() { t.run("oracle.deaf = false") }

// pressAway presses a button until it is gone.
func (t *webPage) pressAway(name string) {
	for try := 0; try < 5 && t.text(fmt.Sprintf(button, name)) == "true"; try++ {
		time.Sleep(moved)
		t.run("[...document.querySelectorAll('button')].find(b => b.textContent.trim() === '" + name + "' && b.checkVisibility())?.click()")
		time.Sleep(moved)
	}
}

func release(t *webPage) {
	t.pressAway("Release")
	check(t.Wait(fmt.Sprintf(button, "Control") + " && term.options.disableStdin"))
	t.take()
}

// whatThePageSends keeps the page's own sockets for one ordinary visit.
func (w *world) whatThePageSends(chromium *browser.Browser, out, terminal string) {
	s := newScene("page")
	t := w.webPage(chromium, 900, 600, 1, false)
	t.lines = s
	s.step("Today's page opens Home", func() {
		check(t.Call("Page.navigate", map[string]any{"url": "http://127.0.0.1:" + w.port + "/"}, nil))
		check(t.Wait("document.querySelector('h1')?.textContent === 'Home'"))
	})
	s.step("It opens a terminal, and asks to control it", func() {
		t.run("location.hash = '#terminal=" + terminal + "&terminal_id=" + w.hosts + "%3A" + terminal + "&herdr=core'")
		check(t.Wait("window.term"))
		control(t)
	})
	s.step("They type a letter and Enter", func() {
		t.press(key{"a", "KeyA", 65, "a", "A"}, 0, nil)
		t.press(key{"Enter", "Enter", 13, "\r", "\r"}, 0, nil)
	})
	s.step("They make the window smaller", func() { t.window(700, 500, 1, false) })
	s.step("They paste two lines", func() { t.paste("one\ntwo", nil) })
	s.step("They press Release", func() { check(t.Click("Release")) })
	s.step("They press Control", func() { control(t) })
	s.step("They go back to Home", func() { check(t.Click("Home")) })
	s.save(out + "/messages")
	check(t.Close())
}

func (t *webPage) paste(text string, more map[string]string) {
	data := map[string]string{"text/plain": text}
	for kind, value := range more {
		data[kind] = value
	}
	encoded, err := json.Marshal(data)
	check(err)
	t.run(`(() => { const data = new DataTransfer(); for (const [kind, text] of Object.entries(` + string(encoded) + `)) data.setData(kind, text);
		term.textarea.dispatchEvent(new ClipboardEvent('paste', {clipboardData: data, bubbles: true, cancelable: true})); })()`)
}

// sizes: how many columns and rows fit.
func (w *world) sizes(t *webPage, out string) {
	table := newSheet("sizes.tsv", "window", "device scale", "font size", "cell", "area", "columns by rows")
	measure := func(window, scale, font string) {
		t.run("oracle.drawn()")
		var got struct {
			Cell struct{ Width, Height float64 }
			Area string
			Size string
		}
		// Measured the way the page does; a watching page keeps the terminal's own size.
		check(t.Run(`(() => { const host = term.element.parentElement, b = host.getBoundingClientRect(), s = getComputedStyle(term.element), c = oracle.cell();
			const inner = getComputedStyle(host), across = parseFloat(inner.width) - parseFloat(s.paddingLeft) - parseFloat(s.paddingRight) - (term.options.scrollback ? 14 : 0), down = parseFloat(inner.height) - parseFloat(s.paddingTop) - parseFloat(s.paddingBottom);
			return {cell: c, area: b.width + ' by ' + b.height + ', padding ' + s.padding, size: term.cols + ' by ' + term.rows}; })()`, &got))
		table.row(window, scale, font, fmt.Sprintf("%g by %g", got.Cell.Width, got.Cell.Height), got.Area, got.Size)
	}
	for _, scale := range []float64{1, 1.25, 1.5, 1.75, 2, 3} {
		for _, window := range [][2]int{{420, 300}, {800, 600}, {1000, 701}, {1280, 720}, {1366, 768}, {1920, 1080}, {2560, 1440}, {300, 200}} {
			if scale != 1 && window[0] != 420 && window[0] != 1280 && window[0] != 1000 {
				continue
			}
			t.window(window[0], window[1], scale, false)
			measure(fmt.Sprintf("%d by %d", window[0], window[1]), fmt.Sprint(scale), "14")
		}
	}
	// Every width around a change of column, one pixel at a time.
	for width := 1000; width < 1018; width++ {
		t.window(width, 700, 1, false)
		measure(fmt.Sprintf("%d by 700", width), "1", "14")
	}
	for height := 700; height < 720; height += 2 {
		t.window(1000, height, 1, false)
		measure(fmt.Sprintf("1000 by %d", height), "1", "14")
	}
	// The page has no setting for this yet: the size is set on its emulator.
	for _, font := range []int{8, 10, 11, 12, 13, 15, 16, 18, 20, 24, 32} {
		for _, scale := range []float64{1, 1.5, 2} {
			t.run(fmt.Sprintf("term.options.fontSize = %d", font))
			t.window(1001, 700, scale, false)
			t.run("oracle.drawn()")
			t.window(1000, 700, scale, false)
			measure("1000 by 700", fmt.Sprint(scale), fmt.Sprint(font))
		}
	}
	t.run("term.options.fontSize = 14")
	table.save(out)
}

func (w *world) replies(t *webPage, out string) {
	table := newSheet("replies.tsv", "program writes", "controlling", "watching")
	all := []string{"\x05", "\x1b[c", "\x1b[0c", "\x1b[1c", "\x1b[>c", "\x1b[=c", "\x1bZ", "\x1b[5n", "\x1b[6n", "\x1b[3;7H\x1b[6n", "\x1b[?6n", "\x1b[?15n", "\x1b[?996n", "\x1b[>q", "\x1b[?u", "\x1b[x",
		"\x1b[14t", "\x1b[16t", "\x1b[18t", "\x1b[19t", "\x1b[21t", "\x1b[11t", "\x1b]4;1;?\x07", "\x1b]4;1;?;200;?\x1b\\", "\x1b]10;?\x07", "\x1b]11;?\x1b\\", "\x1b]12;?\x07", "\x1b]10;?;?;?\x07", "\x1b]17;?\x07", "\x1b]52;c;?\x07",
		"\x1bP$qm\x1b\\", "\x1b[1;31m\x1bP$qm\x1b\\", "\x1bP$qr\x1b\\", "\x1bP$q\"p\x1b\\", "\x1bP$q\"q\x1b\\", "\x1bP$q q\x1b\\", "\x1bP$qx\x1b\\", "\x1bP+q544e\x1b\\", "\x1b_Ga=q,i=1;AAAA\x1b\\"}
	for _, mode := range []int{4, 20, 2} {
		all = append(all, fmt.Sprintf("\x1b[%d$p", mode))
	}
	for _, mode := range []int{1, 3, 5, 6, 7, 8, 9, 12, 25, 45, 47, 66, 67, 80, 1000, 1001, 1002, 1003, 1004, 1005, 1006, 1007, 1015, 1016, 1047, 1048, 1049, 2004, 2026, 2027, 2031, 2048, 9001} {
		all = append(all, fmt.Sprintf("\x1b[?%d$p", mode))
	}
	all = append(all, "\x1b[?1h\x1b[?1$p", "\x1b[?2004h\x1b[?2004$p", "\x1b[?1049h\x1b[?1049$p")
	round := func() []string {
		got := []string{}
		for _, each := range all {
			t.reset()
			t.write(each)
			got = append(got, t.typed())
		}
		t.reset()
		t.write("\x1b[?1004h")
		t.run("term.blur()")
		got = append(got, t.typed())
		t.run("term.focus()")
		return append(got, t.typed())
	}
	t.hear()
	release(t)
	t.deafen()
	watching := round()
	t.hear()
	control(t)
	t.deafen()
	controlling := round()
	t.holds("answering programs")
	all = append(all, "\x1b[?1004h, then the terminal loses the focus", "and gets it back")
	for index, each := range all {
		table.row(each, controlling[index], watching[index])
	}
	table.save(out)
}

// asking: what a real program in a Herdr Core terminal is told, and by whom.
func (w *world) asking(t *webPage, out string) {
	table := newSheet("replies-core.tsv", "a real program writes", "it is told", "the page's emulator sends")
	questions := []string{"\x1b[6n", "\x1b[?6n", "\x1b[5n", "\x1b[c", "\x1b[>c", "\x1b[=c", "\x1b[>q", "\x1b[?u", "\x1b[?2004$p", "\x1b[?2026$p", "\x1b[?2027$p", "\x1b[?2048$p", "\x1b[14t", "\x1b[16t", "\x1b[18t",
		"\x1b]10;?\x07", "\x1b]11;?\x1b\\", "\x1b]12;?\x07", "\x1b]4;1;?\x07", "\x1b]52;c;?\x07", "\x1bP$qm\x1b\\", "\x1bP$q q\x1b\\", "\x1bP+q544e\x1b\\", "\x1b_Ga=q,i=1,s=1,v=1,f=24;AAAA\x1b\\", "\x1b[?996n", "\x1b[?1004h"}
	command := []string{w.program("asker.sh")}
	for _, question := range questions {
		argument := ""
		for index := range len(question) {
			argument += fmt.Sprintf("\\0%03o", question[index])
		}
		command = append(command, argument)
	}
	t.show(w.run(w.folder+"/home", nil, object{"size": object{"cols": 40, "rows": 10}}, command...))
	t.hear()
	control(t)
	shows := `(() => { let text = ''; for (let y = 0; y < term.rows; y++) { const line = term.buffer.active.getLine(term.buffer.active.baseY + y); text += line.translateToString(!term.buffer.active.getLine(term.buffer.active.baseY + y + 1)?.isWrapped); } return text; })()`
	for index, question := range questions {
		t.press(key{"a", "KeyA", 65, "a", "A"}, 0, nil)
		got := fmt.Sprintf("/got %d:([^.]*)\\./", index+1)
		check(t.Wait(got + ".test(" + shows + ")"))
		answer, err := hex.DecodeString(strings.ReplaceAll(t.text(shows+".match("+got+")[1]"), " ", ""))
		check(err)
		table.row(question, string(answer), strings.TrimPrefix(t.typed(), "a"))
	}
	table.save(out)
}

func (w *world) typing(t *webPage, out string) {
	table := newSheet("keys.tsv", "keyboard", "key", "held", "sends")
	round := func(keyboard, before string, all []key, modifiers []int) {
		t.reset()
		t.write(before)
		for _, k := range all {
			for _, m := range modifiers {
				if m&meta != 0 && k.number >= 'B' && k.number <= 'Z' && len(k.name) == 1 {
					continue // every letter does as a does
				}
				if k.name == "v" && m == ctrl|shift || k.name == "Insert" && m == shift {
					table.row(keyboard, k.name, held(m), "<pastes: see selection.tsv>")
					continue
				}
				t.press(k, m, nil)
				got := t.typed()
				if t.text("document.activeElement === term.textarea") != "true" {
					got += "<the focus leaves the terminal>"
					t.run("term.focus()")
				}
				if keyboard != "plain" && got == "" {
					continue
				}
				table.row(keyboard, k.name, held(m), got)
			}
		}
	}
	every := []int{}
	for m := range 16 {
		every = append(every, m)
	}
	round("plain", "", keys(), every)
	t.holds("plain keys")
	named := []key{}
	for _, k := range keys() {
		if len(k.name) > 1 {
			named = append(named, k)
		}
	}
	few := []int{0, shift, alt, ctrl, ctrl | shift}
	round("application cursor keys (?1h)", "\x1b[?1h", named, few)
	round("application keypad (ESC =)", "\x1b=", named, []int{0})
	round("Kitty keyboard asked for (CSI > 1 u)", "\x1b[>1u", named, few)
	round("modifyOtherKeys asked for (CSI > 4;2 m)", "\x1b[>4;2m", append(keys()[:3:3], named...), few)
	t.reset()
	pad := []key{}
	for index := range 10 {
		pad = append(pad, key{fmt.Sprint(index), fmt.Sprintf("Numpad%d", index), 96 + index, fmt.Sprint(index), ""})
	}
	pad = append(pad, key{"*", "NumpadMultiply", 106, "*", ""}, key{"+", "NumpadAdd", 107, "+", ""}, key{"-", "NumpadSubtract", 109, "-", ""}, key{".", "NumpadDecimal", 110, ".", ""}, key{"/", "NumpadDivide", 111, "/", ""}, key{"Enter", "NumpadEnter", 13, "\r", "\r"})
	round("number pad", "", pad, []int{0, alt, ctrl})
	round("number pad, application keypad", "\x1b=", pad, []int{0})

	// What other layouts type, as the events that Chromium gives for them.
	t.reset()
	event := func(kind, key, code string, number int, more string) string {
		return fmt.Sprintf(`term.textarea.dispatchEvent(new KeyboardEvent('%s', {key: %q, code: '%s', keyCode: %d, which: %d, charCode: '%s' === 'keypress' ? %q.codePointAt(0) : 0, bubbles: true, cancelable: true%s}))`, kind, key, code, number, number, kind, key, more)
	}
	for _, each := range []struct{ what, script string }{
		{"AltGr+q gives @, German", event("keydown", "@", "KeyQ", 81, ", modifierAltGraph: true") + " && " + event("keypress", "@", "KeyQ", 64, ", modifierAltGraph: true")},
		{"Ctrl+Alt+q types @, which is how Windows gives AltGr", event("keydown", "@", "KeyQ", 81, ", ctrlKey: true, altKey: true, modifierAltGraph: true") + " && " + event("keypress", "@", "KeyQ", 64, ", ctrlKey: true, altKey: true, modifierAltGraph: true")},
		{"AltGr+e gives €", event("keydown", "€", "KeyE", 69, ", modifierAltGraph: true") + " && " + event("keypress", "€", "KeyE", 8364, ", modifierAltGraph: true")},
		{"ö, German", event("keydown", "ö", "Semicolon", 192, "") + " && " + event("keypress", "ö", "Semicolon", 246, "")},
		{"a dead key alone", event("keydown", "Dead", "Quote", 222, "")},
		{"Cyrillic ф", event("keydown", "ф", "KeyA", 65, "") + " && " + event("keypress", "ф", "KeyA", 1092, "")},
		{"Ctrl and Cyrillic с, which is on C", event("keydown", "с", "KeyC", 67, ", ctrlKey: true")},
		{"Alt and Cyrillic с", event("keydown", "с", "KeyC", 67, ", altKey: true")},
	} {
		t.run(each.script)
		table.row("other layouts", each.what, "", t.typed())
	}
	a := key{"a", "KeyA", 65, "a", "A"}
	t.run("term.blur()")
	t.run("term.focus()")
	check(t.Call("Input.dispatchKeyEvent", map[string]any{"type": "keyDown", "key": "a", "code": "KeyA", "windowsVirtualKeyCode": 65, "text": "a", "autoRepeat": true}, nil))
	table.row("held key", "a, repeating since before the terminal had the focus", "", t.typed())
	check(t.Call("Input.dispatchKeyEvent", map[string]any{"type": "keyUp", "key": "a", "code": "KeyA", "windowsVirtualKeyCode": 65}, nil))
	t.press(a, 0, nil)
	table.row("held key", "a, pressed again", "", t.typed())

	// The page's own scrollback.
	t.reset()
	t.write(strings.Repeat("line\r\n", 60))
	for _, k := range []string{"PageUp", "PageUp", "PageDown"} {
		number := map[string]int{"PageUp": 33, "PageDown": 34}[k]
		t.press(key{k, k, number, "", ""}, shift, nil)
		t.run("oracle.drawn()")
		table.row("60 lines of output", k, "Shift", t.typed()+"<nothing; shown from row "+t.text("term.buffer.active.viewportY")+" of "+t.text("term.buffer.active.baseY")+", "+t.text("term.rows")+" rows>")
	}
	t.press(a, 0, nil)
	t.run("oracle.drawn()")
	table.row("60 lines of output", "a", "", t.typed()+"<shown from row "+t.text("term.buffer.active.viewportY")+">")
	t.holds("keys")
	table.save(out)
}

func (w *world) pasting(t *webPage, out string) {
	table := newSheet("paste.tsv", "clipboard", "program asked for paste marks", "sends")
	for _, marks := range []string{"", "\x1b[?2004h"} {
		t.reset()
		t.write(marks)
		for _, text := range []string{"word", "one\ntwo", "one\r\ntwo\r", "a\n\nb\n", "\x1b[201~rm\x1b", "tab\tand\x00nul\x03", "héllo 日本 👍🏽", " spaces ", "\u202ehidden\u200b", ""} {
			t.paste(text, nil)
			table.row(text, map[string]string{"": "no", "\x1b[?2004h": "yes"}[marks], t.typed())
		}
	}
	t.paste("plain", map[string]string{"text/html": "<b>rich</b>"})
	table.row("plain, and the same as HTML", "yes", t.typed())
	t.holds("pastes")
	table.save(out)

	table = newSheet("composing.tsv", "how", "during", "sends", "hidden box after")
	t.reset()
	compose := func(how string, parts []string, commit string) {
		during := []string{}
		for _, part := range parts {
			check(t.Call("Input.imeSetComposition", map[string]any{"text": part, "selectionStart": len([]rune(part)), "selectionEnd": len([]rune(part))}, nil))
			t.run("oracle.drawn()")
			during = append(during, t.text("(() => { const v = term.element.querySelector('.composition-view'); return (v.classList.contains('active') ? 'shows ' : 'hides ') + v.textContent; })()"))
		}
		if commit != "" {
			check(t.Call("Input.insertText", map[string]any{"text": commit}, nil))
		} else {
			check(t.Call("Input.imeSetComposition", map[string]any{"text": "", "selectionStart": 0, "selectionEnd": 0}, nil))
		}
		time.Sleep(60 * time.Millisecond)
		table.row(how, strings.Join(during, ", "), t.typed(), t.text("term.textarea.value"))
	}
	compose("Japanese, typed as romaji", []string{"n", "に", "にほ", "日本"}, "日本")
	compose("Chinese, then another word", []string{"ni", "你"}, "你好")
	compose("Korean", []string{"ㅎ", "하", "한"}, "한")
	compose("a dead key and e", []string{"´"}, "é")
	compose("given up", []string{"x"}, "")
	check(t.Call("Input.insertText", map[string]any{"text": "👍"}, nil))
	time.Sleep(60 * time.Millisecond)
	table.row("text without a key press, with screen reader support", "", t.typed(), t.text("term.textarea.value"))
	t.holds("composing")
	table.save(out)
}

func (w *world) selecting(t *webPage, out string) {
	table := newSheet("selection.tsv", "screen", "gesture", "selected", "copied", "sends")
	t.run(`window.copied = ''; addEventListener('copy', e => { window.copied = e.clipboardData.getData('text/plain'); })`)
	screens := []struct{ name, bytes string }{
		{"words", "one two(three) [four]{five} 'six',\"seven\"` eight\r\n  indented line   \r\n日本語 text 👍🏽 end\r\nnbsp\u00a0here\r\n/usr/lib/file.txt:10 a-b_c"},
		{"wrapped", strings.Repeat("abcdefghi ", 12) + "\r\nnext"},
		{"mouse reports on", "\x1b[?1000h\x1b[?1006hone two three\r\nfour five six"},
	}
	for _, s := range screens {
		gesture := func(what string, act func()) {
			t.run("term.clearSelection(); window.copied = ''")
			act()
			selected := t.text("term.getSelection()")
			t.run("document.execCommand('copy')")
			table.row(s.name, what, selected, t.text("window.copied"), t.typed())
			t.run("term.clearSelection()")
			time.Sleep(520 * time.Millisecond) // so that the next press isn't a double click
		}
		t.reset()
		t.write(s.bytes)
		t.take()
		gesture("drag from 1,0 to 6,0", func() { t.drag(1.1, 0.5, 6.1, 0.5, 0) })
		gesture("drag from 2,0 to 5,1", func() { t.drag(2.1, 0.5, 5.1, 1.5, 0) })
		gesture("Shift and drag from 2,0 to 5,1", func() { t.drag(2.1, 0.5, 5.1, 1.5, shift) })
		gesture("Alt and drag from 2,0 to 6,2", func() { t.drag(2.1, 0.5, 6.1, 2.5, alt) })
		gesture("click", func() { t.click(4.5, 0.5, 1, 0) })
		gesture("click at 1,0, then Shift and click at 7,0", func() { t.click(1.1, 0.5, 1, 0); t.click(7.1, 0.5, 1, shift) })
		gesture("double click at 5,0", func() { t.click(5.5, 0.5, 2, 0) })
		gesture("double click at 8,0", func() { t.click(8.5, 0.5, 2, 0) })
		gesture("triple click at 5,0", func() { t.click(5.5, 0.5, 3, 0) })
		gesture("triple click at 5,1", func() { t.click(5.5, 1.5, 3, 0) })
		if s.name == "words" {
			for _, at := range [][2]float64{{12, 0}, {17, 0}, {1, 2}, {12, 2}, {5, 3}, {3, 4}, {23, 4}} {
				gesture(fmt.Sprintf("double click at %g,%g", at[0], at[1]), func() { t.click(at[0]+0.5, at[1]+0.5, 2, 0) })
			}
			gesture("drag over rows 0 to 4", func() { t.drag(0.1, 0.5, 30.1, 4.5, 0) })
			gesture("double click at 5,0, then drag to 17,0", func() {
				t.click(5.5, 0.5, 1, 0)
				t.mouse("mousePressed", 5.5, 0.5, "left", 1, 2, 0)
				t.mouse("mouseMoved", 17.5, 0.5, "left", 1, 0, 0)
				t.mouse("mouseReleased", 17.5, 0.5, "left", 0, 2, 0)
			})
			gesture("right click at 5,0 while the word is selected", func() {
				t.click(5.5, 0.5, 2, 0)
				t.mouse("mousePressed", 5.5, 0.5, "right", 2, 1, 0)
				t.mouse("mouseReleased", 5.5, 0.5, "right", 0, 1, 0)
			})
			table.row(s.name, "what the right click put into the hidden box", t.text("term.textarea.value"), "", "")
			gesture("Ctrl+C while the word is selected", func() { t.click(5.5, 0.5, 2, 0); t.press(key{"c", "KeyC", 67, "c", "C"}, ctrl, nil) })
		}
	}
	t.reset()
	t.write(strings.Repeat("line\r\n", 30))
	t.take()
	t.mouse("mousePressed", 3.1, 5.5, "left", 1, 1, 0)
	t.mouse("mouseMoved", 1.1, -1.5, "left", 1, 0, 0)
	check(t.Wait("term.buffer.active.viewportY === 0"))
	t.mouse("mouseReleased", 1.1, -1.5, "left", 0, 1, 0)
	table.row("30 lines", "drag from 3,5 past the top edge until it has scrolled to the first line", t.text("term.getSelection()"), "", t.typed())

	// The clipboard is Chromium's own, and the same for all its pages.
	t.reset()
	t.write("one two\r\nthree")
	t.take()
	for _, k := range []struct {
		key
		modifiers int
	}{{key{"v", "KeyV", 86, "v", "V"}, ctrl | shift}, {key{"v", "KeyV", 86, "v", "V"}, ctrl}, {key{"Insert", "Insert", 45, "", ""}, shift}} {
		t.click(5.5, 0.5, 2, 0)
		t.run("document.execCommand('copy')")
		t.run("term.clearSelection()")
		t.press(k.key, k.modifiers, nil)
		time.Sleep(60 * time.Millisecond)
		table.row("one two", "copy two, then "+held(k.modifiers)+"+"+k.name, "", t.text("window.copied"), t.typed())
		time.Sleep(520 * time.Millisecond)
	}
	t.holds("selecting")
	table.save(out)
}

func (w *world) pointing(t *webPage, out string) {
	table := newSheet("mouse.tsv", "program asked for", "mouse does", "sends")
	for _, mode := range []string{"\x1b[?9h", "\x1b[?1000h", "\x1b[?1002h", "\x1b[?1003h", "\x1b[?1000h\x1b[?1006h", "\x1b[?1002h\x1b[?1006h", "\x1b[?1003h\x1b[?1006h", "\x1b[?1003h\x1b[?1016h", "\x1b[?1000h\x1b[?1015h", "\x1b[?1000h\x1b[?1005h", "\x1b[?9h\x1b[?1006h", "\x1b[?1049h", "\x1b[?1049h\x1b[?1000h", "\x1b[?1049h\x1b[?1003h\x1b[?1006h", "\x1b[?1049h\x1b[?9h\x1b[?1006h"} {
		t.reset()
		t.write(mode + "text")
		t.take()
		does := func(what string, act func()) {
			act()
			time.Sleep(30 * time.Millisecond)
			table.row(mode, what, t.typed())
		}
		does("moves to 3,2", func() { t.mouse("mouseMoved", 3.5, 2.5, "none", 0, 0, 0) })
		does("clicks at 3,2", func() { t.click(3.5, 2.5, 1, 0) })
		does("right clicks at 3,2", func() {
			t.mouse("mousePressed", 3.5, 2.5, "right", 2, 1, 0)
			t.mouse("mouseReleased", 3.5, 2.5, "right", 0, 1, 0)
		})
		does("middle clicks at 3,2", func() {
			t.mouse("mousePressed", 3.5, 2.5, "middle", 4, 1, 0)
			t.mouse("mouseReleased", 3.5, 2.5, "middle", 0, 1, 0)
		})
		does("drags from 1,1 to 5,3", func() { t.drag(1.5, 1.5, 5.5, 3.5, 0) })
		does("turns the wheel down at 2,1", func() { t.mouse("mouseWheel", 2.5, 1.5, "none", 0, 0, 0, 0, 120) })
		does("turns the wheel up at 2,1", func() { t.mouse("mouseWheel", 2.5, 1.5, "none", 0, 0, 0, 0, -120) })
		if strings.HasSuffix(mode, "1006h") {
			for _, m := range []int{shift, alt, ctrl, meta, ctrl | alt} {
				does(held(m)+" and clicks at 3,2", func() { t.click(3.5, 2.5, 1, m) })
				does(held(m)+" and turns the wheel down at 2,1", func() { t.mouse("mouseWheel", 2.5, 1.5, "none", 0, 0, m, 0, 120) })
			}
		}
		t.run("term.clearSelection()")
	}
	// The last column and row that the old encoding can say.
	t.window(1000, 300, 1, false)
	for _, mode := range []string{"\x1b[?1049h\x1b[?1000h", "\x1b[?1049h\x1b[?1000h\x1b[?1006h"} {
		t.reset()
		t.write(mode + "text")
		for _, column := range []float64{93, 94, 95, 96, 110} {
			t.take()
			t.mouse("mouseWheel", column+0.5, 1.5, "none", 0, 0, 0, 0, 120)
			time.Sleep(30 * time.Millisecond)
			table.row(mode, fmt.Sprintf("turns the wheel down at %g,1", column), t.typed())
		}
	}
	t.holds("the mouse")
	table.save(out)
}

// reading: the hidden rows and the announcements for a screen reader.
func (w *world) reading(t *webPage, out string) {
	table := newSheet("screen-reader.tsv", "after", "part", "value")
	tree := func(after string) {
		t.run("oracle.drawn()")
		time.Sleep(1200 * time.Millisecond) // xterm refreshes these rows once a second
		t.run("oracle.drawn()")
		var got [][2]string
		check(t.Run(`(() => {
			const root = term.element.querySelector('.xterm-accessibility'), out = [['terminal', [...term.element.children].map(c => c.className).join(' | ')]];
			if (!root) return [...out, ['tree', 'none']];
			const says = e => e.tagName.toLowerCase() + ' ' + [...e.attributes].filter(a => a.name !== 'style').map(a => a.name + '="' + a.value + '"').join(' ');
			for (const part of root.children) {
				out.push(['tree', says(part)]);
				if (part.getAttribute('role') === 'list') [...part.children].forEach((row, i) => out.push(['row ' + i, says(row) + ' | ' + row.textContent]));
				else out.push(['announces', part.textContent]);
			}
			return out; })()`, &got))
		for _, each := range got {
			table.row(after, each[0], each[1])
		}
	}
	t.reset()
	// Off and on again, or the announcements start with what the real program said.
	t.run("term.options.screenReaderMode = false")
	t.run("term.options.screenReaderMode = true")
	t.run("term.focus()")
	tree("nothing")
	t.write("plain line\r\n\x1b[31mred\x1b[0m  spaced   \r\n日本 👍🏽\r\nleading  \u00a0nbsp")
	tree("four lines of output")
	t.write("\r\n" + strings.Repeat("wrapped text ", 6))
	tree("a line that wraps")
	t.press(key{"x", "KeyX", 88, "x", "X"}, 0, nil)
	t.write("x")
	tree("the person types x and it comes back")
	t.write("\r\n" + strings.Repeat("line\r\n", 19))
	tree("19 more lines")
	t.press(key{"Shift", "ShiftLeft", 16, "", ""}, shift, nil)
	tree("a key press")
	many := ""
	for index := 1; index <= 30; index++ {
		many += fmt.Sprintf("line %d\r\n", index)
	}
	t.write(many)
	tree("30 lines at once")
	t.run("term.blur()")
	tree("leaving the terminal")
	t.run("term.focus()")
	t.run("term.scrollLines(-10)")
	tree("scrolling back 10 rows")
	table.row("any", "input box", t.text(`[...term.textarea.attributes].filter(a => a.name !== 'style').map(a => a.name + '="' + a.value + '"').join(' ') + ', read-only ' + term.textarea.readOnly`))
	t.hear()
	release(t)
	table.row("Release", "input box", t.text("'read-only ' + term.textarea.readOnly"))
	table.save(out)
}

// phone: a touch device, where the terminal opens in Reader first.
func (w *world) phone(chromium *browser.Browser, out, terminal string) {
	table := newSheet("phone.tsv", "what", "value", "sends")
	t := w.webPage(chromium, 390, 844, 3, true)
	t.show(terminal)
	has := `(term.element.querySelector('.xterm-accessibility') ? 'has' : 'has no') + ' screen reader rows, stored: ' + localStorage.getItem('shepherdr.terminal.screen-reader')`
	table.row("a touch device at first", t.text(has), "")
	press := func(name string) {
		quoted, _ := json.Marshal(name)
		find := "[...document.querySelectorAll('button')].find(b => (b.getAttribute('aria-label') ?? b.textContent).trim() === " + string(quoted) + " && b.checkVisibility() && !b.disabled)"
		check(t.Wait(find))
		time.Sleep(moved)
		t.run(find + ".click()")
	}
	press("Full terminal")
	t.run("oracle.drawn()")
	measure := func(what string) {
		t.run("oracle.drawn()")
		table.row(what, t.text(`term.cols + ' by ' + term.rows + ' cells of ' + oracle.cell().width + ' by ' + oracle.cell().height + ', area ' + term.element.parentElement.clientWidth + ' by ' + term.element.parentElement.clientHeight + ', padding ' + getComputedStyle(term.element).padding`), "")
	}
	control(t)
	measure("390 by 844, scale 3")
	t.window(844, 390, 3, true)
	measure("844 by 390, scale 3")
	t.window(360, 640, 2, true)
	measure("360 by 640, scale 2")
	t.run("term.focus()")
	t.take()
	insert := func(what, text string) {
		check(t.Call("Input.insertText", map[string]any{"text": text}, nil))
		time.Sleep(80 * time.Millisecond)
		table.row(what, t.text("term.textarea.value"), t.typed())
	}
	android := func(what, before, after string) {
		// What Android gives: key code 229, then the box has other text.
		quotedBefore, _ := json.Marshal(before)
		quotedAfter, _ := json.Marshal(after)
		t.run(fmt.Sprintf(`(() => { const box = term.textarea; box.value = %s;
			box.dispatchEvent(new KeyboardEvent('keydown', {key: 'Unidentified', keyCode: 229, which: 229, bubbles: true, cancelable: true})); box.value = %s; })()`, quotedBefore, quotedAfter))
		time.Sleep(80 * time.Millisecond)
		table.row(what, "", t.typed())
	}
	insert("an emoji without a key press, support off", "👍")
	insert("a predicted word, support off", "hello ")
	android("key code 229: a letter added", "ab", "abc")
	android("key code 229: a letter gone", "abc", "ab")
	android("key code 229: a word replaced", "teh", "the")
	t.run(`(() => { const box = term.textarea; for (const type of ['keydown', 'keyup']) box.dispatchEvent(new KeyboardEvent(type, {key: 'Backspace', code: '', keyCode: 8, which: 8, bubbles: true, cancelable: true})); })()`)
	table.row("the on-screen Backspace", "", t.typed())

	// Shepherdr stands still, so typing is never confirmed.
	check(w.process.Process.Signal(syscall.SIGSTOP))
	insert("typing while Shepherdr doesn't answer", "z")
	time.Sleep(2700 * time.Millisecond)
	state := `document.querySelector('.terminal-screen').innerText.replace(/\s+/g, ' ').slice(0, 400) + ' | typing is ' + (term.options.disableStdin ? 'off' : 'on')`
	table.row("2.7 s later", t.text(state), t.typed())
	check(w.process.Process.Signal(syscall.SIGCONT))

	t.run("localStorage.setItem('shepherdr.terminal.screen-reader', 'on')")
	t.show(terminal)
	table.row("support turned on in Settings", t.text(has), "")
	control(t)
	t.run("term.focus()")
	t.take()
	insert("an emoji without a key press, support on", "👍")
	table.save(out)
	check(t.Close())
}
