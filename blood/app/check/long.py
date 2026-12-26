#!/usr/bin/env python3
"""Uses today's Shepherdr and this one for a long time beside each other, and looks at what they take.

    long.py GO_PROGRAM BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT HERDR_TUI MINUTES [CHROMIUM] [signed-in]

Eight terminals of a Herdr Core and two of a Herdr TUI write and change their state. Each program has three pages that come
and go, open Home and terminals, type, and read; every few seconds somebody makes, changes or
deletes a ticket, sends a file to a terminal, or shares one. One more terminal prints
short lines without an end, each by itself, because Herdr Core makes one piece of what comes at
once; one page of each program reads them much slower than they come. With net.ipv4.tcp_notsent_lowat
set, only today's is cut off for that: Go's Multipath TCP doesn't keep to it. With CHROMIUM a real page stays on a
terminal of each. Every ten seconds NEW_FOLDER/use.tsv gets the memory, threads, open files and CPU
of each. At the end the last quarter is compared with the second: what still grows then never ends.

With `signed-in` both ask for a sign-in, and everybody has one of their own, with a made-up passkey. Now and then
somebody signs out and in again, or confirms with the passkey, which gives a new sign-in too, while Home, a terminal
and a second tab with the endless lines are open: all of them must end, and the old sign-in must be refused.
The slow page signs out while it takes nothing. The real page signs in again every two minutes.

It stops when less than 8 GB are free on the machine or everything here takes more than 2 GB.
Reports of a program built with --asan or --tsan are failures. Uses three ports, five with `signed-in`, and then `openssl`.
"""
import json, os, random, re, signal, statistics, sys, threading, time

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *
from signing import Passkey, Somebody, cookie, passkey, relay, trust

MINUTES, SIGNED, CHROMIUM = float(sys.argv[7]), "signed-in" in sys.argv[8:], next((a for a in sys.argv[8:] if a != "signed-in"), None)
NAMES, KEYS = ["go", "blood"], ["memory", "threads", "files", "cpu", "processes"]
going, troubles, done, absent = True, [], {}, set()


def count(name, what): done[f"{name} {what}"] = done.get(f"{name} {what}", 0) + 1


def trouble(name, what):
    troubles.append(f"{time.strftime('%H:%M:%S')} {name}: {what}"[:300]); print("trouble", troubles[-1], flush=True)


def tree(pid):
    """A process and all below it."""
    out = [pid]
    for p in out:
        try: out += [int(c) for t in os.listdir(f"/proc/{p}/task") for c in open(f"/proc/{p}/task/{t}/children").read().split()]
        except OSError: pass
    return out


def use(pid):
    """What a process and all below it take now: MB, threads, open files, seconds of CPU."""
    memory = threads = files = 0; cpu = 0.0; processes = tree(pid)
    for p in processes:
        try:
            memory += int(re.search(r"Pss: +(\d+)", open(f"/proc/{p}/smaps_rollup").read())[1]); threads += len(os.listdir(f"/proc/{p}/task")); files += len(os.listdir(f"/proc/{p}/fd"))
            stat = open(f"/proc/{p}/stat").read().rsplit(")", 1)[1].split(); cpu += (int(stat[11]) + int(stat[12]) + int(stat[13]) + int(stat[14])) / os.sysconf("SC_CLK_TCK")
        except (OSError, TypeError): pass
    return round(memory / 1024, 1), threads, files, round(cpu, 1), len(processes)


def free(): return int(re.search(r"MemAvailable: +(\d+)", open("/proc/meminfo").read())[1]) / 1024 ** 2


def status(answer): return int(answer.split(" ", 2)[1]) if answer.startswith("HTTP/1.1 ") else 0


def ends(who, opened, sign_out):
    """Ends somebody's sign-in with `opened` pages on it, and gives them a new one."""
    name, old = who.name, who.cookie; began = time.monotonic()
    try:
        if sign_out: who.sign_out()
        else: who.renew()
        answered = time.monotonic(); most = f"{name} longest wait for a sign-out or a new sign-in, ms"; done[most] = max(done.get(most, 0), round((answered - began) * 1000))
        while any(p.over is None for p in opened) and time.monotonic() < answered + 2: time.sleep(0.01)
        late = [f"{p.over and round(p.over - answered, 2)}" for p in opened if not p.over or p.over > answered + 1]
        if late: trouble(name, f"pages of an ended sign-in went on for these seconds: {late}")
        if status(said := who.program.get("/api/devices", f"Cookie: {old}")) != 401: trouble(name, f"an ended sign-in is answered {said[:80]!r}")
        if sign_out: who.sign_in()
        if status(said := who.get("/api/devices")) != 200: trouble(name, f"a new sign-in is answered {said[:80]!r}")
        count(name, "signed out and in again" if sign_out else "new sign-ins by confirming")
    except (OSError, ValueError, subprocess.SubprocessError) as e: trouble(name, f"ending a sign-in failed: {type(e).__name__} {e}")


def pages(program, own, seed, flood):
    """One person's page that comes and goes."""
    chance = random.Random(seed)
    while going:
        try:
            home = program.page("/api/home?tickets=5"); herdr, space_id, pane, terminal = chance.choice(own); at = f"herdr={herdr}&pane={pane}&terminal={terminal}"
            page = program.page(f"/api/terminal?{at}&mode={'control' if herdr == 'core' else 'takeover'}&cols={chance.randint(40, 160)}&rows={chance.randint(10, 60)}"); end = time.monotonic() + chance.uniform(3, 45); n = 0; time.sleep(1)
            while going and time.monotonic() < end and page.over is None:    # another page may take it
                n += 1; page.say(type="terminal.input", request_id=n, text=f"title seen {n}\r"); count(program.name, "typed")
                if n % 7 == 0 and herdr == "core" and f"{program.name} files" not in absent: send(program, page, (space_id, pane, terminal), chance.randint(1, 200000))
                if n % 5 == 0: page.say(type="terminal.resize", cols=chance.randint(40, 160), rows=chance.randint(10, 60))
                answer = program.get(f"/api/terminal/read?{at}&lines=200&source=recent"); count(program.name, "read")
                if status(answer) not in (200, 409, 503): trouble(program.name, f"Reader answered {answer[:120]!r}")
                time.sleep(chance.uniform(0.3, 3))
            if home.over and going: trouble(program.name, "Home's connection ended by itself")
            if not home.states(): trouble(program.name, "Home never showed anything")
            if not page.head.startswith("HTTP/1.1 101"): trouble(program.name, f"a terminal: {page.head[:60]!r}")
            elif not page.drawn(): trouble(program.name, f"a terminal showed nothing: {page.came[-1:]}")
            opened = [home, page]
            if SIGNED and going and chance.random() < 0.6: opened.append(program.page(f"/api/terminal?{flood}&mode=observe&cols=100&rows=30")); time.sleep(1); ends(program, opened, chance.random() < 0.5)
            for p in opened: p.close()
            count(program.name, "pages")
        except (OSError, ValueError, IndexError) as e: page.over or trouble(program.name, f"a page failed: {type(e).__name__} {e}"); time.sleep(2)
        time.sleep(chance.uniform(0, 4))


def send(program, page, at, size):
    """A file, sent the way the page that holds the terminal does it."""
    handle = [m["handle"] for m in map(json.loads, page.came) if m["type"] == "terminal.controller"]
    if not handle: return
    head = {**dict(zip(("workspace_id", "pane_id", "terminal_id"), at)), "text": "", "files": [{"name": "a.txt", "size": size}], "controller": handle[-1], "intent": "submit"}
    body = json.dumps(head).encode() + b"\n" + b"x" * size
    answer = program.get("/api/terminal/files?herdr=core", "Content-Type: application/octet-stream", f"Content-Length: {len(body)}", method="POST", body=body)
    if status(answer) in (404, 405): absent.add(f"{program.name} files")
    else: count(program.name, f"files sent, {status(answer)}")    # 409 when another page has just taken the terminal


def slow(program, at):
    """A page on a bad line, on a terminal that prints much faster than the page reads."""
    done[f"{program.name} times the slow page was cut off"] = 0
    while going:
        leaves, left = time.monotonic() + random.uniform(20, 90) if SIGNED else float("inf"), None
        s = program.raw("GET", f"/api/terminal?{at}&mode=observe&cols=120&rows=40", "Upgrade: websocket", "Connection: Upgrade", "Sec-WebSocket-Version: 13", "Sec-WebSocket-Key: AAAAAAAAAAAAAAAAAAAAAA==")
        s.setsockopt(socket.SOL_SOCKET, socket.SO_RCVBUF, 1 << 16); s.settimeout(30); data, head, began = b"", False, time.monotonic()
        try:
            while going:
                if left is None and time.monotonic() > leaves: ends(program, [], True); left = time.monotonic()
                if left and time.monotonic() > left + 15: trouble(program.name, "the slow page of an ended sign-in goes on"); break
                more = s.recv(1 << 12); time.sleep(0.02)
                if not more: break
                data += more; done[f"{program.name} KB read slowly"] = done.get(f"{program.name} KB read slowly", 0) + len(more) // 1024
                if not head:
                    if b"\r\n\r\n" not in data: continue
                    if not data.startswith(b"HTTP/1.1 101"): trouble(program.name, f"the slow page: {data[:60]!r}"); break
                    data, head = data.split(b"\r\n\r\n", 1)[1], True
                while len(data) > 1:
                    n, at_ = data[1] & 127, 2
                    if n > 125: size = 2 if n == 126 else 8; n, at_ = int.from_bytes(data[2:2 + size], "big"), 2 + size
                    if len(data) < at_ + n: break
                    if data[0] & 15 == 9: s.sendall(bytes([138, 128 | n]) + b"\0\0\0\0" + data[at_:at_ + n])
                    data = data[at_ + n:]; count(program.name, "messages read slowly")
        except OSError: pass
        s.close()
        if left: count(program.name, "times the slow page signed out")
        elif going: count(program.name, "times the slow page was cut off"); time.sleep(1)


def tickets(program, own, seed):
    """Somebody who makes and changes tickets and files, and keeps only the newest."""
    chance, kept, n = random.Random(seed), [], 0
    env = environment(program.name)
    while going:
        n += 1
        try:
            answer = program.post("/api/tickets/new", body=json.dumps({"key": os.urandom(16).hex(), "title": f"Task {n}", "text": "é" * chance.randint(0, 3000), "to": "nobody"}).encode()); count(program.name, "tickets")
            if status(answer) != 200: trouble(program.name, f"a new ticket: {answer[:200]!r}")
            else: kept.append(int(re.search(r'"number":\s*(\d+)', answer)[1]))
            for name, body in [("comment", {"key": os.urandom(16).hex(), "text": "Hm"}), ("finish", {})]:
                if kept and status(a := program.post(f"/api/tickets/{name}", body=json.dumps({"number": kept[-1], **body}).encode())) != 200: trouble(program.name, f"{name}: {a[:200]!r}")
            while len(kept) > 30: program.post("/api/tickets/delete", body=json.dumps({"number": kept.pop(0)}).encode())
            if SIGNED and n % 10 == 0: ends(program, [], n % 20 == 0)
            if n % 4 == 0 and f"{program.name} share" not in absent:
                path = f"{FOLDER}/{program.name}.txt"; open(path, "w").write("x" * 5000); got = subprocess.run([program.path, "share", path], env=env, capture_output=True, text=True, timeout=20)
                if "can't do that yet" in got.stderr: absent.add(f"{program.name} share")
                elif got.returncode: trouble(program.name, f"share: {got.stderr[:200]}")
                else:
                    count(program.name, "files shared"); listed = json.load(open(f"{env['XDG_DATA_HOME']}/shepherdr/shared/shared.json"))["files"]
                    if len(listed) > 20: program.post("/api/shared/delete", body=json.dumps({"ids": [listed[0]["id"]]}).encode())
        except (OSError, ValueError, TypeError, subprocess.SubprocessError) as e: trouble(program.name, f"a ticket failed: {type(e).__name__} {e}"); time.sleep(2)
        time.sleep(chance.uniform(2, 8))


def again(tab, program):
    """Signs the real page out from outside, and in again with its button."""
    asks = "document.body.innerText.includes('Sign in with a passkey')"; said = program.post("/api/auth/sign-out", cookie(tab, program.host))
    if status(said) != 200 or not tab.until(asks): return trouble(program.name, f"the real page wasn't signed out: {said[:80]!r} {tab.text()[:200]!r}")
    tab.press("Sign in with a passkey")
    if tab.until(f"!{asks}") and cookie(tab, program.host): count(program.name, "the real page signed in again")
    else: trouble(program.name, f"the real page can't sign in again: {tab.text()[:200]!r}")


def work():
    """The ten terminals write, and their agents change their state."""
    n = 0
    while going:
        n += 1
        try: tell(random.choice(TERMINALS), random.choice([f"status {s}" for s in ("working", "idle", "blocked", "done")] + [f"title step {n}"]))
        except TimeoutError: count("the terminals", "too busy for a change")
        except (OSError, AssertionError, ValueError) as e: trouble("Herdr Core", repr(e))
        time.sleep(0.5)


browser = herdr = None
signal.signal(signal.SIGTERM, lambda *_: sys.exit(1))
try:
    hc("server", "start"); folder = f"{HERDR['HOME']}/work"; os.makedirs(folder); os.symlink(sys.argv[6], f"{FOLDER}/bin/herdr")
    TERMINALS = [run(folder, "agent.sh", "claude-code", "working", f"Work {i}") for i in range(8)]
    open(f"{folder}/flood.py", "w").write("import os, time\nn = 0\nwhile True:\n    n += 1; os.write(1, b'\\033[3%dmline %d and a little more\\r\\n' % (n % 8, n)); time.sleep(0.0003)\n")
    flood = ask("terminal.run", cwd=folder, argv=[sys.executable, "-I", f"{folder}/flood.py"], keep=True, no_notify=True, no_parent=True)["address"]
    layout(*[space(f"s{i}", f"space {i}", folder, *TERMINALS[i * 2:i * 2 + 2]) for i in range(4)], space("flood", "flood", folder, flood))
    herdr = start_tui(sys.argv[6])
    for i in range(2): tui("pane.report_agent", pane_id=tui("workspace.create", cwd=folder, label=f"tui {i}", focus=False)["root_pane"]["pane_id"], source="side", agent="claude", state="idle", message="m")
    programs = [Program(path, name, PORT + i, *([("-public-origin", f"https://{name}.example"), f"{name}.example"] if SIGNED else [])) for i, (path, name) in enumerate([(GO, "go"), (BLOOD, "blood")])]; time.sleep(1)
    # Those with pages, the one with tickets and the one with the slow page
    people = [[p] * 5 for p in programs]
    if SIGNED:
        people = [[Somebody(p, key) for _ in range(5)] for p in programs for key in [Passkey(p.host)]]
        for p, all_ in zip(programs, people):
            all_[0].trust(re.search(r"https://\S+#trust=\S+", open(f"{FOLDER}/{p.name}.log").read())[0])
            for somebody in all_[1:]: somebody.sign_in()
    first = people[0][0].page("/api/home"); time.sleep(1); state = json.loads(first.states()[-1]); first.close()
    found = [(h, w["id"], t["pane_id"], t["terminal_id"]) for h in ("core", "tui") for w in state[h]["home"]["workspaces"] for tab in w["tabs"] for t in tab["terminals"]]; where = next(f for f in found if f[1] == "flood"); found.remove(where); where = f"herdr=core&pane={where[2]}&terminal={where[3]}"; assert len(found) == 10, state
    OWN = found[0:4] + found[8:9], found[4:8] + found[9:]    # nobody types where the other does
    if CHROMIUM:
        from browser import Browser
        browser = Browser(CHROMIUM, f"{FOLDER}/chromium", PORT + 2, *(["--host-resolver-rules=" + ", ".join(f"MAP {p.host}:443 127.0.0.1:{PORT + 3 + i}" for i, p in enumerate(programs)) + ", MAP * ~NOTFOUND, EXCLUDE 127.0.0.1", "--ignore-certificate-errors"] if SIGNED else [])); tabs = [browser.tab() for _ in programs]
        for i, (tab, p, own) in enumerate(zip(tabs, programs, OWN)):
            tab.call("Performance.enable")
            if SIGNED: relay(p.host, p.port, PORT + 3 + i); passkey(tab); trust(tab, re.search(r'"link":"([^"]+)"', people[i][0].post("/api/devices/invitations"))[1], "Desk")
            else: tab.open(f"{p.origin}/")
            assert tab.until("document.body?.innerText.includes('Live')"), tab.text()
            tab.open(f"{p.origin}/#terminal={own[0][2]}&terminal_id={own[0][3]}&herdr=core")
    children = [tree(p.process.pid) for p in programs]
    jobs = [threading.Thread(target=work, daemon=True)] + [threading.Thread(target=pages, args=(all_[i], own, i, where), daemon=True) for all_, own in zip(people, OWN) for i in range(3)]
    jobs += [threading.Thread(target=tickets, args=(all_[3], own, 3), daemon=True) for all_, own in zip(people, OWN)]
    jobs += [threading.Thread(target=slow, args=(all_[4], where), daemon=True) for all_ in people]
    for j in jobs: j.start()
    began, rows, stop = time.monotonic(), [], None
    with open(f"{FOLDER}/use.tsv", "w") as out:
        print("seconds", *[f"{n} {k}" for n in NAMES for k in KEYS], *(["go page", "blood page"] if browser else []), "free GB", sep="\t", file=out)
        while time.monotonic() < began + MINUTES * 60 and not stop:
            time.sleep(10); row = [round(time.monotonic() - began)] + [x for p in programs for x in use(p.process.pid)]
            if browser:
                for tab in tabs: tab.call("HeapProfiler.collectGarbage"); tab.events.clear(); h = tab.call("Runtime.getHeapUsage"); row.append(round((h["usedSize"] + h.get("embedderHeapUsedSize", 0) + h.get("backingStorageSize", 0)) / 1024 ** 2, 1))
            if browser and SIGNED and len(rows) % 12 == 5:
                for tab, p in zip(tabs, programs): again(tab, p)
            left = free(); rows.append(row); print(*row, round(left, 1), sep="\t", file=out, flush=True)
            if left < 8: stop = f"only {left:.1f} GB are free on the machine"
            if (own := use(os.getpid())[0]) > 2048: stop = f"everything here takes {own} MB"
            for p in programs:
                if p.process.poll() is not None: stop = f"{p.name} has ended with {p.process.returncode}"
    going = False
    for j in jobs: j.join(60)
    if stop: print(f"stopped after {rows[-1][0]} s: {stop}")
    quarter = max(1, len(rows) // 4); second, last = rows[quarter:2 * quarter] or rows, rows[-quarter:]
    print(f"{'':16}{'second quarter':>16}{'last quarter':>16}{'most':>10}")
    for i, name in enumerate(f"{n} {k}" for n in NAMES for k in KEYS):
        a, b = (statistics.mean(r[1 + i] for r in part) for part in (second, last)); most = max(r[1 + i] for r in rows)
        if "cpu" in name: total = rows[-1][1 + i] - rows[0][1 + i]; print(f"{name:16}{total / max(1, rows[-1][0] - rows[0][0]):15.1%} of one processor, over the whole time"); continue
        print(f"{name:16}{a:16.1f}{b:16.1f}{most:10.1f}")
        if name.startswith("blood") and MINUTES >= 10: check(f"{name} doesn't grow", b <= a * 1.1 + {"memory": 4, "threads": 2, "files": 5, "processes": 1}[name.split()[1]], f"from {a:.1f} to {b:.1f}")
    if browser:
        for i, n in enumerate(NAMES): a, b = (statistics.mean(r[len(NAMES) * len(KEYS) + 1 + i] for r in part) for part in (second, last)); print(f"{n + ' page, MB':16}{a:16.1f}{b:16.1f}")
    print(", ".join(f"{k}: {v}" for k, v in sorted(done.items())))
    for what in sorted(absent): print(f"not joined yet, so not used: {what}")
    if SIGNED:
        kept = {p.name: len(json.load(open(f"{environment(p.name)['XDG_CONFIG_HOME']}/shepherdr/access.json"))["sessions"]) for p in programs}
        check("only the sign-ins in use are kept", set(kept.values()) == {5 + bool(browser)}, str(kept))
    check("the same process served to the end", tree(programs[1].process.pid)[:2] == children[1][:2], f"{children[1]} {tree(programs[1].process.pid)}")
    check("both stop with 0", [p.stop() for p in programs] == [0, 0]); check("it wasn't cut short", not stop, stop or "")
    text = open(f"{FOLDER}/blood.log").read(); found = re.search(r"(Address|Thread|Leak)Sanitizer[^\n]*", text); check("no checker complains", not found, found and text[max(0, found.start() - 200):found.start() + 3000])
    check("nobody had trouble", not troubles, f"{len(troubles)}: {troubles[:5]}")
finally:
    going = False
    for p in Program.every: p.stop()
    if browser: browser.stop()
    if herdr: herdr.terminate(); herdr.wait(10)
    hc("server", "stop")
print("failed:", failed or "nothing"); sys.exit(bool(failed))
