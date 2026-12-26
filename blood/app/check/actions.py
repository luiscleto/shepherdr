#!/usr/bin/env python3
"""Does what Home offers in a real browser, on today's Shepherdr and on this one in turn, with one
Herdr Core, one Herdr TUI and a stand-in for the Herdr app. Then compares the requests' edges, and
ends sign-ins while a space closes.

    actions.py GO_PROGRAM BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT CHROMIUM HERDR APP [PART…]

APP is the program built from `herdr/actions/check/_go/side.go`. PART is `core`, `tui`, `edges` or
`sign_out`, and `computer` or `phone` for one size only. Uses six ports, and `git` and `openssl` from the PATH. NEW_FOLDER's path must be short.
Each part takes about a minute and a half at most.
"""
import json, os, re, shutil, subprocess, sys, threading, time

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *
from browser import Browser
from signing import *

PARTS = sys.argv[9:] or ["core", "tui", "edges", "sign_out"]
SCRIPT = re.search(r"const script = `(.*?)`", open(f"{PROGRAMS}/../go/internal/oracle/passkeys/main.go").read(), re.S)[1]
APP, WORK = f"{FOLDER}/app", f"{HERDR['HOME']}/work"
os.mkdir(APP); os.makedirs(WORK); os.symlink(sys.argv[8], f"{APP}/herdr-app"); os.symlink(sys.argv[7], f"{FOLDER}/bin/herdr")
for tool in ("git", "sh", "sleep"): os.symlink(shutil.which(tool), f"{FOLDER}/bin/{tool}")
open(f"{FOLDER}/bin/herdr-app", "w").write(f"#!/bin/sh\nSIDE_APP={APP} SIDE_APP_CORE={SOCKET} SIDE_TOOLS={FOLDER}/bin exec {APP}/herdr-app \"$@\"\n"); os.chmod(f"{FOLDER}/bin/herdr-app", 0o700)


def window(how): open(f"{APP}/new", "w").write(how); os.replace(f"{APP}/new", f"{APP}/mode")


def start(path, name, port, *options, host=None):
    """With the usual sockets, because the app's actions are off for others."""
    env = environment(name)
    for link, to in {f"{env['XDG_RUNTIME_DIR']}/herdr-core/default.sock": SOCKET, f"{env['XDG_CONFIG_HOME']}/herdr/herdr.sock": TUI, f"{env['XDG_CONFIG_HOME']}/herdr/herdr-client.sock": TUI.replace(".sock", "-client.sock")}.items():
        os.makedirs(os.path.dirname(link), mode=0o700, exist_ok=True)
        if not os.path.islink(link): os.symlink(to, link)
    return Program(path, name, port, options or ("-no-sign-in",), host, custom=False)


def soon(is_so, seconds=6):
    end = time.monotonic() + seconds
    while time.monotonic() < end:
        if got := is_so(): return got
        time.sleep(0.05)


class Home:
    """Home in a tab, and what it said."""
    def __init__(self, tab, program):
        self.tab, self.said, self.program = tab, [], program
        tab.open(program.origin); assert tab.until("!!document.querySelector('.connection-dot-live')"), tab.text()

    def note(self, what): self.said.append(re.sub(r"\s*\n\s*", " | ", what.strip()))
    def shown(self, sel): return f"[...document.querySelectorAll({json.dumps(sel)})].filter(e => e.getClientRects().length)"

    def tap(self, sel, words=None):
        """Taps the first that shows, or the one that says or is called exactly `words`."""
        found = f"{self.shown(sel)}.find(e => {json.dumps(words)} === null || [e.textContent.trim(), e.getAttribute('aria-label')].includes({json.dumps(words)}))"
        if not self.tab.until(f"!!({found})", 5): raise AssertionError(f"no {sel} {words}: {self.tab.js(self.shown('button') + '.map(e => e.getAttribute(`aria-label`) || e.textContent).join(` | `)')}")
        time.sleep(0.65 if self.tab.phone else 0.42)    # right after a change, taps don't count
        self.tab.js(f"({found}).scrollIntoView({{block: 'nearest'}})")
        x, y = self.tab.js(f"(r => [r.x + r.width / 2, r.y + r.height / 2])(({found}).getBoundingClientRect())")
        if self.tab.phone:
            self.tab.call("Input.dispatchTouchEvent", type="touchStart", touchPoints=[{"x": x, "y": y}]); self.tab.call("Input.dispatchTouchEvent", type="touchEnd", touchPoints=[])
        else:
            for kind in ["mousePressed", "mouseReleased"]: self.tab.call("Input.dispatchMouseEvent", type=kind, x=x, y=y, button="left", clickCount=1)

    def sheet(self): return self.tab.js("document.querySelector('.home-action-layer:not([hidden])')?.innerText ?? ''")
    def choose(self, menu, item):
        """Opens a menu, notes what it offers, and takes one."""
        self.tap("button", menu); items = f"{self.shown('[role=menuitem]')}.map(e => e.textContent).join(', ')"
        self.tab.until(items); self.note(f"{menu}: {self.tab.js(items)}"); self.tap("[role=menuitem]", item)

    def pick(self, name, index, item):
        """The same in the menu of a terminal in a space's list."""
        sel = ".terminal-picker-body .workspace-menu-trigger"
        # It stays open after Pin.
        if not self.tab.js(f"{self.shown(sel)}.length"): self.tap(f"[aria-label^='Choose a terminal in {name}']")
        assert self.tab.until(f"{self.shown(sel)}.length > {index}"), self.tab.text()
        self.choose(self.tab.js(f"{self.shown(sel)}[{index}].getAttribute('aria-label')"), item)

    def fill(self, *texts):
        assert self.tab.until(f"{self.shown('.home-action-layer input')}.length"), self.sheet()
        for i, text in enumerate(texts):
            self.tab.js(f"(e => {{ e.value = {json.dumps(text)}; e.dispatchEvent(new Event('input', {{bubbles: true}})) }})({self.shown('.home-action-layer input:not([type=radio])')}[{i}])")

    def confirm(self, before=None, words=None):
        """Notes the sheet, does it, and notes how it ended."""
        self.tab.until("!!document.querySelector('.home-action-layer:not([hidden]) .home-action-primary:not(:disabled)')"); asked = self.sheet(); self.note(asked)
        if before: before()
        self.tap(".home-action-layer button", words) if words else self.tap(".home-action-layer .home-action-primary")
        ended = lambda: self.tab.js("/terminal=/.test(location.hash) ? 'opened' : ''") or ((now := self.sheet()) != asked and "Wait for Herdr" not in now and (now or "closed"))
        how = soon(ended)
        if how == "closed": time.sleep(0.4); how = ended()    # the new terminal comes a moment later
        self.note(str(how))

    def away(self, name):
        """Opens a terminal while Home's own change still runs, which takes three seconds, and comes back after it."""
        self.choose(f"Actions for {name}", "Rename space"); self.fill("late"); window("holds"); self.tap(".home-action-layer .home-action-primary"); time.sleep(0.4); self.note("running: " + self.sheet())
        t = spaces(self.program, "core")[0]["tabs"][0]["terminals"][0]; self.tab.js(f"location.hash = 'terminal={t['pane_id']}&herdr=core'")
        self.note(f"a terminal: {self.tab.until('!!document.querySelector(`.terminal-screen`)')}"); time.sleep(4); window("open")
        self.note("no sheet over it: " + repr(self.sheet()) + str(self.tab.js("/terminal=/.test(location.hash) && !!document.querySelector('.terminal-screen')")))
        self.tap("button", "Home"); time.sleep(0.8); self.note("back on Home: " + self.sheet()); self.done()

    def escape(self): self.tab.call("Input.dispatchKeyEvent", type="rawKeyDown", key="Escape", code="Escape", windowsVirtualKeyCode=27)

    def done(self):
        """Back to Home, and what it shows then."""
        if self.tab.js("/terminal=/.test(location.hash)"):
            self.note("the terminal: " + str(self.tab.until(r"/\$\s*$/m.test(document.body.innerText)", 5) or self.tab.text())); self.tap("button", "Home")
        elif self.sheet(): self.tap(".home-action-layer button", "Done") if "Done" in self.sheet().split("\n") else self.escape()
        self.tab.until("!!document.querySelector('.connection-dot-live') && !document.querySelector('.home-action-layer:not([hidden])')"); time.sleep(0.5)
        self.note("Home: " + self.tab.js("document.querySelector('main').innerText"))


def side_by_side(part, steps):
    """`steps` in each program, one after the other, at the sizes asked for."""
    for phone in [size == "phone" for size in ("computer", "phone") if size in PARTS or not set(PARTS) & {"computer", "phone"}]:
        said = []
        for program in programs:
            home = Home(chromium.tab(phone), program); broke = ""
            try: steps(home)
            except AssertionError as e: broke = repr(e)
            home.tab.shot(f"{FOLDER}/{part}-{program.name}-{'phone' if phone else 'computer'}.png")
            check(f"{part}, {'phone' if phone else 'computer'}, {program.name}: no fault on the page, {len(home.said)} notes", not broke and not home.tab.thrown(), f"{broke} {home.tab.thrown()}")
            said.append(home.said); home.tab.call("Page.close")
        a, b = said
        for one, other in zip(a, b):
            if one != other: check(f"{part}: the same", False, f"\n  go    {one}\n  blood {other}")
        check(f"{part}, {'phone' if phone else 'computer'}: both the same", a == b)
        if os.environ.get("SHOW"): print(*b, sep="\n"); print("--- go", *a[-4:], sep="\n") if a != b else None


def begin(*more):
    """One space with an agent and a terminal, and nothing else in Herdr Core."""
    layout(space("a", "engine", WORK, *(first := [run(WORK, "agent.sh", "claude-code", "working", "Paint the lantern"), run(WORK, "lines.sh", "3")])), *more)
    kept = json.dumps([first, [t["content"]["terminal"] for s in more for t in s["tabs"][0]["root"]["children"]]])
    for t in ask("terminal.list")["terminals"]:
        if f'"{t["address"]}"' not in kept: ask("terminal.kill", terminal=t["address"])


def core(home):
    window("open"); begin(); time.sleep(0.8)
    home.tap("button", "Herdr Core")
    home.tap("button", "New space"); home.fill(f"{WORK}/none", ""); home.confirm(); home.done()
    home.tap("button", "New space"); home.fill(WORK, "lamp"); home.confirm(); home.done()
    home.choose("Actions for lamp", "New tab"); home.confirm(); home.done()
    home.tap("button", "Expand lamp tabs")
    home.choose("Actions for sh", "Rename tab"); home.fill("art <2>"); home.confirm(); home.done()
    home.choose("Actions for lamp", "Rename space"); home.fill("lantern"); home.confirm(); home.done()
    home.choose("Actions for lantern", "Rename space"); window("refuses"); home.fill("x"); home.confirm(); home.done(); window("open")
    if not home.tab.phone: home.away("lantern")
    home.pick("engine", 0, "Pin"); home.done(); home.pick("engine", 0, "Unpin"); home.done()
    home.pick("engine", 1, "New terminal"); home.confirm(); home.done()
    home.pick("engine", 1, "Close terminal"); home.confirm(); home.done(); home.escape()
    home.choose("Actions for lantern", "Close space"); home.confirm(before=lambda: grow("lantern")); home.done()
    sent = send_file(home.program, "core", "lantern"); home.note(f"a file: {sent()}")
    home.choose("Actions for lantern", "Close space"); home.confirm(); home.done()
    layout(ask("doc.get", name="herdr-app")["value"]["spaces"][0])    # the real app takes a closed space away itself
    home.note(f"the space's files are gone: {soon(lambda: not sent())}")
    if not home.tab.phone:
        window("closed"); time.sleep(6.5); home.tap("button", "Actions for engine"); home.note("without a window: " + home.tab.js(f"{home.shown('[role=menuitem]')}.map(e => e.textContent).join(', ')")); home.escape(); home.tap("button", "New space"); home.note(home.sheet()); window("open"); time.sleep(5.5)


def in_tui(home):
    for w in tui("session.snapshot")["snapshot"]["workspaces"]:
        if w["label"] != "harbour" and not (w.get("worktree") or {}).get("is_linked_worktree"): tui("workspace.close", workspace_id=w["workspace_id"], close_group=True)
    repo = f"{HERDR['HOME']}/repo"; shutil.rmtree(repo, ignore_errors=True); shutil.rmtree(f"{HERDR['HOME']}/.herdr", ignore_errors=True); os.makedirs(repo)
    for words in (["init", "-q", "-b", "main"], ["-c", "user.name=x", "-c", "user.email=x@localhost", "commit", "-q", "--allow-empty", "-m", "one"]): subprocess.run(["git", "-C", repo, *words], env=HERDR, check=True)
    time.sleep(0.8); home.tap("button", "Herdr TUI")
    home.tap("button", "New space"); home.fill(f"{WORK}/none", "x"); home.confirm(); home.done()
    home.tap("button", "New space"); home.fill(repo, "quay"); home.confirm(); home.done()
    home.choose("Actions for quay", "New worktree"); home.fill("try"); home.confirm(); home.done()
    home.choose("Actions for quay", "New terminal"); home.confirm(); home.done()
    home.pick("quay", 1, "Rename terminal"); home.fill("logs <1>"); home.confirm(); home.done()
    home.pick("quay", 1, "Close terminal"); home.confirm(); home.done(); home.escape()
    tree = next(w for w in tui("session.snapshot")["snapshot"]["workspaces"] if (w.get("worktree") or {}).get("is_linked_worktree")); more = f"{tree['worktree']['checkout_path']}/more"
    open(more, "w").close(); home.tap("button", "Expand quay worktrees"); home.choose(f"Actions for {tree['label']}", "Delete checkout"); home.confirm(); home.done(); os.remove(more)
    home.choose(f"Actions for {tree['label']}", "Delete checkout"); home.confirm(); home.done(); home.note(f"its folder is there: {os.path.exists(os.path.dirname(more))}")
    home.choose("Actions for quay", "New worktree"); home.fill("two"); home.confirm(); home.done()
    home.choose("Actions for quay", "Close workspace"); home.confirm(); home.done(); tui("workspace.create", cwd=repo, label="quay", focus=False); time.sleep(0.8)
    pane = next(p["pane_id"] for p in tui("session.snapshot")["snapshot"]["panes"] if p["cwd"] == repo)
    home.choose("Actions for quay", "Close workspace"); home.confirm(before=lambda: (tui("pane.report_agent", pane_id=pane, source="side", agent="claude", state="working"), time.sleep(0.3))); home.done()
    sent = send_file(home.program, "tui", "quay"); home.note(f"a file: {sent()}")
    home.choose("Actions for quay", "Close workspace"); home.confirm(); home.done()
    home.note(f"the workspace's files are gone: {soon(lambda: not sent())}")


def grow(name):
    """An agent more in a space, as somebody else would add it."""
    doc = ask("doc.get", name="herdr-app"); each = next(s for s in doc["value"]["spaces"] if s["name"] == name)
    each["tabs"][0]["root"]["children"].append({"type": "block", "id": "pa-more", "content": {"terminal": run(WORK, "agent.sh", "codex", "working", "More")}})
    ask("doc.set", name="herdr-app", value=doc["value"], version=doc["version"]); time.sleep(0.6)


def spaces(program, h, *own):
    page = program.page("/api/home", *own); got = soon(lambda: page.states() and [s for s in page.states() if '"live"' in s]); page.close()
    return json.loads(got[-1])[h]["home"]["workspaces"]


def send_file(program, h, name):
    """Sends a file to the first terminal of a space. Gives a look at what is kept of it."""
    w = next(w for w in spaces(program, h) if w["label"] == name); t = next(t for tab in w["tabs"] for t in tab["terminals"] if t.get("agent"))
    page = program.page(f"/api/terminal?herdr={h}&pane={t['pane_id']}&terminal={t['terminal_id']}&mode=control&cols=80&rows=24") if h == "core" else None
    handle = soon(lambda: re.findall(r'"handle":"([0-9a-f]{64})"', "".join(page.came)))[0] if page else ""
    head = {"controller": handle, "intent": "insert" if page else "", "files": [{"name": "kept.txt", "size": 1}], "pane_id": t["pane_id"], "takeover": False, "terminal_id": t["terminal_id"], "text": "", "workspace_id": w["id"]}
    body = json.dumps(head).encode() + b"\nx"; said = program.get(f"/api/terminal/files?herdr={h}", "Content-Type: application/octet-stream", f"Content-Length: {len(body)}", method="POST", body=body)
    if page: page.close()
    if " 200 " not in said: print(said)
    return lambda: sum("kept.txt" in files for _, _, files in os.walk(f"{FOLDER}/{program.name}"))


PLACES = [f"/api/{of}-actions{end}" for of in ("workspace", "terminal") for end in ("", "/prepare")]


def send(program, path, body=b"{}", method="POST", kind="application/json", origin=None, length=None, more=(), leave=False):
    """One request, with every header as given."""
    lines = [f"{method} {path} HTTP/1.1", f"Host: {program.host}", "Connection: close", f"Content-Length: {len(body) if length is None else length}", *more]
    if kind is not None: lines.append(f"Content-Type: {kind}")
    if origin != "": lines.append(f"Origin: {origin or program.origin}")
    with socket.create_connection(("127.0.0.1", program.port), 20) as s:
        s.sendall("\r\n".join([*lines, "", ""]).encode() + body); data = b""
        if leave: return
        try:
            while part := s.recv(65536): data += part
        except ConnectionResetError: pass
    return re.sub(rb"Date: [^\r]*", b"Date: -", data).replace(b" 'wasm-unsafe-eval'", b"").replace(str(program.port).encode(), b"PORT").decode()


def edges(signed_in):
    def both(what, step):
        a, b = (step(p) for p in programs); check(f"{'with' if signed_in else 'without'} sign-in, {what}", a == b, f"\n  go    {a!r:.900}\n  blood {b!r:.900}"); return a
    name = {"herdr": "core", "action": "rename_space", "workspace_id": "none", "name": "x"}; good = json.dumps(name).encode(); long = lambda n: json.dumps(name | {"name": ""}).encode().replace(b'"name": ""', b'"name": "' + b"x" * (n - len(json.dumps(name | {"name": ""}))) + b'"')
    for path in PLACES:
        for method in ("GET", "HEAD", "PUT", "DELETE", "OPTIONS"): both(f"{method} {path}", lambda p: send(p, path, b"", method))
        both(f"{path}/", lambda p: send(p, path + "/")); both(f"{path}?x=1", lambda p: send(p, path + "?x=1", good))
        for kind in (None, "", "text/plain", "application/json; charset=utf-8", "Application/JSON", "application/json;", "application/jsonx"): both(f"{path} as {kind}", lambda p: send(p, path, good, kind=kind))
        for origin in ("", "null", "http://elsewhere.example", "https://127.0.0.1"): both(f"{path} from {origin!r}", lambda p: send(p, path, good, origin=origin))
        for site in ("cross-site", "same-site", "same-origin", "none"): both(f"{path} {site}", lambda p: send(p, path, good, origin="", more=[f"Sec-Fetch-Site: {site}"]))
        for n in (16383, 16384, 16385, 40000): both(f"{path}, {n} bytes", lambda p: send(p, path, long(n)))
        both(f"{path}, white space to the limit and over", lambda p: [send(p, path, good + b" " * (n - len(good))) for n in (16384, 16385)])
        for body in (b"", b"{", b"[]", b"null", b"{}", b"{}{}", good + b"x", good + b"\n", b"\xef\xbb\xbf" + good, b"\xff", good.replace(b'"none"', b"7"), good.replace(b"core", b"none"), good.replace(b"core", b"tui"), good.replace(b'"herdr": "core", ', b""), good[:-1] + b', "more": 1}', good[:-1] + b', "name": "y"}'):
            both(f"{path}: {body[:70]!r}", lambda p: send(p, path, body))


def leaves(program):
    """The browser is gone before the answer; what was begun goes on."""
    name = f"left {program.name}"; three = [run(WORK, "agent.sh", "codex", "idle", "x") for _ in range(3)]; begin(space("l", name, WORK, *three)); time.sleep(0.8)
    w = next(w for w in spaces(program, "core") if w["label"] == name); close = {"herdr": "core", "action": "close_workspace", "workspace_id": w["id"]}
    said = json.loads(send(program, PLACES[1], json.dumps(close).encode()).split("\r\n\r\n", 1)[1]); send(program, PLACES[0], json.dumps(close | {"expected": said["expected"]}).encode(), leave=True)
    return bool(soon(lambda: alive(three) == 0))


def alive(ones): live = json.dumps(ask("terminal.list")); return sum(f'"{t}"' in live for t in ones)


def signs_out(path):
    """Ends the sign-in at different times while a space with six terminals closes."""
    server = start(path, "one", PORT, "-public-origin", f"https://{HOST}", host=HOST); tab, left = chromium.tab(), []
    if link := re.search(r"https://\S+#trust=\S+", open(f"{FOLDER}/one.log").read()): passkey(tab); trust(tab, link[0], "Desk")
    check(f"{os.path.basename(os.path.dirname(path)) or path}: signed in", is_home(tab), tab.text())
    for n in range(8):
        own = cookie(tab); six = [run(WORK, "agent.sh", "codex", "idle", f"{i}") for i in range(6)]; begin(space("s", "shore", WORK, *six))
        close = {"herdr": "core", "action": "close_workspace", "workspace_id": "s"}; order = lambda path, **more: send(server, path, json.dumps(close | more).encode(), more=[own])
        assert soon(lambda: '"shore"' in json.dumps(spaces(server, "core", own))); said = json.loads(order(PLACES[1]).split("\r\n\r\n", 1)[1]); came = []
        closing = threading.Thread(target=lambda: came.append(order(PLACES[0], expected=said["expected"]))); closing.start(); time.sleep(n * 0.02)
        out = server.post("/api/auth/sign-out", own); then = alive(six); closing.join(); time.sleep(0.5); later = alive(six); left.append(6 - later)
        good = out.startswith("HTTP/1.1 200") and then - later <= 1 and came[0].startswith("HTTP/1.1 " + ("200" if later == 0 else "401")) and order(PLACES[0], expected=said["expected"]).startswith("HTTP/1.1 401")
        check(f"a sign-out {n * 20} ms into a close: {6 - then} of 6 had ended, {6 - later} at the end, {came[0][9:12]}", good, out[:200] + came[0])
        assert tab.until("document.body.innerText.includes('Sign in with a passkey')"), tab.text()
        tab.press("Sign in with a passkey"); assert is_home(tab), tab.text()
    tab.shot(f"{FOLDER}/signed-in.png"); check("stops with 0", server.stop() == 0); tab.call("Page.close"); return left


hc("server", "start"); herdr = start_tui(sys.argv[7]); window("open"); chromium = None
begin(); tui("workspace.create", cwd=WORK, label="harbour", focus=False)
try:
    programs = []
    if set(PARTS) & {"core", "tui", "edges"}: programs = [start(GO, "go", PORT), start(BLOOD, "blood", PORT + 1)]; time.sleep(1.5)
    chromium = Browser(sys.argv[6], f"{FOLDER}/chromium", PORT + 3, f"--host-resolver-rules=MAP {HOST}:443 127.0.0.1:{PORT + 1}, MAP * ~NOTFOUND, EXCLUDE 127.0.0.1", "--ignore-certificate-errors")
    if "core" in PARTS: side_by_side("core", core)
    if "edges" in PARTS:
        edges(False); gone = [leaves(p) for p in programs]; check("a change goes on when the browser leaves", gone == [True, True], gone); check("both stop with 0", [p.stop() for p in programs] == [0, 0])
        programs = [start(path, name, PORT + i, "-public-origin", f"https://{HOST}", host=HOST) for i, (path, name) in enumerate([(GO, "go"), (BLOOD, "blood")])]; edges(True)
    if "tui" in PARTS: side_by_side("tui", in_tui)
    if "sign_out" in PARTS:
        for p in programs: p.stop()
        relay(); mine = signs_out(BLOOD); check(f"some closed in part: {mine}", any(0 < n < 6 for n in mine))
finally:
    for p in Program.every: p.stop()
    if chromium: chromium.stop()
    herdr.terminate(); herdr.wait(10); hc("server", "stop")
print("failed:", failed or "nothing")
sys.exit(bool(failed))
