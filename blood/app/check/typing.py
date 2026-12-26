#!/usr/bin/env python3
"""Typing into the terminal on a phone, with both Herdrs, on a fast and on a slow connection: nothing
around the terminal changes with a letter, nothing is unconfirmed as long as letters arrive, and a
key, a command or a message that is tapped right after letters arrives after them, once. What is typed
after a key comes behind it, or not at all if the key isn't confirmed. A key that the terminal can
make as a keyboard would doesn't wait for Herdr Core, whatever is held with it, and Enter with
something held never arrives as a plain one. A button that a keyboard presses sends its key once,
however long that is held.

    typing.py ANY PROGRAM HERDR_CORE NEW_FOLDER PORT HERDR CHROMIUM

Uses two ports. NEW_FOLDER's path must be short. About a minute. With today's program as PROGRAM it
shows that every letter switches the keys off there, and that a key tapped then is lost. It has no
message box over the terminal, so there each way ends early.
"""
import os, re, shutil, sys, traceback
from concurrent.futures import ThreadPoolExecutor

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *
from browser import Browser
from stand_in import Agent

# What is sent takes `late` ms longer, in order. `seen` has what changed outside the terminal.
PAGE = """(() => {
  window.late = 0; window.seen = []; window.off = [];
  const send = WebSocket.prototype.send; WebSocket.prototype.send = function (m) { late ? setTimeout(() => this.readyState === 1 && send.call(this, m), late) : send.call(this, m); };
  // While `deaf`, the page never hears what became of a key.
  const on = WebSocket.prototype.addEventListener; WebSocket.prototype.addEventListener = function (kind, f, o) { on.call(this, kind, kind === "message" ? (e) => { if (!(window.deaf && `${e.data}`.includes("terminal.key-result"))) f(e); } : f, o); };
  const since = new Map();
  window.watch = () => new MutationObserver((all) => { for (const m of all) {
    const e = m.target.nodeType === 1 ? m.target : m.target.parentElement; if (!e || e.closest(".terminal-full-mount")) continue;
    seen.push([m.type, m.attributeName ?? "", (e.getAttribute("aria-label") || e.className || e.tagName).slice(0, 40)].join(" "));
    if (m.attributeName === "disabled" && e.closest(".terminal-command-bar")) { if (e.disabled) since.set(e, performance.now()); else if (since.has(e)) { off.push(Math.round(performance.now() - since.get(e))); since.delete(e); } }
  } }).observe(document.body, { subtree: true, childList: true, characterData: true, attributes: true });
})()"""
TYPING, BOX = "document.querySelector('.terminal-full-mount textarea')", "document.querySelector('.reader-composer textarea')"


# How programs ask for keys, and what Ctrl+J, Ctrl+Enter, Shift+Enter and Alt+Enter are then.
MODES = {"no mode": ("", "\n", "\x1b[27;5;13~", "\x1b[27;2;13~", "\x1b\r"), "cursor keys": ("\\033[?1h", "\n", "\x1b[27;5;13~", "\x1b[27;2;13~", "\x1b\r"),
    **{f"Kitty's {n}": (f"\\033[>{n}u", "\x1b[106;5u", "\x1b[13;5u", "\x1b[13;2u", "\x1b[13;3u") for n in (1, 3, 7, 31)}, "modifyOtherKeys 1": ("\\033[>4;1m", "\n", "\x1b[27;5;13~", "\x1b[27;2;13~", "\x1b\r"),
    "modifyOtherKeys 2": ("\\033[>4;2m", "\x1b[27;5;106~", "\x1b[27;5;13~", "\x1b[27;2;13~", "\x1b[27;3;13~")}
PINNED = [{"base": "j", "ctrl": True}, {"base": "enter", "ctrl": True}, {"base": "enter", "shift": True}, {"base": "enter", "alt": True}]


class Phone:
    def __init__(self, herdr, late, agent, way="go"):
        self.way, self.name, self.herdr, self.late, self.agent, self.said = way, f"{herdr}, {'slow' if late else 'fast'}", herdr, late, agent, []; self.tab = chromium.tab(True); self.tab.size(411, 796)
        self.tab.call("Page.addScriptToEvaluateOnNewDocument", source=PAGE); self.tab.open(f"{program.origin}/"); assert self.tab.until("document.body.innerText.includes('Engine')")
        self.tab.js("localStorage.setItem('shepherdr.terminal.view', 'terminal')")
        # Herdr has to press this one, in a program without a mode.
        self.slow = ("Ctrl + Enter", "\x1b[27;5;13~") if herdr == "core" else ("Ctrl + c", "\x03")
        if way == "modes": self.tab.js(f"localStorage.setItem('shepherdr.terminal.shortcuts', {json.dumps(json.dumps(PINNED))})"); self.tab.call("Page.reload"); time.sleep(0.5); assert self.tab.until("document.body.innerText.includes('Engine')")
        self.tab.js(f"location.hash = '#terminal={agent.address}&herdr={herdr}'")
        assert self.tab.until(f"document.body.innerText.includes('Controlling') && !!{TYPING}"), self.tab.text(); time.sleep(1.2); self.tab.js(f"late = {late}; {TYPING}.focus()"); time.sleep(0.8)

    def so(self, what, good, more=""): self.said.append((f"{self.name}: {what}", good, repr(more)[:700]))
    def letters(self, text, gap=0.0):
        for c in text: self.tab.call("Input.insertText", text=c); time.sleep(gap)

    def got(self, what, want, seconds=7):
        """What reaches the program."""
        at = self.agent.at + ".typed"; before = os.path.getsize(at); what(); end = time.monotonic() + seconds; came = ""
        while came != want and time.monotonic() < end:
            time.sleep(0.05)
            with open(at, "rb") as f: f.seek(before); came = f.read().decode().replace("\x1b[I", "").replace("\x1b[O", "")
        time.sleep(0.3)
        with open(at, "rb") as f: f.seek(before); return f.read().decode().replace("\x1b[I", "").replace("\x1b[O", "")

    def then(self, what, button, want):
        """Letters, and at once a tap."""
        if self.herdr == "tui": want = re.sub("\x1b\\[20[01]~", "", want)    # It takes the marks off itself, unless the program asked.
        def do(): self.tab.js(f"{TYPING}.focus()"); self.letters("abcde"); self.tab.press(button)
        came = self.got(do, want); self.so(what, came == want, came); assert self.tab.until("!document.body.innerText.includes('Forwarding')", 7); time.sleep(0.7)

    def typed_on(self, button, key, lost=False):
        """Letters, a tap on a key, and letters again at once, without touching the terminal in between."""
        self.tab.js(f"{TYPING}.focus(); deaf = {str(lost).lower()}"); want = "abcde" + key + ("" if lost else "vwxyz"); when = []
        def do(): self.letters("abcde"); self.tab.press(button); when.append(time.monotonic()); self.letters("vwxyz", 0.05)
        came = self.got(do, want); took = time.monotonic() - when[0]; return came == want, took, came

    def rounds(self):
        """A hundred new lines between letters, then every kind of key and command between letters."""
        try:
            self.tab.js(f"{TYPING}.focus()"); time.sleep(3.2 if self.herdr == "core" else 0); line = "Ctrl + J"
            kinds = [(line, "\n"), ("Shift + Tab", "\x1b[Z"), ("Alt + P", "\x1bp"), ("/compact", "\x1b[200~/compact\x1b[201~" if self.herdr == "core" else "/compact"), ("Enter", "\r"), ("Ctrl + O", "\x0f"), ("↑", "\x1b[A"), ("→", "\x1b[C"), self.slow]
            for what, all in (("a hundred new lines", [(line, "\n")] * 100), ("every kind of key and command", kinds * 2)):
                want = "".join(f"{chr(97 + i % 26)}{i}{key}{i}." for i, (_, key) in enumerate(all))
                def do():
                    for i, (button, key) in enumerate(all):
                        self.letters(f"{chr(97 + i % 26)}{i}"); self.tab.press(button); self.letters(f"{i}.")
                        # A key that Herdr presses switches the others off until it is done.
                        if self.herdr == "tui" or button == self.slow[0]: self.tab.until("!document.body.innerText.includes('Forwarding')", 7)
                start = time.monotonic(); came = self.got(do, want); at = next((i for i, (a, b) in enumerate(zip(came, want)) if a != b), min(len(came), len(want)))
                self.so(f"{what} between letters: nothing lost, doubled or out of order", came == want, (at, came[max(0, at - 20):at + 40], want[max(0, at - 20):at + 40], round(time.monotonic() - start, 1)))
            self.so("and the keyboard stays open", self.tab.js(f"document.activeElement === {TYPING} && !{TYPING}.readOnly"))
        except Exception: self.so("the rounds go to their end", False, traceback.format_exc()[-900:])
        self.so("no errors in the rounds", not self.tab.thrown(), self.tab.thrown()[:1]); return self

    def hold(self, find, times=21):
        """A keyboard's Enter, held down on a button that has the focus."""
        self.tab.js(f"({find}).focus()"); key = dict(key="Enter", code="Enter", windowsVirtualKeyCode=13)
        for i in range(times): self.tab.call("Input.dispatchKeyEvent", type="keyDown", autoRepeat=i > 0, text="\r", **key); time.sleep(0.4 if i == 0 else 0.033)
        self.tab.call("Input.dispatchKeyEvent", type="keyUp", **key)

    def held(self):
        try:
            named = lambda words: f"[...document.querySelectorAll('.terminal-command-bar button')].find(b => b.textContent.startsWith({json.dumps(words)}))"
            compact = "\x1b[200~/compact\x1b[201~" if self.herdr == "core" else "/compact"
            for words, want in (("Ctrl + J", "\n"), ("Shift + Tab", "\x1b[Z"), ("Ctrl + c", "\x03"), ("Enter", "\r"), ("Esc", "\x1b"), ("↑", "\x1b[A"), ("/compact", compact)):
                came = self.got(lambda: (self.hold(named(words)), time.sleep(0.4)), want, 1.5); self.so(f"Enter held down on {words} sends it once", came == want, (len(came) / len(want), came[:60])); time.sleep(0.2)
                came = self.got(lambda: (self.hold(named(words), 1), time.sleep(0.2), self.hold(named(words), 1)), want * 2, 1.5); self.so(f"and two presses send it twice", came == want * 2, came[:60]); time.sleep(0.2)
            self.tab.press("Send keys"); time.sleep(0.5); send = "document.querySelector('.keys-send')"
            came = self.got(lambda: (self.hold(send), time.sleep(0.5)), "\x1b", 1.5); self.so("Enter held down on Send in the sheet sends the key once", came == "\x1b", (came[:60], self.tab.js("[document.activeElement?.textContent.slice(0, 40), document.querySelectorAll('dialog[open]').length]")))
            # The key takes longer than a double tap could, and the sheet is closed before it arrives.
            self.tab.js("late = 1500"); self.tab.press("Send keys"); time.sleep(0.5)
            def close_first(): self.tab.js("document.querySelector('.keys-send').click()"); time.sleep(0.2); self.tab.press("Close Send keys"); time.sleep(0.8); self.tab.press("Enter")
            came = self.got(close_first, "\x1b\r", 5); self.tab.js("late = 0"); self.so("the keys work after the sheet was closed on a key that hasn't arrived", came == "\x1b\r", came) if self.herdr == "core" else None
        except Exception: self.so("the presses go to their end", False, traceback.format_exc()[-900:])
        self.so("no errors in the presses", not self.tab.thrown(), self.tab.thrown()[:1]); return self

    def modes(self):
        """Enter with something held, in each way that a program can ask for keys, right after a letter and then typing on."""
        try:
            for mode, (ask_for, *keys) in MODES.items():
                self.agent.shell(f"printf '\\033[?1l\\033[<9u\\033[>4;0m{ask_for}' >/dev/tty"); time.sleep(0.4)
                for button, want in zip(("Ctrl + j", "Ctrl + Enter", "Shift + Enter", "Alt + Enter"), keys):
                    came = self.got(lambda: (self.letters("a"), self.tab.press(button), self.letters("z")), f"a{want}z"); self.so(f"{button} is itself with {mode}", came == f"a{want}z", came)
                    assert self.tab.until("!document.body.innerText.includes('Forwarding')", 7)
        except Exception: self.so("the modes go to their end", False, traceback.format_exc()[-900:])
        return self

    def composed(self, button, want):
        """A tap while the phone's keyboard is still composing a word."""
        self.tab.js(f"{TYPING}.focus()")
        def do(): self.tab.call("Input.imeSetComposition", text="word", selectionStart=4, selectionEnd=4); time.sleep(0.2); self.tab.press(button)
        came = self.got(do, want); self.so(f"a word that is still composed goes before {button}", came == want, came); assert self.tab.until("!document.body.innerText.includes('Forwarding')", 7); time.sleep(0.5)

    def go(self):
        try:
            # The first output after opening may still say "New output" in the status.
            self.letters("x"); time.sleep(1.2); self.tab.js("watch(), 0"); text = "sixtylettersinonegoandnobodystopstolookatanyofthemuntiltheend"[:60]
            came = self.got(lambda: self.letters(text, 0.06), text); self.so("sixty letters arrive, and nothing is unconfirmed", came == text and "could not be confirmed" not in self.tab.text(), came); time.sleep(0.5)
            seen, off = self.tab.js("[seen, off]"); kinds = {}
            for s in seen: kinds[s] = kinds.get(s, 0) + 1
            self.so("they change nothing around the terminal", not seen, (len(seen), "keys off for ms", sorted(off)[len(off) // 2:][:1], max(off, default=0), sorted(kinds.items(), key=lambda x: -x[1])[:8]))
            self.then("a key goes after the letters, once", "Enter", "abcde\r")
            self.then("so does a command of the agent's row", "/compact", "abcde\x1b[200~/compact\x1b[201~")
            good, took, came = self.typed_on("Enter", "\r"); self.so("letters typed after a plain key follow it", good, came)
            if self.herdr == "core": self.so("and the key didn't wait for Core", took < 1.5, took)
            assert self.tab.until("!document.body.innerText.includes('Forwarding')", 7); time.sleep(0.7)
            good, took, came = self.typed_on(*self.slow); self.so("letters typed after a key that Herdr presses follow it", good, came); assert self.tab.until("!document.body.innerText.includes('Forwarding')", 7); time.sleep(0.7)
            if self.herdr == "core": good, took, came = self.typed_on("Ctrl + J", "\n"); self.so("a new line doesn't wait for Core, and letters follow it", good and took < 1.5, (took, came)); time.sleep(0.5)
            # A second tap falls on a key that is off.
            self.tab.js(f"{TYPING}.focus()"); came = self.got(lambda: (self.letters("a"), self.tab.press(self.slow[0]), time.sleep(0.4 if self.herdr == "core" else 0.01), self.tab.press(self.slow[0]), time.sleep(0.4)), "a" + self.slow[1])
            self.so("two taps leave the focus in the terminal", self.tab.js(f"document.activeElement === {TYPING}"), came); assert self.tab.until("!document.body.innerText.includes('Forwarding')", 7); time.sleep(0.5)
            self.composed("Enter", "word\r"); self.composed("Ctrl + c", "word\x03"); self.composed("Ctrl + J", "word\n"); self.composed("/compact", "word/compact" if self.herdr == "tui" else "word\x1b[200~/compact\x1b[201~")
            if self.tab.js(f"!!{BOX}"):
                self.tab.press("Message"); time.sleep(0.8); self.tab.call("Input.insertText", text="note"); time.sleep(0.3); self.then("so does a message", "Insert text", "abcde\x1b[200~note\x1b[201~")
            good, took, came = self.typed_on(*self.slow, True); said = "Could not confirm the key. Check the terminal before sending again. What you typed after it was not sent."
            told = self.tab.until(f"document.body.innerText.includes({json.dumps(said)})", 8); time.sleep(0.5); self.so("nothing goes out after a key that isn't confirmed, and the page says so", good and told, (came, self.tab.text()[-300:]))
        except Exception: self.so("the way goes to its end", False, traceback.format_exc()[-900:])
        self.so("no errors", not self.tab.thrown(), self.tab.thrown()[:1]); return self


hc("server", "start"); herdr = start_tui(shutil.copy(sys.argv[6], f"{FOLDER}/bin/herdr")); chromium = None
try:
    ways = [(h, late) for h in ("core", "tui") for late in (0, 200)] + [("core", 0, "rounds"), ("core", 200, "rounds"), ("tui", 0, "rounds"), ("core", 0, "modes"), ("core", 0, "held"), ("tui", 0, "held")]
    agents = [Agent("blood", BLOOD, f"{i}", w[0] == "tui") for i, w in enumerate(ways)]
    layout(space("one", "Engine", HERDR["HOME"], *(a.address for a, w in zip(agents, ways) if w[0] == "core"))); program = Program(BLOOD, "blood", PORT); time.sleep(1)
    chromium = Browser(sys.argv[7], f"{FOLDER}/chromium", PORT + 1); phones = [Phone(*w[:2], a, *w[2:]) for w, a in zip(ways, agents)]
    with ThreadPoolExecutor(10) as pool: phones = list(pool.map(lambda p: getattr(p, p.way)(), phones))
    for p in phones:
        for each in p.said: check(*each)
finally:
    if chromium: chromium.stop()
    for p in Program.every: p.stop()
    hc("server", "stop"); herdr.terminate(); herdr.wait(10)
print("failed:", failed or "nothing")
sys.exit(bool(failed))
