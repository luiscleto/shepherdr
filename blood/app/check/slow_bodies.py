#!/usr/bin/env python3
"""Many clients who send a request's body a byte at a time, and how others fare meanwhile.

    slow_bodies.py PROGRAM NEW_FOLDER PORT [CPUS]      about a minute

Three times: without sign-in, and with it at an address open to everyone and at one behind sign-in.
In the first, five on slow phones go on writing comments on a ticket.
"""
import collections, json, os, resource, socket, subprocess, sys, threading, time

PROGRAM, FOLDER, PORT, CPUS = sys.argv[1], sys.argv[2], int(sys.argv[3]), int(sys.argv[4]) if len(sys.argv) > 4 else 0
resource.setrlimit(resource.RLIMIT_NOFILE, (resource.getrlimit(resource.RLIMIT_NOFILE)[1],) * 2)
MANY, SECONDS = 1500, 15
failed = []


def check(what, good, more=""):
    print(("ok    " if good else "FAIL  ") + what, more, flush=True)
    if not good: failed.append(what)


def begin(origin, path, size, first=b"", more="Connection: close\r\n"):
    s = socket.create_connection(("127.0.0.1", PORT), timeout=5)
    s.sendall(f"POST {path} HTTP/1.1\r\nHost: {origin.split('//')[1]}\r\nOrigin: {origin}\r\n{more}Content-Type: application/json\r\nContent-Length: {size}\r\n\r\n".encode() + first)
    return s


def answer(s):
    got = b""
    try:
        while part := s.recv(65536): got += part
    except OSError: pass
    s.close()
    return got[9:12].decode() or "none"


def health(origin):
    try:
        with socket.create_connection(("127.0.0.1", PORT), timeout=5) as s:
            s.sendall(f"GET /healthz HTTP/1.1\r\nHost: {origin.split('//')[1]}\r\nConnection: close\r\n\r\n".encode()); return answer(s)
    except OSError as e: return type(e).__name__


def phone(origin, text):
    """A comment of 4 KB in three pieces a second apart. Without a place it hears that before the first."""
    body = json.dumps({"number": 1, "text": text}).encode()
    size, sent = len(body) // 3 + 1, 0
    try:
        s = begin(origin, "/api/tickets/comment", len(body)); s.settimeout(1)
        while sent < len(body):
            try: s.recv(1); s.close(); break
            except TimeoutError: s.sendall(body[sent:sent + size]); sent += size
        else:
            s.settimeout(5); said = answer(s); return said if said == "200" else "cut off"
    except OSError: pass
    return "cut off" if sent else "not let in"


def crowd(origin, path, over, seen):
    """Keeps `MANY` bodies going, a byte every two seconds. Who is dropped comes again."""
    def one():
        try: s = begin(origin, path, 4096, b"{", ""); s.setblocking(False); return s
        except OSError: return None
    all = [one() for _ in range(MANY)]
    while not over.wait(2):
        for i, s in enumerate(all):
            try:
                if s and (said := s.recv(4096)): seen[said[9:12].decode()] += 1
                if s: s.close()
            except BlockingIOError:
                try: s.send(b" "); continue
                except OSError: s.close()
            except OSError: s.close()
            all[i] = one()
    for s in all: s and s.close()


for number, (what, origin, options, path) in enumerate([
    ("without sign-in", f"http://127.0.0.1:{PORT}", ["-no-sign-in"], "/api/tickets/new"),
    ("sign-in on, at sign-in's own address", "https://a.example", ["-public-origin", "https://a.example"], "/api/auth/sign-in/begin"),
    ("sign-in on, nobody signed in, at a private address", "https://a.example", ["-public-origin", "https://a.example"], "/api/tickets/new"),
]):
    place, env = f"{FOLDER}/{number}", {}
    for key, name in {"PATH": "bin", "HOME": "home", "XDG_CONFIG_HOME": "config", "XDG_DATA_HOME": "data", "XDG_RUNTIME_DIR": "run", "TMPDIR": "tmp"}.items():
        env[key] = f"{place}/{name}"; os.makedirs(env[key], mode=0o700)
    limit = (lambda: os.sched_setaffinity(0, sorted(os.sched_getaffinity(0))[:CPUS])) if CPUS else None
    program = subprocess.Popen([PROGRAM, *options, "-listen", f"127.0.0.1:{PORT}"], env=env, stdin=subprocess.DEVNULL, stdout=open(f"{place}/log", "w"), stderr=subprocess.STDOUT, preexec_fn=limit)
    over, seen, said, phones, longest = threading.Event(), collections.Counter(), collections.Counter(), collections.Counter(), 0
    try:
        for _ in range(200):
            if health(origin) == "200": break
            time.sleep(0.02)
        if number == 0:
            new = json.dumps({"key": "0" * 32, "title": "A", "text": "", "to": "nobody"}).encode()
            check("a ticket to comment on", answer(begin(origin, "/api/tickets/new", len(new), new)) == "200")
        slow = threading.Thread(target=crowd, args=(origin, path, over, seen)); slow.start()
        def write():
            while not over.is_set(): phones[phone(origin, "word " * 800)] += 1; time.sleep(0.2)
        writing = [threading.Thread(target=write) for _ in range(5 if number == 0 else 0)]
        for t in writing: t.start()
        end = time.monotonic() + SECONDS
        while time.monotonic() < end:
            began = time.monotonic(); said[health(origin)] += 1; took = time.monotonic() - began
            longest = max(longest, took); time.sleep(max(0, 0.25 - took))
        over.set(); slow.join()
        for t in writing: t.join()
        check(what, said["200"] > 0.3 * sum(said.values()) and set(said) <= {"200", "503"}, f"others: {dict(said)}, longest {longest:.2f} s; the slow ones were told {dict(seen)}")
        if number == 0: check("a slow phone is never cut off", phones["200"] > 5 and not phones["cut off"], dict(phones))
        time.sleep(0.5)
        check("all is well after that", health(origin) == "200")
    finally:
        over.set(); program.terminate(); program.wait(20)
sys.exit(f"failed: {failed}" if failed else 0)
