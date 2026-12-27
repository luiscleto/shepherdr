#!/usr/bin/env python3
"""Every button that can be tapped while a phone's keyboard is open: one tap is enough. In both
views of a terminal and on the pages and sheets with something to type in. The program in the terminal
asks to hear of the focus. The keyboard is made up: the visible height changes when the focus goes,
once before the click and once after it. Prints the taps that each button needs on both programs.

    keyboard.py GO_PROGRAM BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT CHROMIUM [PART...]

The parts are terminal, reader, sheets and tickets. Uses three ports. NEW_FOLDER's path must be short. About a minute.
"""
import os, sys, traceback
from concurrent.futures import ThreadPoolExecutor

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *
from browser import Browser
from stand_in import Agent, until

WHOLE, LEFT = 796, 470
PARTS = sys.argv[7:] or ["terminal", "reader", "sheets", "tickets"]
PAGE = """(() => {
  const view = visualViewport, click = HTMLInputElement.prototype.click; let height = %d;
  Object.defineProperty(view, "height", { get: () => height });
  const typed = (e) => !!e?.matches?.("textarea, input[type=text], input:not([type])"), to = (h) => { if (h !== height) { height = h; view.dispatchEvent(new Event("resize")); } };
  addEventListener("focusin", (e) => { if (typed(e.target)) setTimeout(() => typed(document.activeElement) && to(%d), 100); }, true);
  addEventListener("focusout", (e) => { if (!typed(e.relatedTarget)) %s; }, true);
  const send = WebSocket.prototype.send; window.keys = 0; WebSocket.prototype.send = function (m) { if (/"terminal.send-key"|"text":"\\\\[rn]"/.test(String(m))) keys++; send.call(this, m); };
  HTMLInputElement.prototype.click = function () { window.chosen = this; click.call(this); };
})()"""
LATER = {"before": f"to({WHOLE})", "after": f"setTimeout(() => typed(document.activeElement) || to({WHOLE}), 120)"}


# What the row's buttons are called: here, and on today's page.
MESSAGE, KEYS = {"go": "Message", "blood": "Msg, write a message"}, {"go": "Send keys", "blood": "Keys"}


class Phone:
    def __init__(self, name, order, program, agent, ticket):
        self.name, self.order, self.taps = name, order, {}
        self.program, self.agent, self.ticket = program, agent, ticket; self.tab = chromium.tab(phone=True); self.tab.size(411, WHOLE)

    def show(self, view, where, there):
        self.tab.open("about:blank"); self.tab.open(f"{self.program.origin}/"); self.tab.until("document.body.innerText.includes('Engine')")
        self.tab.js(f"localStorage.setItem('shepherdr.terminal.view', '{view}')"); self.tab.js(PAGE % (WHOLE, LEFT, LATER[self.order]))
        self.tab.js(f"location.hash = '{where}'"); assert self.tab.until(there), self.tab.text(); time.sleep(0.8)

    def finger(self, x, y):
        self.tab.call("Input.dispatchTouchEvent", type="touchStart", touchPoints=[{"x": x, "y": y}]); self.tab.call("Input.dispatchTouchEvent", type="touchEnd", touchPoints=[])

    def place(self, find, off=False):
        """The middle of what `find` is, brought into the part that the keyboard leaves."""
        assert self.tab.until(f"(e => e && ({'true' if off else '!e.disabled'}))({find})", 7), (find, self.tab.text())
        return self.tab.js(f"(e => {{ e.scrollIntoView({{ block: 'center', inline: 'center', behavior: 'instant' }}); const r = e.getBoundingClientRect(); return [r.x + r.width / 2, r.y + r.height / 2]; }})({find})")

    def tap(self, what, find, done, box=None):
        """Opens the keyboard, then taps until `done`."""
        for _ in range(2):
            if self.tab.js("visualViewport.height") == LEFT: break
            self.finger(*(self.place(box) if box else (200, 150))); time.sleep(1)
        assert self.tab.js("visualViewport.height") == LEFT, f"no keyboard for {what}"
        # Herdr Core holds a key for some seconds after typing, and the keys are off until it is pressed.
        self.place(find)
        self.taps[what] = 0
        for _ in range(3):
            self.finger(*self.place(find, off=True)); self.taps[what] += 1
            if self.tab.until(done, 1.2): break
            # A tap that missed may have closed the sheet that the button was in.
            if not self.tab.js(f"!!{find}"): self.taps[what] = "closed"; break
        else: self.taps[what] = "never"
        time.sleep(0.8)

    def attach(self):
        self.tab.call("Page.setInterceptFileChooserDialog", enabled=True); time.sleep(0.7); self.finger(*self.place(named("Attach files"))); time.sleep(0.7)
        self.finger(*self.place("[...document.querySelectorAll('.reader-file-menu button, .files-panel-row button')].filter(e => e.offsetParent)[1]")); assert self.tab.until("!!window.chosen")
        box = self.tab.call("Runtime.evaluate", expression="chosen")["result"]["objectId"]; self.tab.call("DOM.setFileInputFiles", files=[f"{FOLDER}/a.txt"], objectId=box); time.sleep(0.8)

    def a_terminal(self, view):
        shows = {"reader": "!!document.querySelector('.reader-composer')", "terminal": "!!document.querySelector('.terminal-full-mount .xterm-rows, .bt-content')"}[view]
        self.show(view, f"#terminal={self.agent.address}&herdr=core", f"{shows} && document.body.innerText.includes('Controlling')")
        inserts, box = "document.querySelector('.terminal-file-insertion, .files-panel:not([hidden])')", None
        if view == "reader" or self.name == "blood":
            # Only this program has the message box over the terminal too.
            box = "document.querySelector('.reader-composer textarea')"; self.finger(*self.place(named(MESSAGE[self.name]))); time.sleep(1); self.tab.type("hello")
            word = "Send" if view == "reader" else "Insert"; self.tap(f"{view}: {word}", named(f"{word} text"), f"!{box}.offsetParent"); time.sleep(0.5); self.finger(*self.place(named(MESSAGE[self.name]))); time.sleep(1)
            if view != "reader": self.tap(f"{view}: Close composer", named("Close composer"), f"!{box}.offsetParent", box); box = None
        if view == "terminal":
            self.attach(); self.tap(f"{view}: Insert files", named("Insert files"), f"!{inserts}"); self.tap(f"{view}: Attach files", named("Attach files"), f"!!{inserts}")
            self.tap(f"{view}: Cancel", named("Cancel file insertion" if self.name == "go" else "Close files"), f"!{inserts}")
        self.tap(f"{view}: Enter", named("Enter"), "keys === 1", box); self.tap(f"{view}: the agent's key", "document.querySelector('.terminal-agent-bar button:not(.agent-command)')", "keys === 2", box)
        self.tap(f"{view}: Keys", named(KEYS[self.name]), "!!document.querySelector('dialog[open]')", box); self.tab.js("document.querySelector('dialog[open]').close()"); time.sleep(0.8)
        self.tap(f"{view}: More", "document.querySelector('.terminal-more')", "document.querySelector('.terminal-more').getAttribute('aria-expanded') === 'true'", box); self.finger(*self.place("document.querySelector('.terminal-more')")); time.sleep(0.8)
        self.tap(f"{view}: Release", named("Release"), f"!{named('Release')}", box)

    def sheets(self):
        """Keys has a box for a character. The question about a link has none, and opens while the keyboard is there."""
        self.show("terminal", f"#terminal={self.agent.address}&herdr=core", "document.body.innerText.includes('Controlling')")
        # Herdr Core leaves the link out when it draws the screen for somebody new.
        self.agent.shell("printf '\\033]8;;https://tides.example/today\\007tides.example/today\\033]8;;\\007' >/dev/tty")
        link = "[...document.querySelectorAll('.xterm-rows > *, .bt-content *')].filter(e => e.innerText?.includes('tides.example')).pop()"; self.finger(200, 300); time.sleep(1)
        x, y = self.tab.js(f"(r => [r.x + 80, r.y + r.height / 2])({link}.getBoundingClientRect())"); 
        # A link is known only once a finger was there. This program's terminal asks in a bar of its own.
        asks = "!!document.querySelector('dialog[open], .bt-card:not([hidden])')"
        for _ in range(3):
            self.finger(x, y)
            if opened := self.tab.until(asks, 1): break
        assert opened, self.tab.text(); time.sleep(0.8)
        self.finger(*self.place(named("Cancel" if self.tab.js("!!document.querySelector('dialog[open]')") else "Copy"))); self.taps["link question: Cancel or Copy"] = 1 if self.tab.until(f"!({asks})", 1.2) else "never"; time.sleep(1.5)
        box = "document.querySelector('dialog[open] input')"
        for what, done in (("Shift", f"{named('Shift')}?.getAttribute('aria-pressed') === 'true'"), ("Close", "!document.querySelector('dialog[open]')")):
            if not self.tab.js("!!document.querySelector('dialog[open]')"): self.tab.js(f"{named(KEYS[self.name])}.click()"); time.sleep(0.8)
            self.finger(*self.place(named("Character"))); time.sleep(0.8)
            self.tap(f"Keys sheet: {what}", "[...document.querySelectorAll('dialog[open] button')].find(e => e.innerText.trim() === '×')" if what == "Close" else named(what), done, box)

    def tickets(self):
        self.show("reader", f"#ticket={self.ticket}", "document.body.innerText.includes('Which one?')")
        note, comment = ("[...document.querySelectorAll('textarea')].filter(e => e.offsetParent)" + n for n in ("[0]", ".pop()"))
        self.tap("ticket: a choice", "[...document.querySelectorAll('label, button')].find(e => e.offsetParent && e.innerText.includes('A. Day'))", "!!document.querySelector('[aria-checked=true], [aria-pressed=true], input:checked')", note)
        self.finger(*self.place(comment)); time.sleep(1); self.tab.type("ok")
        self.tap("ticket: Add comment", named("Add comment"), f"{comment}.value === ''", comment)
        self.finger(*self.place(note)); time.sleep(1); self.tab.type("ok")
        self.tap("ticket: Send", "[...document.querySelectorAll('button')].find(e => e.offsetParent && e.innerText.startsWith('Send to'))", "/is saved|answered/.test(document.body.innerText)", note)
        self.show("reader", "#tickets", f"!!{named('New ticket')}"); title = "[...document.querySelectorAll('input[type=text]')].filter(e => e.offsetParent)[0]"
        for what in ("Cancel", "Create ticket"):
            self.finger(*self.place(named("New ticket"))); assert self.tab.until(f"!!{title}"); time.sleep(0.8); self.finger(*self.place(title)); time.sleep(1); self.tab.type("ok")
            self.tap(f"New ticket: {what}", named(what), f"!{title}", title)


def named(words): return f"[...document.querySelectorAll('button')].find(e => e.offsetParent && (e.getAttribute('aria-label') || e.innerText.trim()) === '{words}')"


def way(phone):
    try:
        for part in PARTS:
            if part in ("sheets", "tickets"): getattr(phone, part)()
            else: phone.a_terminal(part)
    except Exception: phone.taps["the way goes to its end"] = traceback.format_exc()[-900:]
    phone.taps["errors"] = len(phone.tab.thrown()) or 1
    return phone.taps


open(f"{FOLDER}/a.txt", "w").write("one\n"); hc("server", "start"); chromium = None
try:
    ways, spaces = [], []
    for i, (name, path) in enumerate((("go", GO), ("blood", BLOOD))):
        program = Program(path, name, PORT + i)
        for order in LATER:
            a = Agent(name, path, order, False); a.shell("printf '\\033[?1004h\\033[?2004h' >/dev/tty"); spaces.append(space(name + order, "Engine", HERDR["HOME"], a.address))
            layout(*spaces); time.sleep(1.2)
            ways.append((name, order, program, a, int(re.search(r"\d+", a.ticket("ask --title 'Which one?' --body 'Some words.' --option 'A. Day' --option 'B. Night'"))[0])))
    chromium = Browser(sys.argv[6], f"{FOLDER}/chromium", PORT + 2); found = {}
    phones = [Phone(*w) for w in ways]
    with ThreadPoolExecutor(4) as pool:
        for phone, taps in zip(phones, pool.map(way, phones)): found[phone.name, phone.order] = taps
    print(f"{'':28}{'height before the click':>26}{'after it':>12}\n{'':28}{'go':>16}{'blood':>10}{'go':>6}{'blood':>6}")
    for what in dict.fromkeys(w for taps in found.values() for w in taps):
        a, b, c, d = (found[n, o].get(what, "-") for o in LATER for n in ("go", "blood")); print(f"{what:28}{a!s:>16}{b!s:>10}{c!s:>6}{d!s:>6}")
    for order in LATER: check(f"one tap is enough, with the height changing {order} the click", all(n == 1 for n in found["blood", order].values()), found["blood", order])
finally:
    if chromium: chromium.stop()
    for p in Program.every: p.stop()
    hc("server", "stop")
print("failed:", failed or "nothing")
sys.exit(bool(failed))
