#!/usr/bin/env python3
"""What depends on the system, beside the released Go version: the folders without any options, one
version's state in the other, which terminal shares, a fault of the server, and how much memory a
picture may take. Written for a Mac, where nobody had tried it; works on Linux too.

    by_itself.py GO_PROGRAM BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT HERDR

Uses two ports. NEW_FOLDER's path must be short. About 15 seconds.
"""
import os, shutil, sys, zlib

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *

HERDR_TUI, MAC = shutil.copy(sys.argv[6], f"{FOLDER}/bin/herdr"), sys.platform == "darwin"
for name, path in (("go", GO), ("blood", BLOOD)): os.makedirs(f"{FOLDER}/{name}-bin"); shutil.copy(path, f"{FOLDER}/{name}-bin/shepherdr")


class Plain:
    """Shepherdr started with nothing but a home folder and a port. `how` is what a person types."""
    every = []

    def __init__(self, which, home, port=PORT, how="shepherdr", options=("-no-sign-in",), **more):
        self.bin, self.port = f"{FOLDER}/{which}-bin", port
        self.env = {"HOME": f"{FOLDER}/{home}", "PATH": f"{self.bin}:/usr/bin:/bin", "TMPDIR": f"{FOLDER}/tmp", "TZ": "UTC", **more}
        for place in (self.env["HOME"], self.env["TMPDIR"]): os.makedirs(place, exist_ok=True)
        self.log = f"{FOLDER}/{home}.log"
        # A shell finds it, as for a person: then the program isn't told its whole path.
        self.process = subprocess.Popen(["/bin/sh", "-c", 'exec "$@"', "sh", how, *options, "-listen", f"127.0.0.1:{port}"], env=self.env, cwd=self.bin, stdin=subprocess.DEVNULL, stdout=open(self.log, "a"), stderr=subprocess.STDOUT, start_new_session=True)
        Plain.every.append(self)
        if not self.answers(): self.process.kill(); sys.exit(f"{how} of {which} doesn't start: " + open(self.log).read()[-600:])

    def answers(self, seconds=8):
        end = time.monotonic() + seconds
        while time.monotonic() < end and self.process.poll() is None:
            try:
                with self.ask("GET", "/healthz") as s:
                    if s.recv(9) == b"HTTP/1.1 ": return True    # with sign-in it refuses this address
            except OSError: pass
            time.sleep(0.03)
        return False

    def ask(self, method, path, upgrade=()):
        s = socket.create_connection(("127.0.0.1", self.port), 10)
        s.sendall("\r\n".join([f"{method} {path} HTTP/1.1", f"Host: 127.0.0.1:{self.port}", f"Origin: http://127.0.0.1:{self.port}", *(upgrade or ["Connection: close"]), "", ""]).encode())
        return s

    def raw(self, method, path, *headers): return self.ask(method, path, headers)

    def command(self, *words, **more):
        done = subprocess.run(["shepherdr", *words], executable=f"{self.bin}/shepherdr", env={**self.env, **more}, cwd=FOLDER, stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=20)
        return done.returncode, done.stdout + done.stderr

    def lists(self):
        """The names on Home: files and tickets."""
        page = Page(self, "/api/home?tickets=5"); end, found = time.monotonic() + 6, {}
        while time.monotonic() < end and len(found) < 2:
            found = {m["type"]: m for m in map(json.loads, page.came) if m.get("type") in ("shared", "tickets")}; time.sleep(0.03)
        page.close()
        return sorted(f["name"] for f in found["shared"]["files"]), sorted(t["title"] for t in found["tickets"]["tickets"])

    def stop(self, how=signal.SIGTERM):
        if self.process.poll() is None: self.process.send_signal(how)
        return self.process.wait(10)


def places(home):
    """Every file and folder below a home folder and its rights, with the names that chance makes left out."""
    root = f"{FOLDER}/{home}"
    return sorted((re.sub(r"[0-9a-f]{32}", "ID", os.path.relpath(f"{at}/{n}", root)), oct(os.lstat(f"{at}/{n}").st_mode)) for at, ds, ns in os.walk(root) for n in ds + ns)


def png(w, h):
    part = lambda kind, data: struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))
    rows = zlib.compressobj(1); data = b"".join(rows.compress(b"\0" + bytes([y % 251]) * (w * 4)) for y in range(h)) + rows.flush()
    return b"\x89PNG\r\n\x1a\n" + part(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 6, 0, 0, 0)) + part(b"IDAT", data) + part(b"IEND", b"")


def folders():
    seen = {}
    for which in ("go", "blood"):
        for home, more in ((f"h-{which}", {}), (f"x-{which}", {"XDG_CONFIG_HOME": f"{FOLDER}/x-{which}/elsewhere"})):
            p = Plain(which, home, **more)
            code = p.command("share", f"{FOLDER}/note.txt")[0], p.command("ticket", "new", "--title", f"From {which}")[0]
            seen[home] = places(home), code, p.stop()
            p = Plain(which, home, options=("-public-origin", "https://shepherdr.test"), **more); p.stop(); seen[home] += (places(home),)
    for kind, what in (("h", "without options"), ("x", "with XDG_CONFIG_HOME")): check(f"the same files and folders {what}", seen[f"{kind}-go"] == seen[f"{kind}-blood"], f"\n  go    {seen[f'{kind}-go']}\n  blood {seen[f'{kind}-blood']}")
    names = [name for name, _ in seen["x-blood"][3]]; state = "Library/Application Support/shepherdr" if MAC else "elsewhere/shepherdr"
    check(f"state is in {state}", f"{state}/access.json" in names and seen["x-blood"][1:3] == ((0, 0), 0), f"{names} {seen['x-blood'][1:3]}")
    print("\n".join("      " + name for name in names))


def carried():
    """Each version goes on with what the other one left."""
    home, want = "h-go", (["note.txt"], ["From go"])
    for which in ("blood", "go", "blood"):
        p = Plain(which, home); got = p.lists(); check(f"{which} shows what was there", got == want, f"{got} {want}")
        p.command("ticket", "new", "--title", f"Then {which} {len(want[1])}"); p.command("share", f"{FOLDER}/note.txt"); want = (want[0] + ["note.txt"], sorted(want[1] + [f"Then {which} {len(want[1])}"])); time.sleep(0.2)
        check(f"{which} shows what is new", p.lists() == want, f"{p.lists()} {want}"); p.stop()


def faults():
    for how in ("shepherdr", "./shepherdr"):
        p = Plain("blood", "h-faults", PORT + 1, how); old = children(p.process.pid)
        os.kill(old[0], signal.SIGSEGV); end = time.monotonic() + 12
        while children(p.process.pid) in (old, []) and time.monotonic() < end and p.process.poll() is None: time.sleep(0.05)
        check(f"`{how}` starts again after a fault", len(old) == 1 and p.process.poll() is None and p.answers(), open(p.log).read()[-600:])
        new = children(p.process.pid); os.killpg(p.process.pid, signal.SIGINT)    # as Ctrl+C does
        code = p.process.wait(10); time.sleep(0.1)
        check(f"Ctrl+C ends both with 0", code == 0 and not [x for x in processes() if x[0] in new], f"{code} {new}")


def sharers():
    """Both versions write the same about who shared, from one terminal in each Herdr and from outside."""
    H = HERDR["HOME"]
    open(f"{FOLDER}/bin/agent.sh", "w").write(f"#!/bin/sh\nPATH=$PATH:/usr/bin:/bin\nwhile :; do while read -r run what; do eval \"XDG_RUNTIME_DIR=$run $what\" >{FOLDER}/$1.out 2>&1; echo $? >{FOLDER}/$1.code; done <{FOLDER}/$1.pipe; done\n"); os.chmod(f"{FOLDER}/bin/agent.sh", 0o755)
    for where in ("core", "tui"): os.mkfifo(f"{FOLDER}/{where}.pipe")
    first = ask("terminal.run", cwd=H, argv=["/bin/sh", f"{FOLDER}/bin/agent.sh", "core"], keep=True, no_notify=True, no_parent=True)["address"]
    layout(space("a", "Harbour", H, first))
    pane = tui("workspace.create", cwd=H, label="Lantern", focus=False)["root_pane"]["pane_id"]; tui("pane.send_text", pane_id=pane, text=f"/bin/sh {FOLDER}/bin/agent.sh tui\n")
    both = [Program(GO, "w-go", PORT), Program(BLOOD, "w-blood", PORT + 1)]; time.sleep(1.5); told = []
    for p in both:
        env = environment(p.name); codes = []
        for where in ("core", "tui"):
            for words in ("share note.txt", "ticket new --title Hello"):
                if os.path.exists(f"{FOLDER}/{where}.code"): os.remove(f"{FOLDER}/{where}.code")
                with open(f"{FOLDER}/{where}.pipe", "w") as f: f.write(f"{env['XDG_RUNTIME_DIR']} cd {FOLDER}; XDG_RUNTIME_DIR={env['XDG_RUNTIME_DIR']} {p.path} {words}\n")
                end = time.monotonic() + 15
                while time.monotonic() < end and not (os.path.exists(f"{FOLDER}/{where}.code") and open(f"{FOLDER}/{where}.code").read()): time.sleep(0.03)
                codes.append(open(f"{FOLDER}/{where}.code").read().strip())
        codes.append(subprocess.run([p.path, "share", f"{FOLDER}/note.txt"], env=env, stdin=subprocess.DEVNULL, capture_output=True).returncode)
        kept = f"{env['XDG_DATA_HOME']}/shepherdr/shared"
        told.append((codes, [f.get("source") for f in json.load(open(f"{kept}/shared.json"))["files"]], [json.load(open(f"{kept}/tickets/{n}.json"))["asked_by"] for n in (1, 2)]))
    check("the same is kept about who shares and asks", told[0] == told[1], f"\n  go    {told[0]}\n  blood {told[1]}")
    herdrs = [f and f["herdr"] for f in told[1][1]]; check("the two terminals and Outside Herdr", herdrs == ["core", "tui", None] and all(f["pid"] > 0 and f["start"] > 0 for f in told[1][1][:2]), str(told[1]))
    page = both[1].page("/api/home?tickets=5"); time.sleep(1); ask("terminal.kill", terminal=first); time.sleep(2.5)
    last = [json.loads(m) for m in page.came if m.startswith('{"type":"shared"')][-1]["files"]; now = [bool((f.get("from") or {}).get("current")) for f in last]
    check("a closed terminal counts as closed", now == [False, True, False], str(last)[:900])
    for p in both: p.stop()


def pictures():
    p = Plain("blood", "h-pictures", PORT + 1); open(f"{FOLDER}/large.png", "wb").write(png(8000, 5000)); most, over = [0], threading.Event(); server = children(p.process.pid)[0]

    def watch():
        while not over.is_set():
            mine = children(server)
            if mine: most[0] = max([most[0], *(int(l) for l in subprocess.run(["/bin/ps", "-o", "rss=", "-p", ",".join(map(str, mine))], capture_output=True, text=True).stdout.split())])
    t = threading.Thread(target=watch); t.start(); began = time.monotonic()
    p.command("share", f"{FOLDER}/large.png"); page = Page(p, "/api/home?tickets=5"); time.sleep(0.5); id = [json.loads(m) for m in page.came if m.startswith('{"type":"shared"')][-1]["files"][0]["id"]; page.close()
    data = b""
    with p.ask("GET", f"/api/shared/{id}/thumb") as s:
        s.settimeout(40)
        while part := s.recv(65536): data += part
    over.set(); t.join(); took = time.monotonic() - began
    check("a small picture of 40 megapixels", data.startswith(b"HTTP/1.1 200") and 0 < most[0] < 448 * 1024, f"{data[:60]} {most[0]} KiB"); print(f"      {took:.1f} s, at most {most[0] // 1024} MiB")
    p.stop()


open(f"{FOLDER}/note.txt", "w").write("a note\n")
subprocess.run(["hc", "server", "start"], executable=CORE, env=HERDR, cwd=HERDR["HOME"], check=True, stdout=subprocess.DEVNULL); herdr = start_tui(HERDR_TUI)
try:
    for part in (folders, carried, faults, sharers, pictures): part()
finally:
    for p in Program.every + Plain.every: p.stop()
    herdr.terminate(); herdr.wait(10); hc("server", "stop")
print("failed:", failed or "nothing")
sys.exit(bool(failed))
