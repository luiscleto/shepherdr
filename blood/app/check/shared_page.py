"""The Shared files page in a browser, for shares.py: today's page and this one take the same steps.
Pictures without a small version, sound and video, long text, the keyboard, what screen readers get,
times that move on, deleting that the server refuses, and the browser's own copies."""
import base64, io, math, os, struct, time, traceback, wave, zlib

from tools import *
from person import TOP, Person

NAMED = """(e => !e || e === document.body ? "nothing" : e.localName + " " + (e.getAttribute("aria-label") || e.innerText || ""))"""
OPEN = "[...document.querySelectorAll('[role=dialog], [role=menu]')].filter(e => e.getClientRects().length).map(e => e.innerText).join(' + ')"
KEYS = {"Tab": (9, ""), "Enter": (13, "\r"), "Escape": (27, ""), " ": (32, " "), "ArrowDown": (40, "")}
# A page's clock that can be put forward
CLOCK = """{ const Real = Date; window.ahead = 0;
  window.Date = class extends Real { constructor(...a) { a.length ? super(...a) : super(Real.now() + window.ahead); } static now() { return Real.now() + window.ahead; } }; }"""
# Two seconds of moving picture with a tone, made by the browser itself
FILM = """(async () => {
  const c = document.createElement("canvas"), g = c.getContext("2d"), a = new AudioContext(), o = a.createOscillator(), to = a.createMediaStreamDestination();
  c.width = 320; c.height = 180; o.connect(to); o.start(); await a.resume();
  const draw = setInterval(() => { g.fillStyle = `hsl(${performance.now() / 5 % 360} 90% 50%)`; g.fillRect(0, 0, 320, 180); }, 30);
  const r = new MediaRecorder(new MediaStream([...c.captureStream(30).getTracks(), ...to.stream.getTracks()]), {mimeType: "video/webm;codecs=vp8,opus"}), parts = [];
  r.ondataavailable = e => parts.push(e.data); const over = new Promise(done => r.onstop = done);
  r.start(); setTimeout(() => r.stop(), 2000); await over; clearInterval(draw);
  const b = new Uint8Array(await new Blob(parts).arrayBuffer()); let s = ""; for (const x of b) s += String.fromCharCode(x); return btoa(s); })()"""
MIB = 1 << 20


def noise(w, h):
    """A picture that can't get smaller"""
    part = lambda kind, data: struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))
    rows = b"".join(b"\0" + os.urandom(w * 3) for _ in range(h))
    return b"\x89PNG\r\n\x1a\n" + part(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0)) + part(b"IDAT", zlib.compress(rows, 1)) + part(b"IEND", b"")


def tone():
    out = io.BytesIO()
    with wave.open(out, "wb") as w:
        w.setparams((1, 2, 8000, 0, "NONE", "")); w.writeframes(b"".join(struct.pack("<h", int(9000 * math.sin(i / 3))) for i in range(16000)))
    return out.getvalue()


def make(folder, chromium):
    film = chromium.tab(); got = film.call("Runtime.evaluate", expression=FILM, awaitPromise=True, returnByValue=True, userGesture=True)
    # The first MiB ends inside of the last "é", and some bytes before it aren't text.
    text = b"First line\n\xff\xfe bad \xc3( bytes\n"; text += b"x" * (MIB - 1 - len(text)) + "é past the end\n".encode()
    files = {"wide.png": noise(16400, 100), "large.png": noise(1500, 1200), "torn.png": noise(1500, 1200)[:20] + os.urandom(5 * MIB), "film.webm": base64.b64decode(got["result"]["value"]),
             "tone.wav": tone(), "torn.mp3": os.urandom(5000), "long.txt": text, "whole.txt": text[:MIB - 1], "linked.txt": b"linked"}
    for name, data in {**files, "moving.txt": b"soon"}.items(): open(f"{folder}/{name}", "wb").write(data)
    check("the pictures are over 4 MiB", all(len(files[n]) > 4 * MIB for n in ("wide.png", "large.png", "torn.png")))
    return list(files)


class Reader(Person):
    """Somebody at the Shared files page of one program."""
    def __init__(self, chromium, side, phone):
        super().__init__(chromium.tab(phone=phone), side.name, "phone" if phone else "computer"); self.program = side
        self.tab.call("Page.addScriptToEvaluateOnNewDocument", source=CLOCK)

    def go(self, hash, words): self.tab.js(f"location.hash = {json.dumps(hash)}"); self.wait(words)
    def wait(self, words): self.check(f"{words!r} shows", self.tab.until(f"document.body.innerText.includes({json.dumps(words)})"), self.tab.text()[:1500])
    def gone(self, words): self.check(f"{words!r} is gone", self.tab.until(f"!document.body.innerText.includes({json.dumps(words)})"), self.tab.text()[:1500])
    def keep(self, step): time.sleep(0.4); self.seen[step] = self.tab.text(); self.tab.shot(f"{FOLDER}/{self.side}-{self.kind}-{step.replace(' ', '-')}.png")
    def asked(self, end): return [e["params"]["request"] for e in self.tab.events if e["method"] == "Network.requestWillBeSent" and e["params"]["request"]["url"].endswith(end)]
    def preview(self, name): self.go(f"#shared={self.program.id(name)}", name)

    def tree(self, step):
        """What a screen reader gets, in its order"""
        time.sleep(0.4); said = []; nodes = {n["nodeId"]: n for n in self.tab.call("Accessibility.getFullAXTree")["nodes"]}
        def walk(n):
            role = n.get("role", {}).get("value")
            if not n["ignored"] and role not in ("generic", "none", "InlineTextBox", "RootWebArea"):
                more = {p["name"]: p["value"].get("value") for p in n.get("properties", []) if p["name"] not in ("url", "labelledby", "describedby", "controls")}
                said.append(f"{role} {n.get('name', {}).get('value', '')!r} {n.get('value', {}).get('value', '')} {sorted(more.items())}")
            for c in n.get("childIds", []):
                if c in nodes: walk(nodes[c])
        walk(next(n for n in nodes.values() if "parentId" not in n)); self.seen["tree of " + step] = "\n".join(said)

    def key(self, name, trail):
        code, text = KEYS[name]; about = dict(key=name, code="Space" if name == " " else name, windowsVirtualKeyCode=code)
        self.tab.call("Input.dispatchKeyEvent", type="keyDown" if text else "rawKeyDown", **about, **(dict(text=text) if text else {})); self.tab.call("Input.dispatchKeyEvent", type="keyUp", **about); time.sleep(0.12)
        now = self.tab.js(NAMED + "(document.activeElement)"); trail.append(f"{name}: {now} | {self.tab.js(OPEN)}".replace("\n", " / ")); return now

    def tab_to(self, words, trail):
        for _ in range(90):
            if words in self.key("Tab", trail): return
        self.check(f"the Tab key gets to {words!r}", False, trail[-5:])

    def paused(self):
        """The next request to delete, held before it leaves the browser"""
        end = time.monotonic() + 8
        while time.monotonic() < end:
            self.tab.js("1"); held = [e for e in self.tab.events if e["method"] == "Fetch.requestPaused"]
            if held: self.tab.events = [e for e in self.tab.events if e not in held]; return held[0]["params"]["requestId"]
            time.sleep(0.03)
        raise AssertionError("nothing was asked")


def first(p):
    p.go("#shared", "Harbour"); p.check("what the list shows counts as seen", until_true(lambda: all(f["seen"] for f in p.program.files())), str(p.program.seen())); p.keep("list")
    p.preview("a.txt"); p.wait("0123456789"); p.keep("preview"); p.program.p.post("/api/shared/delete", body=json.dumps({"ids": [p.program.id("a.txt")], "linked": True}).encode()); p.gone("0123456789")


def until_true(look):
    end = time.monotonic() + 5
    while not (good := look()) and time.monotonic() < end: time.sleep(0.05)
    return good


def herdr(p):
    """SHUI-07: a file names its Herdr when Home shows the other one."""
    for shown, other in (("Herdr TUI", "Herdr Core"), ("Herdr Core", "Herdr TUI")):
        p.go("", "Herdr TUI"); p.tap(shown); time.sleep(0.5); p.go("#shared", "pic.png"); p.keep(f"home shows {shown}")
        text = p.seen[f"home shows {shown}"]; p.check(f"while Home shows {shown}, only files from {other} say so", f"· {other}" in text and f"· {shown}" not in text, text[:1500])


def trees(p):
    """SHUI-12"""
    p.go("#shared", "pic.png"); p.tree("the list")
    p.tap("Actions for film.webm"); p.tree("a menu"); p.tap("Delete"); p.wait("Delete film.webm?"); p.tree("the question"); p.tap("Cancel"); time.sleep(0.7)
    p.tap("Newest"); p.wait("Sort shared files"); p.tree("the sorts"); p.tap("By agent"); time.sleep(0.7); p.tree("the list by agent")
    p.tap("By agent"); p.tap("Newest"); time.sleep(0.7)
    for name in ("large.png", "film.webm", "tone.wav", "whole.txt"): p.preview(name); time.sleep(0.6); p.tree(name)
    p.go("#shared", "pic.png")
    still = "(v => v && v.muted && v.paused && v.readyState > 1 && Math.abs(v.currentTime - 0.1) < 0.05 && v.preload === 'metadata' && v.closest('[aria-hidden=true]') !== null)(document.querySelector('.shared-thumb video'))"
    p.check("a video's row shows a still", p.tab.until(still))


def pictures(p):
    """SHUI-03: without a small version the list shows the original, asked for once."""
    p.go("#shared", "wide.png")
    for name, wide in (("wide.png", 16400), ("large.png", None), ("torn.png", 0)):
        img = f"[...document.querySelectorAll('.shared-item')].find(e => e.innerText.includes('{name}')).querySelector('img')"; id = p.program.id(name)
        p.tab.js(f"{img}.scrollIntoView({{block: 'center'}})"); end = "" if wide is not None else "/thumb"
        p.check(f"{name} is there", p.tab.until(f"(i => i.complete && i.src.endsWith('/{id}{end}'))({img})"), p.tab.js(f"{img}.src")); time.sleep(0.3)
        got = p.tab.js(f"{img}.naturalWidth"); p.check(f"{name} has the right picture", got == wide if wide is not None else 0 < got < 1500, got)
        p.seen[f"requests for {name}"] = f"{len(p.asked(id + '/thumb'))} small, {'some' if len(p.asked(id)) else 'no'} original, {got} px"
        if wide == 0: time.sleep(1); again = len(p.asked(id)); time.sleep(1); p.check("a broken picture isn't asked for again and again", len(p.asked(id)) == again <= 2, again)


def media(p):
    """SHUI-20: they play in the browser's own player."""
    for name, kind in (("film.webm", "video"), ("tone.wav", "audio")):
        p.preview(name); it = f"document.querySelector('.shared-layer {kind}')"
        p.check(f"{name} is ready", p.tab.until(f"{it}?.readyState > 1 && {it}.controls && {it}.paused"), p.tab.text()); p.tab.js(f"{it}.focus()")
        p.key(" ", []) if p.kind == "computer" else p.tab.call("Runtime.evaluate", expression=f"{it}.play()", userGesture=True, awaitPromise=True)
        p.check(f"{name} plays", p.tab.until(f"{it}.currentTime > 0.7 && !{it}.error && {it}.webkitAudioDecodedByteCount > 0" + (f" && {it}.webkitDecodedFrameCount > 5 && {it}.playsInline" if kind == "video" else "")), p.tab.js(f"[{it}.currentTime, {it}.paused, {it}.webkitAudioDecodedByteCount, {it}.webkitDecodedFrameCount]"))
        p.check(f"{name} gets to its end", p.tab.until(f"{it}.ended"))
    p.preview("torn.mp3"); p.wait("This browser couldn't play this file. Download it to open it."); p.keep("torn sound")


def long_text(p):
    """SHUI-22"""
    for name in ("long.txt", "whole.txt"):
        p.preview(name); p.wait("First line"); id = p.program.id(name); shown = "document.querySelector('.viewer-text').textContent"
        text = p.tab.js(shown); p.seen[f"text of {name}"] = f"{len(text)} {zlib.crc32(text.encode())} {text[:60]!r} … {text[-90:]!r}"
        p.check(f"{name}: {'cut' if name == 'long.txt' else 'whole'}", ("Showing the first 1 MB. Download the file to see the rest." in text) == (name == "long.txt") and "past the end" not in text, text[-90:])
        p.check(f"{name}: only the start is asked for", {r["headers"].get("Range") for r in p.asked(id)} == {"bytes=0-1048575"}, p.asked(id)); p.keep(name)
    p.go("#shared", "pic.png"); p.tab.call("Network.setBlockedURLs", urls=[f"*{p.program.id('linked.txt')}"]); p.preview("linked.txt"); p.wait("This file couldn't be shown. Download it to open it."); p.keep("text that fails")
    p.tab.call("Network.setBlockedURLs", urls=[]); p.go("#shared", "pic.png")


def keyboard(p):
    """SHUI-15: no mouse at all"""
    # When its 30 seconds are over, today's page draws the rows again and loses the focus; this one keeps it.
    p.tab.open(p.program.p.origin + "/#shared"); p.tab.call("Page.reload"); began = time.monotonic(); p.wait("pic.png"); time.sleep(0.5); t = []
    p.tab_to("Newest", t); p.key("Enter", t); p.key("ArrowDown", t); [p.key("Tab", t) for _ in range(6)]; p.key("Escape", t); p.check("the sort sheet gives the focus back", "Newest" in t[-1] and t[-1].endswith("| "), t[-1]); time.sleep(0.7)
    p.key(" ", t); p.tab_to("Largest", t); p.key("Enter", t); time.sleep(0.7); p.key("Tab", t); p.check("a sort is picked", p.tab.until("document.querySelector('.shared-sort').innerText.includes('Largest')"), t[-3:])
    # In a new quarter of an hour the page asks for the time zone again before it draws.
    p.tab_to("Actions for tone.wav", t); p.tab.js("window.ahead = 16 * 60_000"); p.key("Enter", t); p.check("the menu opens on its first line", "button Open |" in t[-1], t[-1]); p.key("Escape", t); p.check("the menu gives the focus back", "Actions for tone.wav" in t[-1] and t[-1].endswith("| "), t[-1])
    p.key("Enter", t); p.tab_to("Delete", t); p.key("Enter", t); p.check("the question starts on Cancel", "button Cancel |" in t[-1], t[-1]); [p.key("Tab", t) for _ in range(4)]; p.key("Escape", t); time.sleep(0.7); p.key("Tab", t)
    p.tab_to("Open whole.txt", t); p.key("Enter", t); p.wait("First line"); [p.key("Tab", t) for _ in range(5)]; p.key("Escape", t); p.gone("First line"); p.key("Tab", t)
    p.seen["the keyboard's way"] = "\n".join(t)
    p.check("the way was over before the rows were drawn again", time.monotonic() - began < 28, time.monotonic() - began)
    p.tap("Actions for tone.wav"); p.check("a menu opens", p.tab.until(OPEN + " !== ''")); p.touch(640, 5); p.check("a tap beside it closes it", p.tab.until(OPEN + " === ''")); p.tab.js("document.activeElement.blur()")


def refused(p):
    """SHUI-18: a ticket links the file while the browser's request is on its way, so the server itself refuses."""
    number = re.search(r"\d+", p.program.inside("core", "ticket", "ask", "--title", "Which one?", "--option", "A", "--option", "B")[1])[0]
    p.go("#shared", "linked.txt"); p.tap("Actions for linked.txt"); p.tap("Delete"); p.wait("Delete linked.txt?")
    p.tab.call("Fetch.enable", patterns=[{"urlPattern": "*/api/shared/delete"}])
    p.tap("Delete"); p.tab.call("Fetch.failRequest", requestId=p.paused(), errorReason="ConnectionReset"); p.wait("The files weren't deleted. Try again."); p.keep("deleting failed")
    p.tap("Delete"); held = p.paused(); done = p.program.inside("core", "ticket", "link", number, p.program.id("linked.txt")); p.check("the ticket links it", done[0] == 0, done)
    p.tab.call("Fetch.continueRequest", requestId=held); p.wait("A ticket changed, so nothing was deleted. Check the tickets above and choose again."); p.wait("It's linked to a ticket"); p.keep("deleting refused"); p.tree("deleting refused")
    # Today's page loses the focus with the buttons it turned off, though its code means to keep it in the sheet.
    p.check("the focus", p.tab.js(NAMED + "(document.activeElement)") == ("nothing" if p.side == "s-go" else "button Cancel")); p.seen["tree of deleting refused"] = p.seen["tree of deleting refused"].replace("('focused', True), ", "")
    answers = [e["params"]["response"]["status"] for e in p.tab.events if e["method"] == "Network.responseReceived" and e["params"]["response"]["url"].endswith("/api/shared/delete")]; p.check("it was the server who refused", answers == [409], answers)
    p.check("the file is still there", any(f["name"] == "linked.txt" for f in p.program.files())); time.sleep(0.7)
    p.tap("Delete"); p.tab.call("Fetch.continueRequest", requestId=p.paused()); p.gone("linked.txt"); p.tab.call("Fetch.disable")


def copies(p):
    """SHUI-04: once files are deleted, the browser has nothing of them any more."""
    ids = {f["id"]: f["name"] for f in p.program.files()}
    each = lambda way, read: p.tab.js(f"""Promise.all({json.dumps(list(ids))}.flatMap(id => ["", "?download=1", "/thumb"].map(async end => {{
        try {{ const r = await fetch(`/api/shared/${{id}}${{end}}`, {{cache: "{way}", mode: "same-origin"}}); {read} return r.ok ? id + end : ""; }} catch {{ return ""; }} }})))""")
    each("default", "await r.arrayBuffer();"); had = [k for k in each("only-if-cached", "") if k]
    p.seen["kept copies"] = "\n".join(sorted(ids[k[:32]] + k[32:] for k in had)); p.check("the browser had copies of more than ten files", len({k[:32] for k in had}) > 10 and any("/thumb" in k for k in had) and any("?" in k for k in had), len(had))
    p.go("#shared", "pic.png"); p.tap("More for shared files"); p.tap("Delete all"); p.wait("shown?"); p.keep("delete all"); p.tap("Delete "); p.wait("Nothing shared")
    end = time.monotonic() + 8
    while (left := [k for k in each("only-if-cached", "") if k]) and time.monotonic() < end: time.sleep(0.1)
    p.check("they are gone", not left, [ids[k[:32]] + k[32:] for k in left])


def times(p):
    """SHUI-08: the page is left alone, and its times move on once, 30 seconds after it opened."""
    p.tab.open(p.program.p.origin + "/#shared"); p.tab.call("Page.reload"); p.wait("moving.txt"); began = time.monotonic(); row = "[...document.querySelectorAll('.shared-item')].find(e => e.innerText.includes('moving.txt')).innerText"
    p.check("just now", "Just now" in p.tab.js(row), p.tab.js(row)); p.tab.js("window.ahead = 5 * 60_000"); time.sleep(24)
    p.check("nothing moves before", "Just now" in p.tab.js(row), p.tab.js(row)); good = p.tab.until(f"{row}.includes('5 min ago')", 9); p.check("after 30 seconds it is 5 minutes ago", good and time.monotonic() - began < 32, p.tab.js(row))


def way(p):
    try:
        p.tab.open(p.program.p.origin + "/"); p.wait("Harbour")
        for step in (first, pictures, herdr, trees, media, long_text, *((keyboard,) if p.kind == "computer" else ()), refused, copies): step(p)
        if p.kind == "computer": p.program.outside("share", "moving.txt"); times(p)
        p.check("the page threw nothing", not p.tab.thrown(), str(p.tab.thrown())[:600])
    except Exception: p.check("the way goes to its end", False, traceback.format_exc()[-1800:] + p.tab.text()[:800])
