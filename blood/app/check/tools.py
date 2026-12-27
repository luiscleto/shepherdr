"""What the checks beside a real Herdr share: an isolated Herdr Core and Herdr TUI, running programs and pages.

The arguments are GO_PROGRAM BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT.
"""
import base64, json, os, re, signal, socket, struct, subprocess, sys, threading, time, zlib

GO, BLOOD, CORE, FOLDER, PORT = *sys.argv[1:5], int(sys.argv[5])
PROGRAMS = os.path.join(os.path.dirname(os.path.abspath(__file__)), "../../oracle/_record/programs")
os.makedirs(FOLDER)
failed = []


def check(what, good, more=""):
    print(("ok    " if good else "FAIL  ") + what, "" if good else more, flush=True)
    if not good: failed.append(what)


def same_soon(what, look, seconds=6):
    """`look(0)` and `look(1)` are the same within some seconds, and stay so: each program looks for Herdr
    once a second, so one may show something new a moment before the other."""
    end, good = time.monotonic() + seconds, False
    while not good and time.monotonic() < end:
        time.sleep(0.05); a = look(0)
        if a and a == look(1): time.sleep(0.15); good = look(0) == look(1) == a
    check(what, good, "" if good else f"\n  go    {look(0)!r:.1500}\n  blood {look(1)!r:.1500}")


def unframed(answer):
    """An answer without the order of its headers and the way its length is told: Go's server changes those from
    version to version, and `serve/check/compare.py` looks at ours. One that is framed wrong stays as it is."""
    head, _, body = answer.encode().partition(b"\r\n\r\n"); status, *lines = head.split(b"\r\n"); whole = body
    if b"Transfer-Encoding: chunked" in lines:
        whole = b""
        while True:
            size, _, body = body.partition(b"\r\n")
            if not re.fullmatch(rb"[0-9a-f]+", size): return answer
            n = int(size, 16)
            if n == 0: break
            whole += body[:n]; body = body[n + 2:]
        if body != b"\r\n": return answer
    if whole and any(l.startswith(b"Content-Length: ") and int(l[16:]) != len(whole) for l in lines): return answer
    return b"\r\n".join([status, *sorted(l for l in lines if not l.startswith((b"Content-Length: ", b"Transfer-Encoding: "))), b"", whole]).decode()


def environment(name):
    env = {"HC_SESSION": "joined", "HERDR_RELEASES_URL": "http://127.0.0.1:9", "TZ": "UTC", "LANG": "C.UTF-8", "TERM": "xterm-256color", "SHELL": "/bin/sh", "PATH": f"{FOLDER}/bin"}
    for key, place in {"HOME": "home", "XDG_CONFIG_HOME": "config", "XDG_DATA_HOME": "data", "XDG_STATE_HOME": "state", "XDG_CACHE_HOME": "cache", "XDG_RUNTIME_DIR": "run", "TMPDIR": "tmp"}.items():
        env[key] = f"{FOLDER}/{name}/{place}"; os.makedirs(env[key], mode=0o700, exist_ok=True)
    return env


os.makedirs(f"{FOLDER}/bin")
HERDR = environment("core")
TUI = f"{HERDR['XDG_CONFIG_HOME']}/herdr/herdr.sock"
SOCKET = f"{HERDR['XDG_RUNTIME_DIR']}/herdr-core/joined.sock"


def processes():
    """Every process, as its number, its parent's and its program. On Linux the program is known only for those of this user."""
    if sys.platform == "darwin":
        lines = subprocess.run(["/bin/ps", "-axo", "pid=,ppid=,comm="], capture_output=True, text=True, check=True).stdout.splitlines()
        return [(int(a), int(b), c) for a, b, c in (l.split(None, 2) for l in lines if len(l.split(None, 2)) == 3)]
    found = []
    for p in filter(str.isdigit, os.listdir("/proc")):
        try: found.append((int(p), int(open(f"/proc/{p}/stat").read().rsplit(")", 1)[1].split()[1]), os.readlink(f"/proc/{p}/exe")))
        except OSError: pass
    return found


def children(pid): return [p for p, parent, _ in processes() if parent == pid]


def hc(*words): subprocess.run(["hc", *words], executable=CORE, env=HERDR, cwd=HERDR["HOME"], check=True, capture_output=True, timeout=30)


def ask(method, **params):
    with socket.socket(socket.AF_UNIX) as s:
        s.connect(SOCKET); s.settimeout(10); f = s.makefile("rwb")
        for i, (m, p) in enumerate([("hello", {"generation": 1}), (method, params)]):
            f.write(json.dumps({"jsonrpc": "2.0", "id": i, "method": m, "params": p}).encode() + b"\n"); f.flush()
            reply = json.loads(f.readline())
            assert "result" in reply, reply
        return reply["result"]


def tui(method, **params):
    """Asks the Herdr TUI."""
    with socket.socket(socket.AF_UNIX) as s:
        s.settimeout(10); s.connect(TUI); s.sendall(json.dumps({"id": "check", "method": method, "params": params}).encode() + b"\n")
        reply = json.loads(s.makefile().readline())
    assert "error" not in reply, reply
    return reply["result"]


def start_tui(program):
    p = subprocess.Popen([program, "server"], env=HERDR, cwd=HERDR["HOME"], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    for _ in range(300):
        try: tui("session.snapshot"); return p
        except OSError: time.sleep(0.02)
    sys.exit("the Herdr TUI doesn't start")


def run(folder, *argv, **more):
    return ask("terminal.run", cwd=folder, argv=[f"{PROGRAMS}/{argv[0]}", *argv[1:]], keep=True, no_notify=True, no_parent=True, **more)["address"]


def tell(terminal, line):
    keys = [k for c in line for k in (["space"] if c == " " else [c] if c.isalpha() else list("\\0%03o" % ord(c)))]
    ask("terminal.keys", terminal=terminal, keys=keys + ["enter"])


def layout(*spaces):
    version = ask("doc.get", name="herdr-app").get("version", 0)
    ask("doc.set", name="herdr-app", value={"version": 5, "spaces": list(spaces)}, version=version)


def space(id, name, folder, *terminals):
    return {"id": id, "name": name, "folder": folder, "tabs": [{"id": "tb-" + id, "name": "", "root": {"type": "row", "id": "r-" + id, "children": [
        {"type": "block", "id": f"pa-{id}-{i}", "content": {"terminal": t}} for i, t in enumerate(terminals)]}}]}


class Program:
    """A running Shepherdr. Those with the same name share their folders."""
    every = []

    def __init__(self, path, name, port, options=("-no-sign-in",), host=None, custom=True):
        """Without `custom` it follows the usual Herdr Core of its own folders."""
        self.name, self.port, self.path = name, port, path
        self.host, self.origin = host or f"127.0.0.1:{port}", f"https://{host}" if host else f"http://127.0.0.1:{port}"
        self.log = open(f"{FOLDER}/{name}.log", "a")
        self.process = subprocess.Popen([path, *options, "-listen", f"127.0.0.1:{port}", *(["-herdr-core-socket", SOCKET, "-herdr-socket", TUI] if custom else [])], env=environment(name), stdin=subprocess.DEVNULL, stdout=self.log, stderr=self.log, start_new_session=True)
        Program.every.append(self); end = time.monotonic() + 5
        while time.monotonic() < end:
            try: self.get("/healthz"); return
            except OSError: time.sleep(0.02)
        sys.exit(f"{name} doesn't start")

    def stop(self):
        if self.process.poll() is None: self.process.send_signal(signal.SIGTERM)
        return self.process.wait(10)

    def raw(self, method, path, *headers, body=b""):
        s = socket.create_connection(("127.0.0.1", self.port), 10)
        s.sendall("\r\n".join([f"{method} {path} HTTP/1.1", f"Host: {self.host}", f"Origin: {self.origin}", *headers, "", ""]).encode() + body)
        return s

    def post(self, path, *headers, body=b"{}"):
        return self.get(path, "Content-Type: application/json", f"Content-Length: {len(body)}", *headers, method="POST", body=body)

    def get(self, path, *headers, method="GET", body=b""):
        """The whole answer, without what differs by itself."""
        with self.raw(method, path, "Connection: close", *headers, body=body) as s:
            data = b""
            try:
                while part := s.recv(65536): data += part
            except ConnectionResetError: pass    # today's program does this to what it doesn't read
        return re.sub(rb"Date: [^\r]*", b"Date: -", data).replace(b"'wasm-unsafe-eval' ", b"").replace(b" 'wasm-unsafe-eval'", b"").decode()

    def page(self, path, *headers): return Page(self, path, *headers)


def as_text(m):
    """A piece of output as `core/model/output.blood` writes it, as the message that a page gets which doesn't ask for bytes."""
    kind, seq, width, height = struct.unpack("<BQHH", m[:13]); data = m[13:]; assert kind < 4
    if kind & 2: z = zlib.decompressobj(-15); size, noise = struct.unpack("<IB", data[:5]); data = z.decompress(data[5:]); assert z.eof and len(z.unused_data) == noise and len(data) == size
    return json.dumps({"bytes": base64.b64encode(data).decode(), "encoding": "ansi", "full": kind & 1 == 1, "height": height, "seq": seq, "type": "terminal.frame", "width": width}, separators=(",", ":")).encode()


class Page:
    """A WebSocket and everything that came on it. Output that came as bytes is in `came` as it would be in text, and `sizes` has the length of each such message and whether it was packed."""
    def __init__(self, program, path, *headers):
        self.came, self.sizes, self.over, self.program = [], [], None, program
        self.s = program.raw("GET", path, "Upgrade: websocket", "Connection: Upgrade", "Sec-WebSocket-Version: 13", "Sec-WebSocket-Key: AAAAAAAAAAAAAAAAAAAAAA==", *headers)
        self.f = self.s.makefile("rb"); self.lock = threading.Lock(); self.began = time.monotonic()
        head = b""
        while not head.endswith(b"\r\n\r\n"): head += self.f.readline()
        self.head = head.decode()
        self.quiet, self.thread = False, threading.Thread(target=self.read, daemon=True); self.thread.start()

    def read(self):
        message = b""
        try:
            while True:
                a, b = self.f.read(2); n = b & 127
                if n == 126: n, = struct.unpack(">H", self.f.read(2))
                elif n == 127: n, = struct.unpack(">Q", self.f.read(8))
                data = self.f.read(n)
                if a & 15 == 9: self.frame(10, data)
                elif a & 15 == 8: break
                else:
                    # Go sends a message of more than 4 KB in parts. The last one has the first bit set.
                    message += data
                    if a & 15 == 2: self.sizes.append((n, message[0] & 2 != 0)); message = as_text(message)
                    if a & 128: self.came.append(message.decode()); message = b""
        except (OSError, ValueError): pass
        self.over = time.monotonic()

    def frame(self, opcode, data):
        size = bytes([128 | len(data)]) if len(data) < 126 else b"\xfe" + struct.pack(">H", len(data))
        with self.lock: self.s.sendall(bytes([128 | opcode]) + size + b"\0\0\0\0" + data)

    def say(self, **message): self.frame(1, json.dumps(message).encode())
    def close(self):
        # Closing alone does nothing as long as `f` is open.
        try: self.s.shutdown(socket.SHUT_RDWR)
        except OSError: pass
        self.s.close()

    def states(self): return [re.sub(r'"epoch":"[0-9a-f]{32}"', '"epoch":"-"', m) for m in self.came if '"tui":{' in m]
    def notes(self): return [re.sub(r'"handle":"[0-9a-f]{64}"', '"handle":"-"', m) for m in self.came if '"terminal.frame"' not in m and '"terminal.heartbeat"' not in m]
    def drawn(self): return b"".join(base64.b64decode(m["bytes"]) for m in map(json.loads, self.came) if m["type"] == "terminal.frame")


# Every address of the program, and some that aren't there
ADDRESSES = ["/", "/healthz", "/x", "/api", "/api/", "/api/home", "/api/terminal", "/api/terminal/", "/api/terminal/read", "/api/terminal/files", "/api/workspace-actions", "/api/workspace-actions/prepare",
    "/api/terminal-actions", "/api/terminal-actions/prepare", "/api/shared", "/api/shared/", "/api/shared/x", "/api/shared/x/thumb", "/api/shared/delete", "/api/tickets", "/api/tickets?a=<b>&c='d'", "/api/tickets/1/2", "/api//tickets/1", "/api/tickets/", "/api/tickets/99",
    "/api/tickets/x", "/api/tickets/create", "/api/tickets/answer", "/api/tickets/move", "/api/tickets/edit", "/api/tickets/waking", "/api/tickets/assigning", "/api/devices", "/api/devices/x", "/api/devices/revoke",
    "/api/auth/session", "/api/auth/logout", "/api/auth/x", "/api/notifications/config", "/api/notifications/settings", "/api/notifications/settings/read"]
