#!/usr/bin/env python3
"""Signs in with a virtual passkey in a real browser, on today's Shepherdr and on this one in turn,
with one access.json. Then ends sign-ins while a terminal is flooded and typed into.

    signed_in.py GO_PROGRAM BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT CHROMIUM HERDR

Uses six ports, and `openssl` from the PATH. NEW_FOLDER's path must be short. About a minute.
"""
import datetime, json, os, re, shutil, subprocess, sys, threading, time

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *
from browser import Browser
from signing import *
from draft import Draft

SCRIPT = re.search(r"const script = `(.*?)`", open(f"{PROGRAMS}/../go/internal/oracle/passkeys/main.go").read(), re.S)[1]


def start(path, *options, name="one", port=PORT): return Program(path, name, port, options, HOST)
def saved(name="one"): return f"{FOLDER}/{name}/config/shepherdr/access.json"


def command(path, *words, name="one"):
    done = subprocess.run([path, "access", *words], env=environment(name), capture_output=True, text=True, timeout=10)
    return done.returncode, re.sub(r"^time=\S+ ", "", done.stdout), done.stderr


def unwritable(what, tab):
    """Signing in and inviting while the folder of access.json can't be written. Answers what the page was told."""
    before = open(saved()).read(); os.chmod(os.path.dirname(saved()), 0o500)
    try: said = [tab.js(SCRIPT + f"{act}.then(() => 'done', e => e.message)") for act in ("oracleSignIn('/api/auth/reauthenticate')", "post('/api/devices/invitations', {})")]; out = server.post("/api/auth/sign-out", cookie(tab)); said.append((out[:12], "Max-Age=0" in out))
    finally: os.chmod(os.path.dirname(saved()), 0o700)
    check(f"{what}: nothing is written, and it is still signed in", open(saved()).read() == before and tab.js("fetch('/api/devices').then(r => r.status)") == 200)
    check(f"{what}: once it can be written, it works", tab.js(SCRIPT + "oracleSignIn('/api/auth/reauthenticate').then(() => 'done', e => e.message)") == "done")
    return said


def unsaved(what, tab):
    """Signs out on the page while that can't be saved: all goes on. Then it can be saved, and pressing again ends all."""
    own = cookie(tab); before = open(saved()).read(); taken = lambda: os.path.getsize(f"{FOLDER}/taken-core")
    typed = server.page(f"/api/terminal?{at(HERDRS['core'][1])}&mode=control&cols=80&rows=24", own); home = server.page("/api/home", own); time.sleep(1); had = taken()
    tab.press("Settings"); tab.press("Devices")
    # Settings takes no tap in the moment after something in it has changed.
    tab.until("document.body?.innerText?.includes('Sign out')"); time.sleep(1); os.chmod(os.path.dirname(saved()), 0o500)
    try:
        tab.press("Sign out"); told = tab.until("document.body?.innerText?.includes('Could not sign out. Try again.')"); time.sleep(1); typed.say(type="terminal.input", request_id=1, text="on"); time.sleep(0.6)
        check(f"{what}: the page says that it couldn't sign out", told and cookie(tab) == own and open(saved()).read() == before, tab.text()); tab.shot(f"{FOLDER}/unsaved.png")
        check(f"{what}: a terminal and Home go on", taken() == had + 2 and not typed.over and not home.over, f"{had} {taken()} {typed.over} {home.over}")
    finally: os.chmod(os.path.dirname(saved()), 0o700)
    tab.press("Sign out"); out = tab.until("document.body?.innerText?.includes('Sign in with a passkey')"); time.sleep(0.5)
    check(f"{what}: once it can be saved, pressing again signs out", out and cookie(tab) is None and typed.over and home.over and server.get("/api/devices", own).startswith("HTTP/1.1 401"), f"{cookie(tab)} {typed.over} {home.over} {tab.text()}")
    tab.press("Sign in with a passkey"); check(f"{what}: and signs in again", tab.until("!document.body?.innerText?.includes('Sign in with a passkey')") and cookie(tab) not in (None, own), tab.text())


def aged(server):
    """Starts the program again, as if ten minutes had gone by since every passkey was used."""
    server.stop(); state = json.load(open(saved())); then = datetime.datetime.now(datetime.timezone.utc) - datetime.timedelta(minutes=10); stamp = lambda t: t.strftime("%Y-%m-%dT%H:%M:%SZ")
    for s in state["sessions"]: s["created_at"] = s["fresh_at"] = stamp(then); s["expires_at"] = stamp(then + datetime.timedelta(days=30))
    for c in state["credentials"]: c["created_at"] = min(c["created_at"], stamp(then - datetime.timedelta(minutes=1)))
    json.dump(state, open(saved(), "w")); return start(BLOOD)


def failed_checks(what, tab, status):
    """Everything on the page that asks for the passkey first, each refused with this status. All goes on."""
    own = cookie(tab); before = open(saved()).read(); taken = lambda: os.path.getsize(f"{FOLDER}/taken-core"); tab.open(f"https://{HOST}/"); is_home(tab)
    typed = server.page(f"/api/terminal?{at(HERDRS['core'][1])}&mode=control&cols=80&rows=24", own); home = server.page("/api/home", own); time.sleep(1); had = taken()
    tab.press("Settings"); tab.press("Devices"); tab.until("document.body?.innerText?.includes('Sign out')"); tab.js("window.confirm = () => true"); said = []
    asked = lambda: tab.js("performance.getEntriesByType('resource').filter(e => e.name.endsWith('/reauthenticate/finish')).map(e => e.responseStatus)")
    revoke = lambda n: f"[...document.querySelectorAll('button')].filter(e => e.innerText === 'Revoke')[{n}]"
    for words, press in (("An invitation could not be created. Try again.", lambda: tab.press("Trust another device")), *(("This trusted sign-in could not be revoked. Try again.", lambda n=n: tab.js(revoke(n) + ".click()")) for n in (0, 1))):
        time.sleep(1); n = len(asked()); press(); told = tab.until(f"document.body?.innerText?.includes({json.dumps(words)})"); said.append((told, asked()[n:]))
    typed.say(type="terminal.input", request_id=1, text="on"); time.sleep(0.6); tab.shot(f"{FOLDER}/failed-check-{status}.png")
    check(f"{what}: inviting, revoking itself and another each say so", said == [(True, [status])] * 3, f"{said} {tab.text()}")
    check(f"{what}: all goes on", cookie(tab) == own and open(saved()).read() == before and taken() == had + 2 and not typed.over and not home.over and "Live" in tab.text(), f"{had} {taken()} {typed.over} {home.over} {tab.text()}")
    for p in (typed, home): p.close()


def tries_again(what, tab):
    """The same page, once nothing stands in the way."""
    own = cookie(tab); time.sleep(1); tab.press("Trust another device")
    check(f"{what}, and trying again works", tab.until("document.body?.innerText?.includes('#trust=')") and cookie(tab) not in (None, own), tab.text())


def unsaved_check(what, tab):
    os.chmod(os.path.dirname(saved()), 0o500)
    try: failed_checks(what, tab, 503)
    finally: os.chmod(os.path.dirname(saved()), 0o700)
    tries_again(what, tab)


def strange_passkey(what, tab):
    """The browser offers a passkey that isn't trusted, as one that an old password manager still has."""
    key = tab.keys; kept = tab.call("WebAuthn.getCredentials", authenticatorId=key)["credentials"]
    for c in kept: tab.call("WebAuthn.removeCredential", authenticatorId=key, credentialId=c["credentialId"])
    tab.js("""navigator.credentials.create({publicKey: {rp: {name: "x"}, user: {id: new Uint8Array(64), name: "x", displayName: "x"}, challenge: new Uint8Array(32),
        pubKeyCredParams: [{type: "public-key", alg: -7}], authenticatorSelection: {residentKey: "required", userVerification: "required"}}}).then(() => true)""")
    failed_checks(what, tab, 409)
    for c in tab.call("WebAuthn.getCredentials", authenticatorId=key)["credentials"]: tab.call("WebAuthn.removeCredential", authenticatorId=key, credentialId=c["credentialId"])
    for c in kept: tab.call("WebAuthn.addCredential", authenticatorId=key, credential=c)
    tries_again(what, tab)


def everywhere(server, own):
    """How each address answers somebody who is signed in."""
    out = {}
    for a in ADDRESSES:
        for method in ("GET", "HEAD", "POST", "DELETE"):
            said = server.get(a, own, "Content-Type: application/json", "Content-Length: 2", method=method, body=b"{}") if method in ("POST", "DELETE") else server.get(a, own, method=method)
            head, _, body = said.partition("\r\n\r\n"); page = "<html" in body or "Cache-Control: no-cache" in head
            out[method, a] = said[:12] if page or " 200 " in said[:15] else unframed(said)
    return out


def share_big(path):
    done = subprocess.run([path, "share", f"{work}/big.mp4"], env=environment("one"), capture_output=True, text=True, timeout=20)
    check("a file is shared", done.returncode == 0 and f"https://{HOST}/#shared=" in done.stdout, done.stdout + done.stderr)
    return re.search(r"#shared=(\w{32})", done.stdout)[1]


def stalled(what, program, tab, file):
    """A sign-out breaks off a download that nobody takes. Then signs in again."""
    own = cookie(tab); loading = program.raw("GET", f"/api/shared/{file}", own); began = loading.recv(12); time.sleep(0.5)
    asked = time.monotonic(); said = program.post("/api/auth/sign-out", own); took = time.monotonic() - asked; got, over = drain(loading)
    check(f"{what}: a sign-out waits for no browser that takes nothing", began == b"HTTP/1.1 200" and took < 1 and over and 0 < got < 64 << 20 and said.startswith("HTTP/1.1 200"), f"{began} {took} {got} {over} {said}")
    tab.until("document.body?.innerText?.includes('Sign in with a passkey')"); tab.press("Sign in with a passkey")
    check(f"{what}: and signs in again", tab.until("!document.body?.innerText?.includes('Sign in with a passkey')") and cookie(tab) not in (None, own), tab.text())


def drain(s):
    """Takes what still comes: how much, and whether it ended."""
    got = 0; s.settimeout(3)
    try:
        while part := s.recv(1 << 20): got += len(part)
        return got, True
    except ConnectionResetError: return got, True
    except TimeoutError: return got, False


def ending(what, program, own, end, wait=0.0):
    """Ends the sign-in `own` with `end`, while in both Herdrs one terminal is flooded, one is typed into and Reader asks on."""
    home = program.page("/api/home", own); going, answers = True, {h: [] for h in HERDRS}
    floods = {h: program.page(f"/api/terminal?{at(p[0])}&mode=observe&cols=100&rows=30", own) for h, p in HERDRS.items()}
    typed = {h: program.page(f"/api/terminal?{at(p[1])}&mode=control&cols=80&rows=24", own) for h, p in HERDRS.items()}
    taken = lambda h: os.path.getsize(f"{FOLDER}/taken-{h}")

    pane = HERDRS["core"][1]; head = {"controller": "", "intent": "", "files": [{"name": "slow.bin", "size": 9_000_000}], "pane_id": pane, "takeover": False, "terminal_id": ids[pane][1], "text": "", "workspace_id": "c"}
    data = json.dumps(head).encode() + b"\n" + b"x" * 1000
    sending = program.raw("POST", "/api/terminal/files?herdr=core", own, "Content-Type: application/octet-stream", f"Content-Length: {len(data) + 8_999_000}", body=data)
    slow = lambda: "slow.bin" in str(list(os.walk(environment("one")["TMPDIR"])))

    def type_on(h):
        n = 0
        while going and "controller" not in "".join(typed[h].notes()[:1]): time.sleep(0.01)    # `herdr` ends if it hears something sooner
        while going:
            n += 1
            try: typed[h].say(type="terminal.input", request_id=n, text="x")
            except OSError: return
            time.sleep(0.002)

    def read_on(h):
        while going: answers[h].append((time.monotonic(), program.get(f"/api/terminal/read?{at(HERDRS[h][0])}&lines=20&source=recent", own)))
    loading = program.raw("GET", f"/api/shared/{BIG}", own); began = loading.recv(12)
    threads = [threading.Thread(target=t, args=(h,), daemon=True) for t in (type_on, read_on) for h in HERDRS]
    for t in threads: t.start()
    time.sleep(1.2)
    alive = {h: (len(floods[h].came), taken(h), '"ansi"' in answers[h][-1][1]) for h in HERDRS}; home_ran = home.over is None; arrived = slow()
    end(); ended = time.monotonic()
    while not (line := int(open(f"{FOLDER}/counted-core").read() or 0)): pass    # it may be just being written
    time.sleep(0.1); before = {h: (taken(h), len(floods[h].came)) for h in HERDRS}; time.sleep(0.8 + wait)
    going = False
    for t in threads: t.join(5)
    # The Herdr TUI sends only what changes on the screen, so its lines can't be counted.
    last = max([int(n) for m in floods["core"].came[-400:] for n in re.findall(rb"line (\d+) ", base64.b64decode(json.loads(m).get("bytes", "")))] or [0])
    check(f"{what}: everything ran before", home_ran and all(a > 10 and b > 50 and c for a, b, c in alive.values()), f"{alive} {home_ran}")
    check(f"{what}: every page has ended", all(p.over for p in (home, *floods.values(), *typed.values())))
    check(f"{what}: no later output", 0 < last <= line, f"line {last} went out, {line} was the last")
    for h in HERDRS:
        check(f"{what}: nothing more is typed or comes, {h}", (taken(h), len(floods[h].came)) == before[h], f"{before[h]} {taken(h)} {len(floods[h].came)}")
        late = [a for t, a in answers[h] if t > ended + 0.3]
        check(f"{what}: Reader is refused, {h}", late and all(a.startswith("HTTP/1.1 401") for a in late), str(late[:1])[:300])
    check(f"{what}: a file that was arriving is refused and gone", arrived and sending.recv(9000).startswith(b"HTTP/1.1 401") and not slow(), f"{arrived} {slow()}"); sending.close()
    got, over = drain(loading)
    check(f"{what}: a download that ran has stopped", over and began == b"HTTP/1.1 200" and 0 < got < 64 << 20, f"{began} {got} {over}")
    check(f"{what}: a new page is refused", program.get("/api/home", own, *UPGRADE).startswith("HTTP/1.1 401"))


UPGRADE = ["Upgrade: websocket", "Sec-WebSocket-Version: 13", "Sec-WebSocket-Key: AAAAAAAAAAAAAAAAAAAAAA=="]
hc("server", "start"); work = HERDR["HOME"]; os.symlink(sys.argv[7], f"{FOLDER}/bin/herdr"); herdr = start_tui(sys.argv[7])
for h in ("core", "tui"):
    for name, text in {"flood": f'i=0; while :; do i=$((i+1)); echo $i >{FOLDER}/counted-{h}; printf "line %d of quite a lot of output\\r\\n" $i; done', "take": f"/usr/bin/stty raw -echo; printf '\\033]7501;state=idle:app=claude-code\\007'; exec /usr/bin/cat >{FOLDER}/taken-{h}"}.items():
        open(f"{FOLDER}/bin/{name}-{h}.sh", "w").write(f"#!/bin/sh\n{text}\n"); os.chmod(f"{FOLDER}/bin/{name}-{h}.sh", 0o755)
start_own = lambda name: ask("terminal.run", cwd=work, argv=[f"{FOLDER}/bin/{name}-core.sh"], keep=True, no_notify=True, no_parent=True)["address"]


def start_in_tui(name):
    pane = tui("workspace.create", cwd=work, label=name, focus=False)["root_pane"]["pane_id"]
    tui("pane.send_input", pane_id=pane, text=f"exec {FOLDER}/bin/{name}-tui.sh", keys=["enter"])
    return pane


# In each Herdr: what is flooded, and what is typed into
HERDRS = {"core": (start_own("flood"), start_own("take")), "tui": (start_in_tui("flood"), start_in_tui("take"))}
# An agent that asks once `ask` is there, and then writes down what is typed into it
held = f"{FOLDER}/held"
with open(f"{FOLDER}/bin/hold-core.sh", "w") as f: f.write(f"""#!/bin/sh
/usr/bin/stty raw -echo; printf '\\033]7501;state=idle:app=claude-code\\007'
while [ ! -e {FOLDER}/ask ]; do /usr/bin/sleep 0.1; done
{BLOOD} ticket ask --socket {FOLDER}/one/run/shepherdr/share.sock --title 'Which?' --option 'A. Day' --option 'B. Night' >{FOLDER}/asked 2>&1
exec /usr/bin/cat >{held}
""")
os.chmod(f"{FOLDER}/bin/hold-core.sh", 0o755); holding = start_own("hold")
flooding = HERDRS["core"][0]; lines = run(work, "lines.sh", "5"); layout(space("b", "engine", work, lines), space("c", "others", work, *HERDRS["core"], holding))
relay(); chromium = Browser(sys.argv[6], f"{FOLDER}/chromium", PORT + 2, f"--host-resolver-rules=MAP {HOST}:443 127.0.0.1:{PORT + 1}, MAP * ~NOTFOUND, EXCLUDE 127.0.0.1", "--ignore-certificate-errors")
try:
    # Today's program first
    server = start(GO, "-public-origin", f"https://{HOST}"); link = re.search(r"https://\S+#trust=\S+", open(f"{FOLDER}/one.log").read())[0]
    first = chromium.tab(); passkey(first); trust(first, link, "Desk <1>")
    check("a device is trusted by today's program", is_home(first), first.text())
    told = unwritable("today's program", first); answers = everywhere(server, cookie(first))
    page = server.page("/api/home", cookie(first)); time.sleep(1); state = json.loads([m for m in page.came if '"core"' in m][-1]); page.close()
    with open(f"{work}/big.mp4", "wb") as f: f.truncate(64 << 20)
    stalled("today's program", server, first, share_big(GO))
    ids = {t["pane_id"]: (h, t["terminal_id"]) for h in HERDRS for w in state[h]["home"]["workspaces"] for tab in w["tabs"] for t in tab["terminals"]}
    at = lambda pane: "herdr={}&pane={}&terminal={}".format(ids[pane][0], pane, ids[pane][1])
    server.stop()

    # The same file, the same cookie
    server = start(BLOOD); first.open(f"https://{HOST}/")
    check("it is still signed in here", is_home(first), first.text())
    first.press("space engine"); first.until("document.body?.innerText?.includes('Release')"); time.sleep(0.5); first.type("real\r"); time.sleep(0.6)
    check("and types", first.text().count("real") >= 2, first.text()); first.shot(f"{FOLDER}/typed.png")
    a, b = command(GO, "devices"), command(BLOOD, "devices"); check("commands wait for a stop", a == b and "Stop Shepherdr first" in b[2], f"{a} {b}")

    # A file that is still being read when a sign-in ends
    BIG = share_big(BLOOD); stalled("here", server, first, BIG)

    # An agent asks, and the answer is held back because somebody else has begun a line there
    open(f"{FOLDER}/ask", "w").close(); own = cookie(first); answer = []; end = time.time() + 10
    while not os.path.exists(held) and time.time() < end: time.sleep(0.1)
    ticket = lambda: json.load(open(f"{FOLDER}/one/data/shepherdr/shared/tickets/1.json"))
    other = Draft(SOCKET, holding); other.type("half a line"); time.sleep(1)
    asked = json.loads(server.get("/api/tickets/1", own).split("\r\n\r\n", 1)[1])["ticket"]["asked_by"]["from"]["source"]
    text = "[Shepherdr] Ticket #1 was answered.\nChoice:\n  | A. Day\nNote from the person:\n  | Go.\nDetails: shepherdr ticket show 1"
    said = server.post("/api/tickets/answer", own, body=json.dumps({"number": 1, "revision": 1, "answer": "choice", "option": "A. Day", "text": "Go.", "send": {"source": asked, "text": text}}).encode())
    time.sleep(2); check("an answer is held back", said.startswith("HTTP/1.1 200") and open(held).read() == "half a line" and ticket()["trail"][-1]["what"] == "answered", said + open(held).read())
    ending("sign-out", server, own, lambda: answer.append(server.post("/api/auth/sign-out", own)))
    check("its answer", answer[0].startswith("HTTP/1.1 200") and "Max-Age=0" in answer[0] and answer[0].endswith('{"signed_out":true}\n'), answer[0])
    other.type("\r"); time.sleep(2)
    check("what was held back is never typed", open(held, "rb").read() == b"half a line\r", repr(open(held, "rb").read()))
    check("and the ticket says that it isn't confirmed, as today's program does", ticket()["trail"][-1]["what"] == "unconfirmed", json.dumps(ticket())[-900:])
    check("a change is refused", server.post("/api/tickets/comment", own, body=b'{"number":1,"text":"x"}').startswith("HTTP/1.1 401") and server.get("/api/tickets/1", own).startswith("HTTP/1.1 401"))
    check("the browser's page asks to sign in", first.until("document.body?.innerText?.includes('Sign in with a passkey')"), first.text()); first.shot(f"{FOLDER}/sign-in.png")
    first.press("Sign in with a passkey"); check("and signs in again", first.until("!document.body?.innerText?.includes('Sign in with a passkey')") and cookie(first) not in (None, own), first.text())
    late = [server.get("/api/devices", own), server.get("/api/home", own, *UPGRADE), server.post("/api/auth/sign-out", own), server.get("/api/devices", "Cookie: __Host-shepherdr_session=" + "A" * 43)]
    check("a late request with an old cookie leaves the new one", all(a.startswith("HTTP/1.1 401") and "Set-Cookie" not in a for a in late) and server.get("/api/devices", cookie(first)).startswith("HTTP/1.1 200"), str(late)[:900])
    here = unwritable("a folder that can't be written", first); check("and the page is told the same", told == here, f"{told} {here}")
    unsaved("a sign-out that can't be saved", first)
    ours = everywhere(server, cookie(first)); other = [k for k in answers if answers[k] != ours[k]]
    check(f"{len(ours)} requests from somebody signed in", not other, "\n".join(f"{k}\n  go    {answers[k]!r:.700}\n  blood {ours[k]!r:.700}" for k in other[:6]))

    # A second device, on a phone
    link = first.js(SCRIPT + "post('/api/devices/invitations', {}).then(r => r.link)"); second = chromium.tab(phone=True); passkey(second)
    second.open(link); second.until("!!document.querySelector('input')"); second.shot(f"{FOLDER}/trust-phone.png"); trust(second, link, "Phone")
    check("an invitation from here trusts a phone", is_home(second), second.text()); second.shot(f"{FOLDER}/home-phone.png")
    server = aged(server); unsaved_check("a passkey check that can't be saved", first)
    server = aged(server); strange_passkey("a passkey that isn't trusted", first)
    devices = lambda tab: tab.js("fetch('/api/devices').then(r => r.json())"); who = devices(first)["current_trust_id"]; own = cookie(first)
    ending("revoke", server, own, lambda: answer.append(second.js(SCRIPT + f"oracleSignIn('/api/auth/reauthenticate').then(() => post('/api/devices/revoke', {{trust_id: '{who}'}})).then(JSON.stringify)")))
    check("the phone stays signed in", len(devices(second)["devices"]) == 1 and server.get("/api/devices", cookie(second)).startswith("HTTP/1.1 200"), str(devices(second)))

    # A fault, and time that runs out
    child = int(open(f"/proc/{server.process.pid}/task/{server.process.pid}/children").read().split()[0]); os.kill(child, signal.SIGSEGV)
    check("after a fault the phone is still signed in", not time.sleep(1.5) and is_home(second), second.text())
    own = cookie(second); server.stop(); state = json.load(open(saved())); shutil.copytree(f"{FOLDER}/one/config", f"{FOLDER}/kept")
    until = datetime.datetime.now(datetime.timezone.utc) + datetime.timedelta(seconds=10)
    stamp = lambda t: t.strftime("%Y-%m-%dT%H:%M:%SZ")
    for s in state["sessions"]: s["created_at"], s["expires_at"] = stamp(until - datetime.timedelta(days=30)), stamp(until); s["fresh_at"] = s["created_at"]
    for c in state["credentials"]: c["created_at"] = min(c["created_at"], stamp(until - datetime.timedelta(days=31)))
    json.dump(state, open(saved(), "w")); server = start(BLOOD)
    while not all(server.get(f"/api/terminal/read?{at(p[0])}&lines=20&source=recent", own).startswith("HTTP/1.1 200") for p in HERDRS.values()): time.sleep(0.05)    # until it has read both
    ending("time that runs out", server, own, lambda: time.sleep(max(0, until.timestamp() - time.time() + 1.3)))
    server.stop(); check("its sign-in is gone from the file", json.load(open(saved()))["sessions"] in ([], None))

    # Back to today's program, with what this one wrote
    server = start(GO); second.open(f"https://{HOST}/"); second.press("Sign in with a passkey")
    check("today's program signs the phone in again", is_home(second), second.text()); own = cookie(second); server.stop()

    # The same answers and commands from both, on copies of one state
    for name in ("go", "blood"): environment(name); shutil.copytree(f"{FOLDER}/one/config", f"{FOLDER}/{name}/config", dirs_exist_ok=True)
    pair = [start(GO, name="go", port=PORT + 3), start(BLOOD, name="blood", port=PORT + 4)]
    calm = lambda text: re.sub(r"(?<=Expires=)[^;]*|data:image/png;base64,[^\"]*|(?<=[\"=:/ ])[A-Za-z0-9_-]{22,}(?=[\";\s]|$)|\d{4}-\d\d-\d\dT[0-9:.]+Z|(?<=\r\n)[0-9a-f]+(?=\r\n)", "-", text)
    for path in ["/api/auth/sign-in/begin", "/api/auth/sign-in/finish", "/api/auth/trust/begin", "/api/auth/trust/finish", "/api/auth/reauthenticate/begin", "/api/auth/reauthenticate/finish", "/api/devices", "/api/devices/invitations",
                 "/api/devices/revoke", "/api/tickets/1", "/api/tickets/01", "/api/tickets/answer", "/api/tickets/waking", "/api/shared/" + "a" * 32, "/api/shared/" + "a" * 32 + "/thumb", "/api/shared/xyz", "/api/shared/xyz/thumb", "/api/shared/delete", "/api/terminal/read", "/api/terminal", "/api/home", "/api/nothing", "/healthz", "/api/auth/sign-out"]:
        got = [[calm(unframed(x)) for x in (p.get(path), p.get(path, own), p.get(path, "Cookie: __Host-shepherdr_session=" + "A" * 43), p.get(path, own, *UPGRADE[:1]), p.post(path), p.post(path, own), p.post(path, own, body=b"[]"),
            p.post(path, own, body=b"x" * 140000), p.get(path, own, method="POST"), p.post(path, own, "Origin: https://other.example"), p.get(path, own, method="DELETE"))] for p in pair]
        differ = [i for i, (a, b) in enumerate(zip(*got)) if a != b and a and b]
        check(f"answers of {path}", not differ, "".join(f"\n  {i} go    {got[0][i]!r:.700}\n  {i} blood {got[1][i]!r:.700}" for i in differ[:2]))
    check("both stop with 0", [p.stop() for p in pair] == [0, 0])
    for words in [[], ["x"], ["devices"], ["devices", "x"], ["revoke"], ["revoke", "x"], ["invite"], ["revoke", devices_id := json.load(open(saved()))["credentials"][-1]["trust_id"]], ["devices"], ["reset"], ["devices"], ["invite"]]:
        a, b = (command(path, *words, name=name) for name, path in (("go", GO), ("blood", BLOOD)))
        plain = lambda c: (c[0], re.sub("[█▀▄ ]+\n?", "", calm(c[1])), re.sub(r"(?m)^[0-9/]{10} [0-9:]{8} ", "", c[2]))
        check(f"access {' '.join(words)[:20]}", plain(a) == plain(b), f"\n  go    {plain(a)}\n  blood {plain(b)}")
    check("nothing thrown in the browser", not first.thrown() and not second.thrown(), str((first.thrown() + second.thrown())[:2])[:500])
finally:
    for p in Program.every: p.stop()
    chromium.stop(); hc("server", "stop"); herdr.terminate(); herdr.wait(10)
print("failed:", failed or "nothing")
sys.exit(bool(failed))
