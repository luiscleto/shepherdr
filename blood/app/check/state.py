#!/usr/bin/env python3
"""Carries a state over: today's Shepherdr writes devices, notifications, 200 tickets, projects and
files; this one opens them, changes them, and today's opens them again.

    unshare --map-root-user --net python3 app/check/state.py GO_PROGRAM BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT CHROMIUM

What both show has to be the same each time, and what nobody changed has to stay as it was, to the
byte. Then today's program makes the same changes to the same state, and the files of both are
compared. The network of its own leads nowhere, so nothing is sent to the made-up browsers.
NEW_FOLDER's path must be short. Uses three ports, `ip` and `openssl`. About a minute.
"""
import base64, hashlib, http.client, json, os, re, shutil, socket, subprocess, sys, time

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
assert [name for _, name in socket.if_nameindex()] == ["lo"], "start it with unshare, as described above"
subprocess.run(["ip", "link", "set", "lo", "up"], check=True)
from tools import *
from signing import *
from browser import Browser

STATE = f"{FOLDER}/one"
PLACES = {"access": f"{STATE}/config/shepherdr", "shared": f"{STATE}/data/shepherdr/shared"}
NOT_YET = "this build of Shepherdr can't do that yet"
POINT = b"\4" + bytes.fromhex("6B17D1F2E12C4247F8BCE6E563A440F277037D812DEB33A0F4A13945D898C2964FE342E2FE1A7F9B8EE7EB4A7C0F9E162BCE33576B315ECECBB6406837BF51F5")
flat = lambda data: base64.urlsafe_b64encode(data).rstrip(b"=").decode()
skipped, own = set(), None


def start(path): return Program(path, "one", PORT, ("-public-origin", f"https://{HOST}", "-vapid-contact", "mailto:nobody@example.invalid"), HOST)
def key(name): return hashlib.md5(name.encode()).hexdigest()


def ask_page(program, path, body=None, method="POST", raw=False):
    """The status and the body of an answer."""
    c = http.client.HTTPConnection("127.0.0.1", PORT, timeout=20)
    c.request("GET" if body is None else method, path, None if body is None else json.dumps(body).encode(), {"Host": HOST, "Origin": f"https://{HOST}", "Content-Type": "application/json", **({"Cookie": own.removeprefix("Cookie: ")} if own else {})})
    with c.getresponse() as r: data = r.read(); c.close(); return r.status, data if raw else data.decode()


def person(program, name, /, **body):
    status, text = ask_page(program, f"/api/tickets/{name}", body)
    return f"{name} {body.get('number', '')}: {status} {text if status >= 300 else ''}"


def command(program, *words, terminal=None):
    """`shepherdr …` from outside Herdr, or as an agent's command in its terminal."""
    if terminal is None:
        done = subprocess.run([program.path, *words], env=environment("one"), cwd=FOLDER, capture_output=True, text=True, timeout=20); code, out = done.returncode, done.stdout + done.stderr
    else:
        base = f"{FOLDER}/{terminal}"
        for end in ["out", "code"]:
            if os.path.exists(f"{base}.{end}"): os.remove(f"{base}.{end}")
        with open(f"{base}.pipe", "w") as f: f.write(f"XDG_RUNTIME_DIR={STATE}/run {program.path} " + " ".join("'" + w + "'" for w in words) + "\n")
        end = time.monotonic() + 20
        while time.monotonic() < end and not (os.path.exists(f"{base}.code") and open(f"{base}.code").read()): time.sleep(0.02)
        code, out = open(f"{base}.code").read().strip(), open(f"{base}.out").read()
    if NOT_YET in out: skipped.add(f"shepherdr {words[0]}"); return None
    return f"{' '.join(words)[:60]}: {code} {out if str(code) != '0' else ''}"


def shown(program):
    """Everything that a person can see of the state."""
    seen, page = {}, program.page("/api/home?tickets=5", own); end = time.monotonic() + 5
    while time.monotonic() < end and not all(any(m.startswith(f'{{"type":"{t}"') for m in page.came) for t in ("tickets", "shared")): time.sleep(0.05)
    time.sleep(0.5); page.close()
    for kind in ["tickets", "shared"]:
        last = [json.loads(m) for m in page.came if m.startswith(f'{{"type":"{kind}"')]
        if not last: skipped.add(f"the list of {kind} on Home"); continue
        seen[kind] = {k: v for k, v in last[-1].items() if k != "epoch"}
    for ticket in seen.get("tickets", {}).get("tickets", []): seen[f"ticket {ticket['number']}"] = ask_page(program, f"/api/tickets/{ticket['number']}")
    for file in json.load(open(f"{PLACES['shared']}/shared.json"))["files"]:
        for path in [f"/api/shared/{file['id']}", f"/api/shared/{file['id']}/thumbnail"]:
            status, data = ask_page(program, path, raw=True); seen[path] = status, hashlib.md5(data).hexdigest()
    shares = [k for k in seen if k.startswith("/api/shared/")]
    if program.path == BLOOD and all(seen[k][0] == 404 for k in shares):
        skipped.add("shared files")
        for k in shares: del seen[k]
    seen["devices"] = re.sub(r'"last_used_at":"[^"]*"', "", ask_page(program, "/api/devices")[1])
    for i in range(3): seen[f"notifications {i}"] = ask_page(program, "/api/notifications/settings/read", {"endpoint": f"https://1.2.3.4/{i}"})
    if seen["notifications 0"][0] == 404:
        skipped.add("notifications")
        for i in range(3): del seen[f"notifications {i}"]
    return seen


def kept():
    """Every file of the state."""
    return {os.path.relpath(f"{at}/{name}", STATE): (os.stat(f"{at}/{name}").st_mode & 0o777, open(f"{at}/{name}", "rb").read()) for place in PLACES.values() for at, _, names in os.walk(place) for name in names if not name.endswith(".lock")}


def differ(a, b, all=True):
    """What two views or two states of the files don't have in common."""
    return [f"{k}:\n      {str(a.get(k))[:700]}\n      {str(b.get(k))[:700]}" for k in sorted({*a, *b} if all else {*a} & {*b}) if a.get(k) != b.get(k)]


def same(what, a, b, all=True):
    found = differ(a, b, all); check(f"{what} ({len(a)} compared)", not found and len(a) > 5, f"{len(found)} differ\n    " + "\n    ".join(found[:4]))


def complaints(since): return [l for l in open(f"{FOLDER}/one.log").read().splitlines()[since:] if re.search(r"level=(WARN|ERROR)", l) and "herdr is not on PATH" not in l]
def lines(): return len(open(f"{FOLDER}/one.log").read().splitlines())


def make(program):
    """The state, by the ways that it comes about."""
    said = []
    open(f"{FOLDER}/picture.png", "wb").write(open(f"{os.path.dirname(os.path.abspath(__file__))}/../../../web/public/icon-192.png", "rb").read()) if os.path.exists(f"{os.path.dirname(os.path.abspath(__file__))}/../../../web/public/icon-192.png") else shutil.copy(f"{os.path.dirname(os.path.abspath(__file__))}/../../../docs/images/home.png", f"{FOLDER}/picture.png")
    for name, text in {"notes <1>.md": "# Notes\n", "list é.txt": "one\n", "empty.txt": "", "data.bin": "\0\1\2"}.items(): open(f"{FOLDER}/{name}", "w").write(text)
    for i in range(3): said.append(command(program, "share", f"{FOLDER}/picture.png", f"{FOLDER}/notes <1>.md", f"{FOLDER}/list é.txt", terminal=["a", "b", None][i]))
    said.append(command(program, "share", "empty.txt", "data.bin"))
    said += [person(program, "waking", on=True), person(program, "assigning", on=True)]
    spaces = [s["key"] for s in shown(program)["tickets"]["spaces"]]
    for name in ["Harbour", "Lantern é <b>", "Empty"]: said.append(person(program, "projects/save", name=name, spaces=spaces[:1] if name != "Empty" else []))
    for i in range(1, 121): said.append(person(program, "new", key=key(f"new {i}"), title=f"Task {i} <{'é' * (i % 7)}>", text="Line\n\n- **a**\n" * (i % 4), to="nobody" if i % 5 else "person"))
    for i in range(40): said.append(command(program, "ticket", "ask", "--title", f"Question {i}?", "--body", "Which one.", *(["--review"] if i % 4 == 0 else ["--option", "A. Day", "--option", "B. Night"]), terminal="ab"[i % 2]))
    for i in range(40): said.append(command(program, "ticket", *(["new", "--title", f"Work {i}", "--for", "me"] if i % 2 else ["ask", "--title", f"Outside {i}?", "--option", "A. Yes", "--option", "B. No"]), terminal="a" if i % 2 else None))
    for n in range(1, 60): said.append(person(program, "comment", key=key(f"comment {n}"), number=n, text=f"Comment {n}\u202e \"x\"\n"))
    for n in range(60, 80): said.append(person(program, "finish" if n % 2 else "drop", number=n))
    for n in range(20, 40): said.append(person(program, "waits-on/add", number=n, ticket=n + 40))
    for n in range(130, 150): said.append(person(program, "answer", key=key(f"answer {n}"), number=n, revision=1, text="A note", **({"answer": "choice", "option": "A. Day"} if (n - 121) % 4 else {"answer": "changes"})))
    said += [person(program, "delete", number=n) for n in (118, 119)]
    for i in range(3): said.append(f"notifications {i}: {ask_page(program, '/api/notifications/settings', {'subscription': {'endpoint': f'https://1.2.3.4/{i}', 'expirationTime': None, 'keys': {'p256dh': flat(POINT), 'auth': flat(bytes(16))}}, 'events': EVENTS | {'blocked': i > 0}})[0]}")
    return [s for s in said if s]


EVENTS = {name: name in ("done", "ticket_for_you", "file_shared") for name in "working blocked error idle done unknown workspace_opened workspace_closed trusted_sign_in_added trusted_sign_in_removed file_shared ticket_for_you ticket_assigned ticket_commented ticket_created ticket_open ticket_started ticket_finished ticket_dropped ticket_stopped ticket_paused".split()}
CHANGED = {1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 20, 21, 45, 61, 122, 123, 124, 125, 126, 127, 162}


def change(program):
    """One of each change, by a person, an agent and somebody outside Herdr. Only tickets of CHANGED."""
    said, before = [], shown(program); projects = {p["name"]: p for p in before["tickets"]["projects"]}; asked = {t["number"]: t for t in before["tickets"]["tickets"]}
    said += [person(program, "comment", key=key("c1"), number=1, text="Later\n\u202e"), person(program, "edit", number=2, title="Another <title>", text=""), person(program, "assign", number=3, to="person"), person(program, "assign", number=4, to="nobody"),
             person(program, "move", number=5, project=projects["Harbour"]["id"]), person(program, "finish", number=6), person(program, "drop", number=7), person(program, "delete", number=8), person(program, "waits-on/add", number=9, ticket=10),
             person(program, "waits-on/remove", number=20, ticket=60), person(program, "comment", key=key("c2"), number=61, text="After it ended")]
    for n, how in {122: {"answer": "choice", "option": "B. Night"}, 121 + 4: {"answer": "approved"}, 126: {"answer": "choice", "option": "A. Day"}}.items(): said.append(person(program, "answer", key=key(f"later {n}"), number=n, revision=1, text="x" * 3000, **how))
    said.append(person(program, "answer", key=key("wrong"), number=123, revision=9, answer="choice", option="A. Day", text=""))
    said.append(person(program, "watchers/remove", number=124, watcher=asked[124]["watchers"][0]["from"]["source"] if asked[124]["watchers"] else "0" * 24))
    said += [person(program, "projects/save", id=projects["Harbour"]["id"], revision=projects["Harbour"]["revision"], name="Harbour two", spaces=projects["Harbour"]["spaces"]), person(program, "projects/delete", id=projects["Empty"]["id"], revision=projects["Empty"]["revision"]),
             person(program, "projects/save", name="New", spaces=[]), person(program, "waking", on=False)]
    said += [person(program, "new", key=key(f"late {i}"), title=f"Late {i}", text="", to="nobody") for i in range(3)]
    said += [command(program, "ticket", "start", "162", terminal="a"), command(program, "ticket", "comment", "162", "Going well", terminal="a"), command(program, "ticket", "pause", "162", terminal="a"), command(program, "ticket", "comment", "10", "From outside"), command(program, "ticket", "ask", "127", "--title", "Asked again?", terminal="a")]
    said.append(command(program, "share", "notes <1>.md"))
    files = json.load(open(f"{PLACES['shared']}/shared.json"))["files"]; gone = next(f["id"] for f in files if f["name"] == "empty.txt")
    status, _ = ask_page(program, "/api/shared/delete", {"ids": [gone]}); said.append(f"delete a file: {status}")
    said.append(f"notifications: {ask_page(program, '/api/notifications/settings', {'endpoint': 'https://1.2.3.4/2'}, method='DELETE')[0]}")
    return said


def plain(files):
    """The files without what differs by itself: times, and the names that are drawn at random."""
    calm = lambda text: re.sub(r"\b[0-9a-f]{16,64}\b", "HEX", re.sub(r"\b1\d{12}\b|\d{4}-\d\d-\d\dT[0-9:.]+Z", "TIME", text))
    return {calm(name): (mode, calm(data.decode(errors="replace")) if name.endswith(".json") else data) for name, (mode, data) in files.items()}


AGENT = """#!/bin/sh
/usr/bin/stty raw -echo; printf '\\033]7501;state=idle:app=claude-code\\007'
while :; do while read -r line; do eval "$line" >"$1.out" 2>&1; echo $? >"$1.code"; done <"$1.pipe"; done &
exec /usr/bin/cat >/dev/null
"""
open(f"{FOLDER}/bin/agent.sh", "w").write(AGENT); os.chmod(f"{FOLDER}/bin/agent.sh", 0o755)
hc("server", "start"); chromium = None
try:
    terminals = []
    for name in "ab":
        os.mkfifo(f"{FOLDER}/{name}.pipe"); terminals.append(ask("terminal.run", cwd=HERDR["HOME"], argv=[f"{FOLDER}/bin/agent.sh", f"{FOLDER}/{name}"], keep=True, no_notify=True, no_parent=True)["address"])
    layout(space("a", "engine", HERDR["HOME"], terminals[0]), space("b", "sails", HERDR["HOME"], terminals[1])); time.sleep(0.5)

    # Today's program makes the state
    go = start(GO); relay(); chromium = Browser(sys.argv[6], f"{FOLDER}/chromium", PORT + 2, f"--host-resolver-rules=MAP {HOST}:443 127.0.0.1:{PORT + 1}, MAP * ~NOTFOUND, EXCLUDE 127.0.0.1", "--ignore-certificate-errors", "--no-sandbox")
    link = re.search(r"https://\S+#trust=\S+", open(f"{FOLDER}/one.log").read())[0]
    for label in ["Desk <1>", "Phone"]:
        tab = chromium.tab(); passkey(tab); trust(tab, link, label); check(f"{label} is trusted", is_home(tab), tab.text()); own = own or cookie(tab)
        link = json.loads(ask_page(go, "/api/devices/invitations", {})[1] or "{}").get("link", link)
    said = make(go); wrong = [s for s in said if re.search(r": (?!200|201|204|0)", s[:90])]
    check(f"the state is made, in {len(said)} steps", not wrong, str(wrong[:5])[:900]); first = shown(go); check("200 tickets or so", 190 <= len(first["tickets"]["tickets"]) <= 210, str(len(first["tickets"]["tickets"])))
    check("today's program stops", go.stop() == 0); before = kept(); print(f"      {len(before)} files, {sum(len(d) for _, d in before.values()) >> 10} KiB")

    # This one opens it, and changes nothing
    since = lines(); blood = start(BLOOD); now = shown(blood); same("this one shows the same", first if not skipped else {k: first[k] for k in now}, now)
    check("without a complaint", not complaints(since), str(complaints(since))[:900]); check("and stops", blood.stop() == 0)
    now = kept(); same("looking changed no file", {k: v for k, v in before.items() if "access.json" not in k}, {k: v for k, v in now.items() if "access.json" not in k})

    # It changes one of everything, and today's opens that
    blood = start(BLOOD); did = change(blood); second = shown(blood); check("this one stops after its changes", blood.stop() == 0); after = kept()
    since = lines(); go = start(GO); same("today's program shows what this one wrote", second, shown(go), all=False)
    check("without a complaint", not complaints(since), str(complaints(since))[:900]); go.stop()
    ticket = lambda name: int(m[1]) if (m := re.search(r"tickets/(\d+)\.json", name)) else None
    untouched = {k: v for k, v in before.items() if ticket(k) and ticket(k) not in CHANGED}; same("the other tickets are the same to the byte", untouched, {k: after.get(k) for k in untouched})
    lost = [k for k in before if k not in after]; check(f"only what was deleted is gone: {len(lost)}", all("tickets/8.json" in k or "empty.txt" in before[k][1].decode(errors="replace") or k.split("/")[-1] in ("empty.txt", ".thumbnail") for k in lost), str(lost))

    # Today's program makes the same changes to the same state
    for name, place in PLACES.items(): shutil.copytree(place, f"{FOLDER}/after-{name}"); shutil.rmtree(place)
    for name, (mode, data) in before.items(): at = f"{STATE}/{name}"; os.makedirs(os.path.dirname(at), 0o700, exist_ok=True); open(at, "wb").write(data); os.chmod(at, mode)
    go = start(GO); todays = change(go); go.stop(); calm = lambda s: re.sub(r"\b[0-9a-f]{24,64}\b", "HEX", s) if s else s
    pairs = [(a, b) for a, b in zip(todays, did) if b and not ("notifications" in skipped and b.startswith("notifications")) and calm(a) != calm(b) and not ("shared files" in skipped and b.startswith("delete a file"))]
    check(f"the same {len(did)} changes got the same answers", not pairs, str(pairs[:3])[:1500])
    left = {} if skipped else plain(kept())
    if skipped: # what this one can't do yet is missing in its files
        a, b = plain(kept()), plain(after); left = {k: v for k, v in a.items() if "/tickets/" in k}; right = {k: v for k, v in b.items() if "/tickets/" in k}
    else: right = plain(after)
    drop = lambda files: {k: v for k, v in files.items() if "access.json" not in k}
    same("and left the same files", drop(left), drop(right))

    # What this one wrote, once more to and fro
    for name, place in PLACES.items(): shutil.rmtree(place); shutil.copytree(f"{FOLDER}/after-{name}", place)
    go = start(GO); said = [person(go, "comment", key=key("again"), number=1, text="Back again"), person(go, "waking", on=True), person(go, "finish", number=9)]; check("today's program goes on with it", all(": 200" in s for s in said), str(said)); third = shown(go); go.stop()
    since = lines(); blood = start(BLOOD); same("and this one shows that", third, shown(blood), all=False); check("without a complaint", not complaints(since), str(complaints(since))[:900]); blood.stop()
    a, b = (subprocess.run([p, "access", "devices"], env=environment("one"), capture_output=True, text=True, timeout=10) for p in (GO, BLOOD)); check("both list the same devices", a.stdout == b.stdout and "Phone" in a.stdout, a.stdout + a.stderr + b.stdout + b.stderr)
finally:
    for p in Program.every: p.stop()
    if chromium: chromium.stop()
    hc("server", "stop")
for what in sorted(skipped): print(f"not joined yet, so not shown here: {what}")
print("failed:", failed or "nothing")
sys.exit(bool(failed or skipped))
