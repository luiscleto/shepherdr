#!/usr/bin/env python3
"""What sending files leaves for the next start: state files and folders, used by today's Shepherdr
and this one in turn, broken ones, and spaces that closed meanwhile. Then the pace of a body,
Other terminals, and a share socket that can't be opened.

    upload_starts.py GO_PROGRAM BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT HERDR

Uses ten ports. NEW_FOLDER's path must be short. About a minute, half of it for one slow body.
"""
import os, stat, sys
from concurrent.futures import ThreadPoolExecutor

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *

os.symlink(sys.argv[6], f"{FOLDER}/bin/herdr")
PATHS = {"go": GO, "blood": BLOOD}
OCTETS = "Content-Type: application/octet-stream"


def agent_script(name):
    path = f"{FOLDER}/bin/{name}.sh"
    open(path, "w").write(f"#!/bin/sh\n/usr/bin/stty raw -echo\nprintf '\\033]7501;state=idle:app=claude-code\\007'\nexec /usr/bin/cat >{FOLDER}/got-{name}\n"); os.chmod(path, 0o755)
    return path


def tui_agent(name):
    made = tui("workspace.create", cwd=HERDR["HOME"], label="Engine", focus=False); pane = made["root_pane"]["pane_id"]
    tui("pane.send_input", pane_id=pane, text=f"exec {agent_script(name)}", keys=["enter"])
    tui("pane.report_agent", pane_id=pane, source="check", agent="claude", state="idle", message="")
    return pane, made["workspace"]["workspace_id"]


def find(p, side, pane, seconds=8):
    """The space and the terminal's ID that Home gives for `pane`, once an agent is there."""
    home = p.page("/api/home"); end = time.monotonic() + seconds
    try:
        while time.monotonic() < end:
            state = json.loads(home.states()[-1]) if home.states() else {}
            for w in (state.get(side, {}).get("home") or {}).get("workspaces", []):
                for t in [t for tab in w["tabs"] for t in tab["terminals"]]:
                    if t["pane_id"] == pane and t.get("agent"): return w["id"], t["terminal_id"]
            time.sleep(0.05)
    finally: home.close()
    sys.exit(f"{p.name}: no agent in {pane}")


def body(pane, space, terminal, files, **more):
    head = {"controller": "", "intent": "", "files": [{"name": n, "size": len(d)} for n, d in files], "pane_id": pane, "takeover": False, "terminal_id": terminal, "text": "", "workspace_id": space, **more}
    return json.dumps(head).encode() + b"\n" + b"".join(d for _, d in files)


def send(p, herdr, data): return p.get(f"/api/terminal/files?herdr={herdr}", OCTETS, f"Content-Length: {len(data)}", method="POST", body=data)


def disk(name, *others):
    """The upload folders and both state files, without what differs by itself."""
    found, up = [], f"{FOLDER}/{name}/up"
    for where, _, names in os.walk(up):
        found.append((where, stat.filemode(os.stat(where).st_mode)))
        for n in names: s = os.stat(f"{where}/{n}"); found.append((f"{where}/{n}", stat.filemode(s.st_mode), open(f"{where}/{n}").read()))
    config = f"{FOLDER}/{name}/config/shepherdr"
    for n in sorted(os.listdir(config)):
        if n.startswith("uploads") or n.startswith(".uploads"): found.append((n, stat.filemode(os.stat(f"{config}/{n}").st_mode), open(f"{config}/{n}").read()))
    return sorted(calm(name, repr(f), *others) for f in found)


def calm(name, text, *others):
    # A folder that a link replaced is refused by both, in other words.
    text = re.sub(r"openat (shepherdr-\S+): path escapes from parent", rf"open {FOLDER}/{name}/up/\1: not a directory", text)
    for o in others: text = re.sub(rf"\b{re.escape(o)}\b", "SPACE", text)
    return re.sub(r"(?<![0-9a-f])[0-9a-f]{32}(?![0-9a-f])", "-", text).replace(f"/{name}/", "/-/")


def lines(name): return [re.sub(r"^time=\S+ ", "", l) for l in open(f"{FOLDER}/{name}.log") if "is ready" not in l and ("upload" in l.lower() or "folder" in l.lower())]


def folder_of(name, space): return next(a["directory"] for a in json.load(open(f"{FOLDER}/{name}/config/shepherdr/uploads.json"))["associations"] if a["workspace_id"] == space)


def life(name, order, port):
    """The same story, with the programs of `order` in turn on one set of files."""
    pane, space = tui_agent(name); told, spaces, turn = [], [space], iter(order)
    options = ("-no-sign-in", "-upload-parent", f"{FOLDER}/{name}/up")
    def step(what, change=None, sends=True):
        if change: change()
        p = Program(PATHS[next(turn)], name, port, options)
        if sends:
            _, terminal = find(p, "tui", pane); told.append((what, send(p, "tui", body(pane, space, terminal, [("a.txt", what.encode())]))[:12]))
        else: time.sleep(2.5)
        p.stop(); told.append((what, disk(name, *spaces)))
    where = lambda: folder_of(name, space)
    def spoil(): open(f"{where()}/.shepherdr-upload", "a").write(" ")
    def gone(): os.rename(where(), f"{FOLDER}/{name}/moved")
    def link(): old = where(); os.rename(old, f"{FOLDER}/{name}/moved2"); os.symlink(f"{FOLDER}/{name}/moved2", old)
    step("first"); step("again"); step("its folder is gone", gone); step("its folder is a link", link)
    step("its folder is open to others", lambda: os.chmod(where(), 0o755)); step("its marker has more", spoil); step("and then")
    tui("workspace.close", workspace_id=space); step("the space closed meanwhile", sends=False)
    pane, space = tui_agent(name); spaces.append(space); step("another space")
    def closes(): os.chmod(where(), 0o755); tui("workspace.close", workspace_id=space)
    step("closed, but the folder isn't right", closes, sends=False)
    return told, [calm(name, l, *spaces) for l in lines(name)]


def broken(name):
    """How a start ends with each broken state file or parent folder."""
    env = environment(name); config = f"{env['XDG_CONFIG_HOME']}/shepherdr"; os.makedirs(config, mode=0o700); told = []
    def start(what, *options):
        p = subprocess.Popen([PATHS[name.split("-")[0]], "-no-sign-in", "-listen", f"127.0.0.1:{PORT + (8 if name.startswith('go') else 9)}", "-herdr-core-socket", SOCKET, "-herdr-socket", TUI, *options], env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
        try: out, err = p.communicate(timeout=1.2); end = p.returncode, out, err
        except subprocess.TimeoutExpired: p.terminate(); p.communicate(); end = "it runs", p.returncode
        told.append((what, calm(name, re.sub(r"\d{4}/\d\d/\d\d \d\d:\d\d:\d\d|time=\S+", "-", repr(end)))))
    one = lambda **more: {"directory": f"{FOLDER}/{name}/x", "ownership": "a" * 32, "workspace_id": "w1", **more}
    whole = lambda *a, **more: json.dumps({"associations": list(a), "version": 1, **more})
    texts = {"empty": "", "half": "{", "null": "null", "another version": whole(version=2), "no version": '{"associations":[]}', "a field too many": whole(x=1), "a field too many inside": whole(one(x=1)), "twice": whole(one(), one()),
        "a relative path": whole(one(directory="x")), "a path to clean": whole(one(directory="/a/../b")), "no space": whole(one(workspace_id="")), "a bad space": whole(one(workspace_id="-x")), "more after it": whole() + "{}", "a break after it": whole() + "\n\n", "too large": whole() + " " * 4 * 2**20}
    for i, file in enumerate(("uploads.json", "uploads-core.json")):
        path = f"{config}/{file}"
        def put(text): f = os.open(path, os.O_CREAT | os.O_TRUNC | os.O_WRONLY, 0o600); os.write(f, text.encode()); os.close(f)
        for what, text in list(texts.items())[:: 1 if i == 0 else 4]: put(text); start(f"{file}: {what}")
        put(whole()); os.chmod(path, 0o644); start(f"{file}: open to others"); os.chmod(path, 0o600)
        os.link(path, path + ".2"); start(f"{file}: a second name"); os.unlink(path + ".2")
        os.rename(path, path + ".3"); os.symlink(path + ".3", path); start(f"{file}: a link"); os.unlink(path)
        os.mkdir(path); start(f"{file}: a folder"); os.rmdir(path)
    os.chmod(config, 0o755); start("the config folder is open to others"); os.chmod(config, 0o700)
    here = f"{FOLDER}/{name}"; open(f"{here}/file", "w").close(); os.mkdir(f"{here}/real", 0o755); os.symlink(f"{here}/real", f"{here}/link")
    for what, parent in {"a file": f"{here}/file", "relative": "x", "with a quote": f"{here}/a'b", "with a break": f"{here}/a\nb", "new, two deep": f"{here}/new/two", "a link": f"{here}/link", "empty": "", "a file above": f"{here}/file/x"}.items(): start(f"parent: {what}", "-upload-parent", parent)
    told.append([(n, stat.filemode(os.lstat(f"{here}/{n}").st_mode)) for n in ("new", "new/two", "real", "a'b", "a\nb") if os.path.lexists(f"{here}/{n}")])
    return told


def slow(name, port, *options):
    """Bodies that stop arriving, in the JSON and in a file: whether an answer comes after 30 seconds, and which. Then one that ends early."""
    p = Program(PATHS[name.split("-")[0]], name, port, ("-no-sign-in", "-upload-parent", f"{FOLDER}/{name}/up", *options)); pane = CORE_AGENTS[name.split("-")[0]]
    space, terminal = find(p, "core", pane); data = body(pane, space, terminal, [("slow.bin", b"")]).replace(b'"size": 0', b'"size": 9000')
    part = lambda n: p.raw("POST", "/api/terminal/files?herdr=core", OCTETS, f"Content-Length: {len(data) + 9000}", body=(data + b"x" * 1000)[:n])
    began = time.monotonic(); said = []
    for s in (part(40), part(None)):
        s.settimeout(max(33 - time.monotonic() + began, 0.1))
        try: said.append((re.sub(r"Date: [^\r]*", "", s.recv(9000).decode()).replace(" 'wasm-unsafe-eval'", ""), 29.5 < time.monotonic() - began < 32.5))
        except TimeoutError: said.append("nothing")
        s.close()
    s = part(None); s.shutdown(socket.SHUT_WR); s.settimeout(5); early = s.recv(9000).decode().split("\r\n\r\n"); said.append((early[0][:12], early[1])); s.close()
    time.sleep(0.5); left = [f for _, _, files in os.walk(f"{FOLDER}/{name}/up") for f in files if f == "slow.bin"]; p.stop()
    return said, left


def other(name, port):
    """An agent that is in no space gets files, and when it closes, they go."""
    pane = CORE_AGENTS[name + "-other"]; p = Program(PATHS[name], name + "-o", port, ("-no-sign-in", "-upload-parent", f"{FOLDER}/{name}-o/up"))
    space, terminal = find(p, "core", pane); page = p.page(f"/api/terminal?herdr=core&pane={pane}&terminal={terminal}&mode=control&cols=80&rows=24"); handle = None
    while not handle:
        handle = next((m["handle"] for m in map(json.loads, list(page.came)) if m["type"] == "terminal.controller"), None); time.sleep(0.02)
    time.sleep(0.3); answer = send(p, "core", body(pane, space, terminal, [("a.txt", b"1")], controller=handle, intent="submit", text="Look")); time.sleep(0.4)
    typed = calm(name + "-o", repr(open(f"{FOLDER}/got-core-{name}-other", "rb").read())); kept = disk(name + "-o"); page.close()
    return p, (space, answer, typed, kept)


def no_share_socket(name, port):
    os.makedirs(f"{environment(name + '-s')['XDG_RUNTIME_DIR']}/shepherdr", mode=0o755); os.chmod(f"{FOLDER}/{name}-s/run/shepherdr", 0o755)
    p = Program(PATHS[name], name + "-s", port); find(p, "core", CORE_AGENTS[name]); page = p.page("/api/home?tickets=5"); time.sleep(0.6)
    env = environment(name + "-s"); open(f"{env['HOME']}/a.txt", "w").write("1"); r = subprocess.run([p.path, "share", f"{env['HOME']}/a.txt"], env=env, capture_output=True, text=True, timeout=15)
    said = [re.sub(r"^time=\S+ ", "", l) for l in open(f"{FOLDER}/{name}-s.log") if "share" in l and "ready" not in l], (r.returncode, r.stdout, r.stderr), sorted({m[:14] if m[2:6] == "type" else "a state" for m in page.came}), p.get("/healthz"); page.close()
    return calm(name + "-s", repr(said)), p.stop()


def alike(what, a, b):
    if isinstance(a, (list, tuple)) and isinstance(b, (list, tuple)) and len(a) == len(b) and a and isinstance(a[0], (list, tuple)):
        for x, y in zip(a, b): alike(f"{what}: {x[0] if isinstance(x[0], str) else '-'}", tuple(x), tuple(y))
    else: check(what[:150], a == b, f"\n    go    {a!r:.900}\n    blood {b!r:.900}")


herdr = start_tui(sys.argv[6])
try:
    hc("server", "start"); start = lambda n: ask("terminal.run", cwd=HERDR["HOME"], argv=[agent_script(n)], keep=True, no_notify=True, no_parent=True)["address"]
    CORE_AGENTS = {"go": start("core-go"), "blood": start("core-blood"), "go-other": start("core-go-other"), "blood-other": start("core-blood-other")}
    layout(space("a", "Engine", HERDR["HOME"], CORE_AGENTS["go"]), space("b", "Engine", HERDR["HOME"], CORE_AGENTS["blood"]))
    with ThreadPoolExecutor(8) as pool:
        slows = [pool.submit(slow, n, PORT + i, *o) for i, (n, *o) in enumerate([("go-1",), ("blood-1",), ("go-2", "-upload-min-rate", "none"), ("blood-2", "-upload-min-rate", "none")])]
        lives = [pool.submit(life, n, o, PORT + 4 + i) for i, (n, o) in enumerate([("one", ["go"] * 10), ("two", ["blood"] * 10), ("mix", ["go", "blood"] * 5)])]
        (a, log_a), (b, log_b), (c, log_c) = [l.result() for l in lives]
        alike("each alone", a, b); alike("in turn", a, c)
        check("something was sent each time", [s for _, s in a if isinstance(s, str)] == ["HTTP/1.1 200"] * 8, str([s for _, s in a if isinstance(s, str)])); check("the log", log_a == log_b, f"\n{log_a}\n{log_b}")
        a, b = pool.map(broken, ("go-b", "blood-b")); alike("start", a[:-1], b[:-1]); check("the parents it made", a[-1] == b[-1], f"{a[-1]} {b[-1]}"); check("some starts work and some don't", 5 < sum("it runs" in t for _, t in a[:-1]) < len(a) - 9)
        (p, a), (q, b) = other("go", PORT + 7), other("blood", PORT + 4); alike("Other terminals", (a,), (b,)); check("the files came", "200" in a[1] and "a.txt" in a[2], str(a))
        layout(space("a", "Engine", HERDR["HOME"], CORE_AGENTS["go"], CORE_AGENTS["go-other"], CORE_AGENTS["blood-other"]), space("b", "Engine", HERDR["HOME"], CORE_AGENTS["blood"])); time.sleep(2)
        alike("no other terminals any more", disk("go-o"), disk("blood-o")); check("its folder is gone", not any("a.txt" in x for x in disk("go-o")), str(disk("go-o"))); p.stop(); q.stop()
        alike("no share socket", no_share_socket("go", PORT + 5), no_share_socket("blood", PORT + 6))
        a, b, c, d = [s.result() for s in slows]; alike("too slow, or too short", a[0], b[0]); check("it took its time, and nothing is left", [x[1] for x in a[0][:2]] == [True, True] and "400" in a[0][0][0] and "409" in a[0][1][0] and a[1] == b[1] == [], str(a)); check("without a pace it may be slow", c == d and c[0][:2] == ["nothing"] * 2, f"{c} {d}")
finally:
    for p in Program.every: p.stop()
    hc("server", "stop"); herdr.terminate(); herdr.wait(10)
print("failed:", failed or "nothing")
sys.exit(bool(failed))
