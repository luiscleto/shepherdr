#!/usr/bin/env python3
"""How long a phone takes from the tap on a terminal to its first text, and to draw Home. Each visit is made
twice: with an empty cache, and again. Also what it loads, and that Herdr is asked for no size twice.

    opening.py ANY BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT CHROMIUM MS_A_TRIP SLOWER TIMES [OPTION OF CHROMIUM...]

MS_A_TRIP is added to every trip to the program and back, also to those that open a connection. SLOWER is how
many times slower the processor is. Uses three ports. Prints one line of JSON at the end.
"""
import os, sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *
from browser import Browser
from stand_in import Agent

TRIP, SLOWER, TIMES = float(sys.argv[7]) / 1000, int(sys.argv[8]), int(sys.argv[9])
# The page notes when it first shows a terminal's row on Home, and its text. On a canvas there is no text to
# look for: there it is the first drawing after the first output came.
WATCH = """(() => {
  const m = window.seen = { sizes: [], drawn: 0 }, send = WebSocket.prototype.send;
  WebSocket.prototype.send = function (x) { const c = JSON.parse(x); if (c.type === "terminal.resize") m.sizes.push([c.cols, c.rows]); send.call(this, x); };
  const listen = WebSocket.prototype.addEventListener;
  WebSocket.prototype.addEventListener = function (name, act, ...more) { listen.call(this, name, name !== "message" ? act : (e) => { if (typeof e.data !== "string" || /"terminal.frame"/.test(e.data)) m.output ??= performance.now(); act(e); }, ...more); };
  if (window.GPUQueue) { const submit = GPUQueue.prototype.submit; GPUQueue.prototype.submit = function (...a) { if (m.output) m.card ??= performance.now(); return submit.apply(this, a); }; }
  const look = () => {
    const now = performance.now(), row = document.querySelector("[data-pane-id]");
    if (row && !m.home) { m.home = now; if (m.at_once) setTimeout(window.tap, 0); }
    if (!m.text && (m.card || document.querySelector(".bt-rows")?.textContent.includes("first text"))) m.text = now;
    requestAnimationFrame(look);
  };
  window.tap = () => { m.tap = performance.now(); document.querySelector("[data-pane-id]").click(); };
  m.at_once = %s;
  requestAnimationFrame(look);
})()"""


class Line:
    """A slow line to the program. It counts what comes back."""
    def __init__(self, port, to):
        self.to, self.bytes = to, 0; self.s = socket.create_server(("127.0.0.1", port), backlog=64); threading.Thread(target=self.accept, daemon=True).start()

    def accept(self):
        while True:
            try: a = self.s.accept()[0]
            except OSError: return
            b = socket.create_connection(("127.0.0.1", self.to))
            for s in (a, b): s.setsockopt(socket.IPPROTO_TCP, socket.TCP_NODELAY, 1)
            # The browser believes that it is connected a trip too early.
            for x, y, first in ((a, b, TRIP), (b, a, 0)): self.carry(x, y, time.monotonic() + first, y is a)

    def carry(self, x, y, opened, back):
        waiting, more = [], threading.Condition()
        def read():
            while True:
                try: data = x.recv(1 << 16)
                except OSError: data = b""
                if back: self.bytes += len(data)
                # The program answers only at its own address.
                else: data = data.replace(b"127.0.0.1:%d" % (PORT + 2), b"127.0.0.1:%d" % PORT)
                with more: waiting.append((max(time.monotonic(), opened) + TRIP / 2, data)); more.notify()
                if not data: return
        def write():
            while True:
                with more:
                    while not waiting: more.wait()
                    at, data = waiting.pop(0)
                time.sleep(max(0, at - time.monotonic()))
                try:
                    if not data: y.shutdown(socket.SHUT_WR); return
                    y.sendall(data)
                except OSError: return
        for f in (read, write): threading.Thread(target=f, daemon=True).start()


def visit(tab, hash, at_once, later):
    """One visit. Gives its times in ms, and how much came until the tap."""
    if tab.watch: tab.call("Page.removeScriptToEvaluateOnNewDocument", identifier=tab.watch)
    tab.watch = tab.call("Page.addScriptToEvaluateOnNewDocument", source=WATCH % ("true" if at_once else "false"))["identifier"]
    tab.open("about:blank"); time.sleep(0.3); before = line.bytes; tab.open(f"http://127.0.0.1:{PORT + 2}/{hash}")
    if later:
        assert tab.until("seen.home", 15), tab.text(); time.sleep(later); came = line.bytes - before; tab.js("tap()")
    assert tab.until("seen.text", 15), (tab.text(), tab.js("seen"))
    time.sleep(1.5); m = tab.js("({ ...seen, canvas: !!document.querySelector('.bt-canvas') })")
    if m["sizes"]: sizes.add(json.dumps(m["sizes"]))
    painters.add("canvas" if m["canvas"] else "text")
    return m.get("home"), m["text"] - m.get("tap", 0), came if later else line.bytes - before


hc("server", "start"); chromium = None; sizes, painters, got = set(), set(), {}
try:
    agent = Agent("blood", BLOOD, "one", False); layout(space("one", "Engine", HERDR["HOME"], agent.address)); program = Program(BLOOD, "blood", PORT); time.sleep(1)
    agent.shell("printf '\\033[2J\\033[Hfirst text' >/dev/tty"); line = Line(PORT + 2, PORT); chromium = Browser(sys.argv[6], f"{FOLDER}/chromium", PORT + 1, *sys.argv[10:])
    for _ in range(TIMES):
        for name, hash, at_once, later in (("later", "", False, 4 if TRIP else 1.5), ("at once", "", True, 0), ("straight", f"#terminal={agent.address}&herdr=core", False, 0)):
            tab = chromium.tab(True); tab.size(411, 796); tab.watch = None; tab.js("1"); tab.call("Emulation.setCPUThrottlingRate", rate=SLOWER)
            for cache in ("empty", "again"):
                home, text, came = visit(tab, hash, at_once, later)
                for what, x in (("home", home), ("text", text), ("bytes", came)):
                    if x is not None: got.setdefault(f"{name}, {cache}: {what}", []).append(round(x))
            assert not tab.thrown(), tab.thrown()[:1]
            chromium.main.call("Target.disposeBrowserContext", browserContextId=tab.context)
finally:
    if chromium: chromium.stop()
    for p in Program.every: p.stop()
    hc("server", "stop")
print(json.dumps({"got": got, "sizes": sorted(sizes), "painters": sorted(painters)}))
