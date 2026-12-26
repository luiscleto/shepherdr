#!/usr/bin/env python3
"""Two tabs of one browser: a passkey check in one must not lead the other to the sign-in screen, and a real end of the
sign-in must. The answers to the last step of a check are held back, so that the gap between the old and the new sign-in is
wide. About half a minute a program, without Herdr.

    other_tab.py GO_OR_BLOOD_PROGRAM - HERDR_CORE NEW_FOLDER PORT CHROMIUM

Uses three ports, and `openssl` from the PATH.
"""
import datetime, sys, os

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *
from browser import Browser
from signing import *

hold, SCREEN, INVITED = [0], "document.body.innerText.includes('Sign in with a passkey')", "document.body.innerText.includes('#trust=')"
relay(late=lambda data: hold[0] if re.match(rb"POST /api/auth/[a-z-]+/finish", data) else 0)
chromium = Browser(sys.argv[6], f"{FOLDER}/chromium", PORT + 2, f"--host-resolver-rules=MAP {HOST}:443 127.0.0.1:{PORT + 1}, MAP * ~NOTFOUND, EXCLUDE 127.0.0.1", "--ignore-certificate-errors")
saved = f"{FOLDER}/one/config/shepherdr/access.json"
start = lambda: Program(GO, "one", PORT, ("-public-origin", f"https://{HOST}"), HOST)
asked = lambda tab, path: tab.js("0") or [e["params"]["response"]["status"] for e in tab.events if e["method"] == "Network.responseReceived" and e["params"]["response"]["url"].endswith(path)]


def aged():
    """Starts it again, as if every passkey had been used ten minutes ago, and opens the pages again."""
    global server
    server.stop(); state = json.load(open(saved)); now = datetime.datetime.now(datetime.timezone.utc); stamp = lambda minutes: (now + datetime.timedelta(minutes=minutes)).strftime("%Y-%m-%dT%H:%M:%SZ")
    for s in state["sessions"]: s["created_at"] = s["fresh_at"] = stamp(-10); s["expires_at"] = stamp(43200 - 10)
    json.dump(state, open(saved, "w")); server = start(); hold[0] = 0
    for t in tabs: t.open(f"https://{HOST}/")
    for t in tabs: assert t.until("document.body.innerText.includes('Home unavailable')"), t.text()


def devices(tab, wait=True):
    """Opens Devices. Settings takes no tap in the moment after something in it has changed."""
    tab.press("Settings"); tab.press("Devices")
    if wait: assert tab.until("document.body.innerText.includes('Trust another device')"), tab.text(); time.sleep(0.8)


def checking(seconds):
    """The first tab asks for the passkey, and its answer is held back. Returns when the old sign-in has ended."""
    devices(tabs[0]); own, hold[0] = cookie(tabs[0]), seconds; tabs[0].press("Trust another device")
    end = time.monotonic() + 5
    while server.get("/api/devices", own).startswith("HTTP/1.1 200") and time.monotonic() < end: time.sleep(0.02)
    time.sleep(0.3); return own


try:
    server = start(); link = re.search(r"https://\S+#trust=\S+", open(f"{FOLDER}/one.log").read())[0]
    tabs = [chromium.tab()]; passkey(tabs[0]); trust(tabs[0], link, "Desk"); assert tabs[0].until("document.body.innerText.includes('Home unavailable')"), tabs[0].text()
    tabs += [chromium.tab(beside=tabs[0]), chromium.tab(beside=tabs[0]), chromium.tab(beside=tabs[0])]; quiet, listing, inviting = tabs[1:]
    invited = tabs[0].js("fetch('/api/devices/invitations', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: '{}'}).then(r => r.json()).then(r => r.link)")
    other = Somebody(server, Passkey(HOST)); other.trust(invited)

    # A check that works, while the others are on Home, open Devices, and invite
    aged(); devices(inviting); checking(1.5); devices(listing, wait=False); inviting.press("Trust another device"); time.sleep(0.2); old = asked(quiet, "/api/devices")
    check("the first tab has its invitation", tabs[0].until(INVITED), tabs[0].text()); hold[0] = 0; time.sleep(1)
    check("the gap was there: another tab was told 401", 401 in old, str(old))
    check("a tab on Home stays signed in", not quiet.js(SCREEN) and asked(quiet, "/api/devices")[-1:] == [200], quiet.text())
    check("a tab that loads Devices gets the list", listing.until("document.body.innerText.includes('Trust another device')") and not listing.js(SCREEN), listing.text())
    check("a tab that invites gets its invitation", inviting.until(INVITED), inviting.text())

    # Real ends, seen by every tab
    def end(what, act, most=1.0):
        for t in tabs: assert not t.js(SCREEN), t.text()
        act(); began = time.monotonic(); took = []
        for t in tabs: t.until(SCREEN, 9); took.append(round(time.monotonic() - began, 2))
        check(f"{what}: the sign-in screen comes on every tab at once ({max(took)} s)", all(t.js(SCREEN) for t in tabs) and max(took) < most, str(took))

    def again():
        tabs[0].press("Sign in with a passkey"); assert tabs[0].until(f"!{SCREEN}"), tabs[0].text(); time.sleep(0.5)
        for t in tabs[1:]: t.open(f"https://{HOST}/")
        for t in tabs: assert t.until("document.body.innerText.includes('Home unavailable')"), t.text()
    aged(); devices(tabs[0]); end("sign out", lambda: tabs[0].press("Sign out")); again()
    other.program = server; other.renew(); mine = next(d["trust_id"] for d in json.loads(other.get("/api/devices").split("\r\n\r\n", 1)[1])["devices"] if d["label"] == "Desk")

    # A check whose answer never comes, and a sign-in that is over
    aged(); checking(25); hold[0] = 0; before = time.monotonic()
    check("a check that hangs doesn't keep the others", all(t.until(SCREEN, 9) for t in tabs[1:]) and time.monotonic() - before < 7, f"{time.monotonic() - before:.1f} s {[t.js(SCREEN) for t in tabs]}")
    passkey(quiet)
    for c in tabs[0].call("WebAuthn.getCredentials", authenticatorId=tabs[0].keys)["credentials"]: quiet.call("WebAuthn.addCredential", authenticatorId=quiet.keys, credential=c)
    before = time.monotonic(); quiet.press("Sign in with a passkey"); entered = quiet.until(f"!{SCREEN}", 9); sent = asked(quiet, "/api/auth/sign-in/finish")
    check(f"nor from signing in ({time.monotonic() - before:.1f} s), and that is sent once", entered and sent == [200] and asked(tabs[0], "/api/auth/reauthenticate/finish")[-1:] != [401], f"{sent} {quiet.text()}")
    for t in tabs: t.open(f"https://{HOST}/")
    for t in tabs: assert t.until("document.body.innerText.includes('Home unavailable')"), t.text()
    other.program = server; other.renew()
    end("revoked from another device", lambda: other.post("/api/devices/revoke", body=json.dumps({"trust_id": mine}).encode()))

    # A browser without locks: as before
    link = re.search(r'https://[^"]+#trust=[^"]+', other.post("/api/devices/invitations"))[0]; tabs = [chromium.tab()]; passkey(tabs[0])
    tabs[0].call("Page.addScriptToEvaluateOnNewDocument", source="Object.defineProperty(navigator, 'locks', {value: undefined})")
    trust(tabs[0], link, "Without locks"); assert tabs[0].until("document.body.innerText.includes('Home unavailable')"), tabs[0].text(); aged(); devices(tabs[0]); tabs[0].press("Trust another device")
    check("without locks a check works in its own tab", tabs[0].until(INVITED) and tabs[0].js("navigator.locks === undefined"), tabs[0].text())
    check("nothing thrown in the browser", not any(t.thrown() for t in tabs + [quiet, listing, inviting]))
finally:
    for p in Program.every: p.stop()
    chromium.stop()
print("failed:", ", ".join(failed) or "nothing")
sys.exit(bool(failed))
