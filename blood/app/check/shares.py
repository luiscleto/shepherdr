#!/usr/bin/env python3
"""Shares files with today's Shepherdr and with this one, from terminals of the same Herdr Core and
Herdr TUI and from outside. Compares what the command says, the page's lists, every byte of the
files' addresses, deleting, tickets with files, limits and the log. About half a minute.

    shares.py GO_PROGRAM BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT HERDR [CHROMIUM [PART...]]

With CHROMIUM it also uses both pages at computer and phone size (shared_page.py). The parts are answers, computer
and phone, about a minute each; two runs with other folders and ports can go side by side. Run it under env -i. Uses six ports. NEW_FOLDER's path must be short.
"""
import sys, os, zlib

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *
from browser import Browser
from concurrent.futures import ThreadPoolExecutor
import person, shared_page

HERDR_TUI, H, PARTS = sys.argv[6], HERDR["HOME"], sys.argv[8:]
KINDS = [k for k in ("computer", "phone") if sys.argv[7:] and (not PARTS or k in PARTS)]
IDS = r"\b[0-9a-f]{32}\b"
same = 0


def compare(what, one, other):
    global same
    if one == other: same += 1; return
    at = next((i for i, (a, b) in enumerate(zip(str(one), str(other))) if a != b), min(len(str(one)), len(str(other))))
    check(what, False, f"\n     go …{str(one)[max(0, at - 150):at + 250]!r}\n  blood …{str(other)[max(0, at - 150):at + 250]!r}")


def png(w, h, alpha=False):
    size = 4 if alpha else 3
    rows = b"".join(b"\0" + bytes((x * (c + 1) + y * 3) % 256 for x in range(w) for c in range(size)) for y in range(h))
    part = lambda kind, data: struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))
    return b"\x89PNG\r\n\x1a\n" + part(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 6 if alpha else 2, 0, 0, 0)) + part(b"IDAT", zlib.compress(rows)) + part(b"IEND", b"")


FILES = {"a.txt": b"0123456789", "b c.html": b"<script>alert(1)</script>", "\u00e9 \u202e*.md": b"# Hm\n", "pic.png": png(300, 200), "see through.PNG": png(90, 200, True), "broken.jpg": b"\xff\xd8\xffno",
         "clip.mp4": os.urandom(3 << 20), "empty.txt": b"", 'q"\\.pdf': b"%PDF-1.4", "x.bin": bytes(range(256)), "none": b"\0"}
for name, data in FILES.items(): open(f"{H}/{name}", "wb").write(data)
# It runs the commands that come through a pipe.
open(f"{FOLDER}/bin/agent.sh", "w").write(f"""#!/bin/sh
while :; do while read -r run what; do eval "XDG_RUNTIME_DIR=$run $what" >{FOLDER}/$1.out 2>&1; echo $? >{FOLDER}/$1.code; done <{FOLDER}/$1.pipe; done
""")
os.chmod(f"{FOLDER}/bin/agent.sh", 0o755)


def until(what, look, seconds=15):
    end = time.monotonic() + seconds
    while time.monotonic() < end:
        if got := look(): return got
        time.sleep(0.03)
    sys.exit(f"{what}: it didn't happen; see {FOLDER}")


class Side:
    def __init__(self, path, name, port):
        self.path, self.name, self.port, self.ids, self.pages = path, name, port, {}, []
        self.places = {}
        self.start()

    def start(self, *options):
        self.p = Program(self.path, self.name, self.port, ("-no-sign-in", *options))
        self.home = self.p.page("/api/home?tickets=5")
        until("the first list", self.lists)

    def calm(self, text):
        """Without what is each side's own. Ids get their numbers in the order in which they are seen."""
        text = re.sub(IDS, lambda m: f"ID{self.ids.setdefault(m[0], len(self.ids))}", text.replace(self.name, "SIDE").replace(self.path, "PROGRAM").replace(str(self.port), "PORT"))
        text = re.sub(r"\b[0-9a-f]{60}\b", "BOUNDARY", text)
        text = re.sub(r'"(workspace_id|pane_id|terminal_id)":"[^"]*"', r'"\1":"-"', re.sub(r"\b[0-9a-f]{24}\b", "HANDLE", text))
        return re.sub(r"\b1\d{12}\b|\d{4}-\d\d-\d\d[T ][0-9:.]+Z?|(?<=Last-Modified: )[^\r]*", "TIME", text)

    def lists(self): return [m for m in self.home.came if m.startswith('{"type":"shared"')]
    def files(self): return json.loads(self.lists()[-1])["files"]
    def id(self, name): return next(f["id"] for f in self.files()[::-1] if f["name"] == name)

    def outside(self, *words, cwd=None):
        done = subprocess.run([self.path, *words], env=environment(self.name), cwd=cwd or H, stdin=subprocess.DEVNULL, capture_output=True, timeout=30)
        return done.returncode, self.calm(done.stdout.decode(errors="backslashreplace")), self.calm(done.stderr.decode(errors="backslashreplace"))

    def terminal(self, where):
        """A terminal for this side, whose agent runs commands"""
        name = f"{where}-{self.name}"
        os.mkfifo(f"{FOLDER}/{name}.pipe")
        argv = ["/bin/sh", f"{FOLDER}/bin/agent.sh", name]
        if where == "tui":
            pane = tui("workspace.create", cwd=H, label="Tui space", focus=False)["root_pane"]["pane_id"]
            tui("pane.send_text", pane_id=pane, text=" ".join(argv) + "\n")
            tui("pane.report_agent", pane_id=pane, source="side", agent="claude", state="idle")
        else: pane = ask("terminal.run", cwd=H, argv=argv, keep=True, no_notify=True, no_parent=True)["address"]
        self.places[where] = pane

    def inside(self, where, *words):
        name = f"{FOLDER}/{where}-{self.name}"
        if os.path.exists(name + ".code"): os.remove(name + ".code")
        with open(name + ".pipe", "w") as f: f.write(f"{environment(self.name)['XDG_RUNTIME_DIR']} {self.path} " + " ".join(f"'{w}'" for w in words) + "\n")
        code = until(f"{name} runs {words}", lambda: os.path.exists(name + ".code") and open(name + ".code").read().strip())
        return int(code), self.calm(open(name + ".out").read())

    def get(self, path, *headers, **more):
        answer = self.p.get(path, *headers, **more)
        return self.calm(answer)

    def seen(self): return [(f["name"], f["seen"]) for f in self.files()]
    def last(self): return self.calm(self.lists()[-1])
    def logged(self): return [re.sub(r"^time=\S+ ", "", self.calm(l)) for l in open(f"{FOLDER}/{self.name}.log", errors="replace") if "shared" in l.lower() and "is ready" not in l]


subprocess.run([CORE, "server", "start"], executable=CORE, env=HERDR, cwd=H, check=True, stdout=subprocess.DEVNULL)
herdr = start_tui(HERDR_TUI)
sides = []


def both(what, step):
    """Does a step on both sides at once, and compares what comes of it"""
    with ThreadPoolExecutor(2) as pool: one, other = pool.map(step, sides)
    compare(what, one, other)
    return one


def page(kind):
    """What a person sees and does, on both pages"""
    for s in sides: s.p.stop(); s.start()
    chromium = Browser(sys.argv[7], f"{FOLDER}/c-{kind}", PORT + 5, "--mute-audio")
    try:
        names = shared_page.make(H, chromium)
        for s in sides: s.outside("share", *names); s.inside("tui", "share", "film.webm", "pic.png"); s.inside("core", "share", "a.txt", "pic.png")
        people = [shared_page.Reader(chromium, s, kind == "phone") for s in sides]
        with ThreadPoolExecutor(2) as pool: list(pool.map(shared_page.way, people))
        for p in people:
            for said in p.said: check(*said)
        person.compare(*people)
    finally: chromium.stop()


class Enough(Exception): pass


try:
    sides += [Side(GO, "s-go", PORT), Side(BLOOD, "s-blood", PORT + 1)]
    for s in sides:
        for where in ("core", "other", "tui"): s.terminal(where)
    spaces = []
    for s in sides:
        one = space(s.name, "Harbour", H, s.places["core"]); extra = ask("terminal.run", cwd=H, argv=["/bin/sh"], keep=True, no_notify=True, no_parent=True)["address"]
        one["tabs"][0]["name"] = "Art"; one["tabs"] += space(s.name + "2", "", H, extra)["tabs"]; spaces.append(one)
    layout(*spaces)
    time.sleep(1.5)
    if PARTS and "answers" not in PARTS:
        for kind in KINDS: page(kind)
        raise Enough

    # The command
    both("nothing shared yet", Side.last)
    print(both("share from outside", lambda s: s.outside("share", *FILES, "gone.txt", "."))[1])
    for where in ("core", "other", "tui"): print(both(f"share from {where}", lambda s: s.inside(where, "share", "a.txt", "pic.png")))
    for words in [[], ["-h"], ["--json", "a.txt"], ["-x", "a.txt"], ["--ticket", "0", "a.txt"], ["--ticket", "99", "a.txt"], ["-socket", "/nowhere/s", "a.txt"], ["--", "a.txt"], ["share"], [b"bad\xff"]]:
        both(f"share {words}", lambda s: s.outside("share", *words))
    time.sleep(0.5)
    print(both("the list", Side.last)[:1500])
    both("an older page has files, and no tickets", lambda s: (lambda p: (time.sleep(0.5), [m[:9] for m in p.came if "heartbeat" not in m]))(s.p.page("/api/home"))[1])

    # The addresses
    HEADERS = [[], ["Range: bytes=0-3"], ["Range: bytes=2-"], ["Range: bytes=-3"], ["Range: bytes=0-0,2-3"], ["Range: bytes=5-,0-1, -1"], ["Range: bytes=99999999-"], ["Range: bytes=3-1"], ["Range: x"], ["Range: bytes=0-9,0-9"], ["Range: bytes=-0"],
               ['If-None-Match: "ID"'], ['If-None-Match: W/"ID"'], ['If-None-Match: "x", "ID"'], ["If-None-Match: *"], ['If-None-Match: "x"', "If-Modified-Since: DATE"], ["If-Modified-Since: DATE"], ["If-Modified-Since: Fri, 01 Jan 2021 00:00:00 GMT"],
               ['If-Match: "ID"'], ['If-Match: "x"'], ["If-Match: *"], ['If-Match: W/"ID"'], ["If-Unmodified-Since: DATE"], ["If-Unmodified-Since: Fri, 01 Jan 2021 00:00:00 GMT"], ["If-Unmodified-Since: Friday, 01-Jan-21 00:00:00 GMT"],
               ["Range: bytes=0-3", 'If-Range: "ID"'], ["Range: bytes=0-3", 'If-Range: "x"'], ["Range: bytes=0-3", 'If-Range: W/"ID"'], ["Range: bytes=0-3", "If-Range: DATE"], ["Range: bytes=0-3", "If-Range: soon"]]

    def answers(s, name, end, tail, method):
        id = s.id(name); path = f"/api/shared/{id}{end}"; got = []
        date = next((l[15:] for l in s.p.get(path).split("\r\n") if l.startswith("Last-Modified: ")), "none")
        for h in HEADERS: got.append((h, s.get(path + tail, *[l.replace("ID", id + ("-thumbnail" if end else "")).replace("DATE", date) for l in h], method=method)))
        return got
    raw = Program.get
    def wide(self, path, *headers, method="GET", body=b""):    # bytes that aren't text have to count too
        with self.raw(method, path, "Connection: close", *headers, body=body) as c:
            data = b""
            try:
                while part := c.recv(1 << 20): data += part
            except ConnectionResetError: pass
        return re.sub(rb"Date: [^\r]*", b"Date: -", data).replace(b"'wasm-unsafe-eval' ", b"").replace(b" 'wasm-unsafe-eval'", b"").decode("latin-1")
    Program.get = wide
    for name in FILES:
        shown = next(f for f in FILES if f == name)
        listed = sides[0].files()
        kept = [f["name"] for f in listed]
        real = name if name in kept else next(k for k in kept if k.endswith(".md"))
        for end, tail, method in [("", "", "GET"), ("", "?download=1", "GET"), ("", "", "HEAD")] + ([("/thumb", "", "GET"), ("/thumb", "", "HEAD")] if name != "clip.mp4" else []):
            pairs = [answers(s, real, end, tail, method) for s in sides]
            for (h, one), (_, other) in zip(*pairs):
                # Two encoders make two pictures, so only what is said about them has to be the same.
                if end and " 200 OK" in one[:20] or end and " 206 " in one[:20]:
                    one, other = [re.sub(r"(Content-Length|Content-Range): [^\r]*", r"\1: -", x.split("\r\n\r\n")[0]) for x in (one, other)]
                elif end: one, other = [re.sub(r"(?<=bytes \*/)\d+", "-", x) for x in (one, other)]
                compare(f"{method} {name}{end}{tail} {h}", one, other)
    print(sides[1].get(f"/api/shared/{sides[1].id('b c.html')}", "Range: bytes=0-1,3-4"))
    odd = ["xyz", "", "delete", "a" * 32, "a" * 32 + "/thumb", "a" * 31 + "/thumb", "a" * 32 + "/x", "A" * 32, "%61" * 32, "a" * 32 + "/thumb/thumb", "../home", "thumb", "/thumb"]
    for path in odd:
        for method in ("GET", "HEAD", "POST", "DELETE"): both(f"{method} /api/shared/{path}", lambda s: s.get(f"/api/shared/{path}", method=method))
    both("another site's name", lambda s: [s.p.raw("GET", f"/api/shared/{'a' * 32}").close(), s.calm(re.sub("Host: .*", "", s.get(f"/api/shared/{'a' * 32}", "Host: x")))][1])

    # What a page shows is seen
    both("nothing is seen", Side.seen)
    for m in [dict(type="shared.view"), dict(type="shared.view", all=True, more=1), dict(type="shared.view", herdr="core", source="x" * 65), dict(type="x", all=True), dict(type="shared.view", herdr="x", source="y")]:
        for s in sides: s.home.say(**m)
    time.sleep(0.5); both("what means nothing", Side.seen)
    def shows(s, where):
        f = next(f for f in s.files() if f.get("from") and f["from"]["herdr"] == ("tui" if where == "tui" else "core") and (where != "other" or f["from"]["place"] != "Harbour") and (where != "core" or f["from"]["place"] == "Harbour"))
        now = f["from"]["current"]
        s.home.say(type="shared.view", herdr=f["from"]["herdr"], **(dict(source=f["from"]["source"]) if where == "core" else dict(pane_id=now["pane_id"], terminal_id=now["terminal_id"])))
        time.sleep(0.5); return s.seen()
    for where in ("core", "tui", "other"): both(f"a page shows {where}", lambda s: shows(s, where))
    both("shared while it is shown", lambda s: (s.inside("other", "share", "a.txt"), time.sleep(0.4), s.seen())[2])
    both("shared after it left", lambda s: (s.home.say(type="shared.leave"), time.sleep(0.3), s.inside("other", "share", "a.txt"), time.sleep(0.4), s.seen())[3:])
    both("all", lambda s: (s.home.say(type="shared.view", all=True), time.sleep(0.4), s.seen(), s.home.close(), time.sleep(0.3), s.outside("share", "a.txt"))[2])
    for s in sides: s.home = s.p.page("/api/home?tickets=5"); until("a list", s.lists)
    time.sleep(0.3); print(both("a page that is gone shows nothing", Side.seen)[-2:])

    # Tickets
    print(both("a ticket", lambda s: s.inside("core", "ticket", "ask", "--title", "Which?", "--option", "A", "--option", "B")))
    print(both("share --ticket", lambda s: s.inside("core", "share", "--ticket", "1", "a.txt", "pic.png", "gone.txt")))
    both("share --ticket 9", lambda s: s.inside("core", "share", "--ticket", "9", "a.txt"))
    time.sleep(0.4)
    def ticket(s): return re.sub(r'"(revision|asked_at|changed_at|at)":\d+', "", re.sub(r'"space":"[0-9a-f]{16}"', '"space":"-"', s.calm("{" + unframed(s.p.get("/api/tickets/1")).split("{", 1)[1])))
    both("the ticket", ticket)
    def delete(s, body, *headers): return s.get("/api/shared/delete", *(headers or ["Content-Type: application/json"]), f"Content-Length: {len(body)}", method="POST", body=body)
    def some(s, n): return [f["id"] for f in s.files()[-n:]]
    print(both("delete linked", lambda s: delete(s, json.dumps({"ids": some(s, 3)}).encode())))
    both("nothing went", Side.last)
    for body in [b"", b"{}", b"[]", b"null", b'{"ids":[]}', b'{"ids":["x"]}', b'{"ids":["%s"],"x":1}' % (b"a" * 32), b'{"ids":["%s"]}{}' % (b"a" * 32), b'{"ids":null}', b" " * (300 << 10), b'{"ids":["%s"]}' % (b"a" * 32), b'{"ids":[%s]}' % b",".join([b'"%s"' % (b"a" * 32)] * 4097)]:
        both(f"delete {body[:60]}", lambda s: delete(s, body))
    both("delete as text", lambda s: delete(s, b"{}", "Content-Type: text/plain")); both("delete without a type", lambda s: delete(s, b"{}", "X: y"))
    print(both("delete linked too", lambda s: delete(s, json.dumps({"ids": some(s, 1) * 2, "linked": True}).encode())).split("\r\n\r\n")[1])
    time.sleep(0.4); both("the list without it", Side.last); both("the ticket keeps its name", ticket)
    both("linked by its id", lambda s: s.inside("core", "ticket", "link", "1", s.id("clip.mp4")))
    big = [s.p.raw("GET", f"/api/shared/{s.id('clip.mp4')}") for s in sides]
    both("deleted while it is read", lambda s: delete(s, json.dumps({"ids": [s.id("clip.mp4")], "linked": True}).encode()))
    for c in big:
        got = b""
        while len(got.partition(b"\r\n\r\n")[2]) < 3 << 20 and (part := c.recv(1 << 20)): got += part
        compare("a download goes on", got.partition(b"\r\n\r\n")[2], FILES["clip.mp4"]); c.close()
    def stored(s):
        at = f"{FOLDER}/{s.name}/data/shepherdr/shared"
        return sorted((s.calm(os.path.relpath(os.path.join(d, n), at)), oct(os.stat(os.path.join(d, n)).st_mode)) for d, ds, ns in os.walk(at) for n in ds + ns if "tickets" not in d)
    both("the disk", stored)

    # A terminal that closes
    for s in sides: ask("terminal.kill", terminal=s.places["other"])
    time.sleep(2); both("its files have no terminal any more", Side.last)

    # Another start, with limits
    both("it ends with 0", lambda s: s.p.stop())
    for s in sides: open(f"{FOLDER}/{s.name}/data/shepherdr/shared/.incoming/{'b' * 32}", "w").write("half"); s.start("-share-limit", "1KiB", "-share-total", "4KiB")
    time.sleep(1); both("after a new start", Side.last)
    open(f"{H}/big.txt", "wb").write(b"x" * 1025); open(f"{H}/fits.txt", "wb").write(b"x" * 1000)
    print(both("the limits", lambda s: s.outside("share", "big.txt", "fits.txt", "fits.txt")))
    both("make room", lambda s: delete(s, json.dumps({"ids": [f["id"] for f in s.files() if f["name"] in ("pic.png", "see through.PNG")], "linked": True}).encode()))
    print(both("room again", lambda s: s.outside("share", "fits.txt", "fits.txt", "fits.txt", "fits.txt")))
    time.sleep(0.4); both("the list with limits", Side.last)

    for kind in KINDS: page(kind)

    # Another Shepherdr has the folder
    second = [Program(s.path, s.name + "-2", PORT + 2 + i, ("-no-sign-in", "-share-dir", f"{FOLDER}/{s.name}/data/shepherdr/shared")) for i, s in enumerate(sides)]
    for path, method in [("a" * 32, "GET"), ("a" * 32 + "/thumb", "HEAD"), ("delete", "POST"), ("delete", "GET")]:
        compare(f"without sharing: {method} {path}", *[sides[0].calm(p.get(f"/api/shared/{path}", "Content-Type: application/json", "Content-Length: 2" if method == "POST" else "X: y", method=method, body=b"{}" if method == "POST" else b"")).replace(str(p.port), "PORT") for p in second])
    pages = [p.page("/api/home?tickets=5") for p in second]; time.sleep(1)
    compare("without sharing: no lists", *[[m[:20] for m in p.came if '"tui":{' not in m and "heartbeat" not in m] for p in pages])
    compare("they end with 0", *[p.stop() for p in second])
    both("it ends with 0 again", lambda s: s.p.stop())
    print("\n".join(both("the log", Side.logged)))
except Enough: pass
finally:
    for p in Program.every: p.stop()
    herdr.terminate(); herdr.wait()
    subprocess.run([CORE, "server", "stop"], executable=CORE, env=HERDR, cwd=H, stdout=subprocess.DEVNULL)
reports = open(f"{FOLDER}/s-blood.log", errors="replace").read()
check("no checker complains", "WARNING: ThreadSanitizer" not in reports and "ERROR: AddressSanitizer" not in reports)
print(f"{same} equal, {len(failed)} not")
sys.exit(1 if failed else 0)
