#!/usr/bin/env python3
"""The folders for files that people send, and the records of them, in today's Shepherdr and in this one:
how they are named, what becomes of damaged ones, broken records at a start, each program with the
other's records, and spaces that closed meanwhile.

    upload_folders.py GO_PROGRAM BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT HERDR

Uses four ports. NEW_FOLDER's path must be short, because sockets go below it. About a minute.
It must not be run as root, who may read everything.
"""
import concurrent.futures, os, shutil, stat, sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *

os.symlink(sys.argv[6], f"{FOLDER}/bin/herdr")
NAMES, PATHS = ("go", "blood"), {"go": GO, "blood": BLOOD}
HEX = re.compile(r"(?<![0-9a-f])[0-9a-f]{32}(?![0-9a-f])")
STATE = ("uploads.json", "uploads-core.json")
READ = {}    # how much of each log was looked at


def calm(name, text):
    """Without what differs by itself."""
    # Planned: Go says here that a link leads out. This one follows none, so it is no folder.
    text = re.sub(r"openat (shepherdr-\S+): path escapes from parent", rf"open {FOLDER}/{name}/up/\1: not a directory", text)
    text = re.sub(r"time=\S+ |\d{4}/\d\d/\d\d \d\d:\d\d:\d\d ", "", re.sub(r"127\.0\.0\.1:\d+", "127.0.0.1:-", HEX.sub("-", text))).replace(f"{FOLDER}/{name}/", "/-/")
    return re.sub(r'share_command=("[^"]*"|\S+)', "share_command=-", text)


def away(path):
    """Out of the way. Nothing is deleted here."""
    os.makedirs(f"{FOLDER}/away", exist_ok=True); os.rename(path, f"{FOLDER}/away/{len(os.listdir(f'{FOLDER}/away'))}")


def alike(what, results):
    a, b = (calm(n, repr(r)) for n, r in zip(NAMES, results))
    at = next((i for i, (x, y) in enumerate(zip(a, b)) if x != y), min(len(a), len(b)))
    check(what, a == b, f"\n    go    …{a[max(at - 120, 0):at + 300]}\n    blood …{b[max(at - 120, 0):at + 300]}")


def tree(where):
    """Everything below a folder, with modes, contents and where links lead."""
    found = []
    for at, folders, files in os.walk(where):
        for n in folders + files:
            path = f"{at}/{n}"
            try: s = os.lstat(path)
            except PermissionError: found.append((path, "closed", 0, "")); continue
            inside = os.readlink(path) if stat.S_ISLNK(s.st_mode) else open(path, "rb").read(5000) if stat.S_ISREG(s.st_mode) and s.st_mode & 0o400 else ""
            found.append((path, stat.filemode(s.st_mode), s.st_nlink if stat.S_ISREG(s.st_mode) else 0, inside))
    return sorted(found, key=lambda f: HEX.sub("-", f[0]) + repr(f[3]))


# Starts

def record(up, letter="a", space="w1", **more): return {"directory": f"{up}/shepherdr-x-{letter * 32}", "ownership": letter * 32, "workspace_id": space, **more}
def state(*records, **more): return json.dumps({"associations": list(records), "version": 1, **more})


CONTENTS = {
    "nothing in it": lambda up: "", "an empty object": lambda up: "{}", "a good one": lambda up: state(record(up)), "no records": lambda up: state(), "null for records": lambda up: '{"associations":null,"version":1}',
    "version 2": lambda up: state(version=2), "version 1.0": lambda up: '{"version":1.0}', "version as text": lambda up: '{"version":"1"}', "no version": lambda up: '{"associations":[]}', "null": lambda up: "null", "a list": lambda up: "[]",
    "an unknown field": lambda up: state(more=1), "an unknown field in a record": lambda up: state(record(up, more=1)), "names in capitals": lambda up: state(record(up)).replace("version", "VERSION").replace("directory", "Directory"),
    "a name twice": lambda up: '{"version":2,"version":1}', "a space twice": lambda up: state(record(up), record(up, "b")), "no space": lambda up: state(record(up, space="")), "a bad space": lambda up: state(record(up, space="-x")),
    "a long space": lambda up: state(record(up, space="w" * 5000)), "a space as a number": lambda up: state(record(up, space=1)), "a relative folder": lambda up: state(record("up")), "dots in the folder": lambda up: state(record(up + "/../up")),
    "a slash after the folder": lambda up: state(record(up, directory="/x/")), "no folder": lambda up: state({"ownership": "a" * 32, "workspace_id": "w1"}), "no owner": lambda up: state(record(up, ownership="")), "a folder elsewhere": lambda up: state(record("/nowhere")),
    "more after it": lambda up: state() + " {}", "letters after it": lambda up: state() + " x", "spaces after it": lambda up: state() + " \n\t ", "a cut end": lambda up: state(record(up))[:-3], "a mark before it": lambda up: "\ufeff" + state(),
    "half a character": lambda up: state(record(up, space="w1")).encode().replace(b"w1", b"w\xff"), "deep lists": lambda up: '{"associations":' + "[" * 20000, "4 MiB": lambda up: state() + " " * (4 * 2**20 - len(state())), "4 MiB and one": lambda up: state() + " " * (4 * 2**20 - len(state()) + 1),
}


def linked(path): os.rename(path, path + "-other"); os.symlink(path + "-other", path)


def replaced_by_folder(path): away(path); os.mkdir(path, 0o700)


WAYS = {
    "0644": lambda path: os.chmod(path, 0o644), "0400": lambda path: os.chmod(path, 0o400), "0700": lambda path: os.chmod(path, 0o700), "unreadable": lambda path: os.chmod(path, 0), "a link": linked, "a second name": lambda path: os.link(path, path + "-other"),
    "a folder": replaced_by_folder, "an open folder around it": lambda path: os.chmod(os.path.dirname(path), 0o755), "a closed folder around it": lambda path: os.chmod(os.path.dirname(path), 0),
}
PARENTS = {
    "missing": lambda up: None, "two missing": lambda up: up + "/more/of/it", "0755": lambda up: os.makedirs(up, 0o755), "0777": lambda up: (os.mkdir(up), os.chmod(up, 0o777)), "no right to write": lambda up: os.makedirs(up, 0o500), "no right to enter": lambda up: os.makedirs(up, 0o600), "no right at all": lambda up: os.makedirs(up, 0),
    "a link": lambda up: (os.mkdir(up + "-real"), os.symlink(up + "-real", up)), "a link to nowhere": lambda up: os.symlink("/nowhere/at/all", up), "a file": lambda up: open(up, "w").close(), "below a file": lambda up: (open(up, "w").close(), up + "/x")[1],
    "a slash at the end": lambda up: up + "/", "dots": lambda up: up + "/a/../b/./c", "a space": lambda up: up + "/a b", "letters": lambda up: up + "/ü日", "a line break": lambda up: up + "/a\nb", "a control character": lambda up: up + "/a\x1bb", "a quote": lambda up: up + "/a'b\"c",
    "signs": lambda up: up + "/$(x);`y`*", "a backslash": lambda up: up + "/a\\b", "a direction mark": lambda up: up + "/a\u202eb", "a link to a bad name": lambda up: (os.makedirs(up + "-r/a\nb"), os.symlink(up + "-r/a\nb", up)) and None, "too long a name": lambda up: up + "/" + "x" * 300,
}


def start(case, name, up, *more):
    """Starts a program and stops it at once. What it said, and what is there afterwards."""
    env = environment(f"{case}/{name}"); port = PORT + 2 + NAMES.index(name)
    # Appending, because reading moves the place where the program would write next.
    with open(f"{FOLDER}/{case}/{name}.log", "a+") as log:
        p = subprocess.Popen(["shepherdr", "-no-sign-in", "-listen", f"127.0.0.1:{port}", "-herdr-core-socket", f"{FOLDER}/none", "-herdr-socket", f"{FOLDER}/none", "-upload-parent", up, *more], executable=PATHS[name], env=env, stdin=subprocess.DEVNULL, stdout=log, stderr=log)
        end, runs = time.monotonic() + 5, False
        while not runs and p.poll() is None and time.monotonic() < end:
            log.seek(0); runs = "Shepherdr is ready" in log.read(); time.sleep(0.005)
        if runs: p.send_signal(signal.SIGTERM)
        try: code = p.wait(9)
        except subprocess.TimeoutExpired: p.kill(); code = "it hangs"
        log.seek(0); said = log.read()
    return runs, code, said


def starts():
    number = 0
    def compared(what, prepare):
        nonlocal number; number += 1; results = []
        for name in NAMES:
            case = f"s{number}"; home = f"{FOLDER}/{case}/{name}"; os.makedirs(home); config = f"{environment(f'{case}/{name}')['XDG_CONFIG_HOME']}/shepherdr"; os.mkdir(config, 0o700)
            up = prepare(f"{home}/up", config) or f"{home}/up"
            result = start(case, name, up)
            if not os.access(config, os.X_OK): os.chmod(config, 0o700)
            results.append(json.loads(json.dumps(result).replace(f"{FOLDER}/{case}/{name}/", f"{FOLDER}/{name}/")) + [[(f[0].replace(f"/{case}/{name}/", f"/{name}/"), f[1], f[2]) for f in tree(home) if "/up" in f[0] or "/shepherdr" in f[0]]])
        alike(what, results); return results[0][0]
    runs = 0
    for n in STATE:
        for what, content in CONTENTS.items():
            def prepare(up, config):
                data = content(up); open(f"{config}/{n}", "wb").write(data if isinstance(data, bytes) else data.encode()); os.chmod(f"{config}/{n}", 0o600)
            runs += compared(f"{n}: {what}", prepare)
        for what, way in WAYS.items():
            def prepare(up, config): open(f"{config}/{n}", "w").write(state()); os.chmod(f"{config}/{n}", 0o600); way(f"{config}/{n}")
            runs += compared(f"{n}: {what}", prepare)
    for what, make in PARENTS.items():
        def prepare(up, config): made = make(up); return made if isinstance(made, str) else None
        runs += compared(f"upload parent: {what}", prepare)
    check("some of these start and some don't", 20 < runs < number - 20, f"{runs} of {number}")


# Sends to agents in the Herdr TUI

LABELS = ["Engine", "Ünïcödé 日本", "a b\tc  d", "---", "x" * 50, "日" * 20, "_a-", "a/b..c:d", "e\u0301 \u0661\u0662", "🚀 go", "-a_b-", "ab" * 15 + "a日"]


class Agent:
    """A stand-in for an agent in a space of its own."""
    def __init__(self, number, label):
        self.script = f"{FOLDER}/bin/agent-{number}.sh"
        open(self.script, "w").write("#!/bin/sh\n/usr/bin/stty raw -echo\nexec /usr/bin/cat >/dev/null\n"); os.chmod(self.script, 0o755)
        made = tui("workspace.create", cwd=HERDR["HOME"], label=label, focus=False)
        self.pane, self.space = made["root_pane"]["pane_id"], made["workspace"]["workspace_id"]
        tui("pane.send_input", pane_id=self.pane, text=f"exec {self.script}", keys=["enter"])
        tui("pane.report_agent", pane_id=self.pane, source="check", agent="claude", state="idle", message="")


def send(p, agent, name="a.txt", data=b"one"):
    head = {"controller": "", "intent": "", "files": [{"name": name, "size": len(data)}], "pane_id": agent.pane, "takeover": False, "terminal_id": agent.terminal, "text": "", "workspace_id": agent.space}
    body = json.dumps(head).encode() + b"\n" + data
    return p.get("/api/terminal/files?herdr=tui", "Content-Type: application/octet-stream", f"Content-Length: {len(body)}", method="POST", body=body)


def begin(name, folder):
    """Starts a program with the upload folder and records of `folder`."""
    config = f"{environment(name)['XDG_CONFIG_HOME']}/shepherdr"
    if os.path.exists(config): away(config)
    os.makedirs(f"{FOLDER}/of/{folder}/config", 0o700, exist_ok=True); os.makedirs(f"{FOLDER}/of/{folder}/up", 0o700, exist_ok=True)
    shutil.copytree(f"{FOLDER}/of/{folder}/config", config, dirs_exist_ok=True); os.chmod(config, 0o700)
    return Program(PATHS[name], name, PORT + NAMES.index(name), ("-no-sign-in", "-upload-parent", f"{FOLDER}/of/{folder}/up"))


def keep(p, folder):
    """Stops it, and puts its records back into `folder`."""
    code = p.stop(); away(f"{FOLDER}/of/{folder}/config"); shutil.copytree(f"{FOLDER}/{p.name}/config/shepherdr", f"{FOLDER}/of/{folder}/config"); return code


def sees(p, agents, gone=()):
    """Waits until Home has all of the agents and none of the others."""
    page, end = p.page("/api/home"), time.monotonic() + 6
    while time.monotonic() < end:
        states = page.states(); home = (json.loads(states[-1])["tui"].get("home") if states else None) or {"workspaces": []}
        ids = {t["pane_id"]: t["terminal_id"] for w in home["workspaces"] for tab in w["tabs"] for t in tab["terminals"]}
        if all(a.pane in ids for a in agents) and not any(a.pane in ids for a in gone):
            for a in agents: a.terminal = ids[a.pane]
            time.sleep(0.5); page.close(); return
        time.sleep(0.05)
    sys.exit(f"{p.name} doesn't see the agents")


def by_folder(files, up):
    """The same files, one list for each folder in `up`, so that their random names don't decide the order."""
    each = {}
    for f in files: each.setdefault(f[0][len(up) + 1:].split("/")[0], []).append([HEX.sub("-", f[0]), *f[1:]])
    return sorted(each.values(), key=lambda fs: HEX.sub("-", repr(fs)))


def result(p, folder, *answers):
    """The answers, all that is on the disk, and what the log says about it."""
    place = f"{FOLDER}/of/{folder}/"
    lines = open(f"{FOLDER}/{p.name}.log").read().splitlines(); new = lines[READ.get(p.name, 0):]; READ[p.name] = len(lines)
    log = sorted(l.split(" ", 1)[1] for l in new if "upload" in l and "is ready" not in l)    # Go goes through spaces in any order
    plain = lambda where: [(f[0], f[1], f[2], f[3] if isinstance(f[3], str) else f[3].decode("latin-1")) for f in tree(where) if "notifications" not in f[0]]
    said = [answers, by_folder(plain(place + "up"), place + "up"), plain(f"{FOLDER}/{p.name}/config/shepherdr"), log]
    return json.loads(json.dumps(said).replace(place, f"{FOLDER}/{p.name}/"))


def folder_of(folder, agent):
    """The folder that the marker says is this space's."""
    up = f"{FOLDER}/of/{folder}/up"
    for n in os.listdir(up):
        try:
            if json.load(open(f"{up}/{n}/.shepherdr-upload"))["workspace_id"] == agent.space and f"{up}/{n}" in open(f"{FOLDER}/{folder}/config/shepherdr/uploads.json").read(): return f"{up}/{n}"
        except (OSError, ValueError): pass
    sys.exit(f"{folder} has no folder for {agent.space}")


def mark(at): return f"{at}/.shepherdr-upload"
def rewritten(at, change): data = open(mark(at)).read(); open(mark(at), "w").write(change(data))
def moved(at): os.rename(at, at + "-moved")


DAMAGE = {
    "nothing": lambda at: None, "it is gone": away, "it was moved": moved, "another one with its marker is there": lambda at: (moved(at), shutil.copytree(at + "-moved", at)), "a link to it is there": lambda at: (moved(at), os.symlink(at + "-moved", at)),
    "a file is there": lambda at: (moved(at), open(at, "w").close()), "0755": lambda at: os.chmod(at, 0o755), "0500": lambda at: os.chmod(at, 0o500), "0600": lambda at: os.chmod(at, 0o600), "0000": lambda at: os.chmod(at, 0), "no marker": lambda at: away(mark(at)), "an open marker": lambda at: os.chmod(mark(at), 0o644),
    "a linked marker": lambda at: (os.rename(mark(at), at + "/m"), os.symlink("m", mark(at))), "a marker with two names": lambda at: os.link(mark(at), at + "/m"), "a folder as the marker": lambda at: (away(mark(at)), os.mkdir(mark(at))),
    "an empty marker": lambda at: rewritten(at, lambda d: ""), "another space in the marker": lambda at: rewritten(at, lambda d: re.sub(r'(workspace_id":")', r"\1x", d)), "another owner in the marker": lambda at: rewritten(at, lambda d: re.sub(r'(ownership":")\w+', r"\1" + "g" * 32, d)),
    "one field more": lambda at: rewritten(at, lambda d: d.replace("{", '{"a":1,')), "text after the marker": lambda at: rewritten(at, lambda d: d + "{}"), "spaces after the marker": lambda at: rewritten(at, lambda d: d + "  \n"),
    "4096 bytes of marker": lambda at: rewritten(at, lambda d: d + " " * (4096 - len(d))), "4097 bytes of marker": lambda at: rewritten(at, lambda d: d + " " * (4097 - len(d))),
}


def sends():
    agents = [Agent(i, label) for i, label in enumerate(LABELS)]; time.sleep(0.5)
    programs = [begin(n, n) for n in NAMES]
    for p in programs: sees(p, agents)
    alike("names of folders", [result(p, p.name, *[send(p, a) for a in agents]) for p in programs])
    names = ["a.txt", "a (1).txt", ".hid", "end.", "two.tar.gz", "...", "x" * 260 + ".txt", "日" * 90 + ".md", "a\u202eb", "con\n", " ", "a.txt"]
    alike("names of files", [result(p, p.name, *[send(p, agents[1], n) for n in names]) for p in programs])

    def broken(p, damage, stopped, agent):
        """Damage while it runs, or while it is stopped."""
        if stopped:
            keep(p, p.name); damage(folder_of(p.name, agent)); p = begin(p.name, p.name); sees(p, agents)
        else: damage(folder_of(p.name, agent))
        return p, [send(p, agent), send(p, agent)]
    for stopped in (False, True):
        for i, (what, damage) in enumerate(DAMAGE.items()):
            done = [broken(p, damage, stopped, agents[2 + i % 6]) for p in programs]; programs = [p for p, _ in done]
            alike(f"{what}, {'while it was stopped' if stopped else 'while it runs'}", [result(p, p.name, *said) for p, said in done])

    def closed_config(p, mode):
        config = f"{FOLDER}/{p.name}/config/shepherdr"; at = folder_of(p.name, agents[9]); os.chmod(config, mode); away(at); said = send(p, agents[9]); os.chmod(config, 0o700); return result(p, p.name, said, send(p, agents[9]))
    for mode in (0o755, 0o500): alike(f"records that can't be written, {mode:o}", [closed_config(p, mode) for p in programs])

    # Each goes on with the other's folders
    count = lambda n: len(os.listdir(f"{FOLDER}/of/{n}/up")); before = [count(n) for n in NAMES]
    alike("both stop", [keep(p, p.name) for p in programs])
    programs = [begin(n, other) for n, other in zip(NAMES, reversed(NAMES))]
    for p in programs: sees(p, agents)
    said = [[send(p, a, "again.txt") for a in agents] for p in programs]
    alike("each has the other's records", [result(p, other, *s) for p, other, s in zip(programs, reversed(NAMES), said)])
    check("and uses the folders that were there", [count(n) for n in NAMES] == before, f"{before} {[count(n) for n in NAMES]}")

    # Spaces that close: while it runs, and while it is stopped. Two of the folders were damaged.
    tui("workspace.close", workspace_id=agents[0].space); time.sleep(1.2)
    alike("a space closes", [result(p, other) for p, other in zip(programs, reversed(NAMES))])
    for p, other in zip(programs, reversed(NAMES)):
        shutil.copytree(f"{FOLDER}/{p.name}/config/shepherdr", f"{FOLDER}/kept-{other}"); keep(p, other)
    gone = [agents[i] for i in (1, 2, 3, 4)]
    for name in NAMES:
        up = f"{FOLDER}/of/{name}/up"; where = {json.load(open(mark(f"{up}/{n}")))["workspace_id"]: f"{up}/{n}" for n in {os.path.basename(r["directory"]) for r in json.load(open(f"{FOLDER}/of/{name}/config/uploads.json"))["associations"]}}
        rewritten(where[gone[1].space], lambda d: d.replace("{", '{"a":1,')); os.chmod(where[gone[2].space], 0o755); away(where[gone[3].space]); open(where[gone[0].space] + "/mine.txt", "w").write("put there by somebody"); os.mkdir(where[gone[0].space] + "/sub")
    for a in gone: tui("workspace.close", workspace_id=a.space)
    time.sleep(0.5); programs = [begin(n, n) for n in NAMES]
    for p in programs: sees(p, agents[5:], gone)
    time.sleep(1); alike("spaces closed while it was stopped", [result(p, p.name) for p in programs])
    alike("and the others go on", [result(p, p.name, *[send(p, a) for a in agents[5:]]) for p in programs])


herdr = start_tui(sys.argv[6])
try:
    with concurrent.futures.ThreadPoolExecutor(1) as beside:
        done = beside.submit(starts); sends(); done.result()
finally:
    for p in Program.every: p.stop()
    herdr.terminate(); herdr.wait(10)
    for at, folders, _ in os.walk(FOLDER):    # so that all of it can be removed
        for n in folders:
            if not os.path.islink(f"{at}/{n}"): os.chmod(f"{at}/{n}", 0o700)
print("failed:", failed or "nothing")
sys.exit(bool(failed))
