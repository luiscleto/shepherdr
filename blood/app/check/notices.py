#!/usr/bin/env python3
"""Notifications in today's Shepherdr and in this one, on one Herdr Core and with a push server of
their own: the page's requests, what is sent, Settings in a real browser, sign-in and the commands.

    unshare --map-root-user --net --mount python3 app/check/notices.py GO_PROGRAM BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT CHROMIUM HERDR

It has a network of its own that leads nowhere, in which push.example is this machine. So the
programs run unchanged and no real push service is ever asked. NEW_FOLDER's path must be short.
Needs `ip`, `mount` and `openssl` on the PATH. About a minute.
"""
import base64, hashlib, hmac, json, os, re, shutil, socket, ssl, subprocess, sys, threading, time

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *
ask_core = ask
from browser import Browser
from signing import *
from stand_in import Agent, until

assert [name for _, name in socket.if_nameindex()] == ["lo"], "start it with unshare, as described above"
PLACE, NAME = "1.2.3.4", "push.example"


def run_tool(*words): subprocess.run(words, check=True, capture_output=True)


def own_world():
    """Names, certificates and an address that are only seen in here."""
    run_tool("ip", "link", "set", "lo", "up"); run_tool("ip", "address", "add", f"{PLACE}/32", "dev", "lo")
    make = lambda name, who, *more: run_tool("openssl", "req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:P-256", "-nodes", "-days", "2", "-subj", f"/CN={who}", "-keyout", f"{FOLDER}/{name}-key", "-out", f"{FOLDER}/{name}-cert", *more)
    make("authority", "authority"); make("push", NAME, "-CA", f"{FOLDER}/authority-cert", "-CAkey", f"{FOLDER}/authority-key", "-addext", f"subjectAltName=DNS:{NAME}", "-addext", "basicConstraints=critical,CA:FALSE")
    for path, text in {"/etc/hosts": f"127.0.0.1 localhost\n{PLACE} {NAME}\n127.0.0.1 inside.example\n", "/etc/nsswitch.conf": "hosts: files\n", "/etc/resolv.conf": "", "/etc/ssl/certs/ca-certificates.crt": open(f"{FOLDER}/authority-cert").read()}.items():
        own = f"{FOLDER}/{os.path.basename(path)}"; open(own, "w").write(text); run_tool("mount", "--bind", own, os.path.realpath(path))


# The browser's keys, and opening a message with them (RFC 8291). The curve is P-256.
P, N, GX, GY = 2**256 - 2**224 + 2**192 + 2**96 - 1, 0xFFFFFFFF00000000FFFFFFFFFFFFFFFFBCE6FAADA7179E84F3B9CAC2FC632551, 0x6B17D1F2E12C4247F8BCE6E563A440F277037D812DEB33A0F4A13945D898C296, 0x4FE342E2FE1A7F9B8EE7EB4A7C0F9E162BCE33576B315ECECBB6406837BF51F5


def add(a, b):
    if a is None or b is None: return a or b
    if a[0] == b[0] and (a[1] + b[1]) % P == 0: return None
    m = (3 * a[0] * a[0] - 3) * pow(2 * a[1], -1, P) if a == b else (b[1] - a[1]) * pow(b[0] - a[0], -1, P)
    x = (m * m - a[0] - b[0]) % P
    return x, (m * (a[0] - x) - a[1]) % P


def times(n, a):
    out = None
    while n: out, a, n = add(out, a) if n & 1 else out, add(a, a), n >> 1
    return out


wide = lambda n: n.to_bytes(32, "big")
flat = lambda data: base64.urlsafe_b64encode(data).rstrip(b"=").decode()
SECRET, AUTH = int.from_bytes(os.urandom(32), "big") % N, os.urandom(16)
PUBLIC = b"\x04" + b"".join(map(wide, times(SECRET, (GX, GY))))
KEYS = {"p256dh": flat(PUBLIC), "auth": flat(AUTH)}


def opened(body):
    mac = lambda key, data: hmac.new(key, data, hashlib.sha256).digest()
    salt, theirs, sealed = body[:16], body[21:86], body[86:]
    shared = wide(times(SECRET, (int.from_bytes(theirs[1:33], "big"), int.from_bytes(theirs[33:], "big")))[0])
    key = mac(salt, mac(mac(AUTH, shared), b"WebPush: info\0" + PUBLIC + theirs + b"\1"))
    # AES-GCM without looking at its seal: `push/check` compares that.
    r = subprocess.run(["openssl", "enc", "-d", "-aes-128-ctr", "-K", mac(key, b"Content-Encoding: aes128gcm\0\1")[:16].hex(), "-iv", (mac(key, b"Content-Encoding: nonce\0\1")[:12] + b"\0\0\0\2").hex()], input=sealed[:-16], capture_output=True, check=True)
    return json.loads(r.stdout.rstrip(b"\0")[:-1])


got = {}    # by the endpoint's path


def push_server():
    context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER); context.load_cert_chain(f"{FOLDER}/push-cert", f"{FOLDER}/push-key")
    listener = socket.create_server((PLACE, 443))

    def serve(raw):
        try:
            with context.wrap_socket(raw, server_side=True) as s, s.makefile("rb") as f:
                path, size = f.readline().split()[1].decode(), 0
                while (line := f.readline()) not in (b"\r\n", b""):
                    if line.lower().startswith(b"content-length:"): size = int(line[15:])
                message = opened(f.read(size)); got.setdefault(path, []).append(message)
                s.sendall(b"HTTP/1.1 201 Created\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
        except OSError: pass

    def accept():
        while True: threading.Thread(target=serve, args=(listener.accept()[0],), daemon=True).start()
    threading.Thread(target=accept, daemon=True).start()


def soon(look, seconds=8):
    end = time.monotonic() + seconds
    while time.monotonic() < end and not look(): time.sleep(0.05)
    return look()


subscription = lambda path, **more: {"endpoint": f"https://{NAME}{path}", "expirationTime": None, "keys": KEYS, **more}
ask = lambda **more: json.dumps(more).encode()
stored = lambda name: json.load(open(f"{FOLDER}/{name}/config/shepherdr/notifications.json"))
calm = lambda text: re.sub(r'(?<="public_key":")[^"]*|\d{4}-\d\d-\d\dT[0-9:.]+(Z|[+-]\d\d:\d\d)?|\d{4}/\d\d/\d\d \d\d:\d\d:\d\d|go/config|blood/config|(?<=127.0.0.1:)\d+', "-", text)
logs = lambda name: calm("".join(l for l in open(f"{FOLDER}/{name}.log") if "otification" in l))
SETTINGS = "/api/notifications/settings"
CONTACT = ["-vapid-contact", "mailto:person@push.example"]
# What the page may use in a browser that can't reach a push service: a subscription at ours.
STUB = """(() => {
  const KEYS = %s, name = "own-subscription";
  const made = () => { const endpoint = localStorage.getItem(name); return endpoint && { endpoint, toJSON: () => ({ endpoint, expirationTime: null, keys: KEYS }), unsubscribe: async () => (localStorage.removeItem(name), true) }; };
  PushManager.prototype.subscribe = async (o) => { window.subscribedWith = o.applicationServerKey.byteLength + " " + o.userVisibleOnly; localStorage.setItem(name, "https://%s/" + location.port + "-" + innerWidth); return made(); };
  PushManager.prototype.getSubscription = async () => made() || null;
  Notification.requestPermission = () => new Promise((done) => { window.allow = () => done(Notification.permission); });
})()""" % (json.dumps(KEYS), NAME)


def browse(chromium, server, phone):
    """Turns notifications on in a browser, changes a choice and shows a message."""
    what, path = "phone" if phone else "computer", f"/{server.port}-{390 if phone else 1280}"
    tab = chromium.tab(phone=phone); context = tab.call("Target.getTargetInfo")["targetInfo"]["browserContextId"]
    allow = lambda setting: chromium.main.call("Browser.setPermission", permission={"name": "notifications"}, setting=setting, origin=server.origin, browserContextId=context)
    allow("prompt"); tab.call("Page.addScriptToEvaluateOnNewDocument", source=STUB); tab.open(server.origin + "/")
    check(f"{what}: the invitation shows", tab.until("!!document.querySelector('[aria-label=\"Notifications invitation\"]')"), tab.text()); tab.shot(f"{FOLDER}/{what}-invitation.png")
    tab.press("Turn on notifications"); check(f"{what}: permission is asked after the tap", tab.until("!!window.allow")); allow("granted"); tab.js("window.allow()")
    on = soon(lambda: [s for s in stored(server.name)["subscriptions"] or [] if s["endpoint"].endswith(path)])
    check(f"{what}: this browser is saved", bool(on) and tab.js("window.subscribedWith") == "65 true", tab.text())
    tab.until("!!document.querySelector('.settings, [role=dialog]')"); time.sleep(0.3)
    if not tab.js("!!document.querySelector('input[name=working]')?.offsetParent"): tab.press("Settings"); tab.press("Notifications")
    check(f"{what}: the choices show", tab.until("!!document.querySelector('input[name=working]')?.offsetParent"), tab.text()); tab.shot(f"{FOLDER}/{what}-settings.png")
    tab.js("document.querySelector('input[name=working]').click()"); tab.press("Save")
    check(f"{what}: a choice is saved", bool(soon(lambda: [s for s in stored(server.name)["subscriptions"] if s["endpoint"].endswith(path) and s["events"]["working"]])), tab.text())
    before = len(got.get(path, [])); tell(agent, "status working"); time.sleep(0.8); tell(agent, "status blocked")
    check(f"{what}: both changes are sent", soon(lambda: [m["status"] for m in got.get(path, [])[before:]] == ["working", "blocked"]), str(got.get(path)))
    # Handed to the service worker as the browser would, which gets it from the push service.
    tab.call("ServiceWorker.enable"); tab.until("navigator.serviceWorker.ready.then(() => true)"); tab.js("1")
    number = next(v["registrationId"] for e in tab.events if e["method"] == "ServiceWorker.workerVersionUpdated" for v in e["params"]["versions"])
    tab.call("ServiceWorker.deliverPushMessage", origin=server.origin, registrationId=number, data=json.dumps(got[path][-1]))
    shown = "navigator.serviceWorker.ready.then((r) => r.getNotifications()).then((all) => all.map((n) => [n.title, n.body, n.data.destination]))"
    check(f"{what}: the notice says what happened", tab.until(f"{shown}.then((all) => all.length === 1)") and tab.js(shown) == [["Agent is blocked", "lantern", got[path][-1]["destination"]]], str(tab.js(shown)))
    tab.press("Turn off notifications")
    check(f"{what}: turned off, nothing is kept", soon(lambda: not [s for s in stored(server.name)["subscriptions"] or [] if s["endpoint"].endswith(path)]) and tab.until("!localStorage.getItem('own-subscription')"), tab.text())
    check(f"{what}: nothing thrown", not tab.thrown(), str(tab.thrown()[:1])[:500])


def tickets_and_tui(names):
    """What agents do to tickets, in both Herdrs, and what the Herdr TUI itself shows"""
    chosen = {f"ticket_{w}": True for w in ["for_you", "assigned", "commented", "created", "open", "started", "paused", "finished", "dropped", "stopped"]}
    everything = {**chosen, "working": True, "blocked": True, "done": True, "idle": True, "workspace_opened": True, "workspace_closed": True}
    pane = tui("workspace.create", cwd=HERDR["HOME"], label="harbour", focus=False)["root_pane"]["pane_id"]
    status = lambda word: (tui("pane.report_agent", pane_id=pane, source="check", agent="claude", state=word), time.sleep(1))
    status("idle"); agents = {name: [Agent(name, path, "core", False), Agent(name, path, "tui", True)] for name, path, _ in names}
    start = lambda: [Program(path, name, port, ("-no-sign-in", *CONTACT)) for name, path, port in names]
    # Only the side's own name differs, in its agents' spaces.
    told = lambda name: [{k: v.replace(f"{name} ", "") if type(v) is str else v for k, v in m.items()} for m in got.get("/t-" + name, [])]
    pair = start()
    for p in pair: p.post(SETTINGS, body=ask(subscription=subscription("/t-" + p.name), events=everything))
    time.sleep(1.5); got.clear()
    for word in ["blocked", "working", "idle"]: status(word)
    other = tui("workspace.create", cwd=HERDR["HOME"], label="quay", focus=False)["workspace"]["workspace_id"]; time.sleep(1); tui("workspace.close", workspace_id=other); time.sleep(1)
    check("the Herdr TUI: the same messages", until(lambda: len(told("go")) >= 5 and told("go") == told("blood")) and {m["herdr"] for m in told("blood")} == {"tui"}, f"\n  go    {told('go')}\n  blood {told('blood')}")
    got.clear()
    for p in pair:
        core, inside = agents[p.name]
        for agent, words in [(core, "ask --title Which --option 'A. Day' --option 'B. Night'"), (inside, "new --title Yours --for you"), (core, "new --title Free"), (inside, "comment 3 'Not told in the message'"), (inside, "comment 3 'Within a minute'"),
                (inside, "new --title Mine --for me"), (inside, "start 4"), (inside, "pause 4"), (core, "new --title Done --for me"), (core, "finish 5"), (inside, "new --title Gone"), (inside, "drop 6"), (core, "ask --title Look --review")]:
            agent.ticket(words); time.sleep(0.1)
        for path, body in [("comment", {"number": 3, "text": "From the person"}), ("answer", {"number": 1, "revision": 1, "answer": "choice", "option": "A. Day", "send_offered": True})]:
            said = p.post("/api/tickets/" + path, body=json.dumps(body).encode()); check(f"{p.name}: the person's {path}", said.startswith("HTTP/1.1 200"), said)
        time.sleep(1)
    kinds = [m.get("ticket_kind") for m in told("blood")]
    check("tickets: the same messages", until(lambda: told("go") == told("blood")) and len(kinds) == 13 - 2, f"\n  go    {told('go')}\n  blood {told('blood')}")
    check("tickets: every kind that can come so", set(kinds) == {"for_you", "assigned", "created", "commented", "started", "finished", "dropped"}, str(kinds))
    check("tickets: nothing that was written is in them", not any(w in json.dumps(got) for w in ["Which", "Yours", "Not told", "From the person"]), str(told("blood")))
    check("tickets: both stop with 0", [p.stop() for p in pair] == [0, 0])

    # A ticket that has woken its agent ten times, so that the next change stops that
    for name, _, _ in names:
        path = f"{FOLDER}/{name}/data/shepherdr/shared/tickets/7.json"; t = json.load(open(path)); at = t["trail"][-1]["at"]
        t["trail"] += [{"at": at, "who": {"kind": "shepherdr"}, "what": "woke", "whom": {"kind": "terminal", "terminal": t["watchers"][0]["terminal"]}} for _ in range(10)]
        text = json.dumps(t, indent=2, ensure_ascii=False) + "\n"; open(path, "w").write(text)
    pair = start(); time.sleep(1.5); got.clear()
    for p in pair: agents[p.name][1].ticket("comment 7 'One more'")
    check("tickets: the stop after too many wakes", until(lambda: any(m.get("ticket_kind") == "stopped" for m in told("go")) and told("go") == told("blood"), 20), f"\n  go    {told('go')}\n  blood {told('blood')}\n  {open(path).read()[-900:]}")
    for p in pair:
        body = ask(endpoint=f"https://{NAME}/t-{p.name}"); p.get(SETTINGS, "Content-Type: application/json", f"Content-Length: {len(body)}", method="DELETE", body=body); p.stop()


own_world(); push_server(); chromium = herdr = None
try:
    hc("server", "start"); home = HERDR["HOME"]; work = f"{home}/lantern"; os.makedirs(work)
    agent = run(work, "agent.sh", "claude-code", "working", "Paint"); layout(space("a", "lantern", work, agent))

    # The page's requests, without sign-in
    names = [("go", GO, PORT), ("blood", BLOOD, PORT + 1)]
    pair = [Program(path, name, port, ("-no-sign-in",)) for name, path, port in names]
    check("not set up", len({calm(p.post("/api/notifications/config")) for p in pair}) == 1 and '"setup":false' in pair[1].post("/api/notifications/config"))
    for p in pair: p.stop()
    pair = [Program(path, name, port, ("-no-sign-in", *CONTACT)) for name, path, port in names]
    events = {"blocked": True, "done": True, "idle": True, "workspace_opened": True, "workspace_closed": True, "file_shared": True}
    good = ask(subscription=subscription("/same"), events=events)
    requests = [("config", "/api/notifications/config", b"{}")] + [(f"config with {b[:20]!r}", "/api/notifications/config", b) for b in [b"", b"[]", b"null", b'{"a":1}', b"{} {}", b"{}x", b" {}\n", b"{" + b" " * 17000 + b"}"]]
    about = lambda endpoint: ask(endpoint=endpoint)
    places = ["", "x", f"http://{NAME}/a", "https://127.0.0.1/a", "https://inside.example/a", "https://nowhere.example/a", f"https://{NAME}:80/a", f"https://u@{NAME}/a", f"https://{NAME}/{'a' * 5000}"]
    requests += [(f"look at {e[:40]!r}", SETTINGS + "/read", about(e)) for e in [f"https://{NAME}/same", *places]]
    requests += [("save", SETTINGS, good), ("look again", SETTINGS + "/read", about(f"https://{NAME}/same"))]
    requests += [(f"save {e[:40]!r}", SETTINGS, ask(subscription={**subscription(""), "endpoint": e}, events=events)) for e in places]
    requests += [(f"save with {w}", SETTINGS, b) for w, b in {"no events": ask(subscription=subscription("/b")), "a strange event": ask(subscription=subscription("/b"), events={"x": True}), "bad keys": ask(subscription=subscription("/b", keys={"p256dh": "AA", "auth": "AA"}), events=events), "more": ask(subscription=subscription("/b", more=1), events=events), "text": b"x", "too much": good + b" " * 17000}.items()]
    for what, path, body in requests:
        a, b = (calm(p.post(path, body=body)) for p in pair); check(f"request: {what}", a == b, f"\n  go    {a!r:.600}\n  blood {b!r:.600}")
    for kind in ["text/plain", "application/json; charset=utf-8", "Application/JSON", "application/jsonx", None]:
        a, b = (calm(p.get("/api/notifications/config", *([f"Content-Type: {kind}"] if kind else []), "Content-Length: 2", method="POST", body=b"{}")) for p in pair); check(f"request of kind {kind}", a == b, f"\n  go    {a!r:.600}\n  blood {b!r:.600}")
    for method, path in [("GET", SETTINGS), ("GET", "/api/notifications/config"), ("PUT", SETTINGS), ("DELETE", SETTINGS + "/read"), ("DELETE", SETTINGS)]:
        body = about(f"https://{NAME}/other"); a, b = (calm(p.get(path, "Content-Type: application/json", f"Content-Length: {len(body)}", method=method, body=body)) for p in pair); check(f"{method} {path}", a == b, f"\n  go    {a!r:.600}\n  blood {b!r:.600}")
    a, b = (p.post(SETTINGS, "Origin: https://other.example", body=good)[:12] for p in pair); check("another site can't", a == b == "HTTP/1.1 403", f"{a} {b}")

    # What is sent for the same changes
    for p in pair: p.post(SETTINGS, body=ask(subscription=subscription("/" + p.name), events=events)); p.get(SETTINGS, "Content-Type: application/json", f"Content-Length: {len(about(f'https://{NAME}/same'))}", method="DELETE", body=about(f"https://{NAME}/same"))
    time.sleep(1.5); got.clear()
    for word in ["status blocked", "status done", "status working", "status idle"]: tell(agent, word); time.sleep(0.8)
    second = run(work, "lines.sh", "3"); layout(space("a", "lantern", work, agent), space("b", "engine", work, second)); time.sleep(0.8); layout(space("a", "lantern", work, agent)); time.sleep(0.8)
    soon(lambda: len(got.get("/go", [])) >= 5 and len(got.get("/go", [])) == len(got.get("/blood", [])))
    check("the same messages", got.get("/go") == got.get("/blood") and len(got.get("/go", [])) >= 5, f"\n  go    {got.get('/go')}\n  blood {got.get('/blood')}")

    # A file from a terminal, and one from outside
    got.clear(); open(f"{work}/a.txt", "w").write("a")
    for p in pair:
        sending = f"{p.path} share -socket {FOLDER}/{p.name}/run/shepherdr/share.sock {work}/a.txt"
        ask_core("terminal.run", cwd=work, argv=["/bin/sh", "-c", f"/usr/bin/sleep 1; {sending}; exec /usr/bin/sleep 60"], keep=True, no_notify=True, no_parent=True)
    time.sleep(2.5)
    for p in pair: subprocess.run([p.path, "share", f"{work}/a.txt"], env=environment(p.name), stdout=subprocess.DEVNULL, timeout=20)
    soon(lambda: all(len(got.get(f"/{p.name}", [])) == 2 for p in pair))
    a, b = (re.sub(r"[0-9a-f]{24}", "-", json.dumps(got.get(f"/{p.name}"))) for p in pair); check("the same messages about files", a == b and a.count('"file_shared"') == 2, f"\n  go    {a}\n  blood {b}")
    check("both stop with 0", [p.stop() for p in pair] == [0, 0])

    herdr = start_tui(sys.argv[7]); tickets_and_tui(names)
    # Only the Herdr Core matters from here on.
    herdr.terminate(); herdr.wait(); layout(space("a", "lantern", work, agent))

    # Settings in a browser, on this program
    chromium = Browser(sys.argv[6], f"{FOLDER}/chromium", PORT + 2, f"--host-resolver-rules=MAP {HOST}:443 127.0.0.1:{PORT + 1}, MAP * ~NOTFOUND, EXCLUDE 127.0.0.1", "--ignore-certificate-errors", "--no-sandbox")
    server = Program(BLOOD, "blood", PORT + 1, ("-no-sign-in",)); tell(agent, "status idle")
    check("still set up without a contact", '"setup":true' in server.post("/api/notifications/config"))
    browse(chromium, server, phone=False); browse(chromium, server, phone=True); server.stop()

    # A file that can't be used, and the command that starts over
    for name, path, port in names:
        open(f"{FOLDER}/{name}/config/shepherdr/notifications.json", "w").write("{"); open(f"{FOLDER}/{name}.log", "w").close(); p = Program(path, name, port, ("-no-sign-in",))
        got[name] = calm(p.post("/api/notifications/config")) + calm(p.post(SETTINGS, body=good)) + calm(p.post(SETTINGS + "/read", body=about(f"https://{NAME}/same"))) + logs(name); p.stop()
    check("a broken file", got["go"] == got["blood"] and "503" in got["blood"], f"\n  go    {got['go']!r}\n  blood {got['blood']!r}")

    def said(name, path, *words):
        r = subprocess.run([path, *words], env=environment(name), capture_output=True, text=True, timeout=20)
        return r.returncode, calm(re.sub(r"(?<=\")[0-9A-Za-z_-]{20,}(?=\")", "-", r.stdout)), calm(r.stderr)
    commands = lambda *words: [said(name, path, *words) for name, path, _ in names]
    for words in [["-vapid-contact", "x"], ["-vapid-contact", ""], ["-vapid-contact", "http://a.example"], ["-reset-notifications", "-vapid-contact", "x"], ["-reset-notifications"], ["-reset-notifications", "x"]]:
        a, b = commands(*words); check(" ".join(words), a == b, f"\n  go    {a}\n  blood {b}")
    check("nothing is left of it", [os.path.exists(f"{FOLDER}/{name}/config/shepherdr/notifications.json") for name in ("go", "blood")] in ([False, False], [True, True]))

    # With sign-in: a desk and a phone, each with notifications of its own
    relay(); server = Program(BLOOD, "one", PORT, ("-public-origin", f"https://{HOST}", *CONTACT), HOST)
    # The relay leads to PORT. The browser's name for it leads to the relay at PORT + 1.
    link = lambda: re.search(r"https://\S+#trust=\S+", open(f"{FOLDER}/one.log").read())[0]
    desk = chromium.tab(); passkey(desk); trust(desk, link(), "Desk"); check("a desk is trusted", desk.until("document.body.innerText.includes('lantern')"), desk.text())
    everything = {"blocked": True, "trusted_sign_in_added": True, "trusted_sign_in_removed": True}
    save = lambda path, own: server.post(SETTINGS, own, body=ask(subscription=subscription(path), events=everything))
    check("nobody saves without a sign-in", server.post(SETTINGS, body=good).startswith("HTTP/1.1 401")); check("the desk saves", save("/desk", cookie(desk)).startswith("HTTP/1.1 200"), save("/desk", cookie(desk)))
    script = re.search(r"const script = `(.*?)`", open(f"{PROGRAMS}/../go/internal/oracle/passkeys/main.go").read(), re.S)[1]
    phones = []
    for label in ["Phone", "Pad"]:
        invited = desk.js(script + "post('/api/devices/invitations', {}).then(r => r.link)"); tab = chromium.tab(phone=True); passkey(tab); trust(tab, invited, label); tab.until("document.body.innerText.includes('lantern')"); phones.append(tab)
        check(f"the desk hears of {label}", bool(soon(lambda: [m for m in got.get("/desk", []) if m["kind"] == "trusted_sign_in_added" and m.get("trust_label") == label])), str(got.get("/desk")))
        save(f"/{label}", cookie(tab))
    look = lambda path, own: server.post(SETTINGS + "/read", own, body=about(f"https://{NAME}{path}"))
    check("a device doesn't see another's", '"enabled":false' in look("/desk", cookie(phones[0])) and '"enabled":true' in look("/desk", cookie(desk)))
    who = {d["label"]: d["trust_id"] for d in desk.js("fetch('/api/devices').then(r => r.json())")["devices"]}; old = cookie(phones[0])
    answer = desk.js(script + f"oracleSignIn('/api/auth/reauthenticate').then(() => post('/api/devices/revoke', {{trust_id: '{who['Phone']}'}})).then(JSON.stringify)")
    check("the others hear that the phone is gone", all(soon(lambda: [m for m in got.get(p, []) if m["kind"] == "trusted_sign_in_removed" and m.get("trust_label") == "Phone"]) for p in ("/desk", "/Pad")), f"{answer} {got}")
    check("the phone doesn't, and nothing of it is kept", not [m for m in got.get("/Phone", []) if m["kind"] == "trusted_sign_in_removed"] and [s["endpoint"][-4:] for s in stored("one")["subscriptions"]] == ["desk", "/Pad"], str(stored("one")["subscriptions"]))
    before = len(got.get("/Phone", [])); tell(agent, "status working"); time.sleep(0.8); tell(agent, "status blocked"); check("the desk hears of the agent", bool(soon(lambda: [m for m in got["/desk"] if m["kind"] == "status"]))); time.sleep(0.5)
    check("the phone hears nothing more", len(got.get("/Phone", [])) == before and save("/Phone", old).startswith("HTTP/1.1 401")); server.stop()

    # The commands, on copies of that
    for name in ("go", "blood"): shutil.rmtree(f"{FOLDER}/{name}/config"); shutil.copytree(f"{FOLDER}/one/config", f"{FOLDER}/{name}/config")
    for words, left in [(["access", "devices"], 2), (["access", "revoke"], 2), (["access", "revoke", "x"], 2), (["access", "revoke", who["Pad"]], 1), (["access", "reset"], 0)]:
        kept, heard = [], []
        for name, path, _ in names:
            got.clear(); result = said(name, path, *words); kept.append((result, [s["endpoint"] for s in stored(name)["subscriptions"] or []])); heard.append(dict(got))
        check(" ".join(words[:2]), kept[0] == kept[1] and heard[0] == heard[1] and len(kept[1][1]) == left and bool(heard[1]) == (left == 1), f"\n  go    {kept[0]} {heard[0]}\n  blood {kept[1]} {heard[1]}")
finally:
    for p in Program.every: p.stop()
    if chromium: chromium.stop()
    if herdr: herdr.terminate(); herdr.wait()
    hc("server", "stop")
print("failed:", failed or "nothing")
sys.exit(bool(failed))
