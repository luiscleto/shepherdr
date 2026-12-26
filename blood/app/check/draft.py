"""A second person at a terminal of Herdr Core. Until they press Enter, Core holds back what a program types."""
import json, socket, struct, threading


class Draft:
    """Somebody else at the terminal, who types something and doesn't enter it"""

    def __init__(self, core_socket, terminal):
        self.s = socket.socket(socket.AF_UNIX)
        self.s.connect(core_socket)
        self.r = self.s.makefile("rb")
        self.s.sendall(json.dumps({"jsonrpc": "2.0", "id": 0, "method": "hello", "params": {"generation": 1, "framed": True}}).encode() + b"\n")
        self.r.readline()
        self.frame(0, json.dumps({"jsonrpc": "2.0", "id": 1, "method": "terminal.attach", "params": {"terminal": terminal, "cols": 80, "rows": 24, "observe": False}}).encode())
        while True:
            channel, kind, data = self.read()
            if channel == 0 and kind == 0: break
        reply = json.loads(data)
        if "error" in reply: raise SystemExit(f"attach: {reply}")
        self.channel = reply["result"]["channel"]
        threading.Thread(target=self.drain, daemon=True).start()

    def frame(self, channel, data): self.s.sendall(struct.pack("<IBI", channel, 0, len(data)) + data)

    def read(self):
        channel, kind, size = struct.unpack("<IBI", self.r.read(9))
        return channel, kind, self.r.read(size)

    def drain(self):
        try:
            while True: self.read()
        except Exception: pass

    def type(self, text): self.frame(self.channel, text.encode())
