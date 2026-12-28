#!/usr/bin/env python3
"""The message box and the panel for files on a phone, over the terminal and in Reader, with both Herdrs: what reaches the
program, how the box grows, and that the terminal gets one new size for it. The fingers are Chromium's
own touch events. The keyboard is made up: the visible height changes with the focus. In Reader the
phone is also turned.

    message.py ANY BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT HERDR CHROMIUM [PICTURES]

Uses two ports. NEW_FOLDER's path must be short. PICTURES is a folder for pictures of the box, which
are then all it does. Half a minute.
"""
import os, shutil, sys, traceback
from concurrent.futures import ThreadPoolExecutor

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *
from browser import Browser
from stand_in import Agent, until

PICTURES = sys.argv[8] if len(sys.argv) > 8 else ""
WHOLE, LEFT = 796, 470
MESSAGE = "Msg, write a message"
PAGE = """(() => {
  const view = visualViewport; let height = %d;
  Object.defineProperty(view, "height", { get: () => height });
  const typed = (e) => !!e?.matches?.("textarea, input[type=text], input:not([type])") && e.inputMode !== "none", to = (h) => { if (h !== height) { height = h; view.dispatchEvent(new Event("resize")); } };
  addEventListener("focusin", (e) => { if (typed(e.target)) setTimeout(() => typed(document.activeElement) && to(%d), 200); }, true);
  addEventListener("focusout", (e) => { if (!typed(e.relatedTarget)) setTimeout(() => typed(document.activeElement) || to(%d), 200); }, true);
  window.turned = (h) => { height = h; };    // The window's new size, which comes next, says so.
  window.sizes = []; window.sent = []; window.taken = [];
  const send = WebSocket.prototype.send; WebSocket.prototype.send = function (m) { const x = JSON.parse(m); if (x.type === "terminal.resize") sizes.push([x.cols, x.rows].join("x")); else sent.push(x.type); send.call(this, m); };
  for (const name of ["touchstart", "touchmove", "touchend", "pointerdown", "mousedown", "click"]) addEventListener(name, (e) => { if (e.target.matches("textarea") && e.target.closest(".reader-composer") && e.defaultPrevented) taken.push(name); });
  const click = HTMLInputElement.prototype.click; HTMLInputElement.prototype.click = function () { window.chosen = this; click.call(this); };
})()""" % (WHOLE, LEFT, WHOLE)
BOX = "document.querySelector('.reader-composer textarea')"
# The terminal that shows, and its lines with text: where each starts and ends on the screen.
SHOWN = "[...document.querySelectorAll('.terminal-full-mount')].find(e => !e.hidden && !e.inert)"
LINES = f"""(() => {{ const w = document.createTreeWalker({SHOWN}, NodeFilter.SHOW_TEXT), r = document.createRange(), all = []; while (w.nextNode()) if (w.currentNode.data.trim() && w.currentNode.parentElement.getBoundingClientRect().height >= 2) {{ r.selectNode(w.currentNode); const b = r.getBoundingClientRect(); if (b.height) all.push([w.currentNode.data.trim(), b.top, b.bottom]); }} return all; }})()"""
LONG = "\n".join(f"Line {i} of a long message that goes on for more than one row." for i in range(1, 21))


def named(words): return f"[...document.querySelectorAll('button')].find(e => e.offsetParent && (e.getAttribute('aria-label') || e.innerText.trim()) === '{words}')"


class Phone:
    def __init__(self, herdr, view, theme, agent):
        self.name, self.herdr, self.view, self.agent, self.theme, self.wrong = f"{herdr}-{view}-{theme}", herdr, view, agent, theme, []; self.width = 411 if theme == "light" else 360; self.tab = chromium.tab(phone=True); self.tab.size(self.width, WHOLE)
        self.tab.open(f"{program.origin}/"); self.tab.until("document.body.innerText.includes('Engine')"); self.tab.js(f"localStorage.setItem('shepherdr.theme', '{theme}')")

    def is_so(self, what, good, more=""):
        if not good: self.wrong.append(f"{what}: {more!r:.900}")

    def show(self, view, agent=None):
        self.tab.open("about:blank"); self.tab.open(f"{program.origin}/"); self.tab.until("document.body.innerText.includes('Engine')")
        self.tab.js(f"localStorage.setItem('shepherdr.terminal.view', '{view}')"); self.tab.js(PAGE); self.tab.js(f"location.hash = '#terminal={(agent or self.agent).address}&herdr={self.herdr}'")
        there = {"reader": f"!!{BOX}", "terminal": f"!!{SHOWN}?.querySelector('.bt-content')"}[view]
        assert self.tab.until(f"{there} && document.body.innerText.includes('Controlling')"), self.tab.text(); time.sleep(1)

    def finger(self, x, y, *way):
        self.tab.call("Input.dispatchTouchEvent", type="touchStart", touchPoints=[{"x": x, "y": y}])
        for a, b in way: self.tab.call("Input.dispatchTouchEvent", type="touchMove", touchPoints=[{"x": a, "y": b}]); time.sleep(0.02)
        self.tab.call("Input.dispatchTouchEvent", type="touchEnd", touchPoints=[])

    def tap(self, find):
        find = find if "document" in find else named(find)
        assert self.tab.until(f"(e => e && !e.disabled)({find})", 6), (find, self.tab.text())
        self.finger(*self.tab.js(f"(e => {{ e.scrollIntoView({{ block: 'nearest', inline: 'nearest' }}); const r = e.getBoundingClientRect(); return [r.x + r.width / 2, r.y + r.height / 2]; }})({find})")); time.sleep(0.7)

    def write(self, text):
        """Opens the box with a finger and types into it."""
        if not self.tab.js(f"!!{BOX}.offsetParent"): self.tap(MESSAGE)
        assert self.tab.until(f"document.activeElement === {BOX}"), "the box has no focus"
        self.tab.call("Input.insertText", text=text); time.sleep(0.5)

    def add(self, *files, panel=False):
        time.sleep(0.5)    # The page passes over taps on what has just moved.
        self.tab.call("Page.setInterceptFileChooserDialog", enabled=True); self.tab.js("window.chosen = undefined")
        if not panel: self.tap("Add files"); time.sleep(0.5)
        self.tap("Choose files"); assert self.tab.until("!!window.chosen")
        box = self.tab.call("Runtime.evaluate", expression="chosen")["result"]["objectId"]; self.tab.call("DOM.setFileInputFiles", files=[f"{FOLDER}/{f}" for f in files], objectId=box); time.sleep(0.5)

    def got(self, what, agent=None):
        """What reaches the program while `what` is done, with short paths."""
        at = (agent or self.agent).at + ".typed"; before = os.path.getsize(at); what(); size, end = -1, time.time() + 10
        while size != (size := os.path.getsize(at)) or size == before and self.tab.js(f"!!{BOX}.value") and time.time() < end: time.sleep(0.5)
        with open(at, "rb") as f: f.seek(before); return re.sub(r"/[^\] ]*/| \(\d\)", "", f.read().decode().replace("\x1b[I", "").replace("\x1b[O", ""))

    def state(self): return self.tab.js(f"[!!{BOX}.offsetParent, {BOX}.value, document.querySelectorAll('.reader-composer .reader-file-chip').length]")

    def last_line(self):
        """The last line with text is whole above the box and below the header."""
        top, end = self.tab.js("[document.querySelector('.terminal-header').getBoundingClientRect().bottom, [...document.querySelectorAll('.reader-composer, .files-panel')].find(e => !e.hidden).getBoundingClientRect().top]")
        lines = self.tab.js(LINES); low = max(b for _, _, b in lines); return [(t, a, b) for t, a, b in lines if b == low and a >= top - 1 and b <= end + 1], (top, end, lines[-3:])

    def over_terminal(self, view):
        so, js = self.is_so, self.tab.js; self.lines(39, "row", "the end\\033[?2004h")
        self.show(view); so("the row begins with Msg", js("document.querySelector('.terminal-command-bar button').innerText") == "Msg")
        rows = js("sizes.at(-1)"); js("sizes.length = 0"); self.tap(MESSAGE); time.sleep(0.6)
        so("the box has the keyboard", js(f"document.activeElement === {BOX} && visualViewport.height") == LEFT); so("it has both buttons", js(f"!!{named('Insert text')} && !!{named('Send text')}"))
        so("one new size for the box and the keyboard", len(set(js("sizes")) - {rows}) == 1, js("sizes")); good, more = self.last_line(); so("the last line is there", good, more)
        js("sizes.length = 0; sent.length = 0"); heights = []
        for line in LONG.splitlines(): self.write(line + "\n"); heights.append(js(f"{BOX}.offsetHeight"))
        # Less than half where the terminal would keep no four lines.
        so("it grows, up to about half", heights[0] < heights[1] < heights[2] and LEFT * 0.4 <= heights[-1] <= LEFT / 2 and heights[-1] == heights[-3], heights); so("no other size while it grows", not js("sizes"), js("sizes"))
        good, more = self.last_line(); so("the last line is there with a long text", good, more)
        # A finger scrolls the text and puts the cursor. Nothing of the page takes that.
        x, y, h = js(f"(r => [r.x + 100, r.y, r.height])({BOX}.getBoundingClientRect())"); down = js(f"{BOX}.scrollTop"); self.finger(x, y + 60, *[(x, y + 60 + i * 12) for i in range(1, 11)]); time.sleep(0.6)
        so("a finger scrolls the text", js(f"{BOX}.scrollTop") < down - 60, (down, js(f"{BOX}.scrollTop"))); self.finger(x, y + h / 2); time.sleep(0.4)
        so("a tap puts the cursor", 0 < js(f"{BOX}.selectionStart") < len(LONG), js(f"{BOX}.selectionStart")); so("nothing was taken or sent", js("[taken, sent]") == [[], []], js("[taken, sent]"))
        # A slash command goes to the cursor, and the message stays.
        if self.agent.name != "shell": so("a command goes to the cursor", self.got(lambda: self.tap("/compact")) == "\x1b[200~/compact\x1b[201~", self.state()); so("the message stays", self.state() == [True, LONG + "\n", 0], self.state())
        if self.agent.name != "shell": so("a new line isn't Enter", (came := self.got(lambda: self.tap("[...document.querySelectorAll('button')].find(e => e.offsetParent && e.innerText.includes('new line'))"))) == "\n", came)
        # The other view has the same message, open, and only Send.
        self.tap("document.querySelector('.terminal-more')"); self.tap("Reader"); so("Reader has the same message", self.state() == [True, LONG + "\n", 0], self.state()); so("Reader has only Send", js(f"!{named('Insert text')} && !!{named('Send text')}"))
        self.tap("document.querySelector('.terminal-more')"); self.tap("Terminal"); so("and back", self.state() == [True, LONG + "\n", 0] and js(f"!!{named('Insert text')}"), self.state())
        want = "\x1b[200~" + (LONG + "\n").replace("\n", "\r") + "\x1b[201~"; came = self.got(lambda: self.tap("Insert text")); so("Insert goes to the cursor without Enter", came == want, came); so("then the box is empty and closed", self.state() == [False, "", 0], self.state())
        # The same as a paste into the terminal, whether the program asks for marks or not.
        for asks in ("l", "h"):
            self.agent.shell(f"printf '\\033[?2004{asks}' >/dev/tty"); time.sleep(0.5); self.write("one\ntwo"); a = self.got(lambda: self.tap("Insert text"))
            b = self.got(lambda: js(f"""(() => {{ const d = new DataTransfer(); d.setData("text/plain", "one\\ntwo"); {SHOWN}.querySelector("textarea, [contenteditable]").dispatchEvent(new ClipboardEvent("paste", {{ clipboardData: d, bubbles: true, cancelable: true }})); }})()"""))
            self.pastes[asks] = (a, b)
        self.write("now"); came = self.got(lambda: self.tap("Send text")); so("Send adds Enter", came == "\x1b[200~now\x1b[201~\r", came)
        # The first line of an otherwise empty terminal stays in view too.
        self.agent.shell("printf '\\033[2J\\033[Halone' >/dev/tty"); self.write(LONG); good, more = self.last_line(); so("a line at the top stays", good and good[0][0].startswith("alone"), more); js("sizes.length = 0")
        self.tap("Close composer"); time.sleep(0.6); so("closing keeps the message", self.state() == [False, LONG, 0], self.state()); so("and gives the terminal one new size", len(set(js("sizes"))) == 1, js("sizes"))

    def as_a_mouse(self):
        """Touch is a mouse for the program: only the box opens the keyboard."""
        so = self.is_so; self.tap("Use touch as a mouse"); time.sleep(0.5); height = lambda: self.tab.js("visualViewport.height"); self.finger(200, 200); time.sleep(0.6); so("the terminal opens no keyboard as a mouse", height() == WHOLE, height())
        self.write("with a mouse"); so("the box does", height() == LEFT, height()); came = self.got(lambda: self.tap("Insert text")); so("and inserts", came.endswith("\x1b[200~with a mouse\x1b[201~"), came); time.sleep(0.5); so("then the keyboard is shut", height() == WHOLE, height())

    def files(self, view):
        so = self.is_so; self.show(view); self.write("look\nhere"); self.add("a.txt", "b.txt"); so("two files wait", self.state() == [True, "look\nhere", 2], self.state())
        good, more = self.last_line(); so("the last line is there with files", good, more); came = self.got(lambda: self.tap("Insert text and files"))
        so("files and text go to the cursor", came == "\x1b[200~[User uploaded a.txt] [User uploaded b.txt] look\rhere\x1b[201~", came); so("the box is empty", self.state() == [False, "", 0], self.state())
        self.tap(MESSAGE); self.add("a.txt"); came = self.got(lambda: self.tap("Insert files")); so("files alone", came == "\x1b[200~[User uploaded a.txt] \x1b[201~", came)

    def panel(self, view):
        """Attach files has its own files. Those of the message stay with it."""
        so, js, tap = self.is_so, self.tab.js, lambda what: (time.sleep(0.5), self.tap(what)); self.show(view); row = js("[...document.querySelectorAll('.terminal-command-bar')].find(e => e.innerText.includes('Msg')).innerText + [...document.querySelectorAll('.terminal-command-bar button')].filter(e => e.offsetParent).slice(0, 3).map(e => e.getAttribute('aria-label') || e.innerText).join()")
        so("the row's order", row.endswith(f"{MESSAGE},Attach files,Use touch as a mouse"), row); files = lambda: js("[!document.querySelector('.files-panel').hidden, document.querySelectorAll('.files-panel .reader-file-chip').length]")
        rows = js("sizes.at(-1)"); js("sizes.length = 0"); tap("Attach files"); time.sleep(0.6); so("one new size for the panel", len(set(js("sizes")) - {rows}) == 1, js("sizes")); so("the panel is open and empty", files() == [True, 0] and js(f"{named('Insert files')}.disabled"))
        tap(MESSAGE); self.write("look"); self.add("a.txt"); tap("Attach files"); so("the panel closes the box", self.state() == [False, "look", 1] and files() == [True, 0], (self.state(), files()))
        js("sizes.length = 0"); self.add("b.txt", "b.txt", panel=True); so("files wait in the panel", files() == [True, 2] and self.state() == [False, "look", 1], (files(), self.state())); so("no other size for files", not js("sizes"), js("sizes")); good, more = self.last_line(); so("the last line is there over the panel", good, more)
        tap("Remove b.txt"); tap(MESSAGE); so("the box closes the panel", self.state() == [True, "look", 1] and files() == [False, 1], (self.state(), files())); tap("Attach files")
        came = self.got(lambda: tap("Insert files")); so("only the panel's file goes to the cursor", came == "\x1b[200~[User uploaded b.txt] \x1b[201~", came); so("the message stays, the panel is empty and closed", self.state() == [False, "look", 1] and files() == [False, 0], (self.state(), files()))
        tap("Attach files"); self.add("b.txt", panel=True); tap(MESSAGE); came = self.got(lambda: tap("Send text and files")); so("only the message's file goes with it", came == "\x1b[200~User uploaded files:\r- a.txt\r\rlook\x1b[201~\r", came); so("the panel keeps its own", self.state() == [False, "", 0] and files() == [False, 1], (self.state(), files()))

    def reader(self):
        so, js = self.is_so, self.tab.js; self.show("reader"); self.write(LONG); h = js(f"{BOX}.offsetHeight"); so("Reader's box grows as far", LEFT / 2 - 25 <= h <= LEFT / 2, h)
        end = js("(e => e.scrollHeight - e.scrollTop - e.clientHeight)(document.querySelector('.reader-scroll'))"); so("Reader stays at its end", end < 32, end)

    def turn(self):
        """A turned phone wraps long lines another way. Whoever reads further up stays there, and at the end too."""
        so, js = self.is_so, self.tab.js; self.agent.shell("for i in $(/usr/bin/seq 200); do printf 'row %s %s\\r\\n' $i 'with so many words that a phone held upright has no room for all of them in one line, nor in two'; done >/dev/tty"); self.show("reader")
        assert self.tab.until("document.querySelector('.reader-output').textContent.includes('row 200')"), self.tab.text()
        place = lambda: js("(s => { const top = s.getBoundingClientRect().top, row = [...s.querySelectorAll('.reader-line')].find(e => e.getBoundingClientRect().bottom > top + 4); return [Math.round(s.scrollHeight - s.scrollTop - s.clientHeight), Number(row?.textContent.match(/row (\\d+)/)?.[1] ?? 0)]; })(document.querySelector('.reader-scroll'))")
        for up in (0, 100, 300):
            js(f"(s => {{ s.scrollTop = s.scrollHeight - s.clientHeight - {up}; }})(document.querySelector('.reader-scroll'))"); time.sleep(0.3); places = [place()]
            for width, height in ((WHOLE, self.width), (self.width, WHOLE)): js(f"turned({height})"); self.tab.size(width, height); time.sleep(0.8); places.append(place())
            before, turned, back = places
            if up: so(f"{up} pixels up, a turned phone shows the same row", turned[0] >= 32 and abs(turned[1] - before[1]) <= 1 and back == before, places)
            else: so("at the end, a turned phone stays there", turned[0] == back[0] == 0, places)

    def in_a_shell(self):
        """A terminal without an agent has no paperclip, today neither."""
        so = self.is_so
        if self.herdr == "tui": tui("pane.release_agent", pane_id=self.agent.address, source="check", agent="claude"); time.sleep(1.5)
        else: self.agent.at += "-shell"; open(self.agent.at + ".typed", "w").close(); self.agent.address = ask("terminal.run", cwd=HERDR["HOME"], argv=["/bin/sh", "-c", f"/usr/bin/stty raw -echo; exec /usr/bin/cat >>{self.agent.at}.typed"], keep=True, no_notify=True, no_parent=True)["address"]
        self.show("terminal")
        self.write("ls"); so("a shell has no Add files or Attach files", not self.tab.js(f"!!{named('Add files')} || !!{named('Attach files')}")); came = self.got(lambda: self.tap("Insert text")); so("a shell gets text", came == "\x1b[200~ls\x1b[201~", came); self.search()

    def search(self):
        """A paste into the terminal's search stays there."""
        js = self.tab.js; js(f"{SHOWN}.querySelector('textarea').focus()"); self.tab.call("Input.dispatchKeyEvent", type="rawKeyDown", key="F", code="KeyF", windowsVirtualKeyCode=70, modifiers=10); time.sleep(0.5)
        self.is_so("the search opens", js("document.activeElement.matches('.bt-find input')")); kept = []
        came = self.got(lambda: kept.append(js("""(() => { const d = new DataTransfer(); d.setData("text/plain", "ls"); return document.activeElement.dispatchEvent(new ClipboardEvent("paste", { clipboardData: d, bubbles: true, cancelable: true })); })()""")))
        self.is_so("a paste into the search stays there", kept == [True] and came == "", (kept, came))

    def lines(self, count, text, last): self.agent.shell(f"{{ printf '\\033[2J\\033[H'; for i in $(/usr/bin/seq {count}); do printf '%s\\r\\n' \"{text} $i\"; done; printf '{last}'; }} >/dev/tty")

    def picture(self, name):
        """With the box in use. Chromium draws no keyboard, so the picture ends where it would begin."""
        if not self.tab.js(f"document.activeElement === {BOX}"): self.tap(BOX)
        time.sleep(0.6); self.tab.size(self.width, LEFT); time.sleep(0.8); self.tab.shot(f"{PICTURES}/{name}-{self.theme}.png"); self.tab.size(self.width, WHOLE); time.sleep(1)

    def pictures(self):
        self.lines(30, "The bridge is painted from the north side,", "> ")
        self.width = 360; self.tab.size(360, WHOLE)
        for view in ("terminal", "reader"):
            self.show(view); self.tap(MESSAGE); self.picture(f"{view}-empty"); self.write(LONG); self.picture(f"{view}-long")
            self.show(view); self.write("Please compare these two."); self.add("a.txt", "b.txt"); self.picture(f"{view}-two-files")
        self.show("terminal"); self.tap("Attach files"); self.add("a.txt", "b.txt", panel=True); self.tab.shot(f"{PICTURES}/panel-{self.theme}.png")

    def go(self):
        self.pastes = {}
        try:
            if PICTURES: self.pictures()
            else:
                self.over_terminal(self.view); self.files(self.view); self.panel(self.view)
                if self.theme == "light": self.as_a_mouse(); self.reader(); self.turn()
                else: self.in_a_shell()
        except Exception: self.wrong.append(traceback.format_exc()[-1500:])
        self.is_so("no errors", not self.tab.thrown(), self.tab.thrown()[:1]); return self


for f in ("a.txt", "b.txt"): open(f"{FOLDER}/{f}", "w").write("one\n")
hc("server", "start"); herdr = start_tui(shutil.copy(sys.argv[6], f"{FOLDER}/bin/herdr")); chromium = None
try:
    ways = [(h, "terminal", t) for h in (("core",) if PICTURES else ("core", "tui")) for t in ("light", "bloodhound")]
    agents = [Agent("blood", BLOOD, "".join(w), w[0] == "tui") for w in ways]
    layout(space("one", "Engine", HERDR["HOME"], *(a.address for a, w in zip(agents, ways) if w[0] == "core"))); program = Program(BLOOD, "blood", PORT); time.sleep(1)
    chromium = Browser(sys.argv[7], f"{FOLDER}/chromium", PORT + 1); phones = [Phone(*w, a) for w, a in zip(ways, agents)]
    with ThreadPoolExecutor(4) as pool: phones = list(pool.map(Phone.go, phones))
    for p in phones:
        check(p.name, not p.wrong, "\n  " + "\n  ".join(p.wrong))
        for asks, (a, b) in p.pastes.items(): check(f"{p.name}: Insert is what a paste is, {'asked for' if asks == 'h' else 'not asked for'}", a == b, f"{a!r} {b!r}")
finally:
    if chromium: chromium.stop()
    for p in Program.every: p.stop()
    hc("server", "stop"); herdr.terminate(); herdr.wait(10)
print("failed:", failed or "nothing")
sys.exit(bool(failed))
