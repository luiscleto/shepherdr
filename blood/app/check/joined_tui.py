#!/usr/bin/env python3
"""Runs today's Shepherdr and this one on one isolated Herdr TUI and compares Home, terminals,
Reader and refusals.

    joined_tui.py GO_PROGRAM BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT HERDR

Uses two ports. NEW_FOLDER's path must be short, because sockets go below it. About 50 seconds.
"""
import concurrent.futures, os, shutil, sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *

HERDR_TUI = shutil.copy(sys.argv[6], f"{FOLDER}/bin/herdr")    # its own file, to tell its processes from any others


def both(what, step):
    a, b = (step(p) for p in programs)
    check(what, a == b, f"\n  go    {a!r:.900}\n  blood {b!r:.900}")


def streams():
    """The `herdr terminal` processes of this check, by where their program is."""
    return [p for p, _, program in processes() if program == HERDR_TUI and p != herdr.pid]


programs = [Program(path, name, port, ("-no-sign-in", "-log-level", "debug")) for path, name, port in ((GO, "go", PORT), (BLOOD, "blood", PORT + 1))]
herdr = None
try:
    homes = [p.page("/api/home") for p in programs]
    last = lambda i: homes[i].states()[-1] if homes[i].states() else None
    same_soon("Home before the Herdr TUI runs", last)
    herdr = start_tui(HERDR_TUI); same_soon("it starts", lambda i: last(i) if '"live"' in last(i) else None)
    work = f"{HERDR['HOME']}/engine"; os.makedirs(work)
    pane = tui("workspace.create", cwd=work, label="engine <1>", focus=True)["root_pane"]["pane_id"]
    other = tui("pane.split", target_pane_id=pane, direction="right", focus=False)["pane"]["pane_id"]
    time.sleep(0.5); same_soon("a space with two terminals", last)
    for state in ["working", "blocked", "idle"]:
        tui("pane.report_agent", pane_id=pane, source="side", agent="claude", state=state, message="m"); time.sleep(0.3); same_soon(f"an agent that is {state}", last)
    ids = {t["pane_id"]: t["terminal_id"] for w in json.loads(last(0))["tui"]["home"]["workspaces"] for tab in w["tabs"] for t in tab["terminals"]}
    query = f"herdr=tui&pane={pane}&terminal={ids[pane]}"

    for what, path in {
        "Reader's text": f"/api/terminal/read?{query}&lines=500&source=recent", "a few lines": f"/api/terminal/read?{query}&lines=3&source=recent-unwrapped",
        "another source": f"/api/terminal/read?{query}&lines=5&source=x", "an unknown terminal": f"/api/terminal/read?herdr=tui&pane={pane}&terminal=x&lines=5&source=recent",
        "the other Herdr": f"/api/terminal/read?herdr=core&pane={pane}&terminal={ids[pane]}&lines=5&source=recent", "without WebSocket": f"/api/terminal?{query}&mode=takeover&cols=80&rows=24",
        "a bad mode": f"/api/terminal?{query}&mode=x&cols=80&rows=24", "no such terminal": "/api/terminal?herdr=tui&pane=w9:p9&terminal=x&mode=observe&cols=80&rows=24",
    }.items(): both(what, lambda p: p.get(path))

    # As much as Reader ever asks for; Herdr keeps less. And how far that is from the five seconds that it has.
    typist = programs[0].page(f"/api/terminal?{query}&mode=control&cols=100&rows=30"); time.sleep(0.8)
    typist.say(type="terminal.input", request_id=1, text="i=0; while [ $i -lt 21000 ]; do i=$((i+1)); echo \"$i a line of about eighty characters, as many a program prints it, again and\"; done\r"); time.sleep(3)
    all_of_it = f"/api/terminal/read?{query}&lines=20000&source=recent"; start = time.monotonic(); both("20,000 lines", lambda p: p.get(all_of_it))
    print(f"-- both took {time.monotonic() - start:.2f} s together, {len(programs[1].get(all_of_it))} bytes each")
    # Only what changes on the screen is sent, so the words that are looked for below need an empty one.
    typist.say(type="terminal.input", request_id=2, text="printf '\\033[2J\\033[H'\r"); time.sleep(0.3)
    typist.say(type="terminal.release"); time.sleep(0.6)

    def types(page): return sorted({m["type"] for m in map(json.loads, page.came)} - {"terminal.heartbeat"})

    def control(p, mode="control"):
        page = p.page(f"/api/terminal?{query}&mode={mode}&cols=90&rows=30"); time.sleep(0.8)
        page.say(type="terminal.input", request_id=1, text="echo he''llo\r"); time.sleep(0.4)
        page.say(type="terminal.send-key", request_id=2, key="enter"); time.sleep(0.3)
        page.say(type="terminal.resize", cols=100, rows=20); time.sleep(0.4)
        page.say(type="terminal.input", request_id=3, text="echo wi''de\r"); time.sleep(0.4)
        page.frame(2, b"not text"); page.say(type="terminal.x"); time.sleep(0.4)
        page.say(type="terminal.release"); time.sleep(0.6)
        return page.notes(), types(page), b"hello" in page.drawn(), b"wide" in page.drawn(), page.over is not None
    both("typing, a key, a size, a mistake and release", control)
    time.sleep(0.3); check("no process of theirs is left", not streams(), str(streams()))

    def two_pages(p):
        first = p.page(f"/api/terminal?{query}&mode=control&cols=80&rows=24"); time.sleep(0.8)
        second = p.page(f"/api/terminal?{query}&mode=control&cols=70&rows=20"); time.sleep(0.8)
        third = p.page(f"/api/terminal?{query}&mode=takeover&cols=60&rows=18"); time.sleep(0.8)
        third.say(type="terminal.input", request_id=7, text="echo th''ird\r"); time.sleep(0.4)
        said = [(page.notes(), page.over is not None) for page in (first, second, third)], b"third" in third.drawn()
        for page in (first, second, third): page.close()
        # The next one must not meet a process that is still letting go.
        end = time.monotonic() + 5
        while streams() and time.monotonic() < end: time.sleep(0.05)
        return said, len(streams())
    both("two pages that want control, and a third that takes it", two_pages)

    ends = [p.page(f"/api/terminal?herdr=tui&pane={other}&terminal={ids[other]}&mode=observe&cols=80&rows=24") for p in programs]; time.sleep(0.8)
    tui("pane.close", pane_id=other)
    same_soon("a terminal that is closed", lambda i: ends[i].over is not None and ends[i].notes()); same_soon("Home after it", last)

    # A Herdr TUI that hangs. Today's program waits for it without end.
    def read_and_time():
        start = time.monotonic(); status = programs[1].get(all_of_it).split()[1]; return status, time.monotonic() - start
    herdr.send_signal(signal.SIGSTOP)
    try:
        with concurrent.futures.ThreadPoolExecutor(12) as many: got = list(many.map(lambda _: read_and_time(), range(12)))
        check("twelve reads of a Herdr TUI that hangs are given up", all(status == "502" and 4.5 < took < 8 for status, took in got) and not streams(), f"{got} {streams()}")
    finally: herdr.send_signal(signal.SIGCONT)
    time.sleep(1); check("Reader works again", programs[1].get(all_of_it).split()[1] == "200")

    # What a stop, a fault and the end of the Herdr TUI leave behind.
    blood = programs[1]; open_page = lambda: blood.page(f"/api/terminal?{query}&mode=control&cols=80&rows=24")
    page = open_page(); time.sleep(0.8); check("an open terminal has a process", len(streams()) == 1, str(streams()))
    old = children(blood.process.pid); os.kill(old[0], signal.SIGSEGV); end = time.monotonic() + 8
    # The system may write a core file first, which takes a second or more.
    while children(blood.process.pid) in (old, []) and time.monotonic() < end: time.sleep(0.05)
    time.sleep(0.5)
    check("none is left after a fault", not streams(), str(streams()))
    page = open_page(); time.sleep(0.8); herdr.terminate(); herdr.wait(10)
    time.sleep(1); check("its terminal ends", page.over is not None and not streams(), str(streams()))
    herdr = start_tui(HERDR_TUI); time.sleep(2)
    again = blood.page("/api/home"); time.sleep(0.5)
    check("it is followed again", json.loads(again.states()[-1])["tui"]["connection"] == "live", again.states()[-1][:300])
    pane = tui("workspace.create", cwd=work, label="late", focus=True)["root_pane"]["pane_id"]; time.sleep(0.8)
    ids = {t["pane_id"]: t["terminal_id"] for w in json.loads(again.states()[-1])["tui"]["home"]["workspaces"] for tab in w["tabs"] for t in tab["terminals"]}
    query = f"herdr=tui&pane={pane}&terminal={ids[pane]}"; page = open_page(); time.sleep(0.8)
    check("a new terminal opens", len(streams()) == 1, str(page.came)[:300])
    code = blood.stop(); time.sleep(0.5); check("a stop leaves no process", code == 0 and not streams(), f"{code} {streams()}")
finally:
    for p in Program.every: p.stop()
    if herdr: herdr.terminate(); herdr.wait(10)
told = [[re.sub(r"^time=\S+ ", "", l) for l in open(f"{FOLDER}/{name}.log") if "Notification candidate observed" in l] for name in ("go", "blood")]
check(f"notifications hear the same {len(told[0])} times", len(told[0]) > 2 and told[0] == told[1], "\n".join(l[:200] for side in told for l in side))
for name in ["go", "blood"]: print(f"-- log of {name}"); print("\n".join(re.sub(r"^time=\S+ ", "", l)[:230] for l in open(f"{FOLDER}/{name}.log").read().splitlines()[-14:]))
print("failed:", failed or "nothing")
sys.exit(bool(failed))
