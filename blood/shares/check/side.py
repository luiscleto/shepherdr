"""Compares uploads and shared files with today's Shepherdr on real folders.

    python3 shares/check/side.py GO BLOOD FOLDER SEED PART...

GO is what build.py builds, BLOOD is `shares.check`, FOLDER is for the files of this run, which stay.
The parts are turns, twins, index, uploads, records, text, socket, lost, lines, waits, stops, cuts, pictures and thumbs ($PICTURES is a folder of them) and full ($DISKS has the small disks a and b).
"""
import json
import os
import random
import re
import shutil
import signal
import socket
import stat
import subprocess
import sys
import time

GO, BLOOD, PLACE, SEED = sys.argv[1], sys.argv[2], sys.argv[3], int(sys.argv[4])
SECONDS = 15
dice = random.Random(SEED)
counts = {}


def count(what, n=1):
    counts[what] = counts.get(what, 0) + n


def differ(what, *values):
    print("DIFFERENT:", what)
    for v in values:
        print("   ", (v if isinstance(v, str) else json.dumps(v, ensure_ascii=False))[:900])
    sys.exit(1)


class Side:
    """One program that takes orders."""

    def __init__(self, program):
        self.program = program
        self.process = subprocess.Popen([program, "orders"], stdin=subprocess.PIPE, stdout=subprocess.PIPE)

    def ask(self, do, words=(), n=0, m=0):
        self.process.stdin.write(json.dumps({"do": do, "words": list(words), "n": n, "m": m}).encode() + b"\n")
        self.process.stdin.flush()
        line = self.process.stdout.readline()
        if not line:
            differ(f"{self.program} stopped at {do}", list(words))
        return json.loads(line)

    def end(self):
        self.process.stdin.close()
        if self.process.wait(20) != 0:
            differ(f"{self.program} ended with {self.process.returncode}")


NAMES = ["a.txt", "a b.png", "../../etc/passwd", "/abs/x", "", ".", "..", ".thumbnail", ".hidden", "shared.json", "é" * 150 + ".jpeg", "x" * 300,
         "x" * 250 + "." + "y" * 30, "$(touch x) `y` ;&|<>'\".sh", "tab\there\nline", "\u202egnp.exe", "\u200b", "a\\b", "名前.webp", "  spaced  .txt ", "-rf", "~", "%2e%2e%2f",
         ".shepherdr-upload", "CON", "a" * 199 + "é", "x" * 196 + ".tar.gz", "a. b", "😀" * 60, "\x7f\x01\x02", "e\u0301.txt", "\ufeffbom", "a/", "//", "\u2028x"]


def name():
    if dice.random() < 0.6:
        return dice.choice(NAMES)
    return "".join(chr(dice.choice([dice.randrange(1, 128), dice.randrange(128, 0x2100), dice.randrange(0x3000, 0xD000), dice.randrange(0x1F300, 0x1F700)])) for _ in range(dice.randrange(1, 40)))


def tree(top):
    """Everything below a folder, without following links."""
    found = []
    for folder, folders, files in os.walk(top):
        for f in sorted(folders + files):
            path = os.path.join(folder, f)
            try:
                s = os.lstat(path)
            except FileNotFoundError:
                continue
            entry = [os.path.relpath(path, top), oct(s.st_mode)]
            if stat.S_ISREG(s.st_mode) and not f.startswith(".thumbnail"):
                try:
                    with open(path, "rb") as file:
                        entry.append(file.read().decode("utf-8", "replace"))
                except FileNotFoundError:
                    continue
            elif stat.S_ISLNK(s.st_mode):
                entry.append(os.readlink(path))
            found.append(entry)
    return found


class Same:
    """Makes what two runs answer comparable: ids are numbered, times and the folder left out."""

    def __init__(self, base):
        self.base, self.ids = base, {}

    def of(self, value):
        text = json.dumps(value, ensure_ascii=False)
        text = text.replace(self.base, "BASE")
        text = re.sub(r'(\\?"shared_at\\?": ?)\\?"[^"]*"', r'\1"TIME"', text)
        text = re.sub(r"(?<![0-9a-f])[0-9a-f]{32}(?![0-9a-f])", lambda m: f"ID{self.ids.setdefault(m[0], len(self.ids))}", text)
        return text

    def tree(self, top):
        # Sorted by the numbers, not by the ids.
        return sorted(self.of(e) for e in tree(top))


def orders(ids, rng):
    """One random order for a store. The files are named by their place in `ids`."""
    r = rng.random()
    pick = lambda: ids[rng.randrange(len(ids))] if ids and rng.random() < 0.9 else rng.choice(["0" * 32, "../x", "", "tickets"])
    if r < 0.45:
        data = "x" * rng.choice([0, 1, 5, 300, 70000])
        size = 0 if rng.random() < 0.8 else rng.choice([-1, 1, len(data) + 1, 10**12, 2**62])
        return "keep", [name(), data], size, rng.randrange(4)
    if r < 0.6:
        return "delete", [pick() for _ in range(rng.randrange(4))], 0, 0
    if r < 0.75:
        view = [] if rng.random() < 0.4 else ["", "tui", f"p{rng.randrange(4)}", f"t{rng.randrange(4)}"]
        return "show", view, rng.randrange(3), 0
    if r < 0.85:
        return "hide", [], rng.randrange(3), 0
    if r < 0.95:
        return "read", [pick()], 0, 0
    return "list", [], 0, 0


def turns():
    """Both take turns on one folder, and each has to find what the other left."""
    folder, sides = f"{PLACE}/turns", [Side(GO), Side(BLOOD)]
    known, until = [], time.time() + SECONDS
    while time.time() < until:
        side = dice.choice(sides)
        opened = side.ask("open", [folder], 200000, 400000)
        if opened["error"] or opened["files"] != known:
            differ(f"what {side.program} finds", opened, known)
        other = sides[1] if side is sides[0] else sides[0]
        refused = other.ask("open", [folder], -1, -1)
        if "already using the folder" not in refused["error"]:
            differ("a second one opened the folder", refused)
        for _ in range(dice.randrange(1, 12)):
            do, words, n, m = orders([f["id"] for f in known], dice)
            side.ask(do, words, n, m)
            known = side.ask("list")["files"]
            count("orders in turns")
        side.ask("close")
        inside = {e[0].split("/")[0] for e in tree(folder)}
        if inside != {".incoming", "shared.json"} | {f["id"] for f in known} and inside != {".incoming"}:
            differ("the folder", sorted(inside), known)
        count("turns")
    for s in sides:
        s.end()


def twins():
    """The same orders on a folder each. The answers and the folders have to be the same."""
    until, number = time.time() + SECONDS, 0
    a, b = Side(GO), Side(BLOOD)
    while time.time() < until:
        number += 1
        tops = [f"{PLACE}/twins{number}a", f"{PLACE}/twins{number}b"]
        same = [Same(t) for t in tops]
        limits = dice.choice([(-1, -1), (1000, 2000), (100000, 150000)])
        got = [s.of(side.ask("open", [t], *limits)) for side, s, t in zip((a, b), same, tops)]
        ids = [[], []]
        for _ in range(40):
            seed = dice.random()
            asked = []
            for which, side in enumerate((a, b)):
                state = dice.getstate()
                do, words, n, m = orders(ids[which], random.Random(seed))
                asked.append((do, words, n, m))
                if which == 0:
                    dice.setstate(state)
            if asked[0][0] == "keep":
                asked[1] = asked[0]
            answers = [side.ask(*x) for side, x in zip((a, b), asked)]
            ids = [[f["id"] for f in side.ask("list")["files"]] for side in (a, b)]
            got = [s.of(x) for s, x in zip(same, answers)]
            count("the same orders")
            if got[0] != got[1]:
                differ("answers", asked[0], *got)
        # Asking for the small pictures waits until they are made.
        for x, y in zip(*ids):
            if a.ask("picture", [x])["error"] != b.ask("picture", [y])["error"]:
                differ("small pictures", x, y)
        a.ask("close"), b.ask("close")
        trees = [s.tree(t) for s, t in zip(same, tops)]
        if trees[0] != trees[1]:
            differ("folders", [x for x in trees[0] if x not in trees[1]], [x for x in trees[1] if x not in trees[0]])
    a.end(), b.end()


def spoil(data):
    data = bytearray(data)
    for _ in range(dice.randrange(1, 4)):
        at = dice.randrange(len(data) + 1)
        kind = dice.randrange(7)
        if kind == 0:
            del data[at:]
        elif kind == 1:
            del data[at:at + dice.randrange(1, 9)]
        elif kind == 2:
            data[at:at] = dice.choice([b" ", b"\n", b'"', b"{", b"}", b"null", b"\xff", b"\\u0000", b"1e3", b"-", b",", b'"id":"",', b'"Seen":true,', b"\xef\xbb\xbf"])
        elif kind == 3 and at < len(data):
            data[at] = dice.randrange(256)
        elif kind == 4:
            words = [b'"seen"', b'"size"', b'"version": 1', b'"files"', b'"source"', b"true", b"false", b'"name"', b'"start"']
            data = bytearray(bytes(data).replace(dice.choice(words), dice.choice(words + [b"null", b"{}", b"[]", b"-1", b"2", b"1.0", b'"x"']), 1))
        elif kind == 5:
            data += dice.choice([b"x", b"{}", b"\n\n", b"\0"])
        else:
            data[at:at] = data[at:at + dice.randrange(200)]
    return bytes(data)


def index():
    """Indexes that nobody wrote, and folders that something else changed."""
    a, b = Side(GO), Side(BLOOD)
    first = f"{PLACE}/index0"
    a.ask("open", [first], -1, -1)
    for n in NAMES[:12]:
        a.ask("keep", [n, "x" * dice.randrange(50)], 0, dice.randrange(3))
    a.ask("close")
    with open(f"{first}/shared.json", "rb") as f:
        good = f.read()
    until, number, taken = time.time() + SECONDS, 0, 0
    while time.time() < until:
        number += 1
        data = spoil(good)
        extra = dice.randrange(12)
        victim = dice.choice(json.loads(good)["files"])
        got = []
        for side, t in ((a, f"{PLACE}/index{number}a"), (b, f"{PLACE}/index{number}b")):
            shutil.copytree(first, t)
            with open(f"{t}/shared.json", "wb") as f:
                f.write(data if extra > 5 else good)
            path = f"{t}/{victim['id']}/{victim['name']}"
            if extra == 0:
                os.rename(path, path + "x"), os.symlink(path + "x", path)
            elif extra == 1:
                os.chmod(path, 0o644)
            elif extra == 2:
                os.link(path, f"{t}/other")
            elif extra == 3:
                os.rename(f"{t}/{victim['id']}", f"{t}/moved"), os.symlink("moved", f"{t}/{victim['id']}")
            elif extra == 4:
                os.chmod(f"{t}/{victim['id']}", 0o755)
            elif extra == 5:
                os.rename(f"{t}/shared.json", f"{t}/s"), os.symlink("s", f"{t}/shared.json")
            opened = side.ask("open", [t], -1, -1)
            if not opened["error"]:
                side.ask("close")
                taken += 1
            got.append([opened["error"].replace(t, "BASE"), opened["files"], [json.dumps(e).replace(t, "BASE") for e in sorted(tree(t))]])
        count("indexes and folders that something changed")
        if got[0] != got[1]:
            for x, y in zip(*got):
                if x != y:
                    differ(f"spoiled index in {t}, change {extra}", x if isinstance(x, str) else [e for e in x if e not in y], y if isinstance(y, str) else [e for e in y if e not in x])
    count("of them taken", taken // 2)
    a.end(), b.end()


def settle(tops, same):
    """Waits until the cleaning is done and both folders are the same."""
    for _ in range(200):
        trees = [s.tree(t) for s, t in zip(same, tops)]
        if trees[0] == trees[1]:
            return
        time.sleep(0.01)
    differ("upload folders", [x for x in trees[0] if x not in trees[1]], [x for x in trees[1] if x not in trees[0]])


def uploads():
    """The same sends and closed spaces on both sides, and turns on the same folders."""
    sides = [Side(GO), Side(BLOOD)]
    until, number = time.time() + SECONDS, 0
    spaces = ["w1", "w2", "other", "w 3", "../w", "x" * 600, "", "w\n"]
    while time.time() < until:
        number += 1
        tops = [f"{PLACE}/up{number}{x}" for x in "ab"]
        same = [Same(t) for t in tops]
        for round in range(4):
            # From the second round on, each has the other's folder.
            order = sides if round % 2 == 0 else sides[::-1]
            for side, t in zip(order, tops):
                opened = side.ask("uopen", [f"{t}/files", f"{t}/config/uploads.json"])
                if opened["error"]:
                    differ("open", opened)
            for _ in range(8):
                if dice.random() < 0.7:
                    words = [dice.choice(spaces), dice.choice(["Harbour", "a/b", "", "é" * 80, "x y$z", name()]), dice.choice(["forwarded", "unknown", "not_sent", "occupied"])] + [name() for _ in range(dice.randrange(1, 5))]
                    asked = ("send", words, 0)
                else:
                    asked = ("observe", [s for s in spaces[:4] if dice.random() < 0.5], dice.randrange(3))
                got = [s.of(side.ask(*asked)) for side, s in zip(order, same)]
                count("upload orders")
                if got[0] != got[1]:
                    differ("upload answers", asked, *got)
                settle(tops, same)
            for side in order:
                side.ask("close")
            settle(tops, same)
        count("upload folders")
    for s in sides:
        s.end()


def records():
    """Upload records and markers that nobody wrote."""
    sides = [Side(GO), Side(BLOOD)]
    first = f"{PLACE}/records0"
    s = sides[0]
    s.ask("uopen", [f"{first}/files", f"{first}/config/uploads.json"])
    for space in ("w1", "w2"):
        s.ask("send", [space, "Harbour", "forwarded", "a.txt", "b.txt"])
    s.ask("close")
    with open(f"{first}/config/uploads.json", "rb") as f:
        good = f.read()
    until, number = time.time() + SECONDS, 0
    while time.time() < until:
        number += 1
        kind = dice.randrange(3)
        tops, got = [f"{PLACE}/records{number}{x}" for x in "ab"], []
        same = [Same(t) for t in tops]
        data = None
        for side, t, n in zip(sides, tops, same):
            shutil.copytree(first, t)
            here = good.replace(first.encode(), t.encode())
            folder = json.loads(here)["associations"][0]["directory"]
            marker = f"{folder}/.shepherdr-upload"
            path = marker if kind == 0 else f"{t}/config/uploads.json"
            with open(f"{t}/config/uploads.json", "wb") as f:
                f.write(here)
            if kind < 2:
                if data is None:
                    with open(path, "rb") as f:
                        data = spoil(f.read()).replace(t.encode(), b"BASE")
                with open(path, "wb") as f:
                    f.write(data.replace(b"BASE", t.encode()))
            else:
                change = number % 5
                if change == 0:
                    os.rename(folder, folder + "x"), os.symlink(folder + "x", folder)
                elif change == 1:
                    os.chmod(folder, 0o750)
                elif change == 2:
                    os.unlink(marker)
                elif change == 3:
                    os.symlink("/etc", f"{folder}/link")
                    os.makedirs(f"{folder}/deep/er"), os.symlink("..", f"{folder}/deep/er/up")
                else:
                    os.rename(folder, f"{t}/files/away"), os.mkdir(folder, 0o700)
            opened = side.ask("uopen", [f"{t}/files", f"{t}/config/uploads.json"])
            answers = [opened]
            if not opened["error"]:
                answers.append(side.ask("send", ["w1", "Harbour", "forwarded", "c.txt"]))
                side.ask("observe", ["w2"])
                answers.append(side.ask("send", ["w2", "Harbour", "unknown", "a.txt"]))
                side.ask("close")
            got.append(n.of(answers))
        count("upload records and folders that something changed")
        if got[0] != got[1]:
            differ(f"spoiled records, kind {kind} {number % 5}", (data or b"").decode("utf-8", "replace"), *got)
        settle(tops, same)
    for s in sides:
        s.end()


def text():
    """What is typed into the terminal, and limits."""
    sides = [Side(GO), Side(BLOOD)]
    until = time.time() + SECONDS
    while time.time() < until:
        r = dice.random()
        path = lambda: dice.choice(["/tmp/a b", "/home/x/" + name(), "relative", "/x" * 2000, name()])
        if r < 0.45:
            asked = "submission", [dice.choice(["", "look\nhere", name(), "é" * dice.randrange(9000), "\x1b[201~", "x" * 16384])] + [path() for _ in range(dice.randrange(5))]
        elif r < 0.7:
            asked = "insertion", [path() for _ in range(dice.randrange(5))]
        else:
            asked = "limit", [dice.choice(["", "none", "None", "0", "1", "-1", "+1", "1KiB", "1 KiB", "1kib", "1.5GiB", "9223372036854775807", "9223372036854775808", "8589934592GiB", "8589934591GiB", "0x10", "1_0", "KiB", "10MiB ", "007", name()])]
        got = [s.ask(*asked) for s in sides]
        count("texts and limits")
        if got[0] != got[1]:
            differ("text", asked, *got)
    for s in sides:
        s.end()


class Server:
    """The share socket of one side."""

    def __init__(self, program, folder, limit=1000000, total=3000000, rate=0, origin="https://shepherdr.example", pid=None):
        self.socket = f"{folder}/run/share.sock"
        self.folder = f"{folder}/shared"
        self.process = subprocess.Popen([program, "serve", self.folder, self.socket, str(limit), str(total), str(rate), origin, str(pid or os.getpid())], stdin=subprocess.PIPE, stdout=subprocess.PIPE)
        ready = json.loads(self.process.stdout.readline())
        if ready["words"] != ["ready"]:
            differ("it doesn't serve", ready)

    def end(self):
        start = time.time()
        self.process.stdin.close()
        rest = self.process.stdout.read().decode()
        if self.process.wait(20) != 0 or time.time() - start > 5:
            differ("it doesn't stop well", str(self.process.returncode), rest)
        if os.path.lexists(self.socket):
            differ("the socket stays")
        return rest


def index_of(folder):
    with open(f"{folder}/shared.json") as f:
        return json.load(f)


def run(program, arguments, env, cwd, given=None):
    r = subprocess.run([program] + arguments, env=env, cwd=cwd, input=given, stdin=None if given is not None else subprocess.DEVNULL, capture_output=True, timeout=20)
    return [r.returncode, r.stdout.decode("utf-8", "replace"), r.stderr.decode("utf-8", "replace")]


def socket_part():
    """`shepherdr share` and `ticket` of each side with the socket of each side."""
    files = f"{PLACE}/files"
    os.makedirs(files)
    for i, n in enumerate([b"a.txt", "é \u202ex.png".encode(), b"bad\xff\xfe.txt", b"-dash", b"big", b"huge", b"empty", b"secret"]):
        with open(files.encode() + b"/" + n, "wb") as f:
            f.write(b"x" * [5, 100, 7, 3, 900000, 2000000, 0, 9][i])
    os.chmod(f"{files}/secret", 0)
    os.mkfifo(f"{files}/pipe"), os.symlink("a.txt", f"{files}/link"), os.symlink("nowhere", f"{files}/broken"), os.symlink("loop", f"{files}/loop"), os.mkdir(f"{files}/folder")
    cases = [["a.txt"], ["a.txt", "link", "broken", "loop", "folder", "folder/", "pipe", "secret", "nothere", "", ".", "/", "empty", "a.txt/"],
             ["--", "-dash", b"bad\xff\xfe.txt"], ["-dash"], ["big", "huge", "big", "big", "big", "a.txt"], [], ["--help"], ["-h", "x"], ["--ticket", "14", "a.txt"], ["--ticket=13", "a.txt", "empty"],
             ["--ticket", "21", "a.txt"], ["--ticket", "0", "a.txt"], ["--ticket=x", "a.txt"], ["--ticket"], ["--ticket=0x_e", "a.txt"], ["-nope"], ["---x"], ["--=x"], ["-socket=", "a.txt"],
             ["-socket", "/nowhere/x.sock", "a.txt"], ["-socket", "relative.sock", "a.txt"], ["é \u202ex.png"], ["-socket", "/" + "x" * 200, "a.txt"], ["-socket", f"{files}/a.txt", "a.txt"], ["-ticket", "9223372036854775808", "x"]]
    asked = [b'{"do":"show","n":17}', b'"wait-not"', b'[1,2, {"a":"<b>\\u2028"}]', b"null"]
    results = {}
    for s in (GO, BLOOD):
        for c in (GO, BLOOD):
            top = f"{PLACE}/s{int(s == BLOOD)}{int(c == BLOOD)}"
            os.makedirs(top, 0o700)
            server, same = Server(s, top), Same(top)
            base = {"XDG_RUNTIME_DIR": f"{top}/none", "HOME": top}
            inside = {**base, "HERDR_SOCKET_PATH": "/side/../side/herdr.sock", "HERDR_PANE_ID": "p1"}
            wrong = {**base, "HERDR_SOCKET_PATH": "/other/herdr.sock", "HERDR_PANE_ID": "p1", "HC_TERMINAL_SOCKET": "/x", "HC_TERMINAL_ID": "p1"}
            core = {**base, "HERDR_SOCKET_PATH": "/other/herdr.sock", "HERDR_PANE_ID": "p1", "HC_TERMINAL_SOCKET": "/side/core.sock", "HC_TERMINAL_ID": "p1"}
            out = []
            for i, words in enumerate(cases):
                named = any(isinstance(w, str) and w.startswith("-socket") for w in words)
                out.append([str(words), same.of(run(c, ["share"] + ([] if named or not words else ["-socket", server.socket]) + words, [inside, wrong, base, core][i % 4], files))])
                count("share commands")
            for given in asked:
                for env in (inside, wrong):
                    out.append([given.decode(), same.of(run(c, ["ticket", server.socket], env, files, given))])
                    count("ticket commands")
            told = server.end()
            out.append(["what the page hears", [same.of(json.loads(line)) for line in told.splitlines()]])
            out.append(["not running", same.of(run(c, ["share", "-socket", server.socket, "a.txt"], base, files))])
            out.append(["not running", same.of(run(c, ["ticket", server.socket], base, files, b"1"))])
            os.chmod(f"{top}/run", 0o755)
            out.append(["an open folder", same.of(run(c, ["share", "-socket", server.socket, "a.txt"], base, files))])
            out.append(["the index", same.of(index_of(server.folder))])
            results[s, c] = out
    for key, value in results.items():
        for x, y in zip(results[GO, GO], value):
            if x != y:
                differ(f"socket of {key[0]}, command of {key[1]}", x, y)
    notes = [run(p, ["note"], {}, files) for p in (GO, BLOOD)]
    if notes[0] != notes[1]:
        differ("the note", *notes)


def lost():
    """What the command says to a Shepherdr that answers strangely or goes away, and where each side
    looks when nobody says where."""
    import threading
    files = f"{PLACE}/lost"
    os.makedirs(files)
    for n, size in (("a", 5), ("b", 700000), ("c", 5)):
        with open(f"{files}/{n}", "wb") as f:
            f.write(b"x" * size)
    ready, good = b'{"ready":true}\n', b'{"id":"1","name":"N","size":5}\n'
    # What it answers to each line, and how many bytes of a file it takes. Then it goes away.
    talks = [[], [b""], [b"nonsense\n"], [b'{"error":"No."}\n'] * 3, [ready], [ready, 5], [ready, 5, good], [ready, 5, good, ready, 100], [ready, 5, good, b'{"error":"it is full..."}\n', ready, 5, good],
             [ready, 5, b'{"error":"Try again."}\n'], [ready, 5, b"{}\n"], [ready, 5, b'{"id":"1","name":"<x>","size":999999,"address":"https://a/#shared=1","unlinked":"why."}\n', ready, 700000, good, ready, 5, good],
             [b'{"tickets":true}\n', ready, 5, good], [b'{"tickets":true,"error":"closed."}\n'], [b'{"READY":true}\n', 5, good], [b'{"ready":true}'], [b'{"ready":1}\n']]
    got = {}
    for p in (GO, BLOOD):
        for i, script in enumerate(talks):
            for words in (["a", "b", "c"], ["--ticket", "3", "a", "b"]):
                path = f"{files}/s{int(p == BLOOD)}{i}{len(words)}"
                door = socket.socket(socket.AF_UNIX)
                door.bind(path)
                door.listen()

                def serve():
                    c, _ = door.accept()
                    # Some of these talks leave both sides waiting.
                    c.settimeout(1)
                    r = c.makefile("rb")
                    heard.append(r.readline().decode())
                    try:
                        after_bytes = False
                        for step in script:
                            if isinstance(step, int):
                                r.read(step)
                            else:
                                if not after_bytes:
                                    line = r.readline()
                                    heard.append(line.decode("utf-8", "replace"))
                                c.sendall(step)
                            after_bytes = isinstance(step, int)
                    except OSError:
                        pass
                    r.close(), c.close()

                heard = []
                t = threading.Thread(target=serve)
                t.start()
                env = [{}, {"HERDR_SOCKET_PATH": "/a", "HERDR_PANE_ID": "p"}, {"HERDR_SOCKET_PATH": "/a", "HC_TERMINAL_SOCKET": "/b", "HC_TERMINAL_ID": "<t>"}, {"HERDR_SOCKET_PATH": "/a", "HERDR_PANE_ID": "p", "HC_TERMINAL_SOCKET": "/b", "HC_TERMINAL_ID": "t"}][i % 4]
                out = run(p, ["share", "-socket", path] + words, env, files)
                t.join()
                door.close()
                got[p, i, len(words)] = [out, heard]
                count("strange answers")
    for (p, i, n), value in got.items():
        if value != got[GO, i, n]:
            differ(f"to {talks[i]}", got[GO, i, n], value)
    for env in ({}, {"HOME": "/h"}, {"HOME": "/h", "XDG_DATA_HOME": "/d/", "XDG_RUNTIME_DIR": "/r//x", "XDG_CONFIG_HOME": "/c"}, {"HOME": "/h", "XDG_DATA_HOME": "d", "XDG_RUNTIME_DIR": "r"},
                {"HOME": "/h", "XDG_CONFIG_HOME": "c"}, {"XDG_CONFIG_HOME": "/c"}, {"HOME": ""}, {"HOME": "rel"}):
        a, b = (run(p, ["defaults"], env, files) for p in (GO, BLOOD))
        count("environments")
        if a != b:
            differ(f"places for {env}", a, b)


def talk(path, pieces, pause=0.0):
    """Sends pieces and gives everything that comes back."""
    c = socket.socket(socket.AF_UNIX)
    c.settimeout(15)
    c.connect(path)
    got = b""
    try:
        for p in pieces:
            c.sendall(p)
            if pause:
                time.sleep(pause)
        c.shutdown(socket.SHUT_WR)
    except OSError:
        pass
    try:
        while piece := c.recv(65536):
            got += piece
    except ConnectionError:
        pass
    except TimeoutError:
        got += b"TIMEOUT"
    c.close()
    return got.decode("utf-8", "replace")


def lines():
    """What strangers could say on the socket."""
    top = [f"{PLACE}/lines{x}" for x in "ab"]
    servers = []
    for p, t in zip((GO, BLOOD), top):
        os.makedirs(t, 0o700)
        servers.append(Server(p, t))
    same = [Same(t) for t in top]
    hello = b'{"claim":{}}\n'
    claim = b'{"claim":{"tui":{"socket":"/side/herdr.sock","pane":"p1"}}}\n'
    good = [hello, claim, b'{"name":"a","size":3}\n', b"abc", b'{"name":"b.txt","size":0}\n', b'{"size":-1,"link":14}\n', b'{"size":-1,"link":99}\n', b'{"size":-1,"ticket":{"a":1}}\n', b'{"name":"","size":9999999}\n',
            b'{"name":"x","size":-5}\n', b"x" * 70000 + b"\n", b"\n", b"null\n", b"{}\n", b'{"name":"\\ud800","size":1}\nz', b'{"claim":{"tui":null,"extra":1}}\n', b'{"NAME":"c","Size":1}\nq', b'{"size":-1,"ticket":null}\n',
            b'{"name":"' + b"y" * 65000 + b'","size":1}\nq', b'{"name":"' + b"y" * 65600 + b'","size":1}\nq', b'{"size":1e2}\n', b'{"name":"d","size":3}{"x":1}\nabc']
    until = time.time() + SECONDS
    while time.time() < until:
        pieces = [dice.choice([hello, claim])] if dice.random() < 0.85 else []
        pieces += [dice.choice(good) for _ in range(dice.randrange(1, 5))]
        if dice.random() < 0.4:
            i = dice.randrange(len(pieces))
            pieces[i] = spoil(pieces[i][:3000])
        if dice.random() < 0.3:
            whole = b"".join(pieces)
            pieces = [whole[i:i + 7000] for i in range(0, len(whole), 7000)]
        got, took = [], []
        for x, s in zip(servers, same):
            start = time.time()
            got.append(s.of(talk(x.socket, pieces)))
            took.append(round(time.time() - start, 1))
        count("conversations")
        if abs(took[0] - took[1]) > 2:
            differ("how long a conversation takes", b"".join(pieces)[:400].decode("utf-8", "replace"), took, *got)
        if got[0] != got[1]:
            differ("a conversation", b"".join(pieces)[:400].decode("utf-8", "replace"), *got)
    told = [x.end() for x in servers]
    trees = [s.tree(x.folder) for x, s in zip(servers, same)]
    if trees[0] != trees[1]:
        differ("folders", [x for x in trees[0] if x not in trees[1]], [x for x in trees[1] if x not in trees[0]])


def waits():
    """How long either side waits for a silent or slow command, and what many at once do."""
    import threading
    found = {}

    def one(program, what, first, piece, every):
        c = socket.socket(socket.AF_UNIX)
        c.connect(servers[program].socket)
        c.sendall(first)
        start, c_end = time.time(), None
        c.settimeout(every)
        while time.time() - start < 50:
            try:
                got = c.recv(4096)
                if not got:
                    c_end = time.time() - start
                    break
            except TimeoutError:
                try:
                    c.sendall(piece)
                except OSError:
                    c_end = time.time() - start
                    break
            except OSError:
                c_end = time.time() - start
                break
        found[program, what] = c_end
        c.close()

    servers = {}
    for p, t in ((GO, f"{PLACE}/waitsa"), (BLOOD, f"{PLACE}/waitsb")):
        os.makedirs(t, 0o700)
        servers[p] = Server(p, t, rate=1000)
    hello, head = b'{"claim":{}}\n', b'{"name":"a","size":900000}\n'
    kinds = {"says nothing": (b"", b"", 1), "half a line": (b'{"cl', b"", 1), "no file": (hello, b"", 1), "no bytes": (hello + head, b"", 1),
             "a little slow": (hello + head, b"x" * 200, 1), "fast enough": (hello + head, b"x" * 1500, 1)}
    threads = [threading.Thread(target=one, args=(p, k, *v)) for p in servers for k, v in kinds.items()]
    for t in threads:
        t.start()
    # Meanwhile many commands, and some that wait for a ticket until they are gone.
    for p, s in servers.items():
        waiting = []
        for _ in range(35):
            c = socket.socket(socket.AF_UNIX)
            c.connect(s.socket)
            c.sendall(hello + b'{"size":-1,"ticket":"wait"}\n')
            waiting.append(c)
        done = [None] * 60
        def share(i):
            done[i] = talk(s.socket, [hello, b'{"name":"m%d","size":1000}\n' % i, b"m" * 1000])
        many = [threading.Thread(target=share, args=(i,)) for i in range(60)]
        start = time.time()
        for t in many:
            t.start()
        for t in many:
            t.join()
        if any('"id"' not in d for d in done):
            differ(f"many commands at {p}", [d for d in done if '"id"' not in d][:3])
        print(f"    60 commands beside 35 that wait: {time.time() - start:.1f} s, {os.path.basename(p)}")
        for c in waiting:
            c.close()
    for t in threads:
        t.join()
    for k in kinds:
        a, b = found[GO, k], found[BLOOD, k]
        print(f"    {k}: ended after {a and round(a, 1)} and {b and round(b, 1)} s")
        if (a is None) != (b is None) or a and abs(a - b) > 1.5:
            differ(k, a, b)
    # As many commands as may wait here cost no threads, and all hear their answer at once. One more
    # is refused until another goes away.
    def ask():
        c = socket.socket(socket.AF_UNIX)
        c.connect(servers[BLOOD].socket)
        c.settimeout(5)
        c.sendall(hello + b'{"size":-1,"ticket":"wait"}\n')
        return c
    process = servers[BLOOD].process
    def status(key):
        with open(f"/proc/{process.pid}/status") as f:
            return int([l for l in f if l.startswith(key)][0].split()[1])
    time.sleep(0.5)
    before = status("Threads"), status("VmRSS"), len(os.listdir(f"/proc/{process.pid}/fd"))
    held = [ask() for _ in range(500)]
    time.sleep(1)
    last = ask()
    if b"too many commands are waiting" not in last.recv(4096):
        differ("one more that waits")
    after = status("Threads"), status("VmRSS"), len(os.listdir(f"/proc/{process.pid}/fd"))
    print(f"    500 that wait: threads {before[0]} to {after[0]}, {(after[1] - before[1]) // 1024} MiB, open files {before[2]} to {after[2]}")
    held.pop().close()
    time.sleep(0.2)
    held.append(ask())
    if after[0] > 60 or '"id"' not in talk(servers[BLOOD].socket, [hello, b'{"name":"n","size":1}\nn']):
        differ("many that wait for tickets", before, after)
    start = time.time()
    process.stdin.write(b"answer\n"), process.stdin.flush()
    if any(c.recv(4096) != b'{"tickets":true,"late":true}\n' or c.recv(1) for c in held):
        differ("late answers")
    print(f"    all 500 answered in {time.time() - start:.2f} s")
    for c in held + [last]:
        c.close()
    # A stop ends what is under way at once.
    for p, s in servers.items():
        held = []
        for first in (hello + head + b"x" * 1000, hello, b"", hello + b'{"size":-1,"ticket":"wait"}\n'):
            c = socket.socket(socket.AF_UNIX)
            c.connect(s.socket)
            c.sendall(first)
            held.append(c)
        time.sleep(0.3)
        start = time.time()
        s.end()
        print(f"    stopped after {time.time() - start:.2f} s, {os.path.basename(p)}")
        left = os.listdir(f"{s.folder}/.incoming")
        if left:
            differ("arriving files stay after a stop", p, left)


def stops():
    """Ends the Blood side at any moment while files arrive, and looks at what each side finds."""
    top = f"{PLACE}/stops"
    os.makedirs(top, 0o700)
    until, finder = time.time() + SECONDS, [Side(GO), Side(BLOOD)]
    kept = {}
    while time.time() < until:
        server = Server(BLOOD, top, 10**7, 10**9)
        acknowledged = []
        c = socket.socket(socket.AF_UNIX)
        c.settimeout(10)
        c.connect(server.socket)
        end = time.time() + dice.random() * 0.12
        c.sendall(b'{"claim":{}}\n')
        reader = c.makefile("rb")
        child = os.fork()
        if child == 0:
            time.sleep(max(0, end - time.time()))
            os.kill(server.process.pid, signal.SIGKILL)
            os._exit(0)
        try:
            while True:
                size = dice.choice([0, 10, 5000, 300000])
                c.sendall(b'{"name":"%s","size":%d}\n' % (dice.choice([b"a.png", b"b"]), size))
                if b"ready" not in reader.readline():
                    break
                c.sendall(b"z" * size)
                answer = json.loads(reader.readline())
                acknowledged.append((answer["id"], size))
        except (OSError, ValueError):
            pass
        os.waitpid(child, 0)
        server.process.wait()
        c.close()
        side = dice.choice(finder)
        found = side.ask("open", [server.folder], -1, -1)
        if found["error"]:
            differ("after a stop", found)
        have = {f["id"]: f["size"] for f in found["files"]}
        for id, size in list(kept.items()) + acknowledged:
            if have.get(id) != size:
                differ("a file that was kept is gone", id, have)
        kept = have
        inside = {e[0].split("/")[0] for e in tree(server.folder)} - {".incoming", "shared.json"}
        if inside != set(have) or os.listdir(f"{server.folder}/.incoming"):
            differ("what a stop left", sorted(inside - set(have)), sorted(set(have) - inside))
        side.ask("close")
        count("stops")
        count("files that a stopped one had kept", len(acknowledged))
    for f in finder:
        f.end()


def cuts():
    """Ends the Blood side, or with $VICTIM=go the other, at any moment while it keeps uploads. Then
    either side goes on."""
    top = f"{PLACE}/cuts"
    until, finder, typed = time.time() + SECONDS, [Side(GO), Side(BLOOD)], []
    while time.time() < until:
        victim = Side(GO if os.environ.get("VICTIM") == "go" else BLOOD)
        victim.ask("uopen", [f"{top}/files", f"{top}/config/uploads.json"])
        child = os.fork()
        if child == 0:
            time.sleep(dice.random() * 0.03)
            os.kill(victim.process.pid, signal.SIGKILL)
            os._exit(0)
        try:
            while True:
                for order in (["send", ["w1", "Harbour", "forwarded", "a.txt", "b" * 9000, "c"]], ["send", ["w2", "Harbour", "not_sent", "x.txt"]], ["observe", ["w1"]]):
                    victim.process.stdin.write(json.dumps({"do": order[0], "words": order[1], "n": 0, "m": 0}).encode() + b"\n")
                    victim.process.stdin.flush()
                    answer = json.loads(victim.process.stdout.readline())
                    if order[1][0] == "w1" and order[0] == "send" and not answer["error"]:
                        typed += answer["words"][1:]
        except (OSError, ValueError):
            pass
        os.waitpid(child, 0)
        victim.process.wait()
        side = dice.choice(finder)
        opened = side.ask("uopen", [f"{top}/files", f"{top}/config/uploads.json"])
        if opened["error"]:
            differ("after a stop", opened)
        for path in typed:
            if not os.path.isfile(path):
                differ("a file whose path was typed is gone", path)
        again = side.ask("send", ["w2", "Harbour", "forwarded", "y.txt"])
        if again["error"]:
            differ("a send after a stop", again)
        close = dice.random() < 0.3
        side.ask("observe", [] if close else ["w1", "w2"])
        side.ask("close")
        if close:
            typed = []
            if json.load(open(f"{top}/config/uploads.json"))["associations"]:
                differ("a space that closed is still listed")
        count("stops while uploading")
    left = [f for f in os.listdir(f"{top}/files")]
    count("folders that no record names", len(left) - len(json.load(open(f"{top}/config/uploads.json"))["associations"]))
    for f in finder:
        f.end()


def full():
    """The same orders on two small disks, $DISKS/a and $DISKS/b."""
    sides, disks = [Side(GO), Side(BLOOD)], [os.environ["DISKS"] + x for x in ("/a", "/b")]
    same = [Same(d) for d in disks]
    until = time.time() + SECONDS
    while time.time() < until:
        for do, words, limits in (("open", ["{}/shared"], (-1, -1)), ("uopen", ["{}/files", "{}/config/uploads.json"], (0, 0))):
            opened = [s.of(side.ask(do, [w.format(d) for w in words], *limits)) for side, s, d in zip(sides, same, disks)]
            if opened[0] != opened[1]:
                differ("opening on a full disk", *opened)
            if json.loads(opened[0])["error"]:
                count("refused opens on a full disk")
                continue
            for _ in range(25):
                if do == "uopen":
                    asked = [("send", [dice.choice(["w1", "w2"]), "Harbour", "forwarded"] + ["f" * dice.randrange(1, 200) for _ in range(3)])] * 2 if dice.random() < 0.8 else [("observe", dice.choice([[], ["w1"], ["w2"]]))] * 2
                else:
                    lists = [[f["id"] for f in side.ask("list")["files"]] for side in sides]
                    if dice.random() < 0.6 or not lists[0]:
                        asked = [("keep", [dice.choice(["a", "b.txt"]), "z" * dice.choice([0, 1, 4096, 100000, 400000])])] * 2
                    else:
                        i = dice.randrange(len(lists[0]))
                        asked = [("delete", [x[i]]) for x in lists]
                got = [s.of(side.ask(*x)) for side, s, x in zip(sides, same, asked)]
                # Go also names the new index that it couldn't write. That is only for the log.
                got = [re.sub(r"(write|create|sync|replace) (the shared files index|upload association state): .*?(no space left)", r"save \2: \3", g) for g in got]
                count("orders on a small disk")
                if json.loads(got[0])["error"]:
                    count("failures on a small disk")
                if got[0] != got[1]:
                    differ("answers on a small disk", asked[0][0], *got)
                settle(disks, same)
            for side in sides:
                side.ask("close")
            settle(disks, same)
    for s in sides:
        s.end()


def small(program, path, out):
    r = subprocess.run([program, "small", path], stdout=open(out, "wb"), stderr=subprocess.DEVNULL, stdin=subprocess.DEVNULL, timeout=60)
    return r.returncode


def thumbs():
    """Shares every picture in the folder $PICTURES. What is kept beside each has to be what its side
    makes of it alone, and either side serves what the other made."""
    folder = os.environ["PICTURES"]
    names = sorted(os.listdir(folder))
    for p, t in ((GO, f"{PLACE}/thumbsa"), (BLOOD, f"{PLACE}/thumbsb")):
        os.makedirs(t, 0o700)
        server = Server(p, t, 10**9, 10**10)
        start = time.time()
        out = run(p, ["share", "-socket", server.socket] + names, {}, folder)
        if out[0] != 0:
            differ("sharing pictures", out)
        files = index_of(server.folder)["files"]
        while any(not os.path.exists(f"{server.folder}/{f['id']}/.thumbnail") for f in files):
            time.sleep(0.02)
            if time.time() - start > 40:
                differ("small pictures are missing")
        print(f"    {len(files)} pictures shared and made smaller in {time.time() - start:.1f} s, {os.path.basename(p)}")
        server.end()
        other = Side(BLOOD if p == GO else GO)
        other.ask("open", [server.folder], -1, -1)
        for f, n in zip(files, names):
            with open(f"{server.folder}/{f['id']}/.thumbnail", "rb") as x:
                kept = x.read()
            code = small(p, f"{folder}/{n}", f"{PLACE}/alone")
            with open(f"{PLACE}/alone", "rb") as x:
                alone = x.read()
            if kept != alone or (code == 0) != (len(kept) > 0):
                differ("a small picture", p, n, code, len(kept), len(alone))
            served = other.ask("picture", [f["id"]])
            if served["error"] != ("" if kept else "none") or kept and served["words"] != ["image/jpeg" if kept[0] == 255 else "image/png", kept.hex()]:
                differ("a small picture served by the other side", n, served["error"])
            count("small pictures kept and served")
        other.ask("close"), other.end()


def pictures():
    """The small picture of every picture in the folder $PICTURES, whole and spoiled."""
    folder, worst, until = os.environ["PICTURES"], [], time.time() + 3 * SECONDS
    names = sorted(os.listdir(folder))
    dice.shuffle(names)
    round = 0
    while round == 0 or time.time() < until:
        for n in names:
            if round and time.time() > until:
                break
            path = f"{folder}/{n}"
            if round:
                with open(path, "rb") as f:
                    data = f.read()
                path = f"{PLACE}/spoiled"
                with open(path, "wb") as f:
                    f.write(spoil(data))
            codes = [small(p, path, f"{PLACE}/{x}") for p, x in ((GO, "a"), (BLOOD, "b"))]
            what = "spoiled pictures" if round else "pictures"
            count(what)
            if codes != [0, 0]:
                if (codes[0] == 0) != (codes[1] == 0):
                    count(what + " that only " + ("Go" if codes[0] == 0 else "Blood") + " makes smaller, " + n.split(".")[-1])
                    if not round or codes[1] not in (0, 3):
                        print("   only one:", n, codes)
                else:
                    count(what + " without a small one")
                continue
            near = subprocess.run([GO, "near", f"{PLACE}/a", f"{PLACE}/b"], capture_output=True, text=True).stdout.strip()
            if near.startswith("different"):
                print("   ", n, near)
            else:
                worst.append((float(near.split()[-1]), int(near.split()[3]), n, near, round))
        round += 1
    for r in (0, 1):
        print("   furthest", "spoiled" if r else "whole", [(w[2], w[3]) for w in sorted(worst, reverse=True) if min(w[4], 1) == r][:8])


os.makedirs(PLACE, 0o700)
PARTS = {"turns": turns, "twins": twins, "index": index, "uploads": uploads, "records": records, "text": text, "socket": socket_part, "lost": lost, "lines": lines, "stops": stops, "waits": waits, "pictures": pictures, "thumbs": thumbs, "cuts": cuts, "full": full}
for part in sys.argv[5:]:
    start = time.time()
    PARTS[part]()
    print(f"{part}: the same ({time.time() - start:.0f} s)")
for what, n in counts.items():
    print(f"  {n} {what}")
