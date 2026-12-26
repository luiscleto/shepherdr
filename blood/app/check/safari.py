#!/usr/bin/env python3
"""A short way through the page in Safari, or in any browser with a WebDriver: Home, a terminal of each
Herdr with typing, Reader, and the other screens. Each step leaves a picture in NEW_FOLDER.

    safari.py DRIVER BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT HERDR

DRIVER is /usr/bin/safaridriver on a Mac, after `sudo safaridriver --enable`, or chromedriver, with
CHROMIUM as the browser's path. Uses two ports. NEW_FOLDER's path must be short. About 20 seconds.
"""
import http.client, os, shutil, sys, traceback

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *

DRIVER, SAFARI = sys.argv[1], sys.argv[1].endswith("safaridriver")
HERDR_TUI = shutil.copy(sys.argv[6], f"{FOLDER}/bin/herdr")
WORDS, ENTER = "typed in the browser", "\ue007"


def driver(method, path, body=None):
    c = http.client.HTTPConnection("127.0.0.1", PORT + 1, timeout=60)
    c.request(method, path, None if body is None else json.dumps(body), {"Content-Type": "application/json"}); value = json.loads(c.getresponse().read())["value"]; c.close()
    if isinstance(value, dict) and "error" in value: raise RuntimeError(f"{path}: {value['error']}: {value.get('message', '')[:300]}")
    return value


def js(text, *given): return driver("POST", f"{session}/execute/sync", {"script": text, "args": list(given)})
def text(): return js("return document.body ? document.body.innerText : ''")
def picture(name): open(f"{FOLDER}/{name}.png", "wb").write(base64.b64decode(driver("GET", f"{session}/screenshot")))


def until(what, look, seconds=15):
    end, good = time.monotonic() + seconds, False
    while not good and time.monotonic() < end: good = look(); time.sleep(0.05)
    check(what, good, "" if good else f"it shows {text()[:700]!r}")
    return good


def shows(words): return lambda: words in text()
def on_screen(words): return lambda: words in js("return [...document.querySelectorAll('.bt-content')].map(e => e.textContent).join('\\n')")
def to(place): js("location.hash = arguments[0]", place)


def click(place):
    """Presses the mouse in the middle of an element, as a person does."""
    x, y = js("const r = document.querySelector(arguments[0]).getBoundingClientRect(); return [Math.round(r.x + r.width / 2), Math.round(r.y + r.height / 2)]", place)
    driver("POST", f"{session}/actions", {"actions": [{"type": "pointer", "id": "mouse", "parameters": {"pointerType": "mouse"}, "actions": [{"type": "pointerMove", "duration": 0, "x": x, "y": y}, {"type": "pointerDown", "button": 0}, {"type": "pointerUp", "button": 0}]}]})


def type_keys(keys):
    """Strikes keys. They go to what has the focus: no element is named."""
    driver("POST", f"{session}/actions", {"actions": [{"type": "key", "id": "keys", "actions": [{"type": t, "value": k} for k in keys for t in ("keyDown", "keyUp")]}]})


def terminal(name, herdr, pane, terminal=""):
    to(f"#terminal={pane}&herdr={herdr}" + (f"&id={terminal}" if terminal else ""))
    if not until(f"{name}: this page controls the terminal", lambda: "Controlling" in text() and js("return !!document.querySelector('.bt-content')")): return picture(f"{name}-failed")
    until(f"{name}: its text is there", on_screen("line 005"))
    # Not through the terminal's text box, which nobody sees: Safari's driver refuses to type into it.
    js("document.activeElement?.blur()"); click(".bt-pane")
    until(f"{name}: a click gives it the keyboard", lambda: js("return document.hasFocus() && !!document.activeElement?.matches('.bt-typing')"))
    type_keys(WORDS + ENTER)
    until(f"{name}: what is typed comes back", lambda: js("return [...document.querySelectorAll('.bt-content')].map(e => e.textContent).join('\\n')").count(WORDS) > 1)
    picture(name)


hc("server", "start"); herdr = start_tui(HERDR_TUI); web = session = None; log = open(f"{FOLDER}/driver.log", "w")
try:
    work = HERDR["HOME"]; lines = run(work, "lines.sh", "5"); layout(space("one", "Engine", work, lines))
    pane = tui("workspace.create", cwd=work, label="Lantern", focus=False)["root_pane"]["pane_id"]; tui("pane.send_text", pane_id=pane, text=f"clear; exec {PROGRAMS}/lines.sh 5\n")
    program = Program(BLOOD, "blood", PORT, ("-no-sign-in", "-log-level", "debug"))
    # Safari's driver talks to the person's own Safari, so it keeps the environment that it has.
    web = subprocess.Popen([DRIVER, *(["-p", str(PORT + 1)] if SAFARI else [f"--port={PORT + 1}", "--verbose"])], stdin=subprocess.DEVNULL, stdout=log, stderr=log, env=os.environ if SAFARI else environment("web"))
    for _ in range(200):
        try: driver("GET", "/status"); break
        except OSError: time.sleep(0.05)
    wanted = {"browserName": "safari"} if SAFARI else {"browserName": "chrome", "goog:chromeOptions": {"binary": os.environ["CHROMIUM"], "args": ["--headless=new", "--disable-gpu", "--disable-dev-shm-usage"]}}
    got = driver("POST", "/session", {"capabilities": {"alwaysMatch": wanted}}); session = f"/session/{got['sessionId']}"
    print("      ", got["capabilities"].get("browserName"), got["capabilities"].get("browserVersion"))
    driver("POST", f"{session}/window/rect", {"width": 1200, "height": 850})
    driver("POST", f"{session}/url", {"url": program.origin + "/"})
    until("Home shows Herdr Core's space", shows("Engine")); picture("home")
    js("window.wrong = []; addEventListener('error', e => wrong.push(String(e.message))); addEventListener('unhandledrejection', e => wrong.push(String(e.reason)))")
    terminal("core", "core", lines)
    to(""); until("back on Home", shows("Engine"))
    terminal("tui", "tui", pane)
    to(""); js("[...document.querySelectorAll('button, a')].find(e => (e.getAttribute('aria-label') || e.innerText).trim() === 'Settings')?.click()"); until("Settings", shows("Theme")); picture("settings")
    to("#tickets"); until("Tickets", shows("New ticket")); picture("tickets")
    program.stop(); program = Program(BLOOD, "blood", PORT); to(""); until("Home comes back by itself after a restart", shows("Lantern")); picture("again")
    check("no errors on the page", js("return wrong") == [], str(js("return wrong"))[:600])
except Exception:
    check("the way goes to its end", False, traceback.format_exc()[-1500:])
    try: picture("failed")
    except (OSError, RuntimeError, TypeError): pass
finally:
    if session:
        try: driver("DELETE", session)
        except (OSError, RuntimeError): pass
    if web: web.terminate(); web.wait(10)
    for p in Program.every: p.stop()
    herdr.terminate(); herdr.wait(10); hc("server", "stop")
print("failed:", failed or "nothing")
sys.exit(bool(failed))
