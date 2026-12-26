"""A relay between a Shepherdr and a real Herdr."""
from tools import *


class Relay:
    """Stands between a Shepherdr and a real Herdr, writes down each request, and may change an answer."""
    def __init__(self, path, target, change=lambda line: line):
        self.asked, self.change = [], change
        self.listener = socket.socket(socket.AF_UNIX); self.listener.bind(path); self.listener.listen(64)
        threading.Thread(target=self.accept, daemon=True).start()
        self.path, self.target = path, target

    def accept(self):
        while True:
            try: a = self.listener.accept()[0]
            except OSError: return
            b = socket.socket(socket.AF_UNIX)
            try: b.connect(self.target)
            except OSError: a.close(); continue
            for step in (self.requests, self.answers): threading.Thread(target=step, args=(a, b), daemon=True).start()

    def requests(self, a, b):
        try:
            while data := a.recv(1 << 16):
                for m in re.finditer(rb'"id":("[^"]*"|\d+)[^\n]*?"method":"([a-z_.]+)"|"method":"([a-z_.]+)"[^\n]*?"id":("[^"]*"|\d+)', data):
                    self.asked.append(((m[1] or m[4]).decode(), (m[2] or m[3]).decode()))
                b.sendall(data)
        except OSError: pass
        try: b.shutdown(socket.SHUT_WR)
        except OSError: pass

    def answers(self, a, b):
        try:
            with b.makefile("rb") as f:
                a.sendall(self.change(f.readline()))
                while data := f.read1(1 << 16): a.sendall(data)
        except OSError: pass
        for s in (a, b):
            try: s.shutdown(socket.SHUT_RDWR)
            except OSError: pass

    def close(self): self.listener.close(); os.remove(self.path)
