"""Compares who may ask what when sign-in is on: today's program and `check PORT protected`.

    protected.py GO_PORT BLOOD_PORT

Today's program must run with `-public-origin https://a.example`. Only the refusals are compared, with
their headers. Any other answer counts as passed, because the addresses themselves are not built yet.
"""
import itertools, re, socket, sys
from concurrent.futures import ThreadPoolExecutor

PORTS = [int(p) for p in sys.argv[1:3]]
METHODS = ["GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "get"]
PATHS = ["/", "/healthz", "/tickets", "/api", "/api/", "/apix", "/api/none", "/api/home", "/api/terminal", "/api/devices", "/api/auth/sign-in/begin",
         "/api/auth/sign-out", "/api/terminal/files", "/%61pi/devices", "/api/devices/", "/api/%ff", "/api/shared/a%2Fb", "/api//devices", "/x/../api/devices", "https://a.example/api/devices"]
HOSTS = ["a.example", "A.example", "a.example:443", "a.example:PORT", "b.example", "localhost:PORT", "127.0.0.1:PORT", ""]
JSON, FILE, SAME = "Content-Type: application/json", "Content-Type: application/octet-stream", "Origin: https://a.example"
ORIGINS = [[], [SAME], [SAME, SAME], ["Origin: https://a.example/"], ["Origin: http://a.example"], ["Origin: null"], ["Origin: https://b.example"], ["Origin:"]]
TYPES = [[], [JSON], [FILE], [JSON, JSON], [JSON + "; charset=utf-8"], ["Content-Type: Application/JSON"], ["Content-Type: text/plain"]]
UPGRADES = [[], ["Connection: keep-alive, Upgrade", "Upgrade: websocket"], ["Connection: upgrade", "Upgrade: h2c, WebSocket"], ["Upgrade: websocket"]]
REFUSALS = [b"This address cannot use Shepherdr.", b"This request cannot use Shepherdr.", b"Not found.", b"Sign in again."]

cases = [(m, p, h, o, t, []) for m, p, h, o, t in itertools.product(METHODS, PATHS, HOSTS[:1], ORIGINS, TYPES)]
cases += [(m, p, h, [SAME], [JSON], []) for m, p, h in itertools.product(METHODS, PATHS, HOSTS[1:])]
cases += [(m, p, "a.example", o, [], u) for m, p, o, u in itertools.product(METHODS[:3], PATHS, ORIGINS, UPGRADES[1:])]


def ask(port, case):
    method, path, host, *more = case
    lines = [f"{method} {path} HTTP/1.1", f"Host: {host}".replace("PORT", str(port)), *itertools.chain(*more), "Content-Length: 2"]
    if not more[2]: lines.append("Connection: close")
    with socket.create_connection(("127.0.0.1", port), 10) as s:
        s.sendall(("\r\n".join(lines) + "\r\n\r\n{}").encode())
        if more[2]: s.shutdown(socket.SHUT_WR)
        got = b""
        try:
            while data := s.recv(65536): got += data
        except ConnectionError: pass
    status, (head, _, body) = got[9:12], got.partition(b"\r\n\r\n")
    refused = status in (b"401", b"403", b"404", b"421") and b"Content-Type: application/json" in head
    if not refused: return "passed" if status != b"400" else "400"
    if method != "HEAD": assert any(r in body for r in REFUSALS), body
    lines = sorted(l for l in head.split(b"\r\n") if re.match(rb"HTTP|Content-|Cache|Connection", l) and not l.startswith(b"Content-Security"))
    return lines, body


def both(case): return case, ask(PORTS[0], case), ask(PORTS[1], case)


with ThreadPoolExecutor(16) as pool: done = list(pool.map(both, cases))
bad = [d for d in done if d[1] != d[2]]
for case, go, blood in bad[:10]: print("DIFFERENT", case, "\n   go   ", go, "\n   blood", blood)
print(f"{len(done) - len(bad)} of {len(done)} alike, {sum(d[1] == 'passed' for d in done)} of them passed")
sys.exit(bool(bad))
