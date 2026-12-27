#!/usr/bin/env python3
"""Search in a terminal, from the button in its header: with a finger on a phone, 360 and 411 pixels
wide, and with a mouse on a computer, with both Herdrs. What is typed in the search stays there, what
it finds is in view, and closing it opens no keyboard. The keyboard is made up: the visible height
changes with the focus. A computer also looks for a regular expression. Also prints how far back the search
finds something.

    search.py ANY BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT HERDR CHROMIUM [PICTURES]

Uses two ports. NEW_FOLDER's path must be short. PICTURES is a folder for two pictures. A minute.
"""
import os, shutil, sys, traceback
from concurrent.futures import ThreadPoolExecutor

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *
from browser import Browser
from stand_in import Agent

PICTURES = sys.argv[8] if len(sys.argv) > 8 else ""
WHOLE, LEFT, ROWS = 796, 470, 300
PAGE = """(() => {
  const view = visualViewport; let height = %d; window.keyboard = (h) => { if (h !== height) { height = h; view.dispatchEvent(new Event("resize")); } };
  const typed = (e) => !!e?.matches?.("textarea, input[type=text], input:not([type])") && e.inputMode !== "none" && !e.readOnly;
  if (%s) {
    Object.defineProperty(view, "height", { get: () => height });
    addEventListener("focusin", (e) => { if (typed(e.target)) setTimeout(() => typed(document.activeElement) && keyboard(%d), 200); }, true);
    setInterval(() => typed(document.activeElement) || keyboard(%d), 200);
  }
  window.sent = []; const send = WebSocket.prototype.send;
  WebSocket.prototype.send = function (m) { const x = JSON.parse(m); if (!/resize|view/.test(x.type)) sent.push(m); send.call(this, m); };
})()"""
BAR, BOX = "document.querySelector('.bt-find')", "document.querySelector('.bt-find input')"
STATE = """(() => {
  const find = (s) => document.querySelector(s), box = (e) => e && (({ x, y, right, bottom }) => [x, y, right, bottom].map(Math.round))(e.getBoundingClientRect()), bar = find(".bt-find"), at = document.activeElement;
  const now = [...document.querySelectorAll(".bt-match.now")].find((e) => !e.hidden);
  return { open: !!bar && !bar.hidden, told: find(".terminal-search").getAttribute("aria-expanded"), focus: at === find(".bt-find input") ? "search" : at.matches(".bt-typing") ? "terminal" : at.className || at.localName,
    count: find(".bt-find output")?.value, bar: box(bar), now: box(now) ?? null, end: Math.min(box(find(".terminal-production-surface"))[3], visualViewport.height), height: visualViewport.height, top: box(find(".terminal-header"))[3], moved: find(".bt-stage")?.style.translate };
})()"""


class Page:
    def __init__(self, herdr, width, theme, agent, chromium):
        self.herdr, self.width, self.agent, self.theme, self.phone, self.wrong = herdr, width, agent, theme, width < 700, []
        self.name = f"{herdr}-{width}-{theme}"; self.tab = chromium.tab(phone=self.phone); self.js = self.tab.js; self.tab.size(width, WHOLE)
        self.where = f"#terminal={agent.address}&herdr={herdr}"

    def so(self, what, good, more=""):
        if not good: self.wrong.append(f"{what}: {more!r:.700}")

    def show(self, view="terminal"):
        self.tab.open("about:blank"); self.tab.open(f"{program.origin}/"); assert self.tab.until("document.body.innerText.includes('Engine')")
        self.js(f"localStorage.setItem('shepherdr.theme', '{self.theme}'); localStorage.setItem('shepherdr.terminal.view', '{view}')")
        self.tab.open("about:blank"); self.tab.open(f"{program.origin}/"); assert self.tab.until("document.body.innerText.includes('Engine')")
        self.js(PAGE % (WHOLE, "true" if self.phone else "false", LEFT, WHOLE)); self.js(f"location.hash = '{self.where}'")
        assert self.tab.until("!!document.querySelector('.bt-content') && document.body.innerText.includes('Controlling')"), self.tab.text(); time.sleep(1)

    def tap(self, words):
        """A tap or a click on the button with that name, where it is."""
        find = f"[...document.querySelectorAll('button')].find(e => e.offsetParent && (e.getAttribute('aria-label') || e.innerText.trim()) === '{words}')"
        assert self.tab.until(f"(e => e && !e.disabled)({find})", 6), (words, self.tab.text())
        self.at(*self.js(f"(r => [r.x + r.width / 2, r.y + r.height / 2])(({find}).getBoundingClientRect())")); time.sleep(0.7)

    def at(self, x, y):
        if self.phone:
            self.tab.call("Input.dispatchTouchEvent", type="touchStart", touchPoints=[{"x": x, "y": y}]); self.tab.call("Input.dispatchTouchEvent", type="touchEnd", touchPoints=[])
        else:
            for kind in ["mousePressed", "mouseReleased"]: self.tab.call("Input.dispatchMouseEvent", type=kind, x=x, y=y, button="left", clickCount=1)

    def key(self, key, code, held=0):
        for kind in ("rawKeyDown", "keyUp"): self.tab.call("Input.dispatchKeyEvent", type=kind, key=key, code=key, windowsVirtualKeyCode=code, modifiers=held)
        time.sleep(0.4)

    def state(self): return self.js(STATE)
    def typed(self): return self.agent.typed().replace("\x1b[I", "").replace("\x1b[O", "")

    def look_for(self, text):
        """Types into the box that has the focus, over what is in it."""
        self.js(f"{BOX}.select()"); self.tab.type(text); time.sleep(0.8)

    def in_view(self, what):
        s = self.state(); now, bar = s["now"], s["bar"]
        beside = now and (now[0] >= bar[2] or now[2] <= bar[0])
        self.so(f"{what}: what is found is in view", now and now[3] <= s["end"] + 1 and now[1] >= (s["top"] if beside else bar[3]) - 1, s)
        self.so(f"{what}: the whole bar is in view", s["top"] <= bar[1] and bar[3] <= s["end"] and bar[0] >= 0 and bar[2] <= self.width, s)
        return s

    def header(self):
        got = self.js("""(() => { const h = document.querySelector('.terminal-header'), s = document.querySelector('.terminal-search'), m = document.querySelector('.terminal-more'), t = document.querySelector('.terminal-title');
          const r = (e) => e.getBoundingClientRect(), next = [...h.querySelectorAll('button')].filter((e) => e.offsetParent && getComputedStyle(e).visibility === 'visible'), high = r(h).height, state = r(t.querySelector('.terminal-connection')).height;
          const all = { name: s.getAttribute('aria-label'), size: [r(s).width, r(s).height], order: next.map((e) => e.getAttribute('aria-label') || e.innerText), title: r(t).width, wide: document.documentElement.scrollWidth, gap: r(m).width ? r(m).left - r(s).right : 0 };
          s.style.display = 'none'; all.same = r(h).height === high; s.style.display = ''; return all; })()""")
        self.so("the header", got["name"] == "Search" and got["size"] == [44, 44] and got["order"][:2] == ["Home", "Search"] and got["same"] and got["wide"] <= self.width and got["title"] >= 120 and 0 <= got["gap"] <= 12, got)
        if self.phone: self.so("Search is beside More", got["order"][2].startswith("More"), got)
        return got

    def go_round(self, what, sends=False):
        """Opens it with the button, finds, steps, and closes it with the button."""
        before = self.typed(); self.js("sent.length = 0"); self.tap("Search"); s = self.state()
        self.so(f"{what}: it opens with its box ready", s["open"] and s["told"] == "true" and s["focus"] == "search", s)
        if self.phone: self.so(f"{what}: the keyboard opens", s["height"] == LEFT, s)
        self.look_for("needle"); s = self.in_view(what); first, whole = s["count"], int(s["count"].split("/")[1]); self.so(f"{what}: it finds all there is", (whole == 5 if self.herdr == "core" else whole in (1, 2)), s)
        for i in range(whole): self.tap(self.above); self.in_view(f"{what}, {i + 1} up")
        self.so(f"{what}: round to the first again", self.state()["count"] == first, self.state())
        if self.phone: self.so(f"{what}: the keyboard stays", self.state()["height"] == LEFT)
        self.so(f"{what}: nothing reaches the program", self.typed() == before and not self.js("sent"), (self.typed()[len(before):], self.js("sent")))
        self.tap("Search"); s = self.state(); self.so(f"{what}: it closes", not s["open"] and s["told"] == "false" and not s["moved"] and not s["now"], s)
        self.so(f"{what}: closing opens no keyboard" if self.phone else f"{what}: the terminal has the focus again", s["height"] == WHOLE and s["focus"] not in ("search", "terminal") if self.phone else s["focus"] == "terminal", s)
        self.so(f"{what}: still nothing reached the program", self.typed() == before, self.typed()[len(before):]); return whole

    def fill(self):
        """Many rows, with something to find in the first rows, in the middle, on the screen and in its last row."""
        self.agent.shell(f"{{ printf '\\033[2J\\033[3J\\033[H'; for i in $(/usr/bin/seq {ROWS}); do case $i in 2|3|{ROWS // 2}|{ROWS - 25}|{ROWS}) printf 'needle ';; esac; printf 'row %s\\r\\n' $i; done; printf 'ready '; }} >/dev/tty"); time.sleep(1.2)

    def far(self, count):
        """The oldest of `count` rows that the search finds, while they came and after opening the page again."""
        self.agent.shell(f"for i in $(/usr/bin/seq {count}); do printf 'old%s.\\r\\n' $i; done >/dev/tty", 30); time.sleep(2); said = []
        for when in ("while the page was open", "after opening it again"):
            if said: self.show(); time.sleep(1)
            self.tap("Search"); self.look_for("old"); found = self.state()["count"]; low, high = 1, count
            while low < high:
                middle = (low + high) // 2; self.js(f"(e => {{ e.value = 'old{middle}.'; e.dispatchEvent(new Event('input')); }})({BOX})"); time.sleep(0.12)
                if "/" in self.state()["count"]: high = middle
                else: low = middle + 1
            self.tap("Search"); said.append(f"{when}: {found}, the oldest is number {low} of {count}")
        return "; ".join(said)

    def leaves(self):
        """Back leaves the page, as with the message box, and the search is shut when the person comes back."""
        self.tap("Search"); self.look_for("needle"); self.js("history.back()"); self.so("Back goes Home", self.tab.until("!document.querySelector('.terminal-header') && document.body.innerText.includes('Sign-in is off')"), self.tab.text())
        self.js(f"location.hash = '{self.where}'"); assert self.tab.until("document.body.innerText.includes('Controlling') && !!document.querySelector('.bt-content')"); time.sleep(1); s = self.state(); self.so("and the search is shut after it", not s["open"] and s["told"] == "false", s)

    def on_a_phone(self):
        so = self.so; self.go_round("controlling")
        # The person shuts the keyboard and reads on: what was found stays where they can see it.
        self.tap("Search"); self.look_for("needle"); self.tap(self.above); was = self.state()["count"]; self.js(f"keyboard({WHOLE})"); time.sleep(1.2); s = self.in_view("without the keyboard"); so("it is the same one", s["count"] == was or self.herdr == "tui", s)
        # The first row of all has nothing above it, so the text moves down for it.
        self.js(f"{BOX}.focus()"); time.sleep(1); self.look_for("row"); self.tap(self.below); s = self.in_view("the first row"); so("the text moved down for it", s["moved"] and s["count"].startswith("1/"), s)
        self.tap("Close"); s = self.state(); so("its own Close does the same", not s["open"] and s["told"] == "false" and s["height"] == WHOLE, s)
        self.tap("Use touch as a mouse"); self.go_round("touch is a mouse"); self.tap("Use touch as a mouse"); self.js("document.activeElement.blur()"); time.sleep(1.2)
        self.tap("Msg, write a message"); self.tab.call("Input.insertText", text="half a message"); time.sleep(0.5); self.tap("Search"); self.look_for("needle"); self.in_view("over the message box"); self.tap("Search")
        so("the message is still there", self.js("document.querySelector('.reader-composer textarea').value") == "half a message"); self.tap("Close composer")
        self.tap("Release"); assert self.tab.until("document.body.innerText.includes('Observing')"); time.sleep(0.8); self.go_round("only watching"); time.sleep(0.6); self.tap("Control"); assert self.tab.until("document.body.innerText.includes('Controlling')"), self.tab.text()[:300]; time.sleep(0.8)
        self.tap("Search"); self.more("Reader"); so("Reader has no Search", not self.js("!!document.querySelector('.terminal-search').offsetParent")); self.more("Terminal"); s = self.state(); so("and it is shut after Reader", not s["open"] and s["told"] == "false", s)

    def more(self, words):
        if self.width <= 520: self.at(*self.js("(r => [r.x + 22, r.y + 22])(document.querySelector('.terminal-more').getBoundingClientRect())")); time.sleep(0.7)
        self.tap(words)

    def pattern(self):
        """A regular expression. What reads those comes only now, from beside the terminal's other files."""
        # `type` would send some of these signs as other keys.
        put = lambda text: (self.js(f"{BOX}.select()"), self.tab.call("Input.insertText", text=text), time.sleep(0.8))
        came = "performance.getEntriesByType('resource').filter(e => e.name.includes('/pattern.wasm')).length"; self.tap("Search"); self.look_for("needle"); before = self.js(came)
        self.tap("Regular expression"); put(r"^needle row \d+0\b"); s = self.in_view("a regular expression"); self.so("a regular expression finds, and what it needs comes once", before == 0 and s["count"] == ("2/2" if self.herdr == "core" else "1/1") and self.js(came) == 1, (before, s, self.js(came)))
        put("needle ("); s = self.state(); self.so("half a regular expression says so", s["count"] == "incomplete" and not s["now"], s)
        self.tap("Regular expression"); self.look_for("needle"); self.so("and without it the search is as before", "/" in self.state()["count"], self.state()); self.tap("Search")

    def on_a_computer(self):
        so = self.so; self.go_round("controlling"); self.key("F", 70, 10); s = self.state(); so("Ctrl+Shift+F opens it too, and the button knows", s["open"] and s["told"] == "true" and s["focus"] == "search", s)
        before = self.typed(); self.look_for("needle"); self.key("Enter", 13); s = self.in_view("Enter"); so("Enter goes up", s["count"].split("/")[0] == str(int(s["count"].split("/")[1]) - 1), s)
        self.key("Escape", 27); s = self.state(); so("Escape in the box closes it", not s["open"] and s["told"] == "false" and s["focus"] == "terminal", s); so("and doesn't reach the program", self.typed() == before, self.typed()[len(before):])
        self.tap("Search"); self.js("document.querySelector('.terminal-search').focus()"); self.key("Escape", 27); so("Escape on the button closes it", not self.state()["open"], self.state()); so("and doesn't reach the program", self.typed() == before, self.typed()[len(before):])
        self.pattern()
        # In the terminal every key is the program's, also with the search open.
        self.tap("Search"); self.js("document.querySelector('.bt-typing').focus()"); self.key("Escape", 27); self.tab.type("x"); time.sleep(0.6); so("Escape in the terminal is the program's", self.typed() == before + "\x1bx" and self.state()["open"], (self.typed()[len(before):], self.state())); self.tap("Search")
        self.tap("Release"); assert self.tab.until("document.body.innerText.includes('Observing')"); time.sleep(0.8); self.go_round("only watching")

    def go(self):
        try:
            self.show(); self.fill(); self.above, self.below = self.js("((e) => [e, e.nextElementSibling].map((b) => b.getAttribute('aria-label')))(document.querySelector('.bt-find .above'))"); self.head = self.header()
            if PICTURES: self.picture(); return self
            (self.on_a_phone if self.phone else self.on_a_computer)(); self.leaves(); self.reach = self.far(12000)
        except Exception: self.wrong.append(traceback.format_exc()[-1500:])
        self.so("no errors", not self.tab.thrown(), self.tab.thrown()[:1]); return self

    def picture(self):
        """Chromium draws no keyboard, so a phone's picture ends where it would begin."""
        self.agent.shell("{ printf '\\033[2J\\033[3J\\033[H'; /usr/bin/seq 60 | while read -r i; do printf 'test %s passed\\r\\n' $i; [ $((i %% 9)) = 0 ] && printf '\\033[31mwarning\\033[0m: the north lamp is not tested\\r\\n'; done; printf '$ '; } >/dev/tty".replace("%%", "%")); time.sleep(1)
        self.tap("Search"); self.look_for("warning"); self.tap(self.above)
        if self.phone: self.tab.size(self.width, LEFT); time.sleep(1)
        self.tab.shot(f"{PICTURES}/{'phone' if self.phone else 'computer'}-{self.theme}.png")


hc("server", "start"); herdr = start_tui(shutil.copy(sys.argv[6], f"{FOLDER}/bin/herdr")); browser = None
try:
    ways = [("core", 360, "light"), ("core", 1280, "bloodhound")] if PICTURES else [("core", 360, "light"), ("tui", 411, "bloodhound"), ("core", 1280, "bloodhound"), ("tui", 1280, "light")]
    agents = [Agent("blood", BLOOD, f"{h}{w}", h == "tui") for h, w, _ in ways]
    layout(space("one", "Engine", HERDR["HOME"], *(a.address for a, w in zip(agents, ways) if w[0] == "core"))); program = Program(BLOOD, "blood", PORT); time.sleep(1)
    browser = Browser(sys.argv[7], f"{FOLDER}/browser", PORT + 1); pages = [Page(*w, a, browser) for w, a in zip(ways, agents)]
    with ThreadPoolExecutor(4) as pool: pages = list(pool.map(Page.go, pages))
    for p in pages: check(p.name, not p.wrong, "\n  " + "\n  ".join(p.wrong)); print("     ", getattr(p, "head", ""), "\n     ", getattr(p, "reach", ""))
finally:
    if browser: browser.stop()
    for p in Program.every: p.stop()
    hc("server", "stop"); herdr.terminate(); herdr.wait(10)
print("failed:", failed or "nothing")
sys.exit(bool(failed))
