#!/usr/bin/env python3
"""Opening a terminal on a phone gives it its final size at once, whatever shows below it: the row of an agent's keys, or a
message that isn't sent yet. Counts the sizes that the page asks for, and those that the program hears of. Under a minute.

    sizes.py ANY PROGRAM HERDR_CORE NEW_FOLDER PORT CHROMIUM [HERDR]

PROGRAM may also be today's. With HERDR, a Herdr TUI, it looks at that one's terminals too. Uses two ports.
"""
import os, shutil, sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *
from browser import Browser
from stand_in import until
from concurrent.futures import ThreadPoolExecutor

# Notes each size that the page asks for. The browser tells of new heights with the next picture, and a phone may take long
# to draw one: with `late` it does each time.
WATCH = """(() => {
  const asked = window.asked = [], Socket = WebSocket, send = Socket.prototype.send;
  window.WebSocket = class extends Socket { constructor(url, ...more) { super(url, ...more); const u = new URL(url, location); if (u.pathname === "/api/terminal") asked.push(`${u.searchParams.get("cols")}x${u.searchParams.get("rows")}`); } };
  Socket.prototype.send = function (x) { if (typeof x === "string" && x.includes('"terminal.resize"')) { const c = JSON.parse(x); asked.push(`${c.cols}x${c.rows}`); } send.call(this, x); };
  const Observer = ResizeObserver;
  if (LATE) window.ResizeObserver = class extends Observer { constructor(act) { super((...a) => setTimeout(() => act(...a), 200)); } };
})()"""
# Keeps each size it hears of, and prints what is put in `.say`.
PROGRAM = """import fcntl, os, signal, struct, sys, termios, time
at = sys.argv[1]
def note(*_):
    rows, cols = struct.unpack("HHHH", fcntl.ioctl(0, termios.TIOCGWINSZ, b"\\0" * 8))[:2]
    with open(at + ".sizes", "a") as f: f.write(f"{cols}x{rows}\\n")
signal.signal(signal.SIGWINCH, note); note(); print("ready")
while True:
    time.sleep(0.05)
    if os.path.exists(at + ".say"): os.write(1, open(at + ".say", "rb").read()); os.remove(at + ".say")
"""
ROW = "!!document.querySelector('.terminal-agent-bar:not([hidden])')"


class Terminal:
    """A program in a terminal, and what it heard. `agent` is who it says it is, or empty."""
    def __init__(self, name, agent, in_tui=False, late=False):
        self.name, self.agent, self.at, self.herdr, self.late = name, agent, f"{FOLDER}/{name.replace(' ', '-')}", "tui" if in_tui else "core", late
        with open(self.at + ".py", "w") as f: f.write(PROGRAM)
        argv = [sys.executable, "-I", self.at + ".py", self.at]
        if in_tui:
            self.address = tui("workspace.create", cwd=HERDR["HOME"], label=name, focus=False)["root_pane"]["pane_id"]
            tui("pane.send_input", pane_id=self.address, text="exec " + " ".join(argv), keys=["enter"])
        else: self.address = ask("terminal.run", cwd=HERDR["HOME"], argv=argv, keep=True, no_notify=True, no_parent=True)["address"]
        assert until(lambda: os.path.exists(self.at + ".sizes")), name
        if agent: self.says(agent)

    def says(self, agent):
        """Another agent runs in it now, or with an empty one none."""
        if self.herdr == "tui": tui("pane.report_agent", pane_id=self.address, source="check", agent=agent, state="idle"); return
        with open(self.at + ".new", "w") as f: f.write(f"\033]7501;state=idle{agent and ':app=' + agent}\007")
        os.rename(self.at + ".new", self.at + ".say"); assert until(lambda: not os.path.exists(self.at + ".say"))

    def heard(self): return open(self.at + ".sizes").read().split()


def opened(tab, t, how, act):
    """Opens it with `act`, and looks at the sizes from then on. Gives the last one."""
    before = len(t.heard()); act()
    assert tab.until("window.asked?.length && document.querySelector('.terminal-connection')?.textContent.match(/Controlling|Controlled elsewhere/)"), (t.name, how, tab.text())
    # The message box gives the terminal its room 0.4 s after it opens.
    time.sleep(1.2); asked, heard = tab.js("asked"), t.heard()[before:]
    # A page that goes gives Herdr's own size back first.
    if heard[:1] == t.heard()[:1]: heard.pop(0)
    check(f"{t.name}, {how}: one size", len(set(asked)) == 1 and len(heard) <= 1, f"asked {asked}, the program heard {heard}")
    check(f"{t.name}, {how}: {'a row' if t.agent else 'no row'} for the agent", tab.js(ROW) == bool(t.agent))
    seen[t.name, how] = (asked, heard); return asked[-1]


def page(late):
    """A phone's page. It shows the terminal, and not Reader."""
    with ONE_BY_ONE: tab = chromium.tab(True)
    tab.call("Emulation.setDeviceMetricsOverride", width=411, height=796, deviceScaleFactor=2.625, mobile=True)
    tab.call("Page.addScriptToEvaluateOnNewDocument", source=WATCH.replace("LATE", "true" if late else "false")); tab.open(HOME)
    assert tab.until("document.readyState === 'complete' && !!window.asked"), tab.text(); tab.js("localStorage.setItem('shepherdr.terminal.view', 'terminal')"); return tab


def go_there(tab, hash): tab.open("about:blank"); tab.open(HOME + hash)


def ways(t):
    """Every way to open it"""
    tab, card, hash = page(t.late), f"document.querySelector('[data-pane-id=\"{t.address}\"]')", f"#terminal={t.address}&herdr={t.herdr}"
    def go(there): tab.js(f"asked.length = 0, location.hash = {json.dumps(there)}")
    def home():
        tab.press("Home"); tab.until(f"!!{card}", 1) or tab.press("Herdr TUI"); assert tab.until(f"!!{card}"), tab.text(); time.sleep(0.6); tab.js("asked.length = 0")
    opened(tab, t, "straight", lambda: go_there(tab, hash)); size = seen[t.name, "straight"][0][-1]
    opened(tab, t, "reloaded", lambda: (tab.js("window.asked = undefined"), tab.call("Page.reload")))
    for how in ["from Home", "again"]: home(); opened(tab, t, how, lambda: tab.js(card + ".click()"))
    if tab.js("!!document.querySelector('.bt')"):
        # What is written stays while another page shows, and the box is open again afterwards. Today's page has it only in Reader.
        tab.press("essage"); tab.js("asked.length = 0"); assert tab.until("asked.length && document.activeElement.matches('textarea')"), (t.name, tab.text())
        tab.call("Input.insertText", text="Look at this"); time.sleep(0.6); less = tab.js("asked")[-1]; go("#shared"); assert tab.until("!document.querySelector('.terminal-screen')")
        check(f"{t.name}, with a message: the box is there again, and so is the size", opened(tab, t, "with a message", lambda: go(hash)) == less != size)
    home(); tab.js("localStorage.setItem('shepherdr.terminal.view', 'reader')"); opened(tab, t, "in Reader", lambda: go_there(tab, hash))
    # The first page still controls it.
    other = page(t.late); check(f"{t.name}, another tab: the same size", opened(other, t, "another tab", lambda: go_there(other, hash)) == size)
    thrown = tab.thrown() + other.thrown(); check(f"{t.name}: nothing is thrown", not thrown, str(thrown[:1]))


def changing(t):
    """An agent that starts or ends while the terminal is open gets or loses its row, and the terminal one new size."""
    tab = page(t.late); whole = size = opened(tab, t, "before an agent starts", lambda: go_there(tab, f"#terminal={t.address}&herdr={t.herdr}"))
    for agent, row in [("antigravity", True), ("", False)]:
        before = len(t.heard()); tab.js("asked.length = 0"); t.says(agent); came = tab.until(f"{ROW} === {json.dumps(row)}"); time.sleep(1); asked, heard = tab.js("asked"), t.heard()[before:]
        check(f"{t.name}, {'an agent starts' if row else 'it ends'}: one new size", came and len(asked) == 1 and len(heard) == 1 and asked[0] != size, f"{came}, asked {asked}, the program heard {heard}"); size = (asked or [size])[-1]
    check(f"{t.name}: the size is the one from before", size == whole, f"{whole}, then {size}")


hc("server", "start"); chromium, herdr, seen, HOME, ONE_BY_ONE = None, None, {}, f"http://127.0.0.1:{PORT}/", threading.Lock()
try:
    if len(sys.argv) > 7: herdr = start_tui(shutil.copy(sys.argv[7], f"{FOLDER}/bin/herdr"))
    terminals = [Terminal(f"{'agent' if agent else 'shell'}{' late' if late else ''}{' in the TUI' if in_tui else ''}", agent, in_tui, late) for in_tui in ([False, True] if herdr else [False]) for late in [False, True] for agent in ["antigravity", ""]]
    starts = Terminal("starting", ""); layout(*[space(f"s{i}", t.name, HERDR["HOME"], t.address) for i, t in enumerate([*terminals, starts]) if t.herdr == "core"])
    program = Program(BLOOD, "blood", PORT); time.sleep(1); chromium = Browser(sys.argv[6], f"{FOLDER}/chromium", PORT + 1)
    with ThreadPoolExecutor(4) as pool:
        for x in [*[pool.submit(ways, t) for t in terminals], pool.submit(changing, starts)]: x.result()
finally:
    if chromium: chromium.stop()
    for p in Program.every: p.stop()
    if herdr: herdr.terminate(); herdr.wait(10)
    hc("server", "stop")
for (name, how), (asked, heard) in seen.items(): print(f"  {name}, {how}: asked {' '.join(asked)}, heard {' '.join(heard) or 'nothing'}")
sys.exit(f"{len(failed)} failed" if failed else 0)
