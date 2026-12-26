#!/usr/bin/env python3
"""The rows of parity/herdr.md and parity/access.md that no other check here shows: starts that go
wrong, every address, Herdrs of other versions, the ends of a terminal and pages that don't keep up.
Runs today's Shepherdr and this one on real, isolated Herdrs and compares.

    rows.py GO_PROGRAM BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT HERDR [PART...]

PART is starts, users, kills, addresses, versions, ends, pipes, slow or lists. Uses four ports.
NEW_FOLDER's path must be short. About a minute.
"""
import os, random, resource, shutil, sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
PARTS = sys.argv[7:]
from tools import *
from concurrent.futures import ThreadPoolExecutor
from relay import Relay

NAMES = [("go", GO), ("blood", BLOOD)]
HERDR_TUI = shutil.copy(sys.argv[6], f"{FOLDER}/bin/herdr")
pool = ThreadPoolExecutor(2)
each = lambda step: list(pool.map(lambda i: step(i, *NAMES[i]), range(2)))    # both at the same time


def same(what, step):
    a, b = each(step)
    check(what, a == b and bool(a), f"\n  go    {a!r:.1800}\n  blood {b!r:.1800}")
    return a


def calm(text, name, port):
    """Without what differs between the two by itself."""
    text = re.sub(r"(?m)^time=\S+ |^\d{4}/\d\d/\d\d \d\d:\d\d:\d\d ", "", text).replace(f"{FOLDER}/{name}", "FOLDER").replace(GO, "PROGRAM").replace(BLOOD, "PROGRAM").replace(str(port), "PORT")
    return re.sub(r"#trust=\S+|(?m:^[ █▀▄]+$)", "-", text)


# Starts

def brief(name, path, port, *options, herdr=True, **around):
    """Starts it, asks for its health, and stops it. Answers how it ended and all it said."""
    env = {k: v for k, v in {**environment(name), **around}.items() if v is not None}
    if not herdr: env["PATH"] = f"{FOLDER}/nothing"
    p = subprocess.Popen([path, *options, "-listen", f"127.0.0.1:{port}"], env=env, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    end, up = time.monotonic() + 4, False
    while time.monotonic() < end and p.poll() is None and not up:
        try: socket.create_connection(("127.0.0.1", port), 1).close(); up = True
        except OSError: time.sleep(0.02)
    if up: time.sleep(0.3); p.terminate()
    said = p.communicate(timeout=12)[0].decode()
    return up, p.returncode, calm(said, name, port)


def starts():
    state = lambda name, *more: os.path.join(f"{FOLDER}/{name}/config/shepherdr", *more)
    data = lambda name, *more: os.path.join(f"{FOLDER}/{name}/data/shepherdr/shared", *more)
    def write(path, text, mode=0o600): os.makedirs(os.path.dirname(path), mode=0o700, exist_ok=True); open(path, "w").write(text); os.chmod(path, mode)
    def case(what, *options, before=lambda name: None, after=lambda name: None, **more):
        def step(i, name, path):
            before(name)
            try: return brief(name, path, PORT + i, *options, **more)
            finally: after(name)
        return same(f"start: {what}", step)
    off = "-no-sign-in"
    case("with herdr on PATH", off); case("without it", off, herdr=False)
    case("without a folder for running programs", off, XDG_RUNTIME_DIR=None)
    case("a custom Herdr Core", off, "-herdr-core-socket", f"{FOLDER}/none.sock"); case("a custom Herdr TUI", off, "-herdr-socket", f"{FOLDER}/none.sock")
    case("a named origin", off, "-no-sign-in-origin", "https://a.example"); case("protected", "-public-origin", "https://a.example"); case("protected again")
    case("debug", off, "-log-level", "debug"); case("errors only", off, "-log-level", "error")
    for what, file in {"notifications": "notifications.json", "sign-in": "access.json", "files for the Herdr TUI": "uploads.json", "files for Herdr Core": "uploads-core.json"}.items():
        for how, text in {"broken": "{", "of a newer kind": '{"version":99}'}.items():
            kept = {}
            def before(name, file=file, text=text): p = state(name, file); kept[name] = open(p).read() if os.path.exists(p) else None; write(p, text)
            def after(name, file=file): os.remove(state(name, file)); kept[name] is None or write(state(name, file), kept[name])
            case(f"{what} {how}", *([] if file == "access.json" else [off]), before=before, after=after)
            if file == "notifications.json": case(f"{what} {how}, protected", before=before, after=after)
    # Shared files and tickets
    index = "shared.json"
    def swap(place, make):
        def before(name): os.path.lexists(place(name)) and os.rename(place(name), place(name) + ".kept"); make(place(name))
        def after(name): shutil.rmtree(place(name)) if os.path.isdir(place(name)) else os.path.lexists(place(name)) and os.remove(place(name)); os.path.lexists(place(name) + ".kept") and os.rename(place(name) + ".kept", place(name))
        return {"before": before, "after": after}
    case("a broken list of shared files", off, **swap(lambda n: data(n, index), lambda p: write(p, "{")))
    case("a file where the tickets go", off, **swap(lambda n: data(n, "tickets"), lambda p: write(p, "x")))
    case("a file where shared files go", off, **swap(lambda n: data(n), lambda p: write(p, "x")))
    case("something in the way of the share socket", off, **swap(lambda n: f"{FOLDER}/{n}/run/shepherdr/share.sock", lambda p: write(p, "x")))
    case("an open folder for the share socket", off, before=lambda n: os.chmod(f"{FOLDER}/{n}/run/shepherdr", 0o755), after=lambda n: os.chmod(f"{FOLDER}/{n}/run/shepherdr", 0o700))
    for option in ["none/share.sock", "run/own.sock"]: same(f"start: the share socket {option}", lambda i, name, path: brief(name, path, PORT + i, off, "-share-socket", f"{FOLDER}/{name}/{option}"))
    # Another Shepherdr has everything already.
    held = [Program(path, name, PORT + 2 + i, custom=False) for i, (name, path) in enumerate(NAMES)]
    case("beside another one", off); case("beside another one, protected"); same("start: beside another one that has only its shared files", lambda i, name, path: brief(name, path, PORT + i, off, XDG_CONFIG_HOME=f"{FOLDER}/{name}/other", XDG_RUNTIME_DIR=f"{FOLDER}/{name}/other"))
    taken = [socket.create_server(("127.0.0.1", PORT + i)) for i in range(2)]
    for p in held: p.stop()
    def occupied(i, name, path):
        p = subprocess.run([path, off, "-listen", f"127.0.0.1:{PORT + i}"], env=environment(name), stdin=subprocess.DEVNULL, capture_output=True, timeout=10)
        return p.returncode, calm((p.stdout + p.stderr).decode(), name, PORT + i)
    same("start: a port that is taken", occupied)
    for s in taken: s.close()

    # A folder that can't be written while a sign-in changes it
    for words in [("invite",), ("devices",), ("revoke", "x"), ("reset",)]:
        def step(i, name, path):
            before = open(state(name, "access.json")).read(); os.chmod(state(name), 0o500)
            try: p = subprocess.run([path, "access", *words], env=environment(name), stdin=subprocess.DEVNULL, capture_output=True, timeout=10)
            finally: os.chmod(state(name), 0o700)
            return p.returncode, calm((p.stdout + p.stderr).decode(), name, PORT), open(state(name, "access.json")).read() == before, sorted(os.listdir(state(name)))
        same(f"access {words[0]} in a folder that can't be written", step)


# Another user at the share socket

def users():
    """The same words on the share socket from this user and from another one, for whom the folder is opened."""
    both = [Program(path, f"{name}-users", PORT + i) for i, (name, path) in enumerate(NAMES)]; time.sleep(0.3)
    say = "import socket, sys; s = socket.socket(socket.AF_UNIX); s.settimeout(5); s.connect('share.sock'); s.sendall(b'{\"claim\":{}}\\n{\"size\":-1,\"link\":9}\\n'); print(s.recv(4096))"
    def step(i, name, path):
        place = f"{FOLDER}/{name}-users/run/shepherdr"; os.chmod(place, 0o755); os.chmod(f"{place}/share.sock", 0o666)
        other = ["unshare", "--map-root-user", "--map-auto", "setpriv", "--reuid", "7", "--regid", "7", "--clear-groups"]
        out = [subprocess.run([*who, sys.executable, "-I", "-c", say], cwd=place, capture_output=True, text=True, timeout=10) for who in ([], other)]
        return [(o.returncode, o.stdout, o.stderr.strip().split("\n")[-1]) for o in out]
    mine, others = same("the share socket hears this user and no other", step)
    check("the other one got no word", mine[1] not in ("", "b''\n") and (others[1] == "b''\n" or "ConnectionReset" in others[2]), f"{mine} {others}")
    for p in both: p.stop()


# Addresses

def addresses():
    for mode, options, host in [("open", ("-no-sign-in",), None), ("protected", ("-public-origin", "https://a.example"), "a.example")]:
        shutil.rmtree(f"{FOLDER}/one/config", ignore_errors=True)
        both = [Program(path, f"{name}-{mode}", PORT + i, options, host=host) for i, (name, path) in enumerate(NAMES)]
        wrong, count = [], 0
        for address in ADDRESSES:
            for method in ["GET", "HEAD", "POST", "PUT", "DELETE", "OPTIONS"]:
                for headers in [["Content-Length: 2", "Content-Type: application/json"], ["Content-Length: 2"]] if method in ("POST", "DELETE") else [[]]:
                    body = b"{}" if headers else b""
                    a, b = pool.map(lambda p: calm(p.get(address, *headers, *(["X-Forwarded-Proto: https"] if host else []), method=method, body=body), p.name, p.port), both)
                    # The page itself is another one, and it is sent smaller.
                    if "text/html" in a and "<html" in a or method == "HEAD" and "\r\nCache-Control: no-cache" in a: a, b = a[:15], b[:15]
                    count += 1; a == b or wrong.append(f"{method} {address} {headers[1:]}\n    go    {a!r:.500}\n    blood {b!r:.500}")
        check(f"{count} requests, {mode}", not wrong, "\n  " + "\n  ".join(wrong[:12]) + f"\n  {len(wrong)} in all")
        for p in both: p.stop()


# Herdrs of other versions, and what each is asked

def log_of(name, port): return calm(open(f"{FOLDER}/{name}.log").read(), name, port)


def versions():
    tries = [("tui", v) for v in ["0.8.9", "0.9.0", "0.9.6", "1.0.0", "0.9.5-beta.1", "0.9.5+more", "0.9", "banana", ""]] + [("core", v) for v in ["0.1.14", "0.1.15", "0.1.24", "0.1.23-rc.1", "0.2.0", "x", ""]]
    for n, (side, version) in enumerate(tries):
        old = {"tui": b'"version":"0.9.5"', "core": b'"version":"0.1.23"'}[side]
        def step(i, name, path):
            seen = []
            def change(line): seen.append(old in line); return line.replace(old, f'"version":{json.dumps(version)}'.encode())
            relay = Relay(f"{FOLDER}/v{i}.sock", TUI if side == "tui" else SOCKET, change); me = f"{name}-v{n}"
            other = {"tui": SOCKET, "core": TUI}[side]
            p = Program(path, me, PORT + i, ("-no-sign-in", "-herdr-socket", relay.path if side == "tui" else other, "-herdr-core-socket", relay.path if side == "core" else other), custom=False)
            home = p.page("/api/home"); time.sleep(1.1)
            state = json.loads(home.states()[-1])[side]; state.pop("home", None)
            # A second read of the same Herdr says nothing twice.
            (tui if side == "tui" else ask)(*[("workspace.create",), ("terminal.list",)][side == "core"], **({"cwd": HERDR["HOME"], "label": "more", "focus": False} if side == "tui" and i == 0 else {})) if not (side == "tui" and i) else None
            time.sleep(0.5); p.stop(); relay.close()
            return any(seen), state, [l.replace(relay.path, "SOCKET") for l in log_of(me, PORT + i).splitlines() if "ersion" in l or "older" in l or "newer" in l or "outside" in l]
        same(f"a {side} that says {version!r}", step)


def requests():
    """The same things done in a terminal of the Herdr TUI: the same requests, with the same numbers."""
    pane = tui("workspace.create", cwd=HERDR["HOME"], label="asked", focus=False)["root_pane"]["pane_id"]; time.sleep(0.3)
    def step(i, name, path):
        relay = Relay(f"{FOLDER}/r{i}.sock", TUI); os.symlink(TUI[:-5] + "-client.sock", f"{FOLDER}/r{i}-client.sock"); p = Program(path, f"{name}-asked", PORT + i, ("-no-sign-in", "-herdr-socket", relay.path, "-herdr-core-socket", f"{FOLDER}/none.sock"), custom=False)
        home = p.page("/api/home"); time.sleep(0.8)
        ids = {t["pane_id"]: t["terminal_id"] for w in json.loads(home.states()[-1])["tui"]["home"]["workspaces"] for tab in w["tabs"] for t in tab["terminals"]}
        time.sleep(i * 2.5)    # one after the other, because both type into the same terminal
        page = p.page(f"/api/terminal?herdr=tui&pane={pane}&terminal={ids[pane]}&mode=takeover&cols=80&rows=24"); time.sleep(0.8)
        for n in range(3): page.say(type="terminal.send-key", request_id=n, key="enter"); time.sleep(0.2)
        notes = [n for n in page.notes() if "handle" not in n]; page.close(); time.sleep(0.4); p.stop(); relay.close()
        # Reads come when something changes, so only their names and the start of their numbers count.
        first = {}
        for id, method in relay.asked: first.setdefault((method, id.strip('"').rsplit(":", 1)[0]), id)
        keys = [a for a in relay.asked if "send" in a[1]]
        return sorted(first), sorted(set(first.values()))[:2], keys, notes
    print("      asked of the Herdr TUI:", same("the requests to the Herdr TUI", step)[2])


# The ends of a terminal

def raw_frames(p, path, *send, seconds=3.0):
    """Every frame until the connection ends, a closing one with its number."""
    page = p.raw("GET", path, "Upgrade: websocket", "Connection: Upgrade", "Sec-WebSocket-Version: 13", "Sec-WebSocket-Key: AAAAAAAAAAAAAAAAAAAAAA=="); page.settimeout(seconds)
    f = page.makefile("rb"); found = []
    while f.readline() not in (b"\r\n", b""): pass
    try:
        for data in send: time.sleep(0.5); page.sendall(b"\x81\xff" + struct.pack(">Q", len(data)) + b"\0\0\0\0" + data)
    except OSError: pass    # it may be refused before all of it is sent
    try:
        while True:
            a, b = f.read(2); n = b & 127
            n = struct.unpack(">H", f.read(2))[0] if n == 126 else struct.unpack(">Q", f.read(8))[0] if n == 127 else n
            data = f.read(n)
            if a & 15 == 8: found.append(("close", struct.unpack(">H", data[:2])[0] if data else None, data[2:].decode()))
            elif a & 15 == 1 and b"terminal.status" in data: found.append(json.loads(data).get("detail") or json.loads(data).get("message") or data.decode())
    except TimeoutError: found.append("still open")
    except (OSError, ValueError): found.append("over")
    f.close(); page.close(); return found


def ends():
    pane = tui("workspace.create", cwd=HERDR["HOME"], label="ends", focus=False)["root_pane"]["pane_id"]
    lines = run(HERDR["HOME"], "lines.sh", "20"); layout(space("a", "one", HERDR["HOME"], lines)); time.sleep(0.4)
    both = [Program(path, f"{name}-ends", PORT + i) for i, (name, path) in enumerate(NAMES)]
    homes = [p.page("/api/home") for p in both]; time.sleep(1); state = json.loads(homes[0].states()[-1])
    ids = {(s, t["pane_id"]): t["terminal_id"] for s in ("tui", "core") for w in state[s]["home"]["workspaces"] for tab in w["tabs"] for t in tab["terminals"]}
    place = {"tui": f"herdr=tui&pane={pane}&terminal={ids['tui', pane]}", "core": f"herdr=core&pane={lines}&terminal={ids['core', lines]}"}
    # A `herdr` that ends in each way, in place of the one on PATH
    real = f"{FOLDER}/herdr-kept"; os.rename(HERDR_TUI, real); path = f"/api/terminal?{place['tui']}&mode=control&cols=80&rows=24"
    scripts = {"says why and fails": "echo '  no luck today  ' >&2; exit 1", "ends quietly": "exit 0", "fails without a word": "exit 3", "says too much": "i=0; while [ $i -lt 900 ]; do echo 'twelve bytes' >&2; i=$((i+1)); done; exit 1",
        "says bytes that aren't text": "printf 'a\\377b\\n' >&2; exit 1", "prints something else": "echo hello; exit 0", "is ended by a signal": "kill -9 $$"}
    for what, script in scripts.items():
        open(HERDR_TUI, "w").write(f"#!/bin/sh\n{script}\n"); os.chmod(HERDR_TUI, 0o755)
        same(f"a herdr that {what}", lambda i, *_: raw_frames(both[i], path))
    open(HERDR_TUI, "w").write("not a program"); os.chmod(HERDR_TUI, 0o755); same("a herdr that isn't a program", lambda i, *_: raw_frames(both[i], path))
    os.chmod(HERDR_TUI, 0o644); same("a herdr that can't be started", lambda i, *_: raw_frames(both[i], path))
    os.remove(HERDR_TUI); same("no herdr", lambda i, *_: raw_frames(both[i], path)); os.rename(real, HERDR_TUI)
    for side in ("tui", "core"):
        path = f"/api/terminal?{place[side]}&mode=observe&cols=80&rows=24"
        same(f"{side}: a message of over 1 MiB", lambda i, *_: raw_frames(both[i], path, b" " * ((1 << 20) + 1)))
        same(f"{side}: one of just 1 MiB", lambda i, *_: raw_frames(both[i], path, b" " * (1 << 20), seconds=1.5))
        # Nobody answers its pings, but it goes on talking. One that only watches a terminal of the TUI
        # isn't compared: after 17 messages today's program stops reading it and never lets go (ODD-10).
        def silent(i, *_):
            if side == "tui": time.sleep(9 * i)    # only one can have control
            page = Page.__new__(Page); frame = Page.frame; page.frame = lambda op, data: None if op == 10 else frame(page, op, data)
            Page.__init__(page, both[i], path.replace("observe", "takeover") if side == "tui" else path); time.sleep(0.8)
            while page.over is None and time.monotonic() - page.began < 14: page.say(**({"type": "terminal.view", "visible": True} if side == "core" else {"type": "terminal.resize", "cols": 80, "rows": 24})); time.sleep(0.25)
            return page.over is not None and round((page.over - page.began) / 2), sum("heartbeat" in m for m in page.came), [n[:120] for n in page.notes()][:3]
        print("      ends after about twice", same(f"{side}: a page that answers no ping", silent))
    # Ends that come from the Herdr
    watch = [p.page(f"/api/terminal?{place['core']}&mode=observe&cols=80&rows=24") for p in both]; time.sleep(0.6); layout(space("a", "one", HERDR["HOME"])); time.sleep(0.8)
    same("core: a terminal that leaves its space", lambda i, *_: (watch[i].notes()[-1:], watch[i].over is None))
    for p in both: p.stop()


# A terminal of the TUI when the server can't open enough files for it

def pipes():
    pane = tui("workspace.create", cwd=HERDR["HOME"], label="pipes", focus=False)["root_pane"]["pane_id"]; seen = []
    for i, (name, program) in enumerate(NAMES):    # in turn, as only one can have control
        p = Program(program, f"{name}-pipes", PORT + i); home = p.page("/api/home"); time.sleep(1.2)
        terminal = next(t["terminal_id"] for w in json.loads(home.states()[-1])["tui"]["home"]["workspaces"] for tab in w["tabs"] for t in tab["terminals"] if t["pane_id"] == pane)
        path = f"/api/terminal?herdr=tui&pane={pane}&terminal={terminal}&mode=control&cols=80&rows=24"
        server = p.process.pid if name == "go" else children(p.process.pid)[0]; usual = resource.prlimit(server, resource.RLIMIT_NOFILE); told = {}
        for more in range(10, 1, -1):
            taken = {int(n) for n in os.listdir(f"/proc/{server}/fd")}; free = [n for n in range(len(taken) + more) if n not in taken]
            resource.prlimit(server, resource.RLIMIT_NOFILE, (free[more - 1] + 1, usual[1]))
            try: said = raw_frames(p, path, seconds=0.8)
            finally: resource.prlimit(server, resource.RLIMIT_NOFILE, usual)
            told.setdefault(tuple(said), []).append(more); time.sleep(0.3)
        for said, room in told.items(): print(f"      {name}, room for {room} more files: {said}")
        seen.append({said for said in told if len(said) > 1})    # with the least room the page may just end
        check(f"{name}: with room again, the terminal opens", raw_frames(p, path, seconds=0.8) == ["still open"]); p.stop()
    texts = {(f"Could not {what}", "over") for what in ("create the Herdr output stream", "create the Herdr input stream", "start the Herdr terminal stream")}
    check("both say each of the three texts and end the page", seen == [texts, texts], f"\n  go    {seen[0]}\n  blood {seen[1]}")


# Pages that don't keep up, and what Home sends when

def slow():
    space_id = tui("workspace.create", cwd=HERDR["HOME"], label="slow", focus=False)["workspace"]["workspace_id"]
    both = [Program(path, f"{name}-slow", PORT + i) for i, (name, path) in enumerate(NAMES)]
    stuck = []
    for p in both:
        s = socket.socket(); s.setsockopt(socket.SOL_SOCKET, socket.SO_RCVBUF, 4096); s.connect(("127.0.0.1", p.port))
        s.sendall(f"GET /api/home HTTP/1.1\r\nHost: {p.host}\r\nOrigin: {p.origin}\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: AAAAAAAAAAAAAAAAAAAAAA==\r\n\r\n".encode()); stuck.append(s)
    quick = [p.page("/api/home") for p in both]; time.sleep(0.5)
    # Long names, so that a few states fill every buffer on the way.
    spaces = [tui("workspace.create", cwd=HERDR["HOME"], label=f"{n} " + "long " * 200, focus=False)["workspace"]["workspace_id"] for n in range(30)]
    began = time.monotonic(); n = 0
    while time.monotonic() - began < 6: n += 1; tui("workspace.rename", workspace_id=space_id, label=f"turn {n}"); time.sleep(0.004)
    time.sleep(0.8); newest = [q.states()[-1] for q in quick]
    def read(i, *_):
        s = stuck[i]; s.settimeout(1.5); data = b""
        try:
            while part := s.recv(1 << 20): data += part
        except TimeoutError: pass
        s.close()
        turns = [int(t) for t in re.findall(r"turn (\d+)", data.decode(errors="replace"))]
        return turns[-1] == n if turns else None, sorted(set(turns)) == list(dict.fromkeys(turns)), len(set(turns)) < n // 2
    check("both quick pages have the newest state", newest[0] == newest[1] and f"turn {n}" in newest[0], str([re.findall(r"turn \d+", m)[:1] for m in newest]))
    print(f"      {n} changes; the newest one came, in order, with others left out:", same("a page that didn't read for 7 s", read))
    for w in spaces: tui("workspace.close", workspace_id=w)
    for p in both: p.stop()


def kinds(page): return ["home" if '"tui":{' in m else "heartbeat" if "heartbeat" in m else "files" if '"files"' in m[:40] or '"shared' in m[:40] else "tickets" if "ticket" in m[:60] else m[:60] for m in page.came]


def lists():
    """What comes first on Home's connection, and again when a terminal closes that shared a file."""
    both = [Program(path, f"{name}-lists", PORT + i) for i, (name, path) in enumerate(NAMES)]; time.sleep(1)
    for query in ["", "?tickets=5", "?tickets=4", "?tickets=x", "?x=1"]:
        def first(i, *_): page = both[i].page("/api/home" + query); time.sleep(0.6); page.close(); return [k for k in kinds(page) if k != "heartbeat"], [re.sub(r'"[0-9a-f]{16,64}"', '"ID"', m) for m in page.came if '"tui":{' not in m and "heartbeat" not in m]
        print("      ", query or "alone", same(f"Home{query}: what comes first", first)[0])
    both_pages = [p.page("/api/home?tickets=5") for p in both]; time.sleep(0.5); before = [len(p.came) for p in both_pages]
    open(f"{HERDR['HOME']}/note.txt", "w").write("a note\n")
    made = tui("workspace.create", cwd=HERDR["HOME"], label="sharer", focus=False); pane, w = made["root_pane"]["pane_id"], made["workspace"]["workspace_id"]; time.sleep(0.5)
    for i, p in enumerate(both):
        sock = f"{FOLDER}/{p.name}/run/shepherdr/share.sock"
        tui("pane.send_text", pane_id=pane, text=f"HOME={HERDR['HOME']} {p.path} share -socket {sock} {HERDR['HOME']}/note.txt; {p.path} ticket new -socket {sock} --title 'Mine {p.name[0]}' > {FOLDER}/t{i} 2>&1"); tui("pane.send_keys", pane_id=pane, keys=["enter"]); time.sleep(1)
    def news(i, *_):
        text = "\n".join(m for m in both_pages[i].came[before[i]:] if '"tui":{' not in m and "heartbeat" not in m).replace(both[i].name, "NAME").replace(f"Mine {both[i].name[0]}", "Mine")
        before[i] = len(both_pages[i].came)
        return re.sub(r'"[0-9a-f]{16,64}"', '"ID"', re.sub(r"\b\d{13}\b", "TIME", text)), open(f"{FOLDER}/t{i}").read()
    shared = same("a terminal shares a file and makes a ticket", news)
    check("both came with the space's name", "sharer" in shared[0] and "note.txt" in shared[0], shared[0][:1500])
    tui("workspace.close", workspace_id=w); time.sleep(1.2); came = []
    # The Herdr TUI closes the terminal first. A program that looks just then tells of that as well.
    def ends(i, *_): text, said = news(i); lines = text.split("\n"); came.append(len(lines)); return lines[0] + lines[-1], said
    closed = same("then its space closes", ends); print("       lists on the way:", came)
    check("the lists came again without the space being open", "note.txt" in closed[0] and '"closed":true' in closed[0], closed[0][:900])
    for p in both: p.stop()


# Shares that a kill cuts off

def kills():
    """Kills the program at any moment of a row of shares and starts it again: the list can be read, what the
    command said is shared is there whole, and nothing else is left."""
    def step(i, name, path):
        me, wrong, told = f"{name}-kills", [], 0; env = environment(me); folder = f"{env['XDG_DATA_HOME']}/shepherdr/shared"; rnd = random.Random(7); work = f"{FOLDER}/{me}/files"; os.makedirs(work); kept = {}
        for turn in range(25):
            p = Program(path, me, PORT + i, custom=False); names = []
            for k in range(6):
                n = f"{turn}-{k}.bin"; data = rnd.randbytes(rnd.choice([10, 5000, 3_000_000])); open(f"{work}/{n}", "wb").write(data); names.append(n); kept[n] = data
            shares = [subprocess.Popen([path, "share", *[f"{work}/{n}" for n in half]], env=env, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True) for half in (names[:3], names[3:])]
            time.sleep(rnd.random() * 0.12)
            for pid in [p.process.pid, *children(p.process.pid)]:
                try: os.kill(pid, signal.SIGKILL)
                except ProcessLookupError: pass    # the server ends by itself once its parent is gone
            p.process.wait(5); said = "".join(s.communicate(timeout=10)[0] for s in shares)
            time.sleep(0.05); p = Program(path, me, PORT + i, custom=False); time.sleep(0.15)
            listed = {f["name"]: f for f in json.load(open(f"{folder}/shared.json"))["files"]} if os.path.exists(f"{folder}/shared.json") else {}
            # The command says a name only after the file is kept.
            shared = [n for n in names if re.search(rf"^Shared {re.escape(n)}", said, re.M)]; told += len(shared)
            wrong += [f"{turn}: {n} was shared and isn't listed" for n in shared if n not in listed]
            stored = {}
            for f in os.scandir(folder):
                if f.is_dir() and f.name not in (".incoming", "tickets"): stored[f.name] = {n: open(f"{f.path}/{n}", "rb").read() for n in os.listdir(f.path)}
            for n, f in listed.items():
                if stored.get(f["id"], {}).get(n) != kept[n]: wrong.append(f"{turn}: {n} isn't whole")
            left = set(stored) - {f["id"] for f in listed.values()}; left |= set(os.listdir(f"{folder}/.incoming")) | {n for n in os.listdir(folder) if n.startswith(".shared-")}
            if left: wrong.append(f"{turn}: left over {sorted(left)[:3]}")
            p.stop()
            for n in names: os.remove(f"{work}/{n}")
        return wrong[:6], told
    both = each(step)
    for (wrong, told), (name, _) in zip(both, NAMES): check(f"25 kills during shares, {name}: {told} files were shared before", not wrong and 5 < told < 145, f"{wrong} {told}")


herdr = None
try:
    os.makedirs(f"{FOLDER}/nothing")
    todo = PARTS or ["starts", "users", "kills", "addresses", "versions", "ends", "pipes", "slow", "lists"]
    for part in [p for p in (starts, users, kills, addresses) if p.__name__ in todo]: part()
    if set(todo) - {"starts", "users", "kills", "addresses"}: hc("server", "start"); herdr = start_tui(HERDR_TUI)
    for part in [p for p in (versions, requests, ends, pipes, slow, lists) if p.__name__ in todo or p is requests and "versions" in todo]: part()
finally:
    for p in Program.every: p.stop()
    if herdr: herdr.terminate(); herdr.wait(10)
    if set(PARTS or ["ends"]) - {"starts", "users", "kills", "addresses"}:
        try: hc("server", "stop")
        except subprocess.SubprocessError: pass
print("failed:", failed or "nothing")
sys.exit(bool(failed))
