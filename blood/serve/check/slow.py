"""A terminal whose Herdr side is slow. The server must stop reading, go on writing, and still see
when the browser is lost.

    slow.py PORT      about ten seconds
"""
import base64, re, socket, struct, sys, time

PORT = int(sys.argv[1])
KEY = base64.b64encode(b"0123456789abcdef").decode()
failed = []


def check(what, good, more=""):
    print(("ok   " if good else "FAIL ") + what, more, flush=True)
    if not good: failed.append(what)


def order(n, size=0):
    data = b"%0*d" % (size, n)
    return bytes([0x81]) + (bytes([0x80 | len(data)]) if len(data) < 126 else b"\xfe" + struct.pack(">H", len(data))) + bytes(4) + data


class Terminal:
    def __init__(self):
        self.s = socket.create_connection(("127.0.0.1", PORT), 5)
        self.s.sendall(f"GET /api/terminal HTTP/1.1\r\nHost: 127.0.0.1:{PORT}\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: {KEY}\r\nOrigin: http://127.0.0.1:{PORT}\r\n\r\n".encode())
        self.got = b""
        while b"\r\n\r\n" not in self.got: self.got += self.s.recv(4096)
        assert self.got.startswith(b"HTTP/1.1 101"), self.got
        self.got = self.got.partition(b"\r\n\r\n")[2]

    def message(self, answers=True):
        """The next message's opcode and data. Answers pings, unless it can't send now."""
        def need(n):
            while len(self.got) < n:
                more = self.s.recv(65536)
                if not more: raise EOFError
                self.got += more
        need(2); n, at = self.got[1] & 127, 2
        if n == 126: need(4); n, at = struct.unpack(">H", self.got[2:4])[0], 4
        need(at + n)
        opcode, data, self.got = self.got[0] & 15, self.got[at:at + n], self.got[at + n:]
        if opcode == 9 and answers: self.s.sendall(b"\x8a\x80" + bytes(4))
        return opcode, data


def held():
    with socket.create_connection(("127.0.0.1", PORT), 5) as s:
        s.sendall(f"GET /count HTTP/1.1\r\nHost: 127.0.0.1:{PORT}\r\nConnection: close\r\n\r\n".encode())
        got = b""
        while part := s.recv(4096): got += part
    return int(re.search(rb"\r\n\r\n(\d+)", got)[1])


def nothing_is_lost():
    t, events = Terminal(), []
    t.s.sendall(order(1_000_500) + order(5) * 300)
    try:
        while len(events) < 1500:
            opcode, data = t.message()
            if opcode == 1: events.append(int(data.split()[1]))
    except (EOFError, OSError): pass
    check("300 orders behind a slow side all arrive, in order", events == list(range(1, 1501)), len(events))
    t.s.close()


def waits_and_goes_on():
    t = Terminal()
    t.s.sendall(b"".join(order(n) for n in [1_003_500] + [1] * 8))
    began, pings = time.monotonic(), []
    # More than any buffer holds. The browser has to wait with it.
    t.s.setblocking(False)
    sent, block = 0, order(1, 1000) * 50
    while time.monotonic() - began < 1:
        try: sent += t.s.send(block[sent % len(block):])
        except BlockingIOError: time.sleep(0.01)
        except OSError: return check("the browser has to wait", False, "the connection ended")
    check("the browser has to wait", 0 < sent < 30_000_000, f"after {sent / 1e6:.1f} MB")
    t.s.settimeout(5)
    while True:
        opcode, data = t.message(False)
        if opcode == 9: pings.append(time.monotonic() - began)
        if opcode == 1: break
    check("writing goes on meanwhile", bool(pings) and pings[0] < 3, [round(p, 1) for p in pings])
    check("and then reading too", 3 < time.monotonic() - began < 5, data[:8])
    t.s.close()


def lost():
    before = held()
    t = Terminal()
    t.s.sendall(b"".join(order(n) for n in [1_020_000] + [1] * 8))
    time.sleep(0.3)
    open_now = held()
    t.s.setsockopt(socket.SOL_SOCKET, socket.SO_LINGER, struct.pack("ii", 1, 0)); t.s.close()
    began = time.monotonic()
    while held() != before and time.monotonic() - began < 8: time.sleep(0.02)
    check("a lost browser is noticed", open_now == before + 2 and time.monotonic() - began < 0.5, f"after {(time.monotonic() - began) * 1000:.0f} ms")


for part in (lost, nothing_is_lost, waits_and_goes_on): part()
sys.exit(bool(failed))
