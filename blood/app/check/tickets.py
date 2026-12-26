#!/usr/bin/env python3
"""Has today's Shepherdr and this one keep tickets for terminals of the same Herdrs. Compares every
answer, every typed byte, and what each ticket and the page's list say. Three minutes.

    tickets.py GO_PROGRAM BLOOD_PROGRAM HERDR_CORE HERDR PORT TOOLS [SCENE...]

Run it under env -i with TMPDIR on disk (its path has to be short). TOOLS is a folder with sh, cat
and stty. Uses two ports. Every scene has a terminal for each of the two, with a stand-in for an agent.
"""
import base64, contextlib, json, os, re, socket, subprocess, sys, tempfile, threading, time, urllib.error, urllib.parse, urllib.request
from concurrent.futures import ThreadPoolExecutor

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from draft import Draft

GO, BLOOD, CORE, TUI, PORT, TOOLS = *sys.argv[1:5], int(sys.argv[5]), sys.argv[6]
F = tempfile.mkdtemp(prefix="w-", dir=os.environ["TMPDIR"])
for name in ["home", "run/herdr-core", "run/shepherdr", "config/herdr", "data", "state", "cache", "bin", "logs", "go/shepherdr", "blood/shepherdr"]:
    os.makedirs(f"{F}/{name}", 0o700)
ENV = {"HOME": f"{F}/home", "XDG_RUNTIME_DIR": f"{F}/run", "XDG_CONFIG_HOME": f"{F}/config", "XDG_DATA_HOME": f"{F}/data",
       "XDG_STATE_HOME": f"{F}/state", "XDG_CACHE_HOME": f"{F}/cache", "TMPDIR": F, "PATH": f"{F}/bin:{TOOLS}", "HC_SESSION": "side",
       "HERDR_RELEASES_URL": "http://127.0.0.1:9", "LANG": "C.UTF-8", "TERM": "xterm-256color", "SHELL": f"{TOOLS}/sh", "TZ": "UTC"}
CORE_SOCKET, TUI_SOCKET = f"{F}/run/herdr-core/side.sock", f"{F}/config/herdr/herdr.sock"
# It obeys lines in a pipe, and writes down each byte that is typed into its terminal.
AGENT = f"""#!{TOOLS}/sh
name=$1
stty raw -echo
[ -n "$2" ] && printf '\\033]7501;state=%s:app=%s\\007' "$2" "$3"
printf 'ready\\r\\n'
while :; do
	while read -r what rest; do
		case $what in
		state) printf '\\033]7501;state=%s:app=%s\\007' $rest ;;
		run) eval "XDG_RUNTIME_DIR={F}/$4 $5 $rest" >{F}/logs/$name.out 2>&1; echo "$?" >{F}/logs/$name.code ;;
		exit) kill $$; exit ;;
		esac
	done <{F}/logs/$name.pipe
done &
exec cat >>{F}/logs/$name.typed
"""
with open(f"{F}/bin/agent.sh", "w") as f: f.write(AGENT)
os.chmod(f"{F}/bin/agent.sh", 0o755)


def until(what, check, seconds=10):
    end = time.time() + seconds
    while time.time() < end:
        got = check()
        if got: return got
        time.sleep(0.05)
    raise SystemExit(f"{what}: it didn't happen, see {F}")


def core(method, params):
    with socket.socket(socket.AF_UNIX) as s:
        s.connect(CORE_SOCKET)
        r = s.makefile("rb")
        for i, (m, p) in enumerate([("hello", {"generation": 1}), (method, params)]):
            s.sendall(json.dumps({"jsonrpc": "2.0", "id": i, "method": m, "params": p}).encode() + b"\n")
            reply = json.loads(r.readline())
            if "error" in reply: raise SystemExit(f"{method}: {reply['error']}")
        return reply["result"]


def tui(method, params):
    with socket.socket(socket.AF_UNIX) as s:
        s.connect(TUI_SOCKET)
        s.sendall(json.dumps({"id": "side", "method": method, "params": params}).encode() + b"\n")
        reply = json.loads(s.makefile("rb").readline())
        if reply.get("error"): raise SystemExit(f"{method}: {reply['error']}")
        return reply["result"]


class Side:
    """One of the two programs"""

    def __init__(self, who, program, port):
        self.who, self.program, self.port, self.made = who, program, port, []
        self.p = subprocess.Popen([program, "-listen", f"127.0.0.1:{port}", "-no-sign-in", "-herdr-socket", TUI_SOCKET, "-herdr-core-socket", CORE_SOCKET,
                                   "-share-dir", f"{F}/shared-{who}", "-upload-parent", f"{F}/cache"], env={**ENV, "XDG_RUNTIME_DIR": f"{F}/{who}", "XDG_CONFIG_HOME": f"{F}/{who}"},
                                  cwd=f"{F}/home", stdin=subprocess.DEVNULL, stdout=open(f"{F}/logs/{who}", "w"), stderr=subprocess.STDOUT)
        until("Shepherdr starts", lambda: self.ask("GET", "waking-not-there", None)[0] > 0)

    def ask(self, method, path, body, kind="application/json", origin=None):
        """The status, what comes with it, and the body"""
        data = body if body is None or type(body) is bytes else json.dumps(body).encode()
        r = urllib.request.Request(f"http://127.0.0.1:{self.port}/api/tickets/{path}", method=method, data=data, headers={"Origin": origin or f"http://127.0.0.1:{self.port}", "Content-Type": kind})
        try: reply = urllib.request.urlopen(r, timeout=20)
        except urllib.error.HTTPError as e: reply = e
        except OSError: return 0, "", ""
        with reply: return reply.status, reply.read().decode(), {k: v for k, v in reply.headers.items() if k != "Date"}

    def person(self, name, body): return self.ask("POST", name, body)[:2]
    def ticket(self, n): return self.ask("GET", str(n), None)[:2]

    def agent(self, a, *args, command="ticket"):
        for end in ["out", "code"]:
            if os.path.exists(f"{F}/logs/{a.name}.{end}"): os.remove(f"{F}/logs/{a.name}.{end}")
        a.tell("run " + " ".join("'" + x + "'" for x in (command,) + args))
        code = until(f"{a.name} runs {args}", lambda: os.path.exists(f"{F}/logs/{a.name}.code") and open(f"{F}/logs/{a.name}.code").read().strip(), 20)
        return int(code), open(f"{F}/logs/{a.name}.out").read()

    def open(self, address):
        """A page's connection. What the program answers is still to be read."""
        c = socket.create_connection(("127.0.0.1", self.port), 5)
        c.sendall(f"GET /api/{address} HTTP/1.1\r\nHost: 127.0.0.1:{self.port}\r\nOrigin: http://127.0.0.1:{self.port}\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: {base64.b64encode(b'0' * 16).decode()}\r\n\r\n".encode())
        return c

    def lists(self, query="?tickets=5", seconds=1.0):
        """Every message with tickets that Home's connection brings meanwhile"""
        with self.open(f"home{query}") as c:
            f, came, end = c.makefile("rb"), [], time.time() + seconds
            while f.readline() != b"\r\n": pass
            c.settimeout(5)
            while time.time() < end:    # a heartbeat comes every two seconds
                n = f.read(2)[1] & 127
                n = int.from_bytes(f.read(2), "big") if n == 126 else int.from_bytes(f.read(8), "big") if n == 127 else n
                came.append(f.read(n).decode())
        return [m for m in came if m.startswith('{"type":"tickets"')]

    def stop(self):
        self.p.terminate()
        return self.p.wait(10)


class Agent:
    def __init__(self, side, name, state="idle", app="claude-code", in_tui=False):
        self.side, self.name = side, f"{side.who}-{name}"
        os.mkfifo(f"{F}/logs/{self.name}.pipe")
        open(f"{F}/logs/{self.name}.typed", "w").close()
        self.argv = [f"{F}/bin/agent.sh", self.name, state, app, side.who, side.program]
        if in_tui:
            one = tui("workspace.create", {"cwd": f"{F}/home", "label": "tui", "focus": False})["root_pane"]
            self.terminal = one["pane_id"]
            tui("pane.send_text", {"pane_id": self.terminal, "text": " ".join(self.argv) + "\n"})
            tui("pane.report_agent", {"pane_id": self.terminal, "source": "side", "agent": "claude", "state": state})
        else:
            self.terminal = core("terminal.run", {"cwd": f"{F}/home", "argv": self.argv, "keep": True, "no_notify": True, "no_parent": True})["address"]

    def tell(self, line):
        with open(f"{F}/logs/{self.name}.pipe", "w") as f: f.write(line + "\n")

    def typed(self): return open(f"{F}/logs/{self.name}.typed", "rb").read().decode()


wrong = []
same = 0


def compare(what, one, other):
    global same
    if one == other: same += 1
    else: wrong.append(f"{what}\n     go {one!r}\n  blood {other!r}")


def plain(text, a):
    """A ticket without what is its own on each side"""
    text = re.sub(r'"current": \{[^}]*\}', '"current": 1', text.replace(a.name, "AGENT"))
    text = re.sub(r"\d{4}-\d\d-\d\dT[0-9:.]+Z|\b1\d{12}\b", "TIME", text)
    text = re.sub(r'(?:(?<=\\n)|\b)t[0-9a-z]+ +"', 'ID "', text)
    return re.sub(r"\b([0-9a-f]{32}|[0-9a-f]{24}|[0-9a-f]{16})\b", "HEX", text)


def answered(n): return f"[Shepherdr] Ticket #{n} was answered.\nChoice:\n  | A. Day\nNote from the person:\n  | Go.\nDetails: shepherdr ticket show {n}"
def line(n): return f"Shepherdr: ticket {n} was answered. Read it with: shepherdr ticket show {n}"


class Scene:
    """A terminal, its agent and its first ticket, on one side"""

    def __init__(self, side, name, state, in_tui):
        self.side, self.a = side, Agent(side, name, state, in_tui=in_tui)
        self.log, self.n = [], 0

    def ask(self):
        def there():
            code, out = self.side.agent(self.a, "ask", "--json", "--title", "Which?", *(["--review"] if self.a.name.endswith("started") else ["--option", "A. Day", "--option", "B. Night"]))
            return out if code == 0 else None
        out = until(f"{self.a.name} asks", there)
        self.n = json.loads(out)["ticket"]["number"]

    def does(self, *args): self.log.append((args, self.side.agent(self.a, *[x.replace("N", str(self.n)) if x == "N" else x for x in args])))

    def person(self, name, **body):
        got = self.side.person(name, {"number": self.n, **body})
        self.log.append((name, got[0]))
        return got

    def keep(self, n): self.log.append(plain(json.dumps(json.loads(self.side.ticket(n)[1])["ticket"]["trail"]), self.a))

    def answer(self, text=answered):
        t = json.loads(self.side.ticket(self.n)[1])["ticket"]
        self.log.append(t["reply"])
        self.person("answer", revision=1, answer="choice", option="A. Day", text="Go.", send={"source": t["asked_by"]["from"]["source"], "text": text(self.n)})


ALONE = ("switch_", "many")
MAKERS = ["draft_wake", "three", "unblocked", "task", "draft_reassigned", "draft_dropped", "draft_paused", "draft_given", "draft_review"]


@contextlib.contextmanager
def turn(s):
    """These scenes make tickets one after the other, so that both sides give them the same numbers."""
    name = s.a.name.split("-", 1)[1]; before = [m for m in MAKERS if m in names]
    until(f"{name} has its turn", lambda: s.side.made == before[:before.index(name)]); yield; s.side.made.append(name)


def held(s, n):
    """Waits until the line that wakes somebody for this ticket was started, ten seconds after the change. Core has it then, and holds it back."""
    def started(): return any(w.get("tried") for w in json.load(open(f"{F}/shared-{s.side.who}/tickets/{n}.json")).get("wakes", []))
    until(f"the line for {s.a.name}'s #{n} is held back", started, 15); time.sleep(1)


def scene_idle(s): s.answer(); time.sleep(4)
def scene_done(s): s.answer(line); time.sleep(4)
def scene_works(s): s.answer(); time.sleep(4)
def scene_idle_line(s): s.answer(line); time.sleep(4)
def scene_blocked(s): s.answer(); time.sleep(3); s.a.tell("state idle claude-code"); time.sleep(5)
def scene_failed(s): s.answer(); time.sleep(4)
def scene_comment(s): s.person("comment", text="$(touch X)"); s.person("comment", text="Again"); time.sleep(5)
def scene_waits(s): s.person("comment", text="Hm"); time.sleep(4); s.log.append(s.a.typed()); s.a.tell("state idle claude-code"); time.sleep(5)
def scene_ended(s): s.a.tell("exit"); time.sleep(2); s.answer(); time.sleep(4)
def scene_other(s): s.a.tell("state idle codex"); time.sleep(2); s.answer(); time.sleep(1); s.person("comment", text="Hm"); time.sleep(5)
def scene_off(s): s.does("unwatch", "N"); s.person("comment", text="Hm"); time.sleep(5)
def scene_started(s):
    s.person("answer", revision=1, answer="changes", text="Not yet")
    s.does("assign", "N", "me"); s.does("start", "N"); s.a.tell("state working claude-code"); time.sleep(2)
    s.person("comment", text="Hm"); time.sleep(5)
def scene_draft(s):
    d = Draft(CORE_SOCKET, s.a.terminal); d.type("rm -rf no"); time.sleep(1)
    s.answer(); time.sleep(4); s.log.append(s.a.typed())
    d.type("\r"); time.sleep(4)
def scene_draft_stays(s):
    d = Draft(CORE_SOCKET, s.a.terminal); d.type("half a line"); time.sleep(1)
    s.answer(); time.sleep(19)
def scene_draft_deleted(s):
    d = Draft(CORE_SOCKET, s.a.terminal); d.type("half a line"); time.sleep(1)
    s.answer(); time.sleep(3); s.person("delete"); time.sleep(3); d.type("\r"); time.sleep(3)
def scene_draft_wake(s):
    """One line for two tickets is held back, and the agent stops watching one of them. The other waits again."""
    with turn(s): n = json.loads(s.side.agent(s.a, "ask", "--json", "--title", "Two", "--review")[1])["ticket"]["number"]
    d = Draft(CORE_SOCKET, s.a.terminal); d.type("half a line"); time.sleep(1)
    for one in (n, s.n): s.log.append(s.side.person("comment", {"number": one, "text": "Hm"})[0])
    held(s, n); held(s, s.n); s.does("unwatch", "N"); time.sleep(2); s.log.append(s.a.typed()); d.type("\r"); time.sleep(5)
def scene_task(s):
    asker = json.loads(s.side.ticket(s.n)[1])["ticket"]["asked_by"]["from"]
    at = asker["current"]
    with turn(s): s.log.append(s.side.person("new", {"title": "Paint", "to": "terminal", "terminal": {"herdr": "core", "pane_id": at["pane_id"], "terminal_id": at["terminal_id"]},
                               "send": {"source": asker["source"], "text": "Shepherdr: ticket N is assigned to you. Read it with: shepherdr ticket show N"}})[0])
    time.sleep(4)
def scene_waited(s):
    t = threading.Thread(target=s.does, args=("wait", "N")); t.start(); time.sleep(2)
    s.person("answer", revision=1, answer="choice", option="B. Night"); t.join(); time.sleep(2)
def scene_space(s): s.does("agents", "--space"); s.person("comment", text="Hm"); time.sleep(4)
def scene_closed(s): s.a.tell("exit"); time.sleep(1); core("terminal.kill", {"terminal": s.a.terminal}); time.sleep(5); s.person("comment", text="Hm"); time.sleep(4)
def scene_saved(s):
    for offered in (False, True): s.person("answer", revision=1, answer="choice", option="A. Day", send_offered=offered)
    time.sleep(12)
def scene_saved_away(s): s.person("answer", revision=1, answer="choice", option="A. Day", send_offered=False); time.sleep(4); s.a.tell("state idle claude-code"); time.sleep(12)
def scene_three(s):
    with turn(s): ns = [json.loads(s.side.agent(s.a, "ask", "--json", "--title", t, "--review")[1])["ticket"]["number"] for t in ("Two", "Three")]
    for n in [s.n, *ns]: s.log.append(s.side.person("comment", {"number": n, "text": "Hm"})[0])
    time.sleep(12); s.log.append(s.a.typed().replace(str(ns[0]), "N2").replace(str(ns[1]), "N3"))
def scene_minute(s):
    s.person("comment", text="One"); time.sleep(12); s.person("comment", text="Two"); time.sleep(20); s.log.append(s.a.typed()); time.sleep(36)
def scene_who(s):
    """Another agent, somebody outside, the agent itself, and the last ticket that a task waits on"""
    s.does("comment", "N", "Mine"); subprocess.run([s.side.program, "ticket", "comment", str(s.n), "Outside"], env={**ENV, "XDG_RUNTIME_DIR": f"{F}/{s.side.who}"}, stdout=subprocess.DEVNULL, check=True); time.sleep(12); s.log.append(s.a.typed())
    s.side.agent(s.b, "comment", str(s.n), "Theirs"); time.sleep(13); s.log.append(s.a.typed().count("changed")); s.log.append(s.b.typed())
def scene_unblocked(s):
    with turn(s): n = json.loads(s.side.agent(s.a, "new", "--json", "--title", "Paint", "--for", "me", "--waits-on", str(s.n))[1])["ticket"]["number"]; s.does("unwatch", "N")
    s.log.append(s.side.agent(s.b, "comment", str(s.n), "Theirs")[0]); s.person("drop"); time.sleep(12); s.log.append(s.a.typed().replace(str(n), "N2"))
def new_line(s, then):
    """The line for a new task is held back, and then the ticket changes"""
    d = Draft(CORE_SOCKET, s.a.terminal); d.type("half a line"); time.sleep(1); asker = json.loads(s.side.ticket(s.n)[1])["ticket"]["asked_by"]["from"]
    with turn(s): made = s.side.person("new", {"title": "Paint", "to": "terminal", "terminal": {"herdr": "core", **{k: asker["current"][k] for k in ("pane_id", "terminal_id")}}, "send": {"source": asker["source"], "text": "Shepherdr: ticket N is assigned to you. Read it with: shepherdr ticket show N"}})
    n = json.loads(made[1])["ticket"]["number"]; time.sleep(3); s.log.append(then(n)[0]); time.sleep(2); d.type("\r"); time.sleep(3)
    s.keep(n)
def scene_draft_reassigned(s): new_line(s, lambda n: s.side.person("assign", {"number": n, "to": "person"}))
def scene_draft_dropped(s): new_line(s, lambda n: s.side.person("drop", {"number": n}))
def scene_draft_wake_stays(s):
    d = Draft(CORE_SOCKET, s.a.terminal); d.type("half a line"); time.sleep(1); s.person("comment", text="Hm"); time.sleep(22)
def held_line(s, own=True):
    """A line for the person's comment is held back at the agent's terminal, on a task that it works on with `own`"""
    if own:
        with turn(s): s.n = json.loads(s.side.agent(s.a, "new", "--json", "--title", "Paint", "--for", "me")[1])["ticket"]["number"]
        s.does("start", "N"); s.a.tell("state working claude-code"); time.sleep(2)
    d = Draft(CORE_SOCKET, s.a.terminal); d.type("half a line"); time.sleep(1); s.person("comment", text="Hm"); held(s, s.n)
    return d
def scene_draft_paused(s):
    """A held wake goes back to waiting while its ticket is paused"""
    d = held_line(s); s.does("pause", "N"); time.sleep(3); d.type("\r"); time.sleep(3); s.log.append(s.a.typed()); s.a.tell("state idle claude-code"); time.sleep(5)
def scene_draft_review(s):
    """The same while it waits for the person's review"""
    d = held_line(s); s.does("ask", "N", "--review"); time.sleep(3); d.type("\r"); time.sleep(3); s.log.append(s.a.typed()); s.a.tell("state idle claude-code"); time.sleep(5)
def scene_draft_given(s):
    """The person gives the task to another agent"""
    d = held_line(s); own = json.loads(s.side.ticket(s.n)[1])["ticket"]["asked_by"]["from"]["current"]["terminal_id"]
    s.log.append(s.side.person("assign", {"number": s.n, "to": "terminal", "terminal": {"herdr": "core", "pane_id": s.b.terminal, "terminal_id": own.replace(s.a.terminal, s.b.terminal)}})[0])
    time.sleep(3); d.type("\r"); time.sleep(3); s.log.append(s.a.typed()); time.sleep(12); s.log.append(s.b.typed())
def scene_draft_wake_deleted(s): d = held_line(s, False); s.person("delete"); time.sleep(3); d.type("\r"); time.sleep(5)
def scene_draft_closed(s): held_line(s, False); core("terminal.kill", {"terminal": s.a.terminal}); time.sleep(10)
def switch(s, name, other):
    """Switches waking or assigning off while a line is held back for each of the two agents, then lets Core go on"""
    drafts = [Draft(CORE_SOCKET, a.terminal) for a in (s.a, s.b)]
    for d in drafts: d.type("half a line")
    time.sleep(1); other(); s.log.append((s.a.typed(), s.b.typed()))
    s.log.append(s.side.person(name, {"on": False})); time.sleep(2)
    for d in drafts: d.type("\r")
    time.sleep(5); s.log.append((s.a.typed(), s.b.typed())); s.log.append(s.side.person(name, {"on": True})); time.sleep(12)
def scene_many(s):
    """31 texts are held back beside 25 pages and 10 terminals that are open, and one more text is free to go. This Shepherdr types 32 at once."""
    agents, asked = [Agent(s.side, f"many-{i}") for i in range(31)], []; time.sleep(2)
    for a in agents:
        n = json.loads(s.side.agent(a, "ask", "--json", "--title", "Which?", "--option", "A. Day", "--option", "B. Night")[1])["ticket"]["number"]
        asked.append((n, json.loads(s.side.ticket(n)[1])["ticket"]["asked_by"]["from"]))
    drafts = [Draft(CORE_SOCKET, a.terminal) for a in agents]
    for d in drafts: d.type("half a line")
    time.sleep(1)
    places = ["home"] * 25 + ["terminal?" + urllib.parse.urlencode({"herdr": "core", "pane": f["current"]["pane_id"], "terminal": f["current"]["terminal_id"], "mode": "observe", "cols": 80, "rows": 24}) for _, f in asked[:10]]
    opened = [s.side.open(at) for at in places]; s.log.append([c.recv(12) for c in opened])
    for n, f in asked: s.log.append(s.side.person("answer", {"number": n, "revision": 1, "answer": "choice", "option": "A. Day", "text": "Go.", "send": {"source": f["source"], "text": answered(n)}})[0])
    time.sleep(1.5); s.answer(); start = time.time(); until(f"{s.a.name} gets its text beside {len(agents)} that are held back", s.a.typed, 2.5)
    print(f"{s.a.name}: typed after {time.time() - start:.2f} s, while {sum(a.typed() == 'half a line' for a in agents)} are held back")
    s.log.append([a.typed() for a in agents])
    for d in drafts: d.type("\r")
    time.sleep(8); s.log += [a.typed() for a in agents]
    for c in opened: c.close()
    for n, _ in asked: s.log.append(re.findall(r'"what":"([a-z_]+)"', s.side.ticket(n)[1]))
def scene_switch_waking(s):
    """The line that wakes is stopped. An answer that the person sends isn't one, and is typed."""
    n = json.loads(s.side.agent(s.b, "ask", "--json", "--title", "Which?", "--option", "A. Day", "--option", "B. Night")[1])["ticket"]["number"]
    def other():
        s.person("comment", text="Hm"); held(s, s.n); source = json.loads(s.side.ticket(n)[1])["ticket"]["asked_by"]["from"]["source"]
        s.log.append(s.side.person("answer", {"number": n, "revision": 1, "answer": "choice", "option": "A. Day", "text": "Go.", "send": {"source": source, "text": answered(n)}})[0]); time.sleep(2)
    switch(s, "waking", other); s.keep(n)
def scene_switch_assigning(s):
    """The line that is only for another agent's assigning is stopped. One for the person's comment is typed."""
    n = json.loads(s.side.agent(s.b, "new", "--json", "--title", "Paint")[1])["ticket"]["number"]
    m = json.loads(s.side.agent(s.b, "ask", "--json", "--title", "Good?", "--review")[1])["ticket"]["number"]
    def other(): s.log.append(s.side.agent(s.b, "assign", str(n), s.a.terminal)[0]); s.log.append(s.side.person("comment", {"number": m, "text": "Hm"})[0]); held(s, n); held(s, m)
    switch(s, "assigning", other); s.keep(n); s.keep(m)
def scene_tui(s): s.answer(); time.sleep(1); s.person("comment", text="Hm"); time.sleep(4)


def without(side):
    """What a Shepherdr answers that can't use its tickets folder"""
    asked = [("GET", "1", None), ("HEAD", "1", None), ("GET", "new", None), ("POST", "1", b"{}"), ("POST", "x", b"{}")]
    asked += [("POST", name, body) for name in ["new", "comment", "projects/save", "waking"] for body in (b"{}", b"", b" " * 140000)]
    said = [side.ask(*a) for a in asked] + [side.ask("POST", "new", b"{}", kind="text/plain"), side.ask("POST", "new", b"{}", origin="http://other.example")]
    return [(status, text, {k: v for k, v in more.items() if k != "Content-Security-Policy"} if more else more) for status, text, more in said], len(side.lists())


def outside(side, n):
    """What needs no agent: odd requests, commands and files from outside Herdr, and the page's list"""
    got = {}
    ids = r'"current":\{"workspace_id":"[^"]*","pane_id":"[^"]*","terminal_id":"[^"]*"\}|(?<="id":")sp-[01](?=")|\bt[0-9][0-9a-z]*\b'
    calm = lambda text: re.sub(ids, "ID", re.sub(r"\b[0-9a-f]{16,64}\b", "HEX", re.sub(r"\b1\d{12}\b|\d{4}-\d\d-\d\d[T ][0-9:.]+Z?", "TIME", text.replace(f"{side.who}-", "").replace(side.program, "PROGRAM").replace(str(side.port), "PORT").replace(f"{F}/{side.who}", "RUN"))))
    def ask(*args, **more):
        a = side.ask(*args, **more)
        got[f"{args} {more}"[:200]] = (a[0], calm(a[1]), {k: v for k, v in a[2].items() if k not in ("Content-Length", "Transfer-Encoding", "Content-Security-Policy")} if a[2] else a[2])
    for path in ["", str(n), "0", "-1", "01", "+1", "x", "99999", "9" * 30, f"{n}/", f"{n}/x", "%31", "new", "projects"]: ask("GET", path, None)
    names = ["answer", "new", "assign", "watchers/add", "watchers/remove", "move", "waits-on/add", "waits-on/remove", "comment", "finish", "drop", "delete", "edit", "move-tickets", "projects/save", "projects/delete", "waking", "assigning"]
    for name in names + ["x", "Answer", "answer/", "1"]:
        for body in [b"", b"{}", b"[]", b'{"x":1}', b'{"number":99999}', b'{"number":1}{}', b"\xff"]: ask("POST", name, body)
    ask("POST", "comment", b'{"number":%d,"text":"%s"}' % (n, b"a" * 131000)); ask("POST", "comment", b" " * 140000)
    ask("POST", "waking", b'{"on":true}', kind="text/plain"); ask("POST", "waking", b'{"on":true}', origin="http://other.example"); ask("PUT", "waking", b'{"on":true}'); ask("DELETE", "1", None)
    ask("POST", "projects/save", {"name": "Harbour \u202e", "spaces": []}); ask("POST", "assigning", {"on": True})
    env = {**ENV, "XDG_RUNTIME_DIR": f"{F}/{side.who}"}
    def run(program, *words):
        done = subprocess.run([program, *words], env=env, cwd=f"{F}/home", stdin=subprocess.DEVNULL, capture_output=True, timeout=20)
        got[f"{words}"] = (done.returncode, calm(done.stdout.decode()), calm(done.stderr.decode()))
    with open(f"{F}/home/a \u202e.txt", "w") as f: f.write("text")
    run(GO, "share", "--ticket", str(n), f"{F}/home/a \u202e.txt"); run(GO, "share", "--ticket", "99999", f"{F}/home/a \u202e.txt")
    for words in [[], ["help"], ["x"], ["list"], ["list", "--json"], ["show", str(n)], ["show", "99999"], ["new", "--title", b"bad \xff\xfe byte"], ["ask", "--title"], ["note", str(n), "From outside"], ["agents"], ["projects"], ["-socket", "/nowhere/s", "list"], ["list", "-socket", "/nowhere/s"]]: run(side.program, "ticket", *words)
    lists = side.lists()
    got["the page's list"], got["how often"] = calm(lists[-1] if lists else "none"), len(lists)
    got["an older page's lists"] = len(side.lists("")) + len(side.lists("?tickets=4"))
    return got


STATES = {"saved_away": "blocked", "done": "done", "works": "working", "blocked": "blocked", "failed": "error", "waits": "working"}
subprocess.run([CORE, "server", "start"], executable=CORE, env=ENV, cwd=f"{F}/home", check=True, stdout=subprocess.DEVNULL)
herdr = subprocess.Popen([TUI, "server"], env=ENV, cwd=f"{F}/home", stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
sides = []
try:
    until("the Herdr TUI starts", lambda: os.path.exists(TUI_SOCKET))
    time.sleep(0.5)
    sides = [Side("go", GO, PORT), Side("blood", BLOOD, PORT + 1)]
    for s in sides: s.person("waking", {"on": True})
    names = sys.argv[7:] or [n[6:] for n in globals() if n.startswith("scene_")]
    scenes = [[Scene(side, n, STATES.get(n, "idle"), n == "tui") for side in sides] for n in names]
    for n, pair in zip(names, scenes):
        if n in ("who", "unblocked", "draft_given", "switch_waking", "switch_assigning"):
            for s in pair: s.b = Agent(s.side, n + "-b")
    # Each side has a space of its own, with a name to be careful with, whose second tab has the agent.
    def block(i, terminal): return {"type": "block", "id": f"pa-{i}", "content": {"terminal": terminal}}
    def tab(i, name, *blocks): return {"id": f"tb-{i}", "name": name, "root": {"type": "row", "id": f"r-{i}", "children": list(blocks)}}
    if "space" in names:
        at, extra = scenes[names.index("space")], scenes[0]
        spaces = [{"id": f"sp-{i}", "name": 'the "person"\u202e', "folder": f"{F}/home", "tabs": [tab(f"{i}a", "", block(f"{i}a", extra[i].a.terminal)), tab(f"{i}b", "art", block(f"{i}b", at[i].a.terminal))]} for i in (0, 1)]
        core("doc.set", {"name": "herdr-app", "value": {"version": 5, "spaces": spaces}, "version": core("doc.get", {"name": "herdr-app"})["version"]})
    time.sleep(2)
    for pair in scenes:
        for s in pair: s.ask()
    time.sleep(2)
    with ThreadPoolExecutor(64) as pool:
        for job in [pool.submit(globals()["scene_" + n], s) for n, pair in zip(names, scenes) if not n.startswith(ALONE) for s in pair]: job.result()
        # A switch is for the whole program, and `many` fills it, so these go one after the other.
        for n, pair in zip(names, scenes):
            if n.startswith(ALONE): list(pool.map(globals()["scene_" + n], pair))
    last = [outside(s, scenes[0][i].n) for i, s in enumerate(sides)]
    for what, one, other in zip(last[0], last[0].values(), last[1].values()): compare(what, one, other)
    for n, (one, other) in zip(names, scenes):
        compare(f"{n}: number", one.n, other.n)
        compare(f"{n}: replies", plain(repr(one.log), one.a), plain(repr(other.log), other.a))
        compare(f"{n}: typed", one.a.typed(), other.a.typed())
        t = [plain(json.dumps(json.loads(s.side.ticket(s.n)[1]), sort_keys=True), s.a) for s in (one, other)]
        compare(f"{n}: ticket", *t)
        print(f"{n}: {one.a.typed()!r}\n    {[x[1:] if type(x) is tuple else x for x in one.log]}\n    {t[0][:3000]}")
    for s in sides: s.stop(); os.chmod(f"{F}/shared-{s.who}/tickets", 0o755)
    sides = [Side("go", GO, PORT), Side("blood", BLOOD, PORT + 1)]
    off = [without(s) for s in sides]
    print(f"without tickets: {[(a[0], a[2].get('Allow') if a[2] else None) for a in off[0][0]]}, {off[0][1]} lists")
    for one, other in zip(off[0][0], off[1][0]): compare("without tickets", one, other)
    compare("without tickets: lists", off[0][1], off[1][1])
finally:
    compare("both stop with 0", *[s.stop() for s in sides]) if len(sides) == 2 else [s.stop() for s in sides]
    herdr.terminate()
    herdr.wait()
    subprocess.run([CORE, "server", "stop"], env=ENV, cwd=f"{F}/home", stdout=subprocess.DEVNULL)
print("\n".join(wrong))
print(f"{same} equal, {len(wrong)} not; {F}")
sys.exit(1 if wrong else 0)
