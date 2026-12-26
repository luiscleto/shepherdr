#!/usr/bin/env python3
"""Ends sign-ins of browsers that take nothing of an answer, or stop halfway through sending, on today's Shepherdr
and on this one: by a sign-out, a new use of the passkey, a revoke, and time that runs out.

    stuck_ends.py GO_PROGRAM BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT

Run it under env -i. Uses two ports, and `openssl` from the PATH. About a minute.
"""
import datetime, os, sys, zlib

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *
from signing import *

MOST, MANY = 1.0, 40 << 20    # seconds that an end may take, and more bytes than all buffers hold
STUCK = ("download", "thumbnail", "Reader", "ticket", "Home", "terminal")
HALF = ("a ticket's comment", "a project", "deleting files", "sending files", "a download's own body")
FAR = {"Upgrade: websocket", "Connection: Upgrade", "Sec-WebSocket-Version: 13", "Sec-WebSocket-Key: AAAAAAAAAAAAAAAAAAAAAA=="}


def slow_line(program, data):
    """Sends `data` on a connection with small buffers of its own, and takes nothing of what comes."""
    s = socket.socket(); s.setsockopt(socket.SOL_SOCKET, socket.SO_RCVBUF, 4096); s.connect(("127.0.0.1", program.port))
    def send():
        try: s.sendall(data)
        except OSError: pass
    threading.Thread(target=send, daemon=True).start(); return s


def request(who, method, path, *headers): return "\r\n".join([f"{method} {path} HTTP/1.1", f"Host: {who.host}", f"Origin: {who.origin}", f"Cookie: {who.cookie}", *headers, "", ""]).encode()


def stuck(who, kind):
    """A connection of `who` on which far more is asked for than its buffers hold, and nothing is taken."""
    if kind in ("Home", "terminal"): return slow_line(who, request(who, "GET", "/api/home" if kind == "Home" else f"/api/terminal?{AT[who.name]}&mode=observe&cols=200&rows=60", *FAR))
    path = {"download": f"/api/shared/{FILES[who.name][0]}", "thumbnail": f"/api/shared/{FILES[who.name][1]}/thumb", "Reader": f"/api/terminal/read?{AT[who.name]}&lines=1000&source=recent", "ticket": "/api/tickets/1"}[kind]
    size = MANY if kind == "download" else rest(who.raw("GET", path, "Connection: close"))[1]; one = request(who, "GET", path)
    if size < 3000: sys.exit(f"{who.name}: {kind} is only {size} bytes")
    return slow_line(who, one * (MANY // size + 1))


def half(who, kind):
    """A request of `who` whose body stops halfway, and the rest of it."""
    text = {"a ticket's comment": b'{"number":1,"text":"too late"}', "a project": b'{"name":"too late","spaces":[]}', "deleting files": json.dumps({"ids": FILES[who.name], "linked": True}).encode(), "a download's own body": b"x" * 40,
            "sending files": json.dumps({"controller": "", "intent": "submit", "files": [{"name": "late.bin", "size": 10}], "pane_id": PANE, "takeover": False, "terminal_id": AT[who.name].rsplit("=", 1)[1], "text": "", "workspace_id": "s"}).encode() + b"\nxxxxxxxxxx"}[kind]
    method, path = {"a ticket's comment": ("POST", "/api/tickets/comment"), "a project": ("POST", "/api/tickets/projects/save"), "deleting files": ("POST", "/api/shared/delete"), "sending files": ("POST", "/api/terminal/files?herdr=core"),
                    "a download's own body": ("GET", f"/api/shared/{FILES[who.name][1]}")}[kind]
    s = slow_line(who, request(who, method, path, "Content-Type: application/" + ("octet-stream" if kind == "sending files" else "json"), f"Content-Length: {len(text)}") + text[:len(text) - 6]); return s, text[-6:]


def rest(s):
    """What still comes, and whether the connection ended."""
    s.settimeout(3); got = b""; n = 0
    try:
        while part := s.recv(1 << 20): n += len(part); got = got or part
        return got, n, True
    except ConnectionResetError: return got, n, True
    except TimeoutError: return got, n, False


def timed(act, limit=4):
    """How many seconds `act` takes, or None when it isn't over after `limit`."""
    done = []; began = time.monotonic()
    def go():
        try: act(); done.append(time.monotonic() - began)
        except (OSError, ValueError) as e: check("an end", False, repr(e))
    t = threading.Thread(target=go, daemon=True); t.start(); t.join(limit); return (done or [None])[0], t


def another(program, boss):
    """Somebody on a device of their own."""
    who = Somebody(program, Passkey(program.host)); who.trust(re.search(r'"link":"([^"]+)"', boss.post("/api/devices/invitations"))[1]); return who


def revoke(boss, trust_id):
    said = boss.post("/api/devices/revoke", body=json.dumps({"trust_id": trust_id}).encode())
    if not said.startswith("HTTP/1.1 200"): raise ValueError(said)


ENDS = ("sign-out", "passkey", "revoke")


def look(program, boss, kind, how):
    who = another(program, boss) if how == "revoke" else Somebody(program, boss.passkey)
    if how != "revoke": who.sign_in()
    trust_id = how == "revoke" and re.search(r'"current_trust_id":"([^"]+)"', who.get("/api/devices"))[1]
    s, more = (stuck(who, kind), None) if kind in STUCK else half(who, kind); time.sleep(1.2 if kind in STUCK else 0.2)
    took, thread = timed({"sign-out": who.sign_out, "passkey": who.renew, "revoke": lambda: revoke(boss, trust_id)}[how])
    if more:
        # What was half sent is finished after the end.
        try: s.sendall(more)
        except OSError: pass
    got, n, over = rest(s); s.close(); thread.join(20)
    if kind in STUCK: good = n < MANY and (over or took is None); said = f"{n >> 10} KB came{'' if over else ', and it is still open'}"
    else: good = not got or got.startswith((b"HTTP/1.1 401", b"HTTP/1.1 400")); said = repr(got[:20])
    TOOK[program.name, kind, how] = took; return took is not None and took < MOST and good, f"{'more than 4' if took is None else round(took, 2)} s, {said}"


def expiring(name, path, port):
    """All of it at once, for sign-ins whose time runs out."""
    program = start(name, path, port); boss = Somebody(program, KEYS[name]); boss.sign_in(); people = {k: Somebody(program, KEYS[name]) for k in STUCK}
    for p in people.values(): p.sign_in()
    program.stop(); at = f"{environment(name)['XDG_CONFIG_HOME']}/shepherdr/access.json"; state = json.load(open(at)); until = datetime.datetime.now(datetime.timezone.utc) + datetime.timedelta(seconds=9)
    stamp = lambda t: t.strftime("%Y-%m-%dT%H:%M:%SZ"); digest = lambda c: text64(hashlib.sha256(c.split("=", 1)[1].encode()).digest()); own = {digest(p.cookie) for p in people.values()}
    for x in state["sessions"]:
        if x["digest"] in own: x["created_at"] = x["fresh_at"] = stamp(until - datetime.timedelta(days=30)); x["expires_at"] = stamp(until)
    for c in state["credentials"]: c["created_at"] = min(c["created_at"], stamp(until - datetime.timedelta(days=31)))
    json.dump(state, open(at, "w")); program = start(name, path, port); time.sleep(1.5)
    for p in (boss, *people.values()): p.program = program
    lines = {k: stuck(p, k) for k, p in people.items()}; pid = program.process.pid
    time.sleep(max(0, until.timestamp() - time.time() + 2.5)); others = timed(lambda: (boss.get("/api/devices"), boss.renew()))[0]
    # The system says which connections the program still has open: nobody has taken anything.
    left = [k for k, s in lines.items() if held(port, s.getsockname()[1])]; check(f"{name}: time that runs out ends all that is stuck", not left, f"still open: {left}")
    check(f"{name}: and nobody else waits", others is not None and others < MOST, str(others))
    for s in lines.values(): s.close()
    program.stop()


def held(port, peer):
    """Whether the program's side of this connection is still open."""
    for line in open("/proc/net/tcp").read().splitlines()[1:]:
        w = line.split()
        if int(w[1].split(":")[1], 16) == port and int(w[2].split(":")[1], 16) == peer: return w[3] == "01"
    return False


def start(name, path, port): return Program(path, name, port, ("-public-origin", f"https://{name}.example"), f"{name}.example")


def every(name, path, port):
    """The whole measurement for one program."""
    program = start(name, path, port); KEYS[name] = Passkey(program.host); boss = Somebody(program, KEYS[name]); boss.trust(re.search(r"https://\S+#trust=\S+", open(f"{FOLDER}/{name}.log").read())[0])
    said = subprocess.run([path, "share", f"{work}/big.mp4", f"{work}/noise.png"], env=environment(name), check=True, capture_output=True, text=True, timeout=30).stdout; FILES[name] = re.findall(r"#shared=(\w{32})", said)
    made = boss.post("/api/tickets/new", body=json.dumps({"key": os.urandom(16).hex(), "title": "Long", "text": "<é> " * 1500, "to": "nobody"}).encode())
    home = boss.page("/api/home"); time.sleep(1.5); t = json.loads(home.states()[-1])["core"]["home"]["workspaces"][0]["tabs"][0]["terminals"][0]; home.close(); AT[name] = f"herdr=core&pane={t['pane_id']}&terminal={t['terminal_id']}"
    check(f"{name}: is ready", len(FILES[name]) == 2 and made.startswith("HTTP/1.1 200"), said + made[-300:])
    def all_ends(kind):
        for how in ENDS:
            if kind in HALF and how == "passkey": continue
            try: good, more = look(program, boss, kind, how)
            except (OSError, ValueError, TypeError, KeyError) as e: good, more = False, repr(e)
            check(f"{name}: {how} with {kind} halfway", good, more)
    kinds = [threading.Thread(target=all_ends, args=(k,)) for k in STUCK + HALF]
    for t in kinds: t.start()
    for t in kinds: t.join()
    now = boss.get("/api/tickets/1"); check(f"{name}: nothing half sent took effect", "too late" not in now, now[:300])
    left = json.load(open(f"{environment(name)['XDG_DATA_HOME']}/shepherdr/shared/shared.json"))["files"]; check(f"{name}: and no file is gone", len(left) == 2, str(left)); program.stop(); expiring(name, path, port)


TOOK, KEYS, FILES, AT = {}, {}, {}, {}
try:
    hc("server", "start"); work = HERDR["HOME"]
    open(f"{work}/flood.py", "w").write("import os, time\nn = 0\nwhile True:\n    n += 1; os.write(1, b'line %d %s\\r\\n' % (n, b'and a little more ' * 9)); time.sleep(0.0002)\n")
    with open(f"{work}/big.mp4", "wb") as f: f.truncate(MANY * 2)
    part = lambda kind, data: struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))
    open(f"{work}/noise.png", "wb").write(b"\x89PNG\r\n\x1a\n" + part(b"IHDR", struct.pack(">2I5B", 600, 600, 8, 2, 0, 0, 0)) + part(b"IDAT", zlib.compress(b"".join(b"\0" + os.urandom(1800) for _ in range(600)))) + part(b"IEND", b""))
    PANE = ask("terminal.run", cwd=work, argv=[sys.executable, "-I", f"{work}/flood.py"], keep=True, no_notify=True, no_parent=True)["address"]; layout(space("s", "flood", work, PANE))
    both = [threading.Thread(target=every, args=(name, path, PORT + i)) for i, (name, path) in enumerate((("go", GO), ("blood", BLOOD)))]
    for t in both: t.start()
    for t in both: t.join()
    for name in ("go", "blood"): print(f"{name}: longest end {max((t or 99, k, h) for (n, k, h), t in TOOK.items() if n == name)}")
finally:
    for p in Program.every: p.stop()
    hc("server", "stop")
print("failed:", failed or "nothing"); sys.exit(bool(failed))
