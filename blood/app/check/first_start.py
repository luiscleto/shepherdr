#!/usr/bin/env python3
"""Every order in which Herdr Core can start for the first time, in today's Shepherdr and in this one: what
Home shows one after the other, and when it is whole.

    first_start.py GO_PROGRAM BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT

Each program has a stand-in between itself and a real Herdr Core, which makes things late, half or wrong.
No program may be slower than the other by more than half a second. Ours may be sooner: it waits in the
queue of a Herdr Core that has no room, where today's gives up and tries again after a second.
Uses twenty ports. NEW_FOLDER's path must be short, because sockets go below it. About a minute.
"""
import concurrent.futures, os, sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *

EVENT = {"jsonrpc": "2.0", "method": "event", "params": {"type": "doc"}}
line = lambda value: json.dumps(value).encode() + b"\n"


class Between:
    """Passes everything on to Herdr Core. `on(c, data)` may do something else with an answer to `c.method`,
    which is the `c.nth` of its kind: it sends what it wants and answers whether the connection goes on."""
    def __init__(self, path, on=lambda c, data: c.send(data)):
        self.path, self.on, self.seen, self.lock, self.events = path, on, {}, threading.Lock(), []

    def listen(self, room=64):
        self.s = socket.socket(socket.AF_UNIX); self.s.bind(self.path); self.s.listen(room); return self

    def serve(self): threading.Thread(target=self.accept, daemon=True).start()

    def accept(self):
        try:
            while True: threading.Thread(target=self.talk, args=(self.s.accept()[0],), daemon=True).start()
        except OSError: pass

    def talk(self, s):
        c = type("Connection", (), {})(); c.s = s; c.send = lambda data: s.sendall(data) or True; c.between = self
        try:
            with s, socket.socket(socket.AF_UNIX) as core:
                core.connect(SOCKET); theirs, ours = s.makefile("rb"), core.makefile("rb")
                while asked := theirs.readline():
                    c.method = json.loads(asked)["method"]
                    with self.lock: c.nth = self.seen[c.method] = self.seen.get(c.method, 0) + 1
                    core.sendall(asked)
                    if not self.on(c, ours.readline()): return
                    if c.method == "events.subscribe":
                        self.events.append(c)
                        while told := ours.readline(): c.send(told)
        except (OSError, ValueError): pass


def nth(method, what, times=1):
    """Does `what` with the first answers to a method, and nothing with all others."""
    return lambda c, data: what(c, data) if c.method == method and c.nth <= times else c.send(data)


def late(seconds): return lambda c, data: time.sleep(seconds) or c.send(data)
def halves(seconds): return lambda c, data: c.send(data[:len(data) // 2]) and (time.sleep(seconds) or c.send(data[len(data) // 2:]))
def cut(c, data): c.send(data[:len(data) // 2])
def nothing(c, data): return False
def result(value): return lambda c, data: c.send(line({**json.loads(data), "result": value}))
def less(*names): return lambda c, data: c.send(line({**(d := json.loads(data)), "result": {k: v for k, v in d["result"].items() if k not in names}}))
def error(c, data): return c.send(line({"jsonrpc": "2.0", "id": json.loads(data)["id"], "error": {"code": -32000, "message": "starting", "data": {"kind": "starting"}}}))
def then_event(what, seconds=1):
    """Afterwards an event tells that something is new."""
    def do(c, data):
        def tell():
            time.sleep(seconds)
            for e in c.between.events:
                try: e.send(line(EVENT))
                except OSError: pass
        threading.Thread(target=tell, daemon=True).start(); return what(c, data)
    return do


def at_once(on=None):
    def start(path): os.mkdir(os.path.dirname(path)); Between(path, *([on] if on else [])).listen().serve()
    return start


def folder_first(path): os.mkdir(os.path.dirname(path)); time.sleep(1.5); Between(path).listen().serve()
def nobody_listens(path):
    os.mkdir(os.path.dirname(path)); s = socket.socket(socket.AF_UNIX); s.bind(path); s.close(); time.sleep(2.3); os.rename(path, path + "-old"); Between(path).listen().serve()
def not_yet_listening(path):
    os.mkdir(os.path.dirname(path)); b = Between(path); b.s = socket.socket(socket.AF_UNIX); b.s.bind(path); time.sleep(1.7); b.s.listen(64); b.serve()
def a_file(path): os.mkdir(os.path.dirname(path)); open(path, "w").close(); time.sleep(1.5); os.rename(path, path + "-old"); Between(path).listen().serve()
def closed_folder(path): os.mkdir(os.path.dirname(path)); b = Between(path).listen(); os.chmod(os.path.dirname(path), 0); time.sleep(1.5); os.chmod(os.path.dirname(path), 0o700); b.serve()
def link_first(path): folder = os.path.dirname(path); os.symlink(folder + "-real", folder); time.sleep(1.3); os.mkdir(folder + "-real"); Between(path).listen().serve()
def accepts_late(seconds, full=False):
    def start(path):
        os.mkdir(os.path.dirname(path)); b = Between(path).listen(0 if full else 64)
        held = [socket.socket(socket.AF_UNIX) for _ in range(full)]
        for s in held: s.connect(path)
        time.sleep(seconds)
        for s in held: s.close()
        b.serve()
    return start
def dies_and_returns(path):
    os.mkdir(os.path.dirname(path)); first = Between(path, lambda c, data: False).listen(); first.serve(); time.sleep(1.4); os.rename(path, path + "-old"); first.s.shutdown(socket.SHUT_RDWR); time.sleep(0.8); Between(path).listen().serve()


HALF = {"version": 5, "spaces": [{"id": "a", "name": "lantern"}]}
SCENES = {
    "all at once": at_once(), "the folder first": folder_first, "a socket where nobody listens": nobody_listens, "bound but not listening yet": not_yet_listening, "a file in its place": a_file, "a folder that nobody may enter": closed_folder, "a link that leads nowhere yet": link_first,
    "accepts after 3 s": accepts_late(3), "accepts after 5.5 s": accepts_late(5.5), "no room to connect for 3 s": accepts_late(3, 1), "no room to connect for 5.5 s": accepts_late(5.5, 1), "dies while starting": dies_and_returns,
    "the subscription ends at once": at_once(nth("events.subscribe", lambda c, data: c.send(data) and False)), "events stay away": at_once(lambda c, data: c.send(data) and (c.method != "events.subscribe" or time.sleep(9))),
    "an event with the subscription": at_once(nth("events.subscribe", lambda c, data: c.send(data + line(EVENT)))), "half an event with it": at_once(nth("events.subscribe", lambda c, data: c.send(data + line(EVENT)[:20]) and (time.sleep(1.2) or c.send(line(EVENT)[20:])))),
    "an event during the first read": at_once(nth("terminal.list", lambda c, data: [e.send(line(EVENT)) for e in c.between.events] and (time.sleep(0.4) or c.send(data)))),
    "the subscription ends during the first read": at_once(nth("terminal.list", lambda c, data: [e.s.shutdown(socket.SHUT_RDWR) for e in c.between.events] and (time.sleep(0.4) or c.send(data)))),
}
for method in ("hello", "events.subscribe", "terminal.list", "doc.get"):
    for what, do in {"3 s late": late(3), "5.5 s late": late(5.5), "in two halves": halves(1.2), "cut": cut, "missing": nothing, "an error": error, "null": result(None), "empty": result({})}.items():
        SCENES[f"{method}: {what}"] = at_once(nth(method, do))
SCENES |= {
    "hello without most methods": at_once(nth("hello", less("methods"), 2)), "hello without a name": at_once(nth("hello", less("core"), 2)), "hello missing twice": at_once(nth("hello", nothing, 2)),
    "no terminals yet, then an event": at_once(nth("terminal.list", then_event(result({"terminals": []})))), "no layout yet, then an event": at_once(nth("doc.get", then_event(result({"value": None, "version": 0})))),
    "half a layout, then an event": at_once(nth("doc.get", then_event(result({"value": HALF, "version": 1})))), "a layout before its terminals": at_once(nth("terminal.list", then_event(result({"terminals": []}), 0.3), 2)),
    "no terminals yet, and the event is lost": at_once(nth("terminal.list", result({"terminals": []}))), "no layout yet, and the event is lost": at_once(nth("doc.get", result({"value": None, "version": 0}))),
}


def one(number, name, path, start):
    """What Home showed of Herdr Core, and how long after the start the last of it came."""
    place = f"{FOLDER}/{name}{number}/c/s.sock"; os.makedirs(os.path.dirname(os.path.dirname(place)), exist_ok=True)
    p = Program(path, f"{name}{number}", PORT + 2 * (number % 10) + (name == "blood"), ("-no-sign-in", "-herdr-core-socket", place, "-herdr-socket", f"{FOLDER}/none"), custom=False)
    page = p.page("/api/home")
    while '"core":{"connection":"not_running"' not in "".join(page.came): time.sleep(0.01)
    began = time.monotonic(); threading.Thread(target=start, args=(place,), daemon=True).start()
    shown, at, end = [], 0, began + 8.6
    while time.monotonic() < end:
        for state in page.states()[len(shown):]: shown.append(json.loads(state)["core"]); at = time.monotonic() - began
        time.sleep(0.01)
    page.close(); p.stop()
    steps = []
    for s in shown[[s["connection"] for s in shown].index("not_running"):]:    # before that it was still looking
        ids = [t["pane_id"] for w in s["home"]["workspaces"] for tab in w["tabs"] for t in tab["terminals"]]
        step = [s["connection"], s.get("detail", "").replace(place, "SOCKET"), s["gap"], s["last_known"], [w["label"] for w in s["home"]["workspaces"]], ids]
        if not steps or steps[-1] != step: steps.append(step)
    log = [re.sub(r"time=\S+ ", "", l).replace(place, "SOCKET") for l in open(f"{FOLDER}/{name}{number}.log") if "level=ERROR" in l]
    return steps, log, at


def compare(numbers):
    for number in numbers:
        what, start = list(SCENES.items())[number]
        with concurrent.futures.ThreadPoolExecutor(2) as both: a, b = both.map(lambda n: one(number, n, {"go": GO, "blood": BLOOD}[n], start), ("go", "blood"))
        if what == "the subscription ends during the first read":
            # "live" is over the moment it is there. A page gets the newest state, so ours may never hear of it.
            a, b = ((steps[:1] + [s for s in steps[1:] if (s[0], s[2]) != ("live", 0)], log, at) for steps, log, at in (a, b))
        check(f"{what}: last change after {a[2]:.1f} and {b[2]:.1f} s, {a[0][-1][0]}", a[:2] == b[:2] and -1.2 < b[2] - a[2] < 0.6, f"\n  go    {a!r:.1500}\n  blood {b!r:.1500}")


hc("server", "start")
try:
    home = HERDR["HOME"]; os.makedirs(f"{home}/lantern")
    terminals = [run(f"{home}/lantern", "agent.sh", "claude-code", "working", "Paint the lantern"), run(home, "lines.sh", "20")]
    layout(space("a", "lantern", f"{home}/lantern", terminals[0]), space("b", "", home, terminals[1])); time.sleep(0.5)
    with concurrent.futures.ThreadPoolExecutor(10) as rows: list(rows.map(lambda r: compare(range(r, len(SCENES), 10)), range(10)))
finally:
    for p in Program.every: p.stop()
    hc("server", "stop")
print("failed:", failed or "nothing")
sys.exit(bool(failed))
