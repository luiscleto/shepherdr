"""A headless Chromium for the checks, spoken to over its debugging port."""
import base64, json, os, socket, struct, subprocess, time, urllib.request


class Browser:
    def __init__(self, program, folder, port, *options):
        env = {"HOME": folder, "PATH": "/nonexistent", "TMPDIR": folder, "XDG_RUNTIME_DIR": folder, "XDG_CONFIG_HOME": folder, "XDG_CACHE_HOME": folder}
        os.makedirs(folder, exist_ok=True)
        self.port = port
        self.process = subprocess.Popen([program, "--headless=new", f"--remote-debugging-port={port}", f"--user-data-dir={folder}/profile", "--no-first-run", "--disable-gpu", "--disable-background-networking",
            "--disable-component-update", "--no-default-browser-check", *options, "about:blank"], env=env, stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, start_new_session=True)
        end = time.monotonic() + 15
        while True:
            try: self.main = Tab(port, json.load(urllib.request.urlopen(f"http://127.0.0.1:{port}/json/version"))["webSocketDebuggerUrl"]); break
            except OSError:
                if time.monotonic() > end: raise
                time.sleep(0.1)

    def tab(self, phone=False, beside=None):
        """A tab with cookies of its own, or with those of the tab `beside`."""
        context = beside.context if beside else self.main.call("Target.createBrowserContext")["browserContextId"]
        target = self.main.call("Target.createTarget", url="about:blank", browserContextId=context)["targetId"]
        tab = Tab(self.port, f"ws://127.0.0.1:{self.port}/devtools/page/{target}")
        for domain in ["Page", "Runtime", "Network"]: tab.call(domain + ".enable")
        if phone: tab.call("Emulation.setTouchEmulationEnabled", enabled=True)
        tab.context = context; tab.phone = phone; tab.size(390, 844) if phone else tab.size(1280, 800)
        return tab

    def stop(self): self.process.terminate(); self.process.wait(10)


class Tab:
    def __init__(self, port, address):
        self.s = socket.create_connection(("127.0.0.1", port), 30); self.f = self.s.makefile("rb"); self.number = 0; self.events = []
        self.s.sendall(f"GET {address.split(str(port), 1)[1]} HTTP/1.1\r\nHost: 127.0.0.1:{port}\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: AAAAAAAAAAAAAAAAAAAAAA==\r\n\r\n".encode())
        while self.f.readline() != b"\r\n": pass

    def next(self):
        whole = b""
        while True:
            a, b = self.f.read(2); n = b & 127
            if n == 126: n, = struct.unpack(">H", self.f.read(2))
            elif n == 127: n, = struct.unpack(">Q", self.f.read(8))
            whole += self.f.read(n)
            if a & 128: return json.loads(whole)

    def call(self, method, **params):
        self.number += 1; data = json.dumps({"id": self.number, "method": method, "params": params}).encode()
        size = bytes([128 | len(data)]) if len(data) < 126 else b"\xfe" + struct.pack(">H", len(data)) if len(data) < 65536 else b"\xff" + struct.pack(">Q", len(data))
        self.s.sendall(b"\x81" + size + b"\0\0\0\0" + data)
        while (reply := self.next()).get("id") != self.number: self.events.append(reply)
        assert "error" not in reply, (method, reply)
        return reply["result"]

    def js(self, text):
        got = self.call("Runtime.evaluate", expression=text, returnByValue=True, awaitPromise=True)
        assert "exceptionDetails" not in got, got["exceptionDetails"]
        return got["result"].get("value")

    def until(self, text, seconds=8):
        end = time.monotonic() + seconds
        while time.monotonic() < end:
            # A page that was just opened may have no body yet.
            if self.js(f"!!document.body && ({text})"): return True
            time.sleep(0.05)
        return False

    def size(self, width, height): self.call("Emulation.setDeviceMetricsOverride", width=width, height=height, deviceScaleFactor=2 if self.phone else 1, mobile=self.phone)
    def open(self, address): self.call("Page.navigate", url=address)
    def text(self): return self.js("document.body?.innerText ?? ''")
    def shot(self, path): open(path, "wb").write(base64.b64decode(self.call("Page.captureScreenshot", format="png")["data"]))
    def thrown(self): return [e for e in self.events if e["method"] == "Runtime.exceptionThrown"]

    def press(self, words):
        """Presses the button that shows or is named so, with a mouse or a finger, once it is there."""
        found = f"[...document.querySelectorAll('button')].find(e => e.offsetParent && ((e.getAttribute('aria-label') || '') + ' ' + e.innerText).includes({json.dumps(words)}))"
        assert self.until(f"!!({found})"), (words, self.text())
        self.js(f"({found}).scrollIntoView({{block: 'nearest'}})")
        x, y = self.js(f"(r => [r.x + r.width / 2, r.y + r.height / 2])(({found}).getBoundingClientRect())")
        if self.phone:
            self.call("Input.dispatchTouchEvent", type="touchStart", touchPoints=[{"x": x, "y": y}]); self.call("Input.dispatchTouchEvent", type="touchEnd", touchPoints=[])
        else:
            for kind in ["mousePressed", "mouseReleased"]: self.call("Input.dispatchMouseEvent", type=kind, x=x, y=y, button="left", clickCount=1)

    def type(self, text):
        for c in text:
            code = "Enter" if c == "\r" else "Key" + c.upper()
            self.call("Input.dispatchKeyEvent", type="keyDown", key="Enter" if c == "\r" else c, code=code, text=c, windowsVirtualKeyCode=ord(c.upper())); self.call("Input.dispatchKeyEvent", type="keyUp", key=c, code=code)
