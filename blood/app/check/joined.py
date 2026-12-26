#!/usr/bin/env python3
"""Runs today's Shepherdr and this one on one isolated Herdr Core, through the same changes, and
compares what each tells the page: Home, a terminal's connection, Reader's text and refusals.

    joined.py GO_PROGRAM BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT

Uses two ports. NEW_FOLDER's path must be short, because sockets go below it. About a minute.
"""
import json, os, re, signal, subprocess, sys, time

sys.dont_write_bytecode = True

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *


def both(what, step=None):
    """Gives both the same thing to do, and compares the answers."""
    a, b = (step(p) for p in programs)
    check(what, a == b, f"\n  go    {a!r:.900}\n  blood {b!r:.900}")


programs = [Program(GO, "go", PORT), Program(BLOOD, "blood", PORT + 1)]
try:
    homes = [p.page("/api/home?tickets=5") for p in programs]
    last = lambda i: homes[i].states()[-1] if homes[i].states() else None
    check("the opening of a WebSocket", homes[0].head == homes[1].head)
    same_soon("Home before Herdr Core runs", last)
    hc("server", "start")
    same_soon("Herdr Core starts", lambda i: '"core":{"connection":"live"' in last(i) and last(i))
    home = HERDR["HOME"]; work = f"{home}/work"; os.makedirs(f"{work}/lantern/.git")
    open(f"{work}/lantern/.git/HEAD", "w").write("ref: refs/heads/main\n")
    lines = run(work, "lines.sh", "60"); agent = run(f"{work}/lantern", "agent.sh", "claude-code", "working", "Paint the lantern")
    time.sleep(0.5); same_soon("two terminals", lambda i: '"pane_id":"t2"' in last(i) and last(i))
    layout(space("a", "lantern", f"{work}/lantern", agent), space("b", "", work, lines)); time.sleep(0.5); same_soon("two spaces", last)
    for word in ["status blocked", "status done", "title <b>&\u2028</b>"]: tell(agent, word); time.sleep(0.4); same_soon(word, last)
    ask("terminal.label", terminal=agent, labels={"herdr.pinned": "1"}); time.sleep(0.4); same_soon("pinned", last)

    core = json.loads(last(0))["core"]
    ids = {t["pane_id"]: t["terminal_id"] for w in core["home"]["workspaces"] for tab in w["tabs"] for t in tab["terminals"]}
    pane, terminal = lines, ids[lines]
    query = f"herdr=core&pane={pane}&terminal={terminal}"
    socket_headers = ["Upgrade: websocket", "Sec-WebSocket-Version: 13", "Sec-WebSocket-Key: AAAAAAAAAAAAAAAAAAAAAA=="]
    for what, path in {
        "Reader's text": f"/api/terminal/read?{query}&lines=500&source=recent", "a few lines": f"/api/terminal/read?{query}&lines=3&source=recent-unwrapped",
        "no Herdr": "/api/terminal/read", "the TUI": "/api/terminal/read?herdr=tui&pane=a", "another source": f"/api/terminal/read?{query}&lines=5&source=x",
        "too many lines": f"/api/terminal/read?{query}&lines=20001&source=recent", "an unknown terminal": f"/api/terminal/read?herdr=core&pane={pane}&terminal=x&lines=5&source=recent",
        "a bad pane": "/api/terminal/read?herdr=core&pane=-x&lines=5&source=recent", "a terminal without WebSocket": f"/api/terminal?{query}&mode=observe&cols=80&rows=24",
        "takeover": f"/api/terminal?{query}&mode=takeover&cols=80&rows=24", "a bad size": f"/api/terminal?{query}&mode=observe&cols=1&rows=24", "no such terminal": "/api/terminal?herdr=core&pane=t99&terminal=x&mode=observe&cols=80&rows=24",
        "health": "/healthz", "no such address": "/api/nothing", "Home without WebSocket": "/api/home",
    }.items(): both(what, lambda p: p.get(path))
    both("a wrong method", lambda p: p.get("/api/home", method="POST"))
    both("HEAD of Reader", lambda p: p.get(f"/api/terminal/read?{query}&lines=5&source=recent", method="HEAD"))

    watch = [p.page(f"/api/terminal?{query}&mode=observe&cols=80&rows=24") for p in programs]
    same_soon("watching", lambda i: watch[i].drawn()); same_soon("what watching says", lambda i: [json.loads(m)["type"] for m in watch[i].came[:1]])
    for p in watch: p.close()

    def control(p):
        page = p.page(f"/api/terminal?{query}&mode=control&cols=90&rows=30"); time.sleep(0.6)
        page.say(type="terminal.view", visible=True, keep=True)
        page.say(type="terminal.input", request_id=1, text="hello\r"); time.sleep(0.3)
        page.say(type="terminal.send-key", request_id=2, key="enter"); time.sleep(0.3)
        page.say(type="terminal.resize", cols=100, rows=20); time.sleep(0.4)
        page.say(type="terminal.input", request_id=3, text="wide\r"); time.sleep(0.4)
        page.frame(2, b"not text"); page.say(type="terminal.x"); time.sleep(0.4)
        page.say(type="terminal.release"); time.sleep(0.5)
        sizes = [(m["width"], m["height"]) for m in map(json.loads, page.came) if m["type"] == "terminal.frame"]
        return page.notes(), sizes[0], sizes[-1], b"hello" in page.drawn(), b"wide" in page.drawn(), page.over is not None
    both("typing, a key, a size, a mistake and release", control)

    def two_pages(p):
        """One watches while another takes control, then the first takes control, and the second gives up."""
        first = p.page(f"/api/terminal?{query}&mode=observe&cols=80&rows=24"); time.sleep(0.5)
        second = p.page(f"/api/terminal?{query}&mode=control&cols=70&rows=20"); time.sleep(0.7)
        third = p.page(f"/api/terminal?{query}&mode=control&cols=60&rows=18"); time.sleep(0.7)
        second.say(type="terminal.input", request_id=7, text="from the second\r"); time.sleep(0.4)
        third.close(); time.sleep(0.5); second.say(type="terminal.release"); time.sleep(0.5)
        said = [(page.notes(), page.over is not None) for page in (first, second, third)]
        first.close(); second.close(); time.sleep(0.3)
        return said
    both("two pages that both want control", two_pages)

    ends = [p.page(f"/api/terminal?{query}&mode=observe&cols=80&rows=24") for p in programs]; time.sleep(0.6)
    ask("terminal.kill", terminal=lines)
    same_soon("a terminal that ends", lambda i: ends[i].over is not None and ends[i].notes()); same_soon("Home after it", last)

    pane, terminal = agent, ids[agent]; query = f"herdr=core&pane={pane}&terminal={terminal}"
    ends = [p.page(f"/api/terminal?{query}&mode=observe&cols=80&rows=24") for p in programs]; time.sleep(0.6)
    hc("server", "stop"); same_soon("Herdr Core stops", lambda i: '"live"' not in last(i) and last(i))
    same_soon("its terminals", lambda i: ends[i].over is not None and ends[i].notes())
    beats = lambda i: [re.sub("[0-9a-f]{32}", "-", m) for m in homes[i].came if "heartbeat" in m]
    check("heartbeats", beats(0)[0] == beats(1)[0] and abs(len(beats(0)) - len(beats(1))) <= 1, f"{beats(0)[:1]} {beats(1)[:1]} {len(beats(0))} {len(beats(1))}")

    # Only this one: a fault while pages are open brings everything back.
    hc("server", "start"); lines = run(work, "lines.sh", "5"); time.sleep(1.5)
    blood = programs[1]; state = lambda page: json.loads([m for m in page.came if '"tui":{' in m][-1]); epoch = state(homes[1])["epoch"]
    child = children(blood.process.pid)[0]
    os.kill(child, signal.SIGSEGV); time.sleep(1.5)
    check("a fault ends the pages", homes[1].over is not None)
    again = blood.page("/api/home?tickets=5"); time.sleep(1)
    new = state(again)
    check("the server is back, as another start", new["epoch"] != epoch and new["core"]["connection"] == "live", str(new)[:300])
finally:
    for p in programs: p.process.send_signal(signal.SIGTERM)
    codes = [p.process.wait(10) for p in programs]
    try: hc("server", "stop")
    except subprocess.SubprocessError: pass
check("both stop with 0", codes == [0, 0], str(codes))
for name in ["go", "blood"]: print(f"-- log of {name}"); print("\n".join(re.sub(r"^time=\S+ ", "", l)[:230] for l in open(f"{FOLDER}/{name}.log").read().splitlines()))
print("failed:", failed or "nothing")
sys.exit(bool(failed))
