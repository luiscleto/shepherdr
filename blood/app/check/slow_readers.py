#!/usr/bin/env python3
"""Many clients who take the page as slowly as they like, and how others are answered meanwhile.

    slow_readers.py PROGRAM NEW_FOLDER PORT [FILE] [CPUS]      about a minute

FILE is `/page.wasm`, or `/app.js` for today's program. With CPUS the program sees only that many
processors, and so has fewer threads. Nobody signs in.
"""
import collections, os, resource, selectors, socket, subprocess, sys, threading, time

PROGRAM, FOLDER, PORT = sys.argv[1], sys.argv[2], int(sys.argv[3])
FILE, CPUS = sys.argv[4] if len(sys.argv) > 4 else "/page.wasm", int(sys.argv[5]) if len(sys.argv) > 5 else 0
resource.setrlimit(resource.RLIMIT_NOFILE, (resource.getrlimit(resource.RLIMIT_NOFILE)[1],) * 2)
MANY = 1500
failed = []


def check(what, good, more=""):
    print(("ok    " if good else "FAIL  ") + what, more, flush=True)
    if not good: failed.append(what)


def ask(path, buffer=0):
    s = socket.socket()
    if buffer: s.setsockopt(socket.SOL_SOCKET, socket.SO_RCVBUF, buffer)
    s.settimeout(5); s.connect(("127.0.0.1", PORT))
    s.sendall(f"GET {path} HTTP/1.1\r\nHost: 127.0.0.1:{PORT}\r\nConnection: close\r\n\r\n".encode())
    return s


def fetch(path):
    """The status and how many bytes came, or what went wrong."""
    try:
        with ask(path) as s:
            got = bytearray()
            while part := s.recv(1 << 18): got += part
        return got[9:12].decode(), len(got)
    except OSError as e: return type(e).__name__, 0


class Slow:
    """Keeps `MANY` of them open: `take` bytes each every `every` seconds. Who is dropped comes again if `again`."""
    def __init__(self, take, every, again=False):
        self.take, self.every, self.again, self.open, self.dropped, self.refused, self.over = take, every, again, [], 0, 0, False
        self.open = [self.one() for _ in range(MANY)]
        self.task = threading.Thread(target=self.run); self.task.start()

    def one(self):
        try: return ask(FILE, 4096)
        except OSError: return None

    def run(self):
        while not self.over:
            for i, s in enumerate(self.open):
                if not s: continue
                left, first = self.take, True
                try:
                    while left > 0 and (part := s.recv(min(left, 65536), socket.MSG_DONTWAIT)):
                        if first and part.startswith(b"HTTP/1.1 503"): self.refused += 1
                        left -= len(part); first = False
                    if left == self.take: raise ConnectionError
                except BlockingIOError: pass
                except OSError:
                    s.close(); self.dropped += 1; self.open[i] = self.one() if self.again else None
            time.sleep(self.every)

    def end(self):
        self.over = True; self.task.join()
        for s in self.open: s and s.close()


def others(seconds):
    """Asks for `/healthz` four times a second. How often each answer came, and the longest wait."""
    said, longest, end = collections.Counter(), 0, time.monotonic() + seconds
    while time.monotonic() < end:
        began = time.monotonic(); said[fetch("/healthz")[0]] += 1; took = time.monotonic() - began
        longest = max(longest, took); time.sleep(max(0, 0.25 - took))
    return dict(said), f"longest {longest:.2f} s"


env = {"PATH": FOLDER}
for key, place in {"HOME": "home", "XDG_CONFIG_HOME": "config", "XDG_DATA_HOME": "data", "XDG_RUNTIME_DIR": "run", "TMPDIR": "tmp"}.items():
    env[key] = f"{FOLDER}/{place}"; os.makedirs(env[key], mode=0o700)
limit = (lambda: os.sched_setaffinity(0, sorted(os.sched_getaffinity(0))[:CPUS])) if CPUS else None
program = subprocess.Popen([PROGRAM, "-no-sign-in", "-listen", f"127.0.0.1:{PORT}"], env=env, stdin=subprocess.DEVNULL, stdout=open(f"{FOLDER}/log", "w"), stderr=subprocess.STDOUT, preexec_fn=limit)
try:
    for _ in range(200):
        if fetch("/healthz")[0] == "200": break
        time.sleep(0.02)
    size = fetch(FILE)[1]
    began, whole = time.monotonic(), []
    crowd = [threading.Thread(target=lambda: whole.append(fetch(FILE))) for _ in range(600)]
    for t in crowd: t.start()
    for t in crowd: t.join()
    check("600 ordinary downloads at once", whole.count(("200", size)) == 600, f"{collections.Counter(w[0] for w in whole)} in {time.monotonic() - began:.1f} s")
    for what, take, every, again in [("a burst that takes 3,000 bytes every 2 s", 3000, 2, False)] * 3 + [("the same who come again when dropped", 3000, 2, True), ("who take 20,000 bytes every 2 s", 20_000, 2, False)]:
        began = time.monotonic(); slow = Slow(take, every, again); opened = time.monotonic() - began
        said, longest = others(9)
        slow.end()
        check(what, said.get("200", 0) > (0.5 if again else 0.8) * sum(said.values()) and set(said) <= {"200", "503"}, f"opened in {opened:.1f} s; others: {said}, {longest}; dropped {slow.dropped}, told 503 {slow.refused}")
    time.sleep(0.5)
    check("all is well after that", fetch(FILE) == ("200", size))
finally:
    program.terminate(); program.wait(20)
sys.exit(f"failed: {failed}" if failed else 0)
