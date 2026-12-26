#!/usr/bin/env python3
"""60 terminals in view at once, 30 in each Herdr, with `ulimit -n 256`, on today's program and then on
this one. Both raise their own limit. Today's gives `herdr` the one it was started with, this one its
own higher one, which is a planned difference (D9). A Mac doesn't tell the limits of others, so only the terminals count there.

    open_files.py GO_PROGRAM BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT HERDR

Uses one port. NEW_FOLDER's path must be short. About ten seconds.
"""
import os, resource, shutil, sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *

HERDR_TUI = shutil.copy(sys.argv[6], f"{FOLDER}/bin/herdr")
HARD = resource.getrlimit(resource.RLIMIT_NOFILE)[1]


def limit(pid):
    """What it may have open now, and at most. Go stops one short of the most."""
    if sys.platform == "darwin": return None
    now, most = map(int, re.search(r"Max open files +(\d+) +(\d+)", open(f"/proc/{pid}/limits").read()).groups())
    return "the most" if now >= most - 1 else now, most


hc("server", "start"); herdr = start_tui(HERDR_TUI)
try:
    work = HERDR["HOME"]
    for n in range(30): tui("workspace.create", cwd=work, label=f"w{n}", focus=False)
    layout(space("a", "many", work, *[run(work, "lines.sh", "5") for _ in range(30)]))
    resource.setrlimit(resource.RLIMIT_NOFILE, (256, HARD))    # for what is started from here on
    seen = {}
    for name, path in [("go", GO), ("blood", BLOOD)]:
        p = Program(path, name, PORT); home = p.page("/api/home"); time.sleep(1.5); state = json.loads(home.states()[-1])
        ids = [(h, t["pane_id"], t["terminal_id"]) for h in ("tui", "core") for w in state[h]["home"]["workspaces"] for tab in w["tabs"] for t in tab["terminals"]]
        pages = [p.page(f"/api/terminal?herdr={h}&pane={pane}&terminal={t}&mode=observe&cols=80&rows=24") for h, pane, t in ids]
        end = time.monotonic() + 10
        while time.monotonic() < end and not all(q.came for q in pages): time.sleep(0.1)
        time.sleep(2.5)    # and they stay
        server = p.process.pid if name == "go" else children(p.process.pid)[0]
        streams = [p for p, parent, program in processes() if parent == server and program == HERDR_TUI]
        seen[name] = {"limit": limit(server), "limits of herdr": sorted({limit(c) for c in streams} - {None}), "streams": len(streams)}
        check(f"{name}: 60 terminals are in view", len(ids) == 60 and all(q.over is None and q.drawn() for q in pages), f"{len(ids)} {sum(q.over is None for q in pages)} {[q.notes()[-1:] for q in pages if q.over][:2]}")
        check(f"{name}: 30 of them have a herdr of their own", len(streams) == 30, str(len(streams)))
        for q in pages: q.close()
        p.stop()
    if sys.platform != "darwin": check("both have raised their own limit", all(seen[n]["limit"] == ("the most", HARD) for n in seen), str(seen))
    if sys.platform != "darwin": check("what each gives to herdr", [seen[n]["limits of herdr"] for n in ("go", "blood")] == [[(256, HARD)], [("the most", HARD)]], str(seen))
finally:
    for p in Program.every: p.stop()
    herdr.terminate(); herdr.wait(10); hc("server", "stop")
print("failed:", failed or "nothing")
sys.exit(bool(failed))
