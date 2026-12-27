#!/usr/bin/env python3
"""What a browser keeps of the page when another version of the program takes over, there and back: with a
page that was open meanwhile, and only then gets the terminal's files, and with an ordinary reload.

    update.py ANY PROGRAM HERDR_CORE NEW_FOLDER PORT DRIVER OTHER_PROGRAM [BROWSER]

The two programs need pages with different files. DRIVER is chromedriver or geckodriver, or anything else that
speaks WebDriver, and BROWSER is the browser's own path. All but Chromium get the page over HTTPS, as people do,
because only there Firefox and WebKit take `immutable` at its word; that needs openssl. Uses three ports. Half a minute.
"""
import hashlib, http.client, os, re, ssl, sys, traceback

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *
from stand_in import Agent

DRIVER, OTHER, BROWSER = sys.argv[6], sys.argv[7], sys.argv[8] if len(sys.argv) > 8 else ""
# Chromium keeps nothing from an address whose certificate it doesn't know.
TLS = "chrom" not in os.path.basename(DRIVER); AT = f"http{'s' * TLS}://127.0.0.1:{PORT + 2}/"
# Every file of the page that this visit loaded, with the sum of what the browser has for it now.
LOADED = """const all = {};
for (const { name } of performance.getEntriesByType("resource")) {
  const { pathname } = new URL(name);
  if (!/\\.(js|css|wasm|woff2)$/.test(pathname)) continue;
  const data = await (await fetch(name, { cache: "force-cache" })).arrayBuffer();
  all[pathname] = [...new Uint8Array(await crypto.subtle.digest("SHA-256", data))].map((x) => x.toString(16).padStart(2, "0")).join("");
}
return all;"""


class Line:
    """The way to whichever program runs. It notes what the browser asks for, and can break off what names `refused`."""
    def __init__(self):
        self.asked, self.refused, self.tls = [], None, None
        if TLS:
            subprocess.run(["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "2", "-subj", "/CN=127.0.0.1", "-addext", "subjectAltName=IP:127.0.0.1", "-keyout", f"{FOLDER}/key", "-out", f"{FOLDER}/cert"], check=True, capture_output=True)
            self.tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER); self.tls.load_cert_chain(f"{FOLDER}/cert", f"{FOLDER}/key")
        self.s = socket.create_server(("127.0.0.1", PORT + 2), backlog=64); threading.Thread(target=self.accept, daemon=True).start()

    def files(self): return [p for p in self.asked if re.search(r"\.(js|css|wasm|woff2)$", p) and p != "/service-worker.js"]

    def accept(self):
        while True:
            a = self.s.accept()[0]
            try: b = socket.create_connection(("127.0.0.1", PORT))
            except OSError: a.close(); continue
            threading.Thread(target=self.join, args=(a, b), daemon=True).start()

    def join(self, a, b):
        try: a = self.tls.wrap_socket(a, server_side=True) if TLS else a
        except OSError: b.close(); return
        for x, y in ((a, b), (b, a)): threading.Thread(target=self.carry, args=(x, y, x is a), daemon=True).start()

    def carry(self, x, y, there):
        try:
            while data := x.recv(1 << 16):
                if there and (m := re.match(rb"[A-Z]+ (\S+) HTTP/1", data)):
                    path = m[1].decode()
                    if self.refused and self.refused in path: break
                    self.asked.append(path)
                    # The program answers only at its own address.
                    data = data.replace(b"https://", b"http://").replace(b"127.0.0.1:%d" % (PORT + 2), b"127.0.0.1:%d" % PORT)
                y.sendall(data)
        except OSError: pass
        for s in (x, y):
            try: s.shutdown(socket.SHUT_RDWR)
            except OSError: pass


def driver(method, path, body=None):
    c = http.client.HTTPConnection("127.0.0.1", PORT + 1, timeout=60)
    c.request(method, path, None if body is None else json.dumps(body), {"Content-Type": "application/json"}); value = json.loads(c.getresponse().read())["value"]; c.close()
    if isinstance(value, dict) and "error" in value: raise RuntimeError(f"{path}: {value['error']}: {value.get('message', '')[:300]}")
    return value


class Visitor:
    """A browser that has never been here."""
    def __init__(self):
        kind = os.path.basename(DRIVER)
        wanted = {"goog:chromeOptions": {"args": ["--headless=new", "--disable-gpu", "--disable-dev-shm-usage"], **({"binary": BROWSER} if BROWSER else {})}} if "chrom" in kind \
            else {"moz:firefoxOptions": {"args": ["-headless"], **({"binary": BROWSER} if BROWSER else {})}} if "gecko" in kind else {}
        got = driver("POST", "/session", {"capabilities": {"alwaysMatch": {**wanted, **({"acceptInsecureCerts": True} if TLS else {})}}}); self.at = f"/session/{got['sessionId']}"; self.webkit = "webkit" in got["capabilities"].get("browserName", "").lower(); self.name = f"{got['capabilities'].get('browserName')} {got['capabilities'].get('browserVersion')}"

    def js(self, text): return driver("POST", f"{self.at}/execute/sync", {"script": f"return (async () => {{ {text} }})()", "args": []})
    def open(self): driver("POST", f"{self.at}/url", {"url": AT})
    # Firefox's driver would pass over what the browser keeps, which an ordinary reload doesn't.
    def reload(self): self.js("window.left = true; setTimeout(() => location.reload())"); assert self.until("!window.left")
    def leave(self): driver("DELETE", self.at)

    def until(self, text, seconds=15):
        end = time.monotonic() + seconds
        while time.monotonic() < end:
            try:
                if self.js(f"return !!document.body && !!({text})"): return True
            except RuntimeError: pass    # the page is just changing
            time.sleep(0.05)
        return False

    def home(self): return self.until("document.querySelector('[data-pane-id]')")

    def terminal(self):
        """Opens the terminal from Home, and goes back there."""
        self.js("document.querySelector('[data-pane-id]').click()")
        good = self.until("[...document.querySelectorAll('.bt-content')].some((e) => e.textContent.includes('first text'))"); self.shown = self.js("return document.body.innerText")[:300]
        self.js("location.hash = ''"); return good and self.home()


def start(path):
    program = Program(path, "blood", PORT); program.index = program.get("/").partition("\r\n\r\n")[2]
    return program


def sum_of(program, path):
    """What the running program has at this address"""
    c = http.client.HTTPConnection("127.0.0.1", PORT, timeout=10); c.request("GET", path); data = c.getresponse().read(); c.close()
    return hashlib.sha256(data).hexdigest()


def is_new(what, visitor, program):
    src = visitor.js("return document.querySelector('script[type=module]').getAttribute('src')")
    check(f"{what}: it is the new page at once", f'src="{src}"' in program.index, src)


def is_whole(what, visitor, program):
    """The browser has the running program's version of every file that this visit loaded. Looking changes what WebKit
    keeps in memory, so this comes last."""
    end = time.monotonic() + 8
    # The terminal's files come ahead, once the browser is idle.
    while (loaded := visitor.js(LOADED)) and not any("/bloodterm/" in p for p in loaded) and time.monotonic() < end: time.sleep(0.2)
    wrong = [p for p, has in loaded.items() if has != sum_of(program, p)]
    check(f"{what}: every file is this version's", len(loaded) > 6 and not wrong, (len(loaded), wrong))


def way(first, second, what):
    """`first` runs, and `second` takes its place."""
    program = start(first); visitor = Visitor(); print("      ", what, "in", visitor.name, flush=True)
    try:
        line.refused = "/bloodterm/"; visitor.open(); check(f"{what}: Home", visitor.home()); time.sleep(1.5)
        program.stop(); program = start(second); line.refused = None; line.asked.clear()
        check(f"{what}: the page that was open gets a terminal", visitor.home() and visitor.terminal(), visitor.__dict__.get("shown"))
        print("        it asked for", sorted({re.sub("[0-9a-f]{32}", "HASH", p) for p in line.asked if "view.js" in p}), flush=True)
        line.asked.clear(); visitor.reload(); check(f"{what}: Home after a reload", visitor.home()); is_new(what, visitor, program); check(f"{what}: a terminal", visitor.terminal(), visitor.__dict__.get("shown"))
        # WebKit has its own way with a file that a script asks for: it doesn't use the preload, and asks again when
        # the page is loaded again. It did before any file was kept, too.
        own = [p for p in line.asked if visitor.webkit and p.endswith("/page.wasm")]; files = [p for p in line.files() if p not in own]
        check(f"{what}: no file comes twice", len({p.rsplit("/kept/")[-1] for p in files}) == len(files), sorted(p for p in files if files.count(p) > 1))
        for again in "reload", "open":
            line.asked.clear(); getattr(visitor, again)(); check(f"{what}: Home once more", visitor.home()); is_new(what, visitor, program)
            if "/kept/" in program.index: check(f"{what}: {again} asks only for the page itself", "/" in line.asked and not [p for p in line.files() if again == "open" or p not in own], line.asked)
            is_whole(what, visitor, program)
        # This page has the terminal's files already.
        program.stop(); program = start(first); line.asked.clear()
        check(f"{what}, and back: the page that was open", visitor.home() and visitor.terminal(), visitor.__dict__.get("shown"))
        visitor.reload(); check(f"{what}, and back: Home after a reload", visitor.home()); is_new(f"{what}, and back", visitor, program); is_whole(f"{what}, and back", visitor, program)
        check(f"{what}, and back: a terminal", visitor.terminal(), visitor.__dict__.get("shown"))
    except Exception: check(f"{what}: the way goes to its end", False, traceback.format_exc()[-1500:])
    finally: line.refused = None; visitor.leave(); program.stop()


hc("server", "start"); web = None
try:
    agent = Agent("blood", BLOOD, "one", False); layout(space("one", "Engine", HERDR["HOME"], agent.address)); time.sleep(0.5); agent.shell("printf '\\033[2J\\033[Hfirst text' >/dev/tty"); line = Line()
    log = open(f"{FOLDER}/driver.log", "w"); web = subprocess.Popen([DRIVER, f"--port={PORT + 1}"], stdin=subprocess.DEVNULL, stdout=log, stderr=log, env={**environment("web"), "MOZ_HEADLESS": "1"}, start_new_session=True)
    for _ in range(200):
        try: driver("GET", "/status"); break
        except OSError: time.sleep(0.05)
    way(BLOOD, OTHER, "one to other"); way(OTHER, BLOOD, "other to one")
finally:
    if web: web.terminate(); web.wait(10)
    for p in Program.every: p.stop()
    hc("server", "stop")
print("failed:", failed or "nothing")
sys.exit(bool(failed))
