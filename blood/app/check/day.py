#!/usr/bin/env python3
"""A person's day with today's Shepherdr and with this one, in a real browser at computer and phone size.

    day.py GO_PROGRAM BLOOD_PROGRAM HERDR_CORE HERDR_TUI HERDR_APP CHROMIUM NEW_FOLDER PORT [--today]

Each program has a Herdr Core, a Herdr TUI, a browser and a copy of the same saved state of its own,
and both walk the same steps at the same time. Then what each step showed is compared, in words
and in pictures. NEW_FOLDER/report.html shows the steps that differ side by side. HERDR_APP is the
program of herdr/actions/check, which stands in for the Herdr app. With --today, today's program
walks on both sides, which shows what differs by itself.

NEW_FOLDER's path must be short, because sockets go below it. Uses sixteen ports. About three minutes.
"""
import difflib, html, json, os, re, shutil, signal, subprocess, sys, time, socket

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
HERE = os.path.dirname(os.path.abspath(__file__))

# What the page shows, in order: its texts, and every control with its name and state.
SHOWN = """(() => {
  const out = [], drawn = e => { const s = getComputedStyle(e); return s.visibility !== 'hidden' && s.display !== 'none' }, sized = e => { const r = e.getBoundingClientRect(); return r.width > 1 && r.height > 1 };
  const clean = t => t.replace(/\\s+/g, ' ').trim();
  const walk = e => {
    if (e.nodeType === 3) { const t = clean(e.data); if (t && sized(e.parentElement)) out.push(t); return }
    if (e.nodeType !== 1 || ['SCRIPT', 'STYLE'].includes(e.tagName) || e.getAttribute('aria-hidden') === 'true') return;
    if (e.matches('.xterm, .bt, canvas, [data-terminal]')) { out.push('(a terminal)'); return }
    if (!drawn(e)) return;
    if (e.matches('button, a[href], input, textarea, select')) {
      if (!sized(e)) return;
      const states = ['aria-pressed', 'aria-expanded', 'aria-checked', 'aria-current'].filter(a => e.hasAttribute(a)).map(a => a.slice(5) + '=' + e.getAttribute(a));
      if (e.disabled) states.push('disabled'); if (e.checked) states.push('checked'); if (e.placeholder) states.push('placeholder=' + e.placeholder); if (e.value && e.tagName !== 'BUTTON' && !['radio', 'checkbox'].includes(e.type)) states.push('value=' + e.value);
      out.push('[' + e.tagName.toLowerCase() + '] ' + [e.getAttribute('aria-label') || clean(e.innerText || ''), ...states].join(' | ')); return }
    if (e.tagName === 'IMG') { out.push('(picture) ' + e.alt); return }
    // A text with only words in it is one, however the page puts it together.
    if (sized(e) && e.firstChild && ![...e.querySelectorAll('*')].some(c => getComputedStyle(c).display !== 'inline' || c.matches('button, a, input, textarea, select, img, svg') || c.getAttribute('aria-hidden') === 'true')) { const t = clean(e.innerText); if (t) out.push(t); return }
    for (const c of e.childNodes) walk(c);
  };
  if (!document.body) return ''; walk(document.body); if (window.asked) { out.push('asked: ' + window.asked); window.asked = '' }
  return out.join('\\n') })()"""


SIZES = ["computer", "phone"]
AGENT = """#!/bin/sh
# An agent's stand-in: writes down what is typed, and runs the lines of a pipe as its own commands.
/usr/bin/stty raw -echo; printf '\\033]7501;state=idle:app=claude-code\\007\\033]2;Paint the lantern\\007\\033[H\\033[2J\\033[3Jready\\r\\n'
while :; do
	while read -r line; do eval "$line" >"$1.out" 2>&1; echo $? >"$1.code"; done <"$1.pipe"
done &
exec /usr/bin/cat >>"$1.typed"
"""
# Words that say a part isn't in a program yet.
NOT_YET = "this build of Shepherdr can't do that yet"

# Keeps what the page asks its server, and the answers. Nobody has to press a confirmation.
ASKED = """window.confirm = t => { window.asked = t; return true }; window.answers = [];
const real = window.fetch; window.fetch = async (...a) => { const r = await real(...a), u = new URL(r.url || a[0].url || a[0], location);
  if (u.pathname.startsWith('/api/')) { const kept = [a[1]?.method || a[0].method || 'GET', u.pathname + u.search, typeof a[1]?.body === 'string' ? a[1].body : '', r.status]; window.answers.push(kept); r.clone().text().then(t => kept.push(t.slice(0, 20000)), () => {}) }
  return r }"""


def sort(value):
    """JSON in a text as its value, because the order of names doesn't matter."""
    try: return json.loads(value) if isinstance(value, str) and value[:1] in "{[" else value
    except ValueError: return value


class Missing(Exception): pass
class Stopped(Exception): pass


def seed():
    """Saved state, written by today's program: two files and three tickets from outside Herdr."""
    from tools import FOLDER, GO, Program, environment
    program, env = Program(GO, "one", int(sys.argv[5])), environment("one")
    open(f"{FOLDER}/notes.md", "w").write("# Notes\n\n- one\n- **two**\n"); shutil.copy(f"{HERE}/../../../docs/images/home.png" if os.path.exists(f"{HERE}/../../../docs/images/home.png") else f"{HERE}/../../../web/public/icon-192.png", f"{FOLDER}/picture.png")
    try:
        for words in [["share", "notes.md"], ["share", "picture.png"], ["ticket", "new", "--title", "Sand the hull", "--body", "Before **winter**."], ["ticket", "ask", "--title", "Which colour?", "--option", "A. Red", "--option", "B. Green"], ["ticket", "ask", "--title", "Is the plan right?", "--review"]]:
            subprocess.run([GO, *words], env=env, cwd=FOLDER, check=True, capture_output=True, timeout=10)
    finally: program.stop()


class Day:
    """One program's day, and what each step showed."""

    def __init__(self, path, herdr, app, chromium, seeded):
        import tools, signing, browser
        self.browser = self.herdr = None
        self.gap = None; self.t, self.s, self.steps, self.path, self.size = tools, signing, [], path, ""
        self.begin = lambda: self.start(herdr, app, chromium, seeded, browser)

    def start(self, herdr, app, chromium, seeded, browser):
        tools, signing, path = self.t, self.s, self.path; F = self.F = tools.FOLDER
        for name in ["config", "data"]:
            if os.path.exists(f"{seeded}/{name}"): shutil.copytree(f"{seeded}/{name}", f"{F}/one/{name}")
        # As on a normal machine, one home for Shepherdr and both Herdrs, with their usual sockets.
        env = tools.HERDR = tools.environment("one") | {"HC_SESSION": "default"}; os.makedirs(f"{F}/pictures"); os.makedirs(f"{F}/app")
        tools.SOCKET, tools.TUI = f"{env['XDG_RUNTIME_DIR']}/herdr-core/default.sock", f"{env['XDG_CONFIG_HOME']}/herdr/herdr.sock"
        for name, to in {"herdr": herdr, "git": shutil.which("git"), "sh": "/bin/sh"}.items(): os.symlink(to, f"{F}/bin/{name}")
        os.symlink(app, f"{F}/app/herdr-app"); open(f"{F}/app/mode", "w").write("open")
        self.script("herdr-app", f'#!/bin/sh\nSIDE_APP={F}/app SIDE_APP_CORE={tools.SOCKET} exec {F}/app/herdr-app "$@"\n'); self.script("agent.sh", AGENT)
        # In both Herdrs a space with a repository, and an agent; in Herdr Core also some lines.
        tools.hc("server", "start"); self.herdr = tools.start_tui(herdr); self.work = f"{tools.HERDR['HOME']}/engine"; os.makedirs(self.work)
        for words in [["init", "-q", "-b", "main"], ["-c", "user.name=x", "-c", "user.email=x@example.invalid", "commit", "-q", "--allow-empty", "-m", "one"]]: subprocess.run(["git", *words], cwd=self.work, env=tools.HERDR | {"PATH": os.environ["PATH"]}, check=True)
        for name in ["core", "tui"]: os.mkfifo(f"{F}/{name}.pipe"); open(f"{F}/{name}.typed", "w").close()
        agent = tools.ask("terminal.run", cwd=self.work, argv=[f"{F}/bin/agent.sh", f"{F}/core"], keep=True, no_notify=True, no_parent=True)["address"]
        tools.layout(tools.space("a", "engine", self.work, agent, tools.run(self.work, "lines.sh", "40")))
        pane = tools.tui("workspace.create", cwd=self.work, label="engine", focus=True)["root_pane"]["pane_id"]
        tools.tui("pane.send_input", pane_id=pane, text=f"exec {F}/bin/agent.sh {F}/tui", keys=["enter"]); time.sleep(0.5)
        tools.tui("pane.report_agent", pane_id=pane, source="side", agent="claude", state="idle", message="ready")
        signing.relay(); self.browser = browser.Browser(chromium, f"{F}/chromium", tools.PORT + 2, f"--host-resolver-rules=MAP {signing.HOST}:443 127.0.0.1:{tools.PORT + 1}, MAP * ~NOTFOUND, EXCLUDE 127.0.0.1", "--ignore-certificate-errors", "--lang=en-GB")
        self.program = tools.Program(path, "one", tools.PORT, ("-public-origin", f"https://{signing.HOST}"), signing.HOST, custom=False)

    def script(self, name, text): open(f"{self.F}/bin/{name}", "w").write(text); os.chmod(f"{self.F}/bin/{name}", 0o755)
    def typed(self, where="core"): return open(f"{self.F}/{where}.typed", "rb").read().decode()

    def agent(self, line, where="core"):
        """Has the agent run a command, and returns what it wrote and its code."""
        base = f"{self.F}/{where}"
        for end in ["out", "code"]:
            if os.path.exists(f"{base}.{end}"): os.remove(f"{base}.{end}")
        with open(f"{base}.pipe", "w") as f: f.write(line.replace("shepherdr ", f"XDG_RUNTIME_DIR={self.F}/one/run {self.path} ", 1) + "\n")
        end = time.monotonic() + 15
        while time.monotonic() < end and not (os.path.exists(f"{base}.code") and open(f"{base}.code").read()): time.sleep(0.05)
        out = open(f"{base}.out").read()
        if NOT_YET in out: raise Missing(line.split()[1])
        return f"{out}exit {open(f'{base}.code').read()}"

    def calm(self, text):
        """Without what differs by itself."""
        text = text.replace(self.F, "FOLDER").replace(self.path, "PROGRAM")
        for what, to in [(r"#trust=[\w-]+", "#trust=…"), (r"\b1\d{12}\b", "TIME"), (r"\b(term_|sp|tb)?[0-9a-f]{14,64}\b", "HEX"), (r"\b([Jj]ust now|\d+ ?(s|m|sec|min|seconds?|minutes?)( ago)?)\b", "AGO"), (r"\d{4}-\d\d-\d\dT[0-9:.]+Z", "TIME"), (r"\b\d{1,2}:\d\d(:\d\d)?( [AP]M)?\b", "TIME"), (r"(?<![A-Za-z0-9_/-])([A-Za-z0-9_-]{22}|(?=[A-Za-z0-9_-]*[0-9A-Z])[A-Za-z0-9_-]{40,})(?![A-Za-z0-9_-])", "RANDOM"), (r"data:image/png;base64,[^\"\\]*", "PICTURE"), (r"\bt[0-9][0-9a-z]{2,}\b", "ID")]: text = re.sub(what, to, text)
        return text

    def settled(self, tab):
        """What the page shows, once that stays for a while."""
        end, last, since = time.monotonic() + 6, None, time.monotonic()
        while time.monotonic() < end:
            now = tab.js(SHOWN)
            if now != last: last, since = now, time.monotonic()
            elif time.monotonic() > since + 0.6: break
            time.sleep(0.1)
        return last

    def step(self, name, do, tab=None, back=None):
        """Does something, and keeps what it answered and what the page shows then. `back` opens an address first."""
        began, said, problem, part = time.monotonic(), None, None, None
        tab = tab or self.tab; thrown = len(tab.thrown())
        try:
            if back is not None: self.go(tab, back)
            said = do()
        except Missing as e: part = str(e)
        except (AssertionError, KeyError, OSError, TypeError, ValueError, subprocess.SubprocessError) as e: problem = f"{type(e).__name__}: {e}"[:600]
        try: shown = self.settled(tab)
        except AssertionError as e: shown = f"the page doesn't answer: {e}"
        answers = [[sort(x) for x in a] for a in tab.js("(window.answers || []).splice(0)")]
        # A page that asks for an address its server doesn't have waits for a part that isn't joined.
        gone = [a for a in answers if a[3:] == [404, {"error": "Not found."}]]
        failed = problem or part; asked = [f"{g[0]} {g[1]}" for g in gone] if self.path != self.t.GO else []
        # What Home asks by itself doesn't stand in the way of what the person does.
        self.gap = next((g for g in asked if g != "POST /api/notifications/config"), self.gap)
        if self.gap: part, problem = part or self.gap, None
        # The pictures go without what is random or differs between the folders.
        hide = "[...document.querySelectorAll('*')].filter(e => e.matches('.access-qr') || !e.children.length && (e.textContent.includes('#trust=') || e.textContent.includes(%s))).forEach(e => e.style.visibility = '%s')"
        picture = f"{len(self.steps):02d}.png"; tab.js(hide % (json.dumps(self.F), "hidden")); tab.shot(f"{self.F}/pictures/{picture}"); tab.js(hide % (json.dumps(self.F), ""))
        self.steps.append({"name": f"{self.size}: {name}", "said": self.calm(str(said)) if said is not None else "", "problem": self.calm(problem) if problem else "", "missing": part, "shown": self.calm(shown), "picture": picture,
            "gone": asked, "answers": sorted(self.calm(json.dumps(a, sort_keys=True, ensure_ascii=False)) for a in answers), "thrown": [self.calm(json.dumps(e["params"]["exceptionDetails"].get("exception", {}).get("description", "?")))[:400] for e in tab.thrown()[thrown:]], "seconds": round(time.monotonic() - began, 1)})
        json.dump(self.steps, open(f"{self.F}/steps.json", "w"), indent=1)
        if failed: raise Stopped    # what follows in this part of the day needs it

    # What a person does
    def go(self, tab, address):
        tab.js(f"location.hash = {json.dumps(address)}") if tab.js("location.host") == self.s.HOST else tab.open(f"https://{self.s.HOST}/{address}")
        self.settled(tab)

    def press(self, *names, tab=None, exact=True):
        """Presses controls after each other, each as soon as it is there. A name is its whole name, or its beginning with `exact` off."""
        tab = tab or self.tab
        for name in names:
            find = f"""(() => {{ const want = {json.dumps(name)}, all = [...document.querySelectorAll('button, a[href], [role=menuitem], summary, label, input[type=checkbox], input[type=radio]')].filter(e => {{ const r = e.getBoundingClientRect(); return r.width && r.height && !e.disabled && getComputedStyle(e).visibility !== 'hidden' }});
              const name = e => (e.getAttribute('aria-label') || e.innerText || '').replace(/\\s+/g, ' ').trim();
              const found = all.filter(e => name(e) === want).pop() || {str(not exact).lower()} && all.find(e => name(e).startsWith(want)); if (!found) return null;
              found.scrollIntoView({{block: 'nearest'}}); const r = found.getBoundingClientRect(), x = r.x + r.width / 2, y = r.y + r.height / 2, top = document.elementFromPoint(x, y);
              return [x, y, !!top && (found.contains(top) || top.contains(found))] }})()"""
            at, end = None, time.monotonic() + 5
            while time.monotonic() < end and not (at and at[2]): time.sleep(0.1); at = tab.js(find)
            assert at, f"there is no control named {name!r}"
            assert at[2], f"something covers {name!r}"
            time.sleep(0.45)    # sheets ignore a second tap that comes too soon
            at = tab.js(find) or at
            if tab.phone:
                tab.call("Input.dispatchTouchEvent", type="touchStart", touchPoints=[{"x": at[0], "y": at[1]}]); tab.call("Input.dispatchTouchEvent", type="touchEnd", touchPoints=[])
            else:
                for kind in ["mousePressed", "mouseReleased"]: tab.call("Input.dispatchMouseEvent", type=kind, x=at[0], y=at[1], button="left", clickCount=1)

    def fill(self, field, text, tab=None):
        """Types into the visible field that matches a selector."""
        tab = tab or self.tab; find = f"[...document.querySelectorAll({json.dumps(field)})].filter(e => e.getBoundingClientRect().width).pop()"
        assert tab.until(f"!!{find}", 6), f"there is no field {field}"
        tab.js(f"(e => {{ e.focus(); e.select?.() }})({find})"); tab.call("Input.insertText", text=text)

    def files(self, *paths):
        """Adds files as a person does, and answers the system's file chooser."""
        tab = self.tab; tab.call("Page.setInterceptFileChooserDialog", enabled=True); before = len(tab.events); self.press("Add files", "Choose files"); end = time.monotonic() + 5; opened = None
        while not opened and time.monotonic() < end: tab.js("1"); opened = next((e for e in tab.events[before:] if e["method"] == "Page.fileChooserOpened"), None); time.sleep(0.05)
        assert opened, "no file chooser opened"
        tab.call("DOM.setFileInputFiles", files=list(paths), backendNodeId=opened["params"]["backendNodeId"])

    def new_tab(self, phone):
        tab = self.browser.tab(phone); self.s.passkey(tab); tab.call("DOM.enable")
        tab.call("Emulation.setTimezoneOverride", timezoneId="UTC"); tab.call("Emulation.setEmulatedMedia", features=[{"name": "prefers-reduced-motion", "value": "reduce"}])
        tab.call("Page.addScriptToEvaluateOnNewDocument", source=ASKED)
        return tab

    def day(self, phone):
        self.size = "phone" if phone else "computer"; self.phone = phone; step, press, fill = self.step, self.press, self.fill
        self.tab = tab = self.new_tab(phone); self.trust(re.search(r"https://\S+#trust=\S+", open(f"{self.F}/one.log").read())[0])
        for part in [lambda: self.spaces("core"), lambda: self.spaces("tui"), lambda: self.terminal("core"), lambda: self.terminal("tui"), self.saved_files, self.file, self.ticket, self.settings]:
            self.gap = None
            try: tab.call("Page.reload"); self.go(tab, ""); part()
            except Stopped: pass

    def trust(self, link, who=""):
        self.step(f"{who}the trust link", lambda: self.tab.open(link))
        self.step(f"{who}trust this device", lambda: (self.fill("input", f"{who}<1> {self.size}"), self.press("Trust this device"), None)[-1])

    def done(self):
        """Closes the message that says that something was done, if there is one."""
        self.settled(self.tab)
        if self.tab.js("[...document.querySelectorAll('button')].some(e => e.innerText === 'Done' && e.getBoundingClientRect().width)"): self.press("Done")
        if self.tab.js("location.hash") not in ("", "#"): self.press("Home")

    def spaces(self, herdr):
        """New space, a tab in it, another name, and closing it."""
        step, press, fill = self.step, self.press, self.fill; name = {"core": "Herdr Core", "tui": "Herdr TUI"}[herdr]; made = f"{self.size}-{herdr}"; folder = f"{self.F}/one/home/{made}"; os.makedirs(folder)
        do = lambda what, *names: step(f"{name}, {what}", lambda: press(*names, exact=False))
        do("Home", name)
        do("New space", "New space")
        def create():
            fill("input[name=working_directory]", folder)
            if herdr == "tui": fill("input[name=label]", made)
            press("Create space")
        step(f"{name}, create it", create); step(f"{name}, Home shows it", self.done)
        do("the space's menu", f"Actions for {made}")
        if herdr == "core": do("New tab", "New tab"); do("start the tab", "New tab"); step(f"{name}, Home shows the tab", self.done)
        else:
            do("New terminal", "New terminal"); do("beside it", "Beside"); step(f"{name}, Home shows the terminal", self.done)
            do("New worktree", "Actions for engine", "New worktree"); step(f"{name}, name its branch", lambda: (fill("input[name=branch]", f"paint-{self.size}"), press("New worktree"), None)[-1]); step(f"{name}, Home shows the worktree", lambda: (self.done(), press("Expand all"), None)[-1])
        if herdr == "core":
            do("rename the space", f"Actions for {made}", "Rename space"); step(f"{name}, save the name", lambda: (fill("form input", made + " two"), press("Rename space"), None)[-1]); step(f"{name}, Home shows the name", self.done)
        do("close the space", f"Actions for {made}", "Close space" if herdr == "core" else "Close workspace")
        do("yes, close it", "Close "); step(f"{name}, Home without it", self.done)

    def terminal(self, herdr):
        """A terminal, whole and in Reader, with an agent that writes down what comes."""
        step, press, fill = self.step, self.press, self.fill; name = {"core": "Herdr Core", "tui": "Herdr TUI"}[herdr]
        do = lambda what, *names: step(f"{name}, {what}", lambda: press(*names, exact=False))
        press(name); step(f"{name}, open the agent", lambda: press(*(["Choose a terminal in engine", "Open claude-code, space engine"] if herdr == "core" else ["Open engine"]), exact=False))
        def heard(what, wait=1.0):
            before = len(self.typed(herdr)); time.sleep(0.8); what(); time.sleep(wait); return self.typed(herdr)[before:]
        if self.phone:
            # Reader is where a phone writes a message and adds files.
            open(f"{self.F}/chart <1>.txt", "w").write("a chart\n")
            if self.tab.js("[...document.querySelectorAll('button')].some(e => e.getAttribute('aria-label') === 'Reader')"): do("Reader", "More", "Reader")
            do("Message", "Message" if self.tab.js("[...document.querySelectorAll('button')].some(e => e.innerText === 'Message')") else "Msg"); step(f"{name}, a message", lambda: fill("textarea", "Look at this\nplease")); step(f"{name}, add a file", lambda: self.files(f"{self.F}/chart <1>.txt"))
            step(f"{name}, send both", lambda: heard(lambda: press("Send", exact=False), 2.5)); press("More", exact=False)
            step(f"{name}, the terminal", lambda: press("Full terminal" if self.tab.js("!!document.querySelector('[aria-label=\"Full terminal\"]')") else "Terminal"))
        step(f"{name}, type", lambda: heard(lambda: self.tab.type("abc\r")))
        step(f"{name}, a key", lambda: heard(lambda: press("Esc"))); do("Release", "Release"); do("Home again", "Home")

    def open_page(self, name):
        """Opens a page from Home, whose button only a page that has it shows."""
        def go():
            if not self.tab.until(f"[...document.querySelectorAll('button')].some(e => (e.getAttribute('aria-label') || e.innerText).startsWith({json.dumps(name)}))", 5): raise Missing(f"Home's button for {name}")
            self.press(name, exact=False)
        self.step(name, go)

    def saved_files(self):
        do = lambda what, *names: self.step(what, lambda: self.press(*names, exact=False))
        self.open_page("Shared files"); do("open a picture", "Open picture.png"); do("back to the files", "Back"); do("open a text", "Open notes.md"); do("as it is", "Raw"); do("back to the files again", "Back")
        do("sort them", "Newest first"); self.step("the files after a reload", lambda: (self.tab.call("Page.reload"), None)[-1])

    def file(self):
        do = lambda what, *names: self.step(what, lambda: self.press(*names, exact=False))
        open(f"{self.F}/plan.md", "w").write("# The plan\n\n1. Sand\n2. Paint\n\n`code` and [a link](https://example.invalid)\n")
        self.step("an agent shares a file", lambda: self.agent(f"shepherdr share {self.F}/plan.md"))
        do("the list with it", "Shared files"); do("open the file", "Open plan.md"); do("back", "Back"); do("its menu", "Actions for plan.md"); do("delete it", "Delete")
        do("yes, delete it", "Delete"); do("Home after files", "Home")

    def ticket(self):
        do = lambda what, *names: self.step(what, lambda: self.press(*names, exact=False))
        self.step("an agent asks", lambda: self.agent("shepherdr ticket ask --title 'Which **varnish**?' --option 'A. Matt' --option 'B. Gloss' --body 'Both dry in a day.'"))
        self.open_page("Tickets"); do("open the ticket", "Which **varnish**"); do("choose", "A. Matt")
        self.step("a note", lambda: self.fill("textarea:not([placeholder^=Write])", "Two layers."))
        def send():
            before = len(self.typed()); self.press("Send", exact=False); time.sleep(3); return self.typed()[before:]
        self.step("send the answer", send)

    def settings(self):
        do = lambda what, *names: self.step(what, lambda: self.press(*names, exact=False))
        do("Settings", "Settings")
        do("Notifications", "Notifications"); do("Tickets in Settings", "Tickets"); do("For your agents", "For your agents"); do("Devices", "Devices")
        do("Trust another device", "Trust another device"); invitation = self.tab.js("document.querySelector('.access-invitation-link')?.textContent")
        self.step("Settings again", lambda: (self.go(self.tab, ""), self.tab.call("Page.reload"), self.press("Settings"), None)[-1])
        do("Devices again", "Devices"); do("Sign out", "Sign out")
        self.step("what the browser keeps", lambda: self.tab.js("JSON.stringify([{...localStorage}, {...sessionStorage}, location.hash])"))
        do("sign in again", "Sign in with a passkey")
        self.tab = self.new_tab(not self.phone); self.trust(invitation, "another device, ")


# Counts the points that differ in two pictures, and marks them in a third.
PICTURES = """(async (a, b) => {
  const load = async d => { const i = new Image(); i.src = 'data:image/png;base64,' + d; await i.decode(); return i };
  const [p, q] = [await load(a), await load(b)], w = Math.max(p.width, q.width), h = Math.max(p.height, q.height);
  const data = i => { const c = new OffscreenCanvas(w, h).getContext('2d'); c.drawImage(i, 0, 0); return c.getImageData(0, 0, w, h) };
  const x = data(p), y = data(q); let n = 0, box = [w, h, 0, 0];
  for (let i = 0; i < x.data.length; i += 4) {
    const far = Math.max(...[0, 1, 2].map(k => Math.abs(x.data[i + k] - y.data[i + k]))) > 24;
    if (far) { n++; const u = i / 4 % w, v = Math.floor(i / 4 / w); box = [Math.min(box[0], u), Math.min(box[1], v), Math.max(box[2], u), Math.max(box[3], v)] }
    for (const k of [0, 1, 2]) y.data[i + k] = far ? [255, 0, 90][k] : 200 + x.data[i + k] / 5;
  }
  const c = document.createElement('canvas'); c.width = w; c.height = h; c.getContext('2d').putImageData(y, 0, 0);
  return {share: n / w / h, box, marked: n ? c.toDataURL('image/png').split(',')[1] : ''} })"""


def compare(folder, chromium, port):
    """Prints what differs and writes report.html. Returns how many steps differ."""
    from browser import Browser
    import base64
    today, here = [{s["name"]: s | {"picture": f"{n}-{size[0]}/pictures/{s['picture']}"} for size in SIZES for s in json.load(open(f"{folder}/{n}-{size[0]}/steps.json"))} for n in ("today", "blood")]; stopped = "differ"; told = set(); counts = {"alike": 0, "differ": 0, "not joined yet": 0, "not walked": 0}; rows, unreached = [], []
    chrome = Browser(chromium, f"{folder}/looker", port); tab = chrome.tab()
    try:
        for i, (name, a) in enumerate(today.items()):
            if name not in here: counts[stopped] += 1; unreached.append(name); continue
            b = here[name]; shots = [a["picture"], b["picture"]]
            read = lambda n: base64.b64encode(open(f"{folder}/{shots[n]}", "rb").read()).decode()
            picture = tab.js(f"{PICTURES}('{read(0)}', '{read(1)}')"); found = []
            for gone in b["gone"]:
                if gone not in told: told.add(gone); print(f"not joined yet {gone}")
            known = lambda answers: [x for x in answers if not any(g.split()[1] in x for g in b["gone"])]
            for what in ["said", "problem", "answers", "thrown"]:
                if known(a[what]) != known(b[what]) if what == "answers" else a[what] != b[what]: 
                    one, other = (str(known(x[what]) if what == "answers" else x[what]) for x in (a, b)); at = max(0, len(os.path.commonprefix([one, other])) - 90)
                    found += [f"{what}: today {'…' * (at > 0)}{one[at:at + 400]}", f"{what}: here  {'…' * (at > 0)}{other[at:at + 400]}"]
            found += [l for l in difflib.unified_diff(a["shown"].split("\n"), b["shown"].split("\n"), "today", "here", lineterm="", n=0) if not l.startswith(("---", "+++", "@@"))]
            if picture["share"] > 0.0005: found.append(f"picture: {picture['share']:.2%} of it, within {picture['box']}")
            state = "not joined yet" if b["missing"] else "not walked" if a["problem"] and b["problem"] else "differ" if found else "alike"
            counts[state] += 1; stopped = "not joined yet" if state == "not joined yet" else "differ"
            if state == "alike": continue
            if state == "not joined yet": found = [f"{b['missing']} isn't in this program yet"]
            # What was told of an earlier step is only counted.
            fresh = [l for l in found if l not in told and not l.startswith("picture:")]; told |= set(fresh); more = len(found) - len(fresh) - sum(l.startswith("picture:") for l in found)
            if state == "not walked": found = [f"neither could: {a['problem']}"]
            print(f"{state:14} {name}"); [print(f"          {l[:300]}") for l in fresh[:14] + [l for l in found if l.startswith("picture:")]]
            if more: print(f"          and {more} told before")
            if len(fresh) > 14: print(f"          … {len(fresh) - 14} more in the report")
            if picture["marked"]: open(f"{folder}/{i:02d}.png", "wb").write(base64.b64decode(picture["marked"]))
            shown = "".join(f"<figure><img src='{src}'><figcaption>{text}</figcaption></figure>" for src, text in [(shots[0], "today"), (shots[1], "here"), *([(f"{i:02d}.png", "what differs")] if picture["marked"] else [])])
            rows.append(f"<section><h2>{i:02d} {html.escape(name)}: {state}</h2><pre>{html.escape(chr(10).join(found))}</pre>{shown}</section>")
    finally: chrome.stop()
    for name in here.keys() - today.keys(): print(f"differ         {name}: only here"); counts["differ"] += 1
    print(f"not reached: {', '.join(unreached) or 'nothing'}")
    said = ", ".join(f"{n} {what}" for what, n in counts.items()); print(said)
    open(f"{folder}/report.html", "w").write(f"<!doctype html><meta charset=utf-8><title>A day, side by side</title><style>body{{font:14px sans-serif}}figure{{display:inline-block;margin:4px;vertical-align:top}}img{{max-width:30vw;border:1px solid #888}}pre{{white-space:pre-wrap}}</style><h1>{said}</h1>{''.join(rows)}")
    return sum(counts.values()) - counts["alike"]


def main():
    if sys.argv[1] == "seed": sys.argv.pop(1); return seed()
    if sys.argv[1] == "walk":
        signal.signal(signal.SIGTERM, lambda *_: sys.exit(1))
        _, _, size, path, herdr, app, chromium, seeded, *rest = sys.argv; sys.argv = [sys.argv[0], *rest]
        day = Day(path, herdr, app, chromium, seeded); import tools
        try: day.begin(); day.day(size == "phone")
        except Stopped: pass    # nobody could sign in, and the comparison tells it
        finally:
            for p in tools.Program.every: p.stop()
            if day.browser: day.browser.stop()
            if day.herdr: day.herdr.terminate(); day.herdr.wait(10)
            tools.hc("server", "stop")
        return
    if sys.argv[1] == "compare": sys.exit(bool(compare(*sys.argv[2:4], int(sys.argv[4]))))
    go, blood, core, herdr, app, chromium, folder, port = *sys.argv[1:8], int(sys.argv[8])
    if len(os.path.abspath(folder)) > 45: sys.exit("NEW_FOLDER's path is too long: sockets go below it, and Linux allows them 107 characters")
    for p in range(port, port + 16):
        with socket.socket() as s:
            s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
            try: s.bind(("127.0.0.1", p))
            except OSError: sys.exit(f"port {p} is in use")
    os.makedirs(folder); shared = [go, blood, core]
    if "--today" in sys.argv: blood = go
    subprocess.run([sys.executable, __file__, "seed", *shared, f"{folder}/seed", str(port)], check=True)
    walks = [subprocess.Popen([sys.executable, __file__, "walk", size, path, herdr, app, chromium, f"{folder}/seed/one", *shared, f"{folder}/{name}-{size[0]}", str(port + 4 * i)])
             for i, (name, path, size) in enumerate((n, p, s) for s in SIZES for n, p in [("today", go), ("blood", blood)])]
    codes = [w.wait() for w in walks]; missing = [n for n in ("today-c", "blood-c", "today-p", "blood-p") if not os.path.exists(f"{folder}/{n}/steps.json")]
    if missing: sys.exit(f"these walks never began, see above: {', '.join(missing)}")
    sys.exit(bool(compare(folder, chromium, port + 3) or any(codes)))


if __name__ == "__main__": main()
