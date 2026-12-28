#!/usr/bin/env python3
"""What page/bloodterm/view.js promises, on the whole page with a real Herdr Core: a double tap on a
link opens and copies nothing unread, every way to paste is marked, a key held since before types
nothing, a swipe turns nothing more after a key, Reader and back keeps its place, watching sends nothing, a terminal waits for its styles,
its files come ahead and may fail to, no size is told twice, and nothing keeps watching a page that was left. tmux control mode in output does
nothing, a cursor blinks unless a program says otherwise, and of two pages at one terminal the one that is
only open leaves its size alone. The fingers are Chromium's own touch events.

    terminal.py ANY BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT CHROMIUM

Uses two ports. NEW_FOLDER's path must be short. About a minute.
"""
import os, sys, traceback

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *
from browser import Browser
from stand_in import Agent

PAGE = """(() => {
  window.sizes = []; window.sent = []; window.opened = []; window.copied = []; window.watching = new Set();
  const send = WebSocket.prototype.send; WebSocket.prototype.send = function (m) { const x = JSON.parse(m); if (x.type === "terminal.resize") sizes.push([x.cols, x.rows]); else if (/input|scroll/.test(x.type)) sent.push(x); send.call(this, m); };
  window.open = (to) => { opened.push(to); return null; };
  Object.defineProperty(navigator, "clipboard", { value: { writeText: async (t) => { copied.push(t); }, readText: async () => "one\\ntwo" } });
  for (const name of ["ResizeObserver", "MutationObserver", "IntersectionObserver"]) window[name] = class extends window[name] {
    observe(...a) { watching.add(this); super.observe(...a); } disconnect() { watching.delete(this); super.disconnect(); } };
})()"""
CARD, TYPING, LINK = "document.querySelector('.bt-card')", "document.querySelector('.bt-typing')", "https://evil.example/login"
SHOWS = "document.body.innerText.includes('Controlling') && !!document.querySelector('.bt-content')"


class Visit:
    def __init__(self, phone):
        self.tab = chromium.tab(phone); self.name = "phone" if phone else "computer"; self.tab.size(411, 796) if phone else None
        self.tab.call("Page.addScriptToEvaluateOnNewDocument", source=PAGE); self.home()
        if phone: self.tab.js("localStorage.setItem('shepherdr.terminal.view', 'terminal')")

    def so(self, what, good, more=""): check(f"{self.name}: {what}", good, repr(more)[:500])
    def home(self): self.tab.open("about:blank"); self.tab.open(f"{program.origin}/"); assert self.tab.until("document.body.innerText.includes('Engine')"), self.tab.text()
    def to(self, hash): self.tab.js(f"location.hash = '{hash}'")
    def show(self): self.to(PLACE); assert self.tab.until(SHOWS), self.tab.text(); time.sleep(0.8)
    def touch(self, kind, *at): self.tab.call("Input.dispatchTouchEvent", type=kind, touchPoints=[{"x": at[0], "y": at[1]}] if at else [])
    def tap(self, x, y): self.touch("touchStart", x, y); self.touch("touchEnd")
    def middle(self, find): return self.tab.js(f"(r => [r.x + r.width / 2, r.y + r.height / 2])({find}.getBoundingClientRect())")
    def button(self, words): return self.middle(f"[...document.querySelectorAll('.bt-panel button')].find(e => e.offsetParent && e.textContent === '{words}')")
    def went(self): return self.tab.js("[opened.splice(0), copied.splice(0)]")
    def asks(self): return self.tab.js(f"!{CARD}.hidden")

    def got(self, do):
        """What reaches the program."""
        at = agent.at + ".typed"; before = os.path.getsize(at); do(); time.sleep(0.6)
        with open(at, "rb") as f: f.seek(before); return f.read().decode()

    def link(self, up):
        """A link over the whole row, `up` rows above the last. Gives where the row is."""
        if self.asks(): self.tap(200, 200)
        cols, rows = self.tab.js("sizes.at(-1)"); words = ("double tap " * 20)[:cols]
        agent.shell(f"printf '\\033[2J\\033[{rows - up};1H\\033]8;;{LINK}\\033\\\\{words}\\033]8;;\\033\\\\' >/dev/tty"); time.sleep(0.5)
        left, top, width, height = self.tab.js("(r => [r.x, r.y, r.width, r.height])(document.querySelector('.bt-pane').getBoundingClientRect())")
        rect = self.tab.js("(r => [r.y, r.height])([...document.querySelectorAll('.bt-content *')].filter(e => e.textContent.includes('double tap') && !e.children.length).pop().getBoundingClientRect())")
        return left + width, rect[0] + rect[1] / 2

    def links(self):
        wrong, asked = [], 0
        for up in range(4):
            right, y = self.link(up)
            for from_right in (9, 39, 69, 99, 129):
                for apart in (0.06, 0.18, 0.35):
                    if self.asks(): self.tap(200, 200); time.sleep(0.1)
                    self.tap(right - from_right, y); asked += self.asks(); time.sleep(apart); self.tap(right - from_right, y); time.sleep(0.05)
                    if (went := self.went()) != [[], []]: wrong.append((up, from_right, apart, went))
        self.so("the first tap asks", asked == 60, asked); self.so("a double tap opens and copies nothing", not wrong, wrong)
        # The finger came down too early, however late it leaves.
        right, y = self.link(0); self.tap(right - 90, y); time.sleep(0.15); self.touch("touchStart", right - 90, y); time.sleep(0.9); self.touch("touchEnd"); time.sleep(0.1); self.so("nor does a finger that came down at once and stays", self.went() == [[], []] and self.asks())
        for words, want in (("Open", [[LINK], []]), ("Copy", [[], [LINK]])):
            right, y = self.link(0); self.tap(100, y); time.sleep(0.8); self.so(f"the address shows before {words}", LINK in self.tab.js(f"{CARD}.innerText.replace(/\\n/g, '')"))
            self.tap(*self.button(words)); time.sleep(0.2); went = self.went(); self.so(f"one tap on {words} is enough", went == want and not self.asks(), went)

    def pastes(self):
        agent.shell("printf '\\033[2J\\033[Hsome words to hold\\033[?2004l' >/dev/tty"); time.sleep(0.4); want = "\x1b[200~one\rtwo\x1b[201~"
        data = "const d = new DataTransfer(); d.setData('text/plain', 'one\\ntwo');"; typed = lambda kind: f"{TYPING}.dispatchEvent(new InputEvent('beforeinput', {{ inputType: '{kind}', dataTransfer: d, bubbles: true, cancelable: true }}))"
        for what, act in (("a paste", f"{TYPING}.dispatchEvent(new ClipboardEvent('paste', {{ clipboardData: d, bubbles: true, cancelable: true }}))"), ("a paste by the keyboard", typed("insertFromPaste")), ("a drop", typed("insertFromDrop"))):
            came = self.got(lambda: self.tab.js(f"(() => {{ {data} {act}; }})()")); self.so(f"{what} is marked, though the program didn't ask", came == want, came)
        if not self.tab.phone: return
        x, y = self.middle("document.querySelector('.bt-content')"); top = self.tab.js("document.querySelector('.bt-pane').getBoundingClientRect().top"); self.touch("touchStart", 60, top + 14); time.sleep(0.7); self.touch("touchEnd"); time.sleep(0.3)
        came = self.got(lambda: self.tap(*self.button("Paste"))); self.so("the bar's Paste is marked", came == want, came)

    def slants(self):
        """Only where the page draws the letters itself, as here without a graphics card."""
        agent.shell("printf '\\033[2J\\033[H\\033[3mslanted\\033[0m' >/dev/tty"); time.sleep(0.4)
        came = self.tab.js("(() => { const e = [...document.querySelectorAll('.bt-content span')].find(x => x.textContent === 'slanted'), of = (x) => x && [getComputedStyle(x).fontStyle, getComputedStyle(x).fontSynthesisStyle]; return [of(e), of(document.body)]; })()")
        self.so("slanted letters are slanted, and only here", came == [["italic", "auto"], ["normal", "none"]], came)

    def keys(self):
        key = lambda kind, **more: self.tab.call("Input.dispatchKeyEvent", type=kind, key="a", code="KeyA", windowsVirtualKeyCode=65, **more); self.tab.js(f"{TYPING}.focus()")
        came = self.got(lambda: [key("keyDown", text="a", autoRepeat=True) for _ in range(3)]); self.so("a key held since before types nothing", came == "", came); key("keyUp")
        came = self.got(lambda: (key("keyDown", text="a"), key("keyDown", text="a", autoRepeat=True), key("keyUp"))); self.so("a key pressed here repeats", came == "aa", came)

    def swipes(self):
        """For a program that takes the mouse, or fills the screen and gets arrow keys. The text glides for about a second after the finger left."""
        js, turn = self.tab.js, re.compile(r"\x1b\[(?:<65;\d+;\d+M|B)"); box = "document.querySelector('.reader-composer textarea')"
        def fling(act=lambda: None):
            x, y = self.middle("document.querySelector('.bt-pane')"); self.touch("touchStart", x, y + 120)
            for i in range(1, 11): self.touch("touchMove", x, y + 120 - 25 * i); time.sleep(0.01)
            self.touch("touchEnd"); time.sleep(0.1); act(); time.sleep(0.8)
        letter = lambda: (js(f"{TYPING}.focus()"), self.tab.call("Input.insertText", text="q"))
        paste = lambda: js(f"(() => {{ const d = new DataTransfer(); d.setData('text/plain', 'x'); {TYPING}.dispatchEvent(new ClipboardEvent('paste', {{ clipboardData: d, bubbles: true, cancelable: true }})); }})()")
        acts = [("a key of the row", lambda: self.tab.press("Enter"), "\r"), ("a letter", letter, "q"), ("a paste", paste, "\x1b[200~x\x1b[201~"),
            ("a command of the row", lambda: self.tab.press("/clear"), "\x1b[200~/clear\x1b[201~"), ("a message", lambda: self.tab.press("Send"), "\x1b[200~/exit\x1b[201~\r")]
        for kind, modes in (("arrow keys", "[?1049h"), ("the mouse", "[?1000h\\033[?1006h")):
            agent.shell(f"printf '\\033{modes}' >/dev/tty"); time.sleep(0.4); whole = len(turn.findall(self.got(fling)))
            for what, act, sends in acts:
                if what == "a message": self.tab.press("Msg"); assert self.tab.until(f"!!{box}?.offsetParent"); js(f"{box}.focus()"); self.tab.call("Input.insertText", text="/exit"); time.sleep(0.4)
                came = self.got(lambda: fling(act)); before, _, after = came.partition(sends)
                self.so(f"{kind}: after a swipe, {what} is the last that a program gets", sends in came and after == "" and 0 < len(turn.findall(before)) < whole, (whole, came))
                if what == "a message" and js(f"!!{box}?.offsetParent"): self.tab.press("Msg"); time.sleep(0.4)
            again = len(turn.findall(self.got(fling))); self.so(f"{kind}: and the next swipe goes on as before", again >= whole * 0.8 > 0, (whole, again))
        agent.shell("printf '\\033[?1000l\\033[?1049l' >/dev/tty")

    def keeps_place(self):
        """In its own history, to Reader and back."""
        agent.shell("seq 300 | sed 's/^/row /; s/$/\\r/' >/dev/tty"); time.sleep(0.6); x, y = self.middle("document.querySelector('.bt-pane')")
        self.touch("touchStart", x, y - 120)
        for i in range(1, 11): self.touch("touchMove", x, y - 120 + 25 * i); time.sleep(0.01)
        self.touch("touchEnd"); time.sleep(1.5); at = "(p => [Math.round(p.scrollTop), Math.round(p.scrollHeight - p.clientHeight)])(document.querySelector('.bt-pane'))"; before = self.tab.js(at)
        for view in ("Reader", "Terminal"): self.tap(*self.middle("document.querySelector('.terminal-more')")); self.tab.press(view); time.sleep(0.8)
        came = self.tab.js(at); self.so("Reader and back leaves the terminal where it was", before[0] < before[1] - 100 and came == before, (before, came))

    def control_mode(self):
        self.tab.js(f"{TYPING}.focus()"); agent.shell("printf '\\033[2J\\033[Hone\\033]0;t\\033P1000p%%begin 1 2 1\\n\\007\\033[0m two' >/dev/tty"); time.sleep(0.6)
        seen = self.tab.js("[document.querySelector('.bt-content').textContent.trim(), !!document.querySelector('.bt-ask')?.checkVisibility(), document.activeElement.className]")
        came = self.got(lambda: self.tab.type("ok\r")); self.so("tmux control mode in output does nothing", "two" in seen[0] and seen[1:] == [False, "bt-typing"] and came == "ok\r", (seen, came))

    def cursor(self):
        """As it is on opening, and after each of these."""
        blinks = f"document.querySelector('.bt-cursor').getAnimations().length > 0"; self.tab.js(f"{TYPING}.focus()"); came = []
        for what, wants in (("", True), ("\\033[2 q", False), ("\\033[0 q", True), ("\\033[2 q\\033[!p", True), ("\\033[2 q\\033c", True)):
            agent.shell(f"printf '{what}' >/dev/tty"); time.sleep(0.4)
            if self.tab.js(blinks) != wants: came.append((what, wants))
        self.so("the cursor blinks, also after a program resets it", not came, came)
        # That also made Herdr Core forget the agent, and its keys took their row along.
        agent.says("idle"); time.sleep(1.5)

    def watches(self):
        self.tab.press("Release"); assert self.tab.until("document.body.innerText.includes('Observing')"), self.tab.text(); time.sleep(0.5); self.tab.js("sent.length = 0")
        agent.shell("printf '\\033[?1000h\\033[?1006h\\033[6n' >/dev/tty"); self.tab.js(f"{TYPING}.focus()"); self.tab.type("a\r"); self.tab.js(f"(() => {{ const d = new DataTransfer(); d.setData('text/plain', 'x'); {TYPING}.dispatchEvent(new ClipboardEvent('paste', {{ clipboardData: d, bubbles: true, cancelable: true }})); }})()")
        x, y = self.middle("document.querySelector('.bt-pane')")
        if self.tab.phone: self.tap(x, y); self.touch("touchStart", x, y); [self.touch("touchMove", x, y - 20 * i) for i in range(1, 8)]; self.touch("touchEnd")
        else: self.tab.call("Input.dispatchMouseEvent", type="mouseWheel", x=x, y=y, deltaX=0, deltaY=-200); [self.tab.call("Input.dispatchMouseEvent", type=k, x=x, y=y, button="left", clickCount=1) for k in ("mousePressed", "mouseReleased")]
        time.sleep(0.5); sent = self.tab.js("sent"); self.so("watching sends nothing", sent == [], sent); agent.shell("printf '\\033[?1000l\\033[?1006l' >/dev/tty")

    def leaves(self):
        counts = []
        for _ in range(3): self.show(); self.to(""); assert self.tab.until("document.body.innerText.includes('Engine')"); time.sleep(0.6); counts.append(self.tab.js("watching.size"))
        self.so("nothing goes on watching a page that was left", len(set(counts)) == 1, counts)

    def styles(self):
        """Another terminal opens while the first one's styles are still on their way."""
        self.home(); usual = self.sizes_of(); tab = self.tab; held = self.hold("*/bloodterm/terminal.css"); self.home(); self.to(PLACE); self.soon(held)
        self.to(""); time.sleep(0.3); self.to(PLACE); time.sleep(1); self.so("a terminal waits for its styles", held() and tab.js("sizes.length === 0 && !document.querySelector('.bt-content')"), (held(), tab.js("sizes")))
        for request in held(): tab.call("Fetch.continueRequest", requestId=request)
        assert tab.until(SHOWS), tab.text(); time.sleep(0.8); sizes = tab.js("sizes"); tab.call("Fetch.disable"); self.so("and then has its usual size", {tuple(s) for s in sizes} == usual, (sizes, usual))

    def hold(self, address):
        """Keeps what is at this address from coming. Gives what looks for those that wait."""
        self.tab.call("Fetch.enable", patterns=[{"urlPattern": address}]); self.tab.call("Network.setCacheDisabled", cacheDisabled=True); self.tab.events.clear()
        return lambda: [e["params"]["requestId"] for e in self.tab.events if e["method"] == "Fetch.requestPaused"]

    def soon(self, look):
        end = time.monotonic() + 8
        while not look() and time.monotonic() < end: self.tab.js("1"); time.sleep(0.05)
        return look()

    def ahead(self):
        tab = self.tab; came = "performance.getEntriesByType('resource').filter(e => e.name.includes('/bloodterm/')).length"
        self.home(); self.so("a terminal's files come ahead", tab.until(f"document.fonts.check('14px \"IBM Plex Mono\"') && {came} > 4"), tab.js(came)); before = tab.js(came)
        self.show(); self.so("and opening it asks for none of them again", tab.js(came) == before, (before, tab.js(came)))
        held = self.hold("*/bloodterm/*"); self.home(); self.soon(held)
        for request in held(): tab.call("Fetch.failRequest", requestId=request, errorReason="ConnectionFailed")
        time.sleep(0.5); self.so("if they fail to, nobody hears of it", "Engine" in tab.text() and not tab.thrown(), tab.text()); tab.call("Fetch.disable"); self.show(); self.so("and a terminal opens as usual", True)

    def one_size(self):
        self.home(); usual = self.sizes_of(); tab = self.tab; tab.js("sizes.length = 0; for (let i = 0; i < 3; i++) document.fonts.dispatchEvent(new Event('loadingdone'))"); time.sleep(0.5)
        self.so("the same size again isn't told", tab.js("sizes") == [], tab.js("sizes"))
        # The font is so late that the first text can't wait for it.
        held = self.hold("*.woff2"); self.home(); tab.js("sizes.length = 0"); self.to(PLACE); self.so("the first text doesn't wait for its font", self.soon(held) and tab.until(SHOWS), tab.text()); time.sleep(0.5)
        for request in held(): tab.call("Fetch.continueRequest", requestId=request)
        time.sleep(1); sizes = tab.js("sizes"); tab.call("Fetch.disable"); self.so("and a late font changes the size once at most", {tuple(sizes[-1])} == usual and len(sizes) <= 2 and len({tuple(s) for s in sizes}) == len(sizes), (sizes, usual))

    def sizes_of(self): self.tab.js("sizes.length = 0"); self.show(); return {tuple(s) for s in self.tab.js("sizes")}

    def go(self):
        try:
            self.show()
            if self.tab.phone: self.links()
            self.pastes(); self.slants(); self.keys(); (self.swipes(), self.keeps_place()) if self.tab.phone else None; self.control_mode(); self.cursor(); self.watches(); self.to(""); time.sleep(0.5); self.leaves(); self.styles(); self.ahead(); self.one_size()
        except Exception: self.so("the way goes to its end", False, traceback.format_exc()[-1500:])
        self.so("no errors", not self.tab.thrown(), self.tab.thrown()[:1])


def two_pages():
    """A wide page makes the terminal wider than a small one. That gets a scroll bar, which takes room from its rows."""
    small, wide = Visit(False), Visit(False); wide.tab.size(1700, 1000)
    for v in (small, wide): v.tab.call("Emulation.setFocusEmulationEnabled", enabled=True)
    # Rows are less than 20 pixels high, so at one of these heights the bar takes a whole row.
    for height in (692, 701):
        small.tab.size(800, height)
        for v in (small, wide): v.home(); v.show()
        small.tab.js("sizes.length = 0"); wide.tab.js(f"{TYPING}.focus()"); wide.tab.type("a"); time.sleep(0.5)
        # The others hear of a size with the next output.
        agent.shell("printf . >/dev/tty"); time.sleep(0.8)
        cols, rows = wide.tab.js("sizes.at(-1)"); has = agent.shell("stty size </dev/tty")[1].split(); asked = small.tab.js("sizes")
        check(f"{height} pixels: a page that is only open asks for no size", asked == [] and has == [str(rows), str(cols)] and small.tab.js("(p => p.scrollWidth > p.clientWidth && p.offsetHeight > p.clientHeight)(document.querySelector('.bt-pane'))"), repr((asked, has, cols, rows)))


hc("server", "start"); chromium = None
try:
    agent = Agent("blood", BLOOD, "one", False); layout(space("one", "Engine", HERDR["HOME"], agent.address)); program = Program(BLOOD, "blood", PORT); time.sleep(1); PLACE = f"#terminal={agent.address}&herdr=core"
    chromium = Browser(sys.argv[6], f"{FOLDER}/chromium", PORT + 1)
    for phone in (True, False): Visit(phone).go()
    two_pages()
finally:
    if chromium: chromium.stop()
    for p in Program.every: p.stop()
    hc("server", "stop")
print("failed:", failed or "nothing")
sys.exit(bool(failed))
