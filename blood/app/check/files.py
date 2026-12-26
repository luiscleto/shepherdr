#!/usr/bin/env python3
"""Sends files to agents in both Herdrs through today's Shepherdr and this one, and compares the
answers, what the agents got and what is on the disk.

    files.py GO_PROGRAM BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT HERDR [SECONDS]

Uses two ports. NEW_FOLDER's path must be short, because sockets go below it. About a minute.
With SECONDS it only sends spoiled bodies, for that long.
"""
import os, random, stat, sys, threading

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *

os.symlink(sys.argv[6], f"{FOLDER}/bin/herdr")
SPACES = {"go": "space-a", "blood": "space-b"}    # of one length, so that both get the same damage
OCTETS = "Content-Type: application/octet-stream"


class Agent:
    """A stand-in for an agent, which keeps what is typed into it. Each program has its own, in each Herdr."""
    def __init__(self, herdr, who):
        self.herdr, self.got = herdr, f"{FOLDER}/got-{herdr}-{who}"
        script = f"{FOLDER}/bin/agent-{herdr}-{who}.sh"
        open(script, "w").write(f"#!/bin/sh\nPATH=$PATH:/usr/bin:/bin\nstty raw -echo\nprintf '\\033]7501;state=idle:app=claude-code\\007'\nexec cat >{self.got}\n"); os.chmod(script, 0o755)
        if herdr == "core":
            self.pane = ask("terminal.run", cwd=HERDR["HOME"], argv=[script], keep=True, no_notify=True, no_parent=True)["address"]
        else:
            made = tui("workspace.create", cwd=HERDR["HOME"], label=f"Engine {who} <ü>", focus=False)
            self.pane, self.space = made["root_pane"]["pane_id"], made["workspace"]["workspace_id"]
            tui("pane.send_input", pane_id=self.pane, text=f"exec {script}", keys=["enter"])
            tui("pane.report_agent", pane_id=self.pane, source="check", agent="claude", state="idle", message="")

    def read(self): return open(self.got, "rb").read() if os.path.exists(self.got) else b""


def body(agent, data=(("a.txt", b"one"),), rest=b"", **more):
    head = {"controller": "", "intent": "", "files": [{"name": n, "size": len(d)} for n, d in data], "pane_id": agent.pane, "takeover": False, "terminal_id": agent.terminal, "text": "", "workspace_id": agent.space, **more}
    return json.dumps(head).encode() + b"\n" + b"".join(d for _, d in data) + rest


def send(p, agent, data, *headers, kind=OCTETS, length=None):
    return unframed(p.get(f"/api/terminal/files?herdr={agent.herdr}", *([kind] if kind else []), f"Content-Length: {len(data) if length is None else length}", *headers, method="POST", body=data))


def disk(p):
    """Everything below the upload folder, and the two files that say whose it is, without what differs by itself."""
    found = []
    for where, _, names in sorted(os.walk(f"{FOLDER}/{p.name}/up")):
        found.append((where, stat.filemode(os.stat(where).st_mode)))
        for n in sorted(names): s = os.stat(f"{where}/{n}"); found.append((f"{where}/{n}", stat.filemode(s.st_mode), open(f"{where}/{n}", "rb").read() if s.st_size < 5000 else s.st_size))
    for n in ("uploads.json", "uploads-core.json"):
        path = f"{FOLDER}/{p.name}/config/shepherdr/{n}"
        if os.path.exists(path): found.append((n, stat.filemode(os.stat(path).st_mode), open(path).read()))
    return calm(p, repr(sorted(found)))


def calm(p, text): return re.sub(r"(?<![0-9a-f])[0-9a-f]{32}(?![0-9a-f])", "-", text).replace(f"/{p.name}/", "/-/").replace(f"Engine {p.name}", "Engine -").replace(f"Engine-{p.name}", "Engine--").replace(agents["tui"][p.name].space, "SPACE").replace(SPACES[p.name], "SPACE")


def apart(a, b):
    """Where two results part."""
    at = next((i for i, (x, y) in enumerate(zip(a, b)) if x != y), min(len(a), len(b)))
    return f"\n    go    …{a[max(at - 90, 0):at + 300]}\n    blood …{b[max(at - 90, 0):at + 300]}"


def both(what, step):
    a, b = (calm(p, repr(step(p, {h: agents[h][p.name] for h in agents}))) for p in programs)
    check(what, a == b, apart(a, b))


def typed(agent, step):
    """The answer to `step`, and what the agent got meanwhile."""
    before = len(agent.read()); answer = step(); time.sleep(0.35)
    return answer, agent.read()[before:]


def controls(p, agent):
    """A page that controls the agent's terminal, and its handle."""
    page = p.page(f"/api/terminal?herdr={agent.herdr}&pane={agent.pane}&terminal={agent.terminal}&mode=control&cols=80&rows=24"); end = time.monotonic() + 4
    while time.monotonic() < end:
        for m in map(json.loads, list(page.came)):
            if m["type"] == "terminal.controller": time.sleep(0.2); return page, m["handle"]
        time.sleep(0.02)
    sys.exit(f"{p.name} doesn't control {agent.herdr}: {page.notes()}")


def spoiled(dice, data):
    """A few random changes, mostly in the JSON."""
    for _ in range(dice.randrange(5)):
        at = dice.randrange(min(len(data), 330) + 1); n = dice.randrange(1, 12)
        data = dice.choice((lambda: data[:at] + data[at + n:], lambda: data[:at] + bytes([dice.randrange(256)]) + data[at + 1:], lambda: data[:at] + dice.choice((b"{", b"}", b"[", b"]", b'"', b"\\", b",", b":", b"\n", b"null", b"-1", b"1e2", b"\\u00e9", b"\\ud800", b"\xff", b'"files":[],', b'"TEXT":"x",', b" ")) + data[at:], lambda: data[:at] + data[at:at + n] * 2 + data[at + n:], lambda: data[:at]))()
    return data


def spoil_for(seconds):
    """Core without a page refuses every send at the end, so nothing is typed whatever gets through."""
    end, seen, different = time.monotonic() + seconds, [0] * 6, []
    def one(k):
        dice = random.Random(k + int(time.time()) * 10)
        while time.monotonic() < end and len(different) < 6:
            some = [(dice.choice(("a", "ü.txt", "x/y")), bytes(dice.randrange(256) for _ in range(dice.randrange(20)))) for _ in range(dice.randrange(1, 4))]
            text = dice.choice(("", "hé\n"))
            heads = {p.name: spoiled(random.Random(s), body(agents["core"][p.name], some, text=text)) for s in [dice.randrange(2**60)] for p in programs}
            answers = [re.sub(r"Date: [^\r]*", "", calm(p, repr(send(p, agents["core"][p.name], heads[p.name])))) for p in programs]
            seen[k] += 1
            if answers[0] != answers[1]: different.append((heads["blood"], answers))
    threads = [threading.Thread(target=one, args=(k,)) for k in range(6)]; [t.start() for t in threads]; [t.join() for t in threads]
    check(f"{sum(seen)} spoiled bodies", not different, "\n" + "\n".join(f"  {h!r:.700}{apart(*a)}" for h, a in different))
    both("no file is left of them", lambda p, a: disk(p))
    check("both still run", all(p.process.poll() is None for p in programs))


programs, herdr = [], start_tui(sys.argv[6])
try:
    hc("server", "start")
    agents = {h: {name: Agent(h, name) for name in ("go", "blood")} for h in ("core", "tui")}
    layout(*(space(SPACES[name], f"Core Engine {name} <ü>", HERDR["HOME"], agents["core"][name].pane) for name in ("go", "blood")))
    for name in ("go", "blood"): agents["core"][name].space = SPACES[name]
    for name, path in (("go", GO), ("blood", BLOOD)):
        os.makedirs(f"{FOLDER}/{name}/up")
        programs.append(Program(path, name, PORT + len(programs), ("-no-sign-in", "-upload-parent", f"{FOLDER}/{name}/up", "-upload-limit", "4MiB")))
    for p in programs:
        home = p.page("/api/home"); end = time.monotonic() + 5
        while time.monotonic() < end:
            state = json.loads(home.states()[-1]) if home.states() else None
            ids = {t["pane_id"]: (t["terminal_id"], t.get("agent")) for h in agents for w in ((state or {}).get(h, {}).get("home") or {}).get("workspaces", []) for tab in w["tabs"] for t in tab["terminals"]}
            if all(agents[h][p.name].pane in ids for h in agents): break
            time.sleep(0.05)
        for h in agents: agents[h][p.name].terminal = ids[agents[h][p.name].pane][0]
        time.sleep(0.4); home.close()

    if len(sys.argv) > 7: spoil_for(int(sys.argv[7])); sys.exit(bool(failed))

    # Refusals
    for h in agents:
        x = lambda a: body(a[h])
        both(f"{h}: another type", lambda p, a: [send(p, a[h], x(a), kind=k) for k in ("Content-Type: application/json", None, OCTETS + "; charset=utf-8")])
        both(f"{h}: broken JSON", lambda p, a: [send(p, a[h], d) for d in (b"", b"{", b"{}", b"{}\n", b"[]\n", b"x\n", b'{"a":1}\n', x(a).replace(b"\n", b" ", 1), x(a).replace(b"\n", b"", 1), b" \n" + x(a), x(a).replace(b", ", b",\n"))])
        for what, more in {"a wrong space": {"workspace_id": "x"}, "a bad space": {"workspace_id": "-x"}, "a wrong terminal": {"terminal_id": "x"}, "no pane": {"pane_id": ""}, "no files": {"files": []}, "a negative size": {"files": [{"name": "a", "size": -1}]},
                "huge sizes": {"files": [{"name": "a", "size": 2**63 - 1}, {"name": "a", "size": 1}]}, "over the limit": {"files": [{"name": "a", "size": 4 * 2**20 + 1}]}, "an intent alone": {"intent": "submit"}, "a short handle": {"controller": "x", "intent": "submit"},
                "a strange handle": {"controller": "0" * 64, "intent": "submit"}, "a handle and takeover": {"controller": "0" * 64, "intent": "submit", "takeover": True}, "a field too many": {"x": 1}, "a wrong type": {"text": 1}}.items():
            both(f"{h}: {what}", lambda p, a: send(p, a[h], body(a[h], **more)))
        both(f"{h}: a long name list", lambda p, a: [send(p, a[h], body(a[h], text="x" * n)) for n in (2**20 - 2000, 2**20 + 10)] if h == "core" else 0)
        both(f"{h}: too few bytes", lambda p, a: "Files were not sent" in (lambda s: (s.shutdown(socket.SHUT_WR), s.recv(9000).decode())[1])(p.raw("POST", f"/api/terminal/files?herdr={h}", OCTETS, "Content-Length: 900", body=body(a[h])[:-1])))
    both("another Herdr", lambda p, a: [p.get(f"/api/terminal/files{q}", OCTETS, "Content-Length: 0", method="POST") for q in ("", "?herdr=x")]); both("GET", lambda p, a: p.get("/api/terminal/files?herdr=core"))
    both("nothing is left of them", lambda p, a: (disk(p), a["core"].read(), a["tui"].read()))

    # Sends
    many = [("plan ü.md", b"# Plan"), ("../../etc/passwd", b"x"), ("a.txt", b"1"), ("a.txt", b"2"), ("$(rm) `x`;'.sh", b""), (".shepherdr-upload", b"mine"), ("big.bin", os.urandom(3_000_000))]
    both("core: without a page", lambda p, a: typed(a["core"], lambda: send(p, a["core"], body(a["core"]))))
    both("tui: without a page", lambda p, a: typed(a["tui"], lambda: send(p, a["tui"], body(a["tui"], many, text="Look at\nthese \x1b[201~ files\r\nplease"))))
    both("the files", lambda p, a: disk(p))
    for h in agents:
        def through(p, a):
            page, handle = controls(p, a[h]); said = []
            say = lambda d: typed(a[h], lambda: send(p, a[h], d))
            said.append(say(body(a[h], many, controller=handle, intent="submit", text="Look <here>"))); said.append(say(body(a[h], controller=handle, intent="insert"))); said.append(say(body(a[h], controller=handle, intent="submit")))
            said.append(say(body(a[h], controller=handle, intent="submit", rest=b"more"))); said.append(say(body(a[h], controller=handle[::-1], intent="submit")))
            page.say(type="terminal.input", request_id=5, text="typed"); time.sleep(0.3)
            if h == "tui": said.append(say(body(a[h]))); said.append(say(body(a[h], takeover=True))); time.sleep(0.5)
            notes = page.notes(); page.close(); time.sleep(0.6); said.append(say(body(a[h], controller=handle, intent="submit"))); return said, notes, a[h].read().split(b"/")[-1]
        both(f"{h}: through its page", through)
    both("all files", lambda p, a: disk(p))

    # A browser that leaves when `herdr` has some of the text and takes no more
    real = os.readlink(f"{FOLDER}/bin/herdr"); os.remove(f"{FOLDER}/bin/herdr"); frame = {"type": "terminal.frame", "seq": 1, "encoding": "ansi", "width": 80, "height": 24, "full": True, "bytes": "YQ=="}
    open(f"{FOLDER}/bin/herdr", "w").write(f"#!/bin/sh\necho '{json.dumps(frame)}'\nexec /bin/sleep 25\n"); os.chmod(f"{FOLDER}/bin/herdr", 0o755)
    def leaves(p, a):    # Today's program kills `herdr` and then writes down the broken pipe, so the reason in the log isn't compared.
        server = p.process.pid if p.name == "go" else children(p.process.pid)[0]; logged = lambda: [re.sub(r"^time=\S+ | error=.*", "", l) for l in open(f"{FOLDER}/{p.name}.log") if "file send" in l]
        before = len(logged()); data = body(a["tui"], text="x" * 300_000); s = p.raw("POST", "/api/terminal/files?herdr=tui", OCTETS, f"Content-Length: {len(data)}", body=data); time.sleep(2.5)
        waits = len(children(server)); s.close(); end = time.monotonic() + 8
        while children(server) and time.monotonic() < end: time.sleep(0.05)
        print(f"      {p.name}: herdr is gone {8 - end + time.monotonic():.1f} s after the browser"); time.sleep(0.3); return waits, len(children(server)), logged()[before:], disk(p)
    both("tui: the browser leaves while herdr takes no more", leaves)
    os.remove(f"{FOLDER}/bin/herdr"); os.symlink(real, f"{FOLDER}/bin/herdr")

    # A send that is still arriving when its space closes, or when Shepherdr stops
    def arriving(p, agent, size=2_000_000):
        s = p.raw("POST", f"/api/terminal/files?herdr={agent.herdr}", OCTETS, f"Content-Length: {len(body(agent)) + size}", body=body(agent, [("slow.bin", b"")]).replace(b'"size": 0', b'"size": %d' % size) + b"x" * 1000)
        end = time.monotonic() + 3
        while "slow.bin" not in str(list(os.walk(f"{FOLDER}/{p.name}/up"))) and time.monotonic() < end: time.sleep(0.02)
        return s, "slow.bin" in str(list(os.walk(f"{FOLDER}/{p.name}/up")))
    def said(s):
        try: return unframed(re.sub(rb"Date: [^\r]*", b"Date: -", s.recv(9000)).decode()).encode()
        except OSError as e: return repr(e).encode()
    def closes(p, a):
        s, came = arriving(p, a["tui"]); began = time.monotonic(); tui("workspace.close", workspace_id=a["tui"].space)
        answer = said(s).replace(b" 'wasm-unsafe-eval'", b""); quick = time.monotonic() - began < 2; s.close(); time.sleep(0.5); return came, answer, quick, disk(p)
    both("its space closes meanwhile", closes)
    def stops(p, a):
        s, came = arriving(p, a["core"]); began = time.monotonic(); p.process.send_signal(signal.SIGTERM); code = p.process.wait(12)
        return came, code, 4.5 < time.monotonic() - began < 7, disk(p)
    both("Shepherdr stops meanwhile", stops)
finally:
    for p in Program.every: p.stop()
    hc("server", "stop"); herdr.terminate(); herdr.wait(10)
for name in ["go", "blood"]: print(f"-- log of {name}"); print("\n".join(re.sub(r"^time=\S+ ", "", l)[:230] for l in open(f"{FOLDER}/{name}.log").read().splitlines()[-9:]))
print("failed:", failed or "nothing")
sys.exit(bool(failed))
