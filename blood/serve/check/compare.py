#!/usr/bin/env python3
"""Sends the same bytes to the Go server and the Blood one and compares what comes back.

    compare.py GO_PORT BLOOD_PORT            the written cases (about ten seconds)
    compare.py GO_PORT BLOOD_PORT idle       the one minute idle limit
    compare.py GO_PORT BLOOD_PORT stops      when pages that stop reading are cut off, 25 seconds
    compare.py GO_PORT BLOOD_PORT random N [SEED]   N random changes of the written cases
    compare.py GO_PORT BLOOD_PORT program [N]       the whole programs: today's Shepherdr and this one,
                                                    with N random changes too


Both ports must have the same number of digits, and differ only in the last. An answer is its bytes (without the date), whether
the connection was closed, and when, to half a second.
"""
import asyncio, base64, random, re, socket, struct, sys, time
from concurrent.futures import ThreadPoolExecutor

PORTS = [int(sys.argv[1]), int(sys.argv[2])]
again = 0
page = []   # what `/` is in either program: two pages, on purpose
KEY = base64.b64encode(b"0123456789abcdef").decode()


def req(line, *headers, body=b"", host="127.0.0.1:PORT"):
    lines = [line] + ([f"Host: {host}"] if host is not None else []) + list(headers)
    return "\r\n".join(lines).encode("latin-1") + b"\r\n\r\n" + body


def post(path, body, *headers):
    return req(f"POST {path} HTTP/1.1", "Origin: http://127.0.0.1:PORT", *headers, body=body)


def frame(opcode, data=b"", fin=True, mask=b"\x01\x02\x03\x04", rsv=0, wide=0):
    n = len(data)
    head = bytes([(0x80 if fin else 0) | rsv | opcode])
    bit = 0x80 if mask else 0
    if wide == 0 and n < 126: head += bytes([bit | n])
    elif wide <= 2 and n < 65536: head += bytes([bit | 126]) + struct.pack(">H", n)
    else: head += bytes([bit | 127]) + struct.pack(">Q", n)
    if mask: data = mask + bytes(b ^ mask[i % 4] for i, b in enumerate(data))
    return head + data


def upgrade(*changes, path="/api/home", line=None, host="127.0.0.1:PORT"):
    headers = {"Connection": "Upgrade", "Upgrade": "websocket", "Sec-WebSocket-Version": "13",
               "Sec-WebSocket-Key": KEY, "Origin": "http://127.0.0.1:PORT"}
    for name, value in changes:
        if value is None: headers.pop(name)
        else: headers[name] = value
    return req(line or f"GET {path} HTTP/1.1", *[f"{k}: {v}" for k, v in headers.items()], host=host)


PING = req("GET /healthz HTTP/1.1")
UP = upgrade()
CASES = {}


def case(name, *parts, hold=0.8, end=False):
    """parts: bytes to send, or a number of seconds to wait."""
    assert name not in CASES, name
    CASES[name] = (parts, hold, end)


# First lines
for m in ["GET", "HEAD", "OPTIONS", "TRACE", "CONNECT", "BREW", "get", "PATCH", "PUT", "DELETE", "G@T", "G!T", ""]:
    case(f"method {m or 'none'}", req(f"{m} / HTTP/1.1", "Origin: http://127.0.0.1:PORT"), PING)
for v in ["HTTP/1.0", "HTTP/1.1", "HTTP/1.2", "HTTP/2.0", "HTTP/0.9", "HTTP/1.10", "HTTP/3", "http/1.1", "HTTP/1.x", "", "HTTP/1.1 x"]:
    case(f"version {v or 'none'}", req(f"GET /healthz {v}".rstrip() if not v else f"GET /healthz {v}"), PING)
for t in ["/", "//", "/./a", "/a/../b", "/a//b", "/a/", "/%2e%2e/a", "/%2Fa", "/%zz", "/%", "/%2", "/a%00b", "/a b", "/\x01", "/\x7f",
          "/é", "/a?b=%zz", "/?a;b", "/#x", "/a#b?c", "a", "*", "?x", "", "http://127.0.0.1:PORT/healthz", "http://evil/healthz",
          "https://127.0.0.1:PORT/a", "HTTP://127.0.0.1:PORT/healthz", "http:/a", "http:a", "//evil/healthz", "///a", "/healthz/", "/healthz?x",
          "/item/a%2Fb/part", "/item//part", "/item/x/part/", "/item/a%20b/part", "/item/%/part", "/item/x", "/item/..%2f/part", "/item/%2f/part", "/item/%2F", "/item/%2f%2f/part",
          "http://u@127.0.0.1:PORT/healthz", "http://[::1]:PORT/healthz", "http://[::1/healthz", "http://127.0.0.1:x/a", "/:a", "a:b", "1:b",
          "/a\\b", "/<\">", "/[a]", "/a+b", "/%41%7e", "/...", "/a/./", "/a/..", "/~a!$&'()*+,;=:@"]:
    case(f"target {t!r}", req(f"GET {t} HTTP/1.1"), PING)
    case(f"target delete {t!r}", req(f"DELETE {t} HTTP/1.1", "Origin: http://127.0.0.1:PORT"))
for m, p in [("GET", "/item/exact"), ("POST", "/item/exact"), ("PUT", "/item/exact"), ("DELETE", "/item/exact"), ("POST", "/item/x/part"),
             ("HEAD", "/item/x/part"), ("POST", "/healthz"), ("PUT", "/nothing"), ("DELETE", "/healthz"), ("GET", "/echo"), ("HEAD", "/long"),
             ("CONNECT", "/healthz"), ("CONNECT", "//a/../b"), ("POST", "/item//exact"), ("DELETE", "/item//x?q=1"), ("GET", "/item/a/../b/part?x=y")]:
    case(f"route {m} {p}", req(f"{m} {p} HTTP/1.1", "Origin: http://127.0.0.1:PORT"), PING)
case("connect authority", req("CONNECT 127.0.0.1:PORT HTTP/1.1"), PING)
case("options star", req("OPTIONS * HTTP/1.1"), PING)
case("options star 1.0", req("OPTIONS * HTTP/1.0"))
case("options star body", req("OPTIONS * HTTP/1.1", "Content-Length: 5", body=b"hello"), PING)
case("star post", post("*", b"hi", "Content-Length: 2"), PING)
case("empty lines first", b"\r\n\r\n", PING)
case("line feeds only", req("GET /healthz HTTP/1.1").replace(b"\r\n", b"\n"), PING)
case("long target", req("GET /" + "a" * 9000 + " HTTP/1.1"), PING)
case("two spaces", req("GET  /healthz HTTP/1.1"), PING)
case("tabs", req("GET\t/healthz\tHTTP/1.1"), PING)
case("binary", bytes(range(256)) * 4)
case("tls", bytes.fromhex("1603010200010001fc0303") + b"\0" * 100, end=True)

# Hosts
for h in ["127.0.0.1", "localhost:PORT", "LOCALHOST:PORT", "[::1]:PORT", "evil:PORT", "", "127.0.0.1:PORT ", "a b", "127.0.0.1:PORT/", "é", "a,b",
          "127.0.0.1.:PORT", "0x7f.1:PORT", "[::1%25x]:PORT", "::1:PORT", "127.0.0.1:0PORT"]:
    case(f"host {h!r}", req("GET /healthz HTTP/1.1", host=h), PING)
case("no host", req("GET /healthz HTTP/1.1", host=None), PING)
case("no host 1.0", req("GET /healthz HTTP/1.0", host=None))
case("two hosts", req("GET /healthz HTTP/1.1", "Host: 127.0.0.1:PORT"), PING)
case("host other target", req("GET http://127.0.0.1:PORT/healthz HTTP/1.1", host="evil"), PING)

# Header lines
for h in ["A", "A:", ": b", " A: b", "A : b", "A\t: b", "A: b\r\n c", "A: b\r\n\tc", "A: \x01", "A: \x00", "A: \x7f", "A: é", "A: \t", "é: b", "A(: b", "A: b\rc",
          "a" * 5000 + ": b", "A: " + "b" * 70000, "Connection: close", "Connection: keep-alive", "Connection: Close, x", "Connection: x,close", "Connection: closed",
          "Connection: close\r\nConnection: keep-alive", "Connection: keep-alive\r\nConnection: close", "Upgrade: h2c", "Expect: 100-continue", "Expect: x", "Expect: 100-Continue",
          "Expect: ", "Transfer-Encoding: chunked", "Transfer-Encoding: gzip", "Transfer-Encoding: identity", "Transfer-Encoding: gzip, chunked", "Transfer-Encoding: Chunked",
          "Transfer-Encoding: chunked\r\nTransfer-Encoding: chunked", "Transfer-Encoding: chunked\r\nContent-Length: 3", "Transfer-Encoding: ", "Content-Length: 0", "Content-Length: ",
          "Content-Length: -1", "Content-Length: +1", "Content-Length: 1x", "Content-Length: 0\r\nContent-Length: 0", "Content-Length: 0\r\nContent-Length: 1", "Content-Length: 0, 0",
          "Content-Length: 99999999999999999999", "Content-Length: 00", "Trailer: A", "Trailer: Content-Length", "Transfer-Encoding: chunked\r\nTrailer: Content-Length", "Range: bytes=0-1", "Origin: http://evil", "Cookie: a=b"]:
    case(f"header {h[:60]!r}", req("GET /healthz HTTP/1.1", h), PING, end=True)
    case(f"header 1.0 {h[:60]!r}", req("GET /healthz HTTP/1.0", h), PING, end=True)
BOTH = "Connection: keep-alive\r\nConnection: close"
for path in ["GET /healthz", "POST /echo", "POST /small", "GET /page", "GET /item/x/part", "HEAD /healthz"]:
    for version in ["1.0", "1.1"]:
        for says in [BOTH, "Connection: close, keep-alive", "Connection: keep-alive", "Connection: x close, keep-alive", "Connection: x keep-alive, close", "Connection: x keep-alive", "Connection: x close", "Connection: :close,Keep-Alive", "Connection: keep-alive\r\nConnection: x close"]:
            for body in [b"", b"abc", b"GET /item/x/part HTTP/1.1\r\nHost: 127.0.0.1:PORT\r\n\r\n", b"=" * 300_000]:
                size = len(body.replace(b"PORT", b"12345"))
                case(f"both {path} {version} {says[11:]!r} {size}", req(f"{path} HTTP/{version}", "Origin: http://127.0.0.1:PORT", says, f"Content-Length: {size}") + body, PING, end=True)
for n in [495, 498, 499, 500, 501, 600]:
    case(f"{n} headers", req("GET /healthz HTTP/1.1", *[f"A{i}: b" for i in range(n)]), PING)
case("huge header", req("GET /healthz HTTP/1.1", "A: " + "b" * 1_100_000), hold=1.5)
case("almost huge header", req("GET /healthz HTTP/1.1", "A: " + "b" * 1_040_000), PING, hold=1.5)
case("http 1.0 keep-alive", req("GET /healthz HTTP/1.0", "Connection: keep-alive"), PING)
case("http 1.0 keep-alive long", req("GET /long HTTP/1.0", "Connection: keep-alive"))
case("http 1.0 keep-alive head", req("HEAD /long HTTP/1.0", "Connection: keep-alive"), PING)
case("http 1.0 keep-alive refused", req("GET /healthz HTTP/1.0", "Connection: keep-alive", host="evil"), PING)

# Origins
for o in [None, "http://127.0.0.1:PORT", "http://localhost:PORT", "null", "", "http://127.0.0.1:PORT/", "HTTP://127.0.0.1:PORT", "https://127.0.0.1:PORT", "http://evil"]:
    for m in ["GET", "POST", "DELETE", "OPTIONS"]:
        case(f"origin {o!r} {m}", req(f"{m} /item/exact HTTP/1.1", *([f"Origin: {o}"] if o is not None else [])), PING)
case("two origins", req("POST /item/exact HTTP/1.1", "Origin: http://127.0.0.1:PORT", "Origin: http://127.0.0.1:PORT"), PING)

# Bodies
CH = "Transfer-Encoding: chunked"
for path in ["/echo", "/small", "/item/exact", "/nothing"]:
    case(f"body {path}", post(path, b"hello", "Content-Length: 5"), PING)
    case(f"body short {path}", post(path, b"hel", "Content-Length: 5"), end=True)
    case(f"body cut then rest {path}", post(path, b"hel", "Content-Length: 5"), 0.2, b"lo" + PING)
    case(f"body late {path}", post(path, b"hel", "Content-Length: 5"), hold=4)
    case(f"body 1001 {path}", post(path, b"x" * 1001, "Content-Length: 1001"), PING)
    case(f"body 1000 {path}", post(path, b"x" * 1000, "Content-Length: 1000"), PING)
    for n in [262143, 262144, 262145, 400000]:
        case(f"body {n} {path}", post(path, b"x" * n, f"Content-Length: {n}"), PING, hold=1.5)
        case(f"body {n} chunked {path}", post(path, b"%x\r\n" % n + b"x" * n + b"\r\n0\r\n\r\n", CH), PING, hold=1.5)
    for b in [b"5\r\nhello\r\n0\r\n\r\n", b"0\r\n\r\n", b"5\nhello\n0\n\n", b"5;a=b\r\nhello\r\n0\r\n\r\n", b"5 \r\nhello\r\n0\r\n\r\n", b"05\r\nhello\r\n0\r\n\r\n", b"5\r\nhelloX\r\n0\r\n\r\n",
              b"g\r\n", b"\r\n", b"-1\r\n", b"fffffffffffffffff\r\n", b"ffffffffffffffff\r\n", b"ffffffffffffffff\r\nabc", b"dfffffffffffffff\r\nabc", b"7fffffffffffffff\r\nabc", b"8000000000000000\r\nabc", b"ffffffffffffe000\r\nabc", b"ffffffffffffdff0\r\nabc", b"5\r\nhello\r\n0\r\nA: b\r\n\r\n", b"5\r\nhello\r\n0\r\nbad\r\n\r\n", b"5\r\nhello\r\n0\r\n",
              b"5;" + b"a" * 5000 + b"\r\nhello\r\n0\r\n\r\n", b"A\r\n0123456789\r\n0\r\n\r\n", b"1\r\na\r\n" * 300 + b"0\r\n\r\n", b"0x5\r\nhello\r\n0\r\n\r\n", b"5\r\nhel"]:
        case(f"chunks {path} {b[:40]!r}", post(path, b, CH), PING, end=True)
    case(f"continue {path}", post(path, b"", "Content-Length: 5", "Expect: 100-continue"), 0.3, b"hello", PING)
    case(f"continue chunked {path}", post(path, b"", CH, "Expect: 100-continue"), 0.3, b"5\r\nhello\r\n0\r\n\r\n", PING)
    case(f"continue empty {path}", post(path, b"", "Content-Length: 0", "Expect: 100-continue"), PING)
    case(f"close with body {path}", post(path, b"hello", "Content-Length: 5", "Connection: close"), PING)
    case(f"after post {path}", post(path, b"hello", "Content-Length: 5"), b"\r\n\r\n", PING)
    case(f"after post five {path}", post(path, b"hello", "Content-Length: 5"), b"\r\n\r\n\n", PING)
case("get with body", req("GET /healthz HTTP/1.1", "Content-Length: 5", body=b"hello"), PING)
case("get with late body", req("GET /healthz HTTP/1.1", "Content-Length: 5"), hold=4)
case("slow body", post("/echo", b"", "Content-Length: 30"), *[x for _ in range(10) for x in (0.4, b"abc")], hold=1)

# Many at once, slow and cut heads
case("three at once", PING * 3)
case("one by one", *[PING[i:i + 1] for i in range(len(PING))])
case("nothing", hold=6)
case("half a head", PING[:20], hold=6)
case("half a head closed", PING[:20], end=True)
case("head without end", PING[:-2], end=True)
case("closed at once", end=True)
case("slow second", PING, 0.3, PING[:10], hold=6)
case("three bytes after", PING, 0.3, b"GET", hold=6)

# WebSockets, the handshake
case("ws plain", UP, hold=3)
for name, value in [("Connection", None), ("Connection", "keep-alive, Upgrade"), ("Connection", "upgrade"), ("Connection", "Upgrade x"), ("Connection", "x;y, Upgrade"), ("Connection", "Upgrade, "),
                    ("Connection", ",Upgrade"), ("Upgrade", None), ("Upgrade", "WebSocket"), ("Upgrade", "h2c"), ("Upgrade", "h2c, websocket"), ("Upgrade", "websocket/13"),
                    ("Sec-WebSocket-Version", None), ("Sec-WebSocket-Version", "12"), ("Sec-WebSocket-Version", "8, 13"), ("Sec-WebSocket-Version", "13 "),
                    ("Sec-WebSocket-Key", None), ("Sec-WebSocket-Key", ""), ("Sec-WebSocket-Key", "abc"), ("Sec-WebSocket-Key", KEY[:-1]), ("Sec-WebSocket-Key", KEY + "="),
                    ("Sec-WebSocket-Key", base64.b64encode(b"x" * 15).decode()), ("Sec-WebSocket-Key", base64.b64encode(b"x" * 17).decode()), ("Sec-WebSocket-Key", "MDEyMzQ1Njc4OWFiY2RlZh=="),
                    ("Origin", None), ("Origin", "http://evil"), ("Origin", "http://localhost:PORT"), ("Sec-WebSocket-Protocol", "chat"), ("Sec-WebSocket-Extensions", "permessage-deflate"),
                    ("Content-Length", "0"), ("Content-Length", "3")]:
    case(f"ws {name}: {value}", upgrade((name, value)), hold=1)
case("ws post", upgrade(line="POST /api/home HTTP/1.1"), PING)
case("ws head", upgrade(line="HEAD /api/home HTTP/1.1"), PING)
case("ws 1.0", upgrade(line="GET /api/home HTTP/1.0"), hold=1)
case("ws elsewhere", upgrade(path="/healthz"), PING)
case("ws bad host", upgrade(host="evil"), PING)
case("ws talks first", UP + frame(1, b"=hi"), hold=1)
case("ws after ping", PING, UP, hold=1)

# WebSockets, messages
def ws(name, *parts, hold=0.8, end=False): case("ws " + name, UP, 0.2, *parts, hold=hold, end=end)
E = frame(1, b"=ok")
ws("echo", E)
ws("two", E + E)
ws("empty text", frame(1), E)
ws("binary", frame(2, b"=no"), E)
for n in [125, 126, 127, 1023, 1024, 1025, 65535, 65536, 70000]: ws(f"text {n}", frame(1, b"=" * n), E)
for w in [2, 3]: ws(f"longer length {w}", frame(1, b"=ok", wide=w), E)
ws("huge length", b"\x81\xff\x7f\xff\xff\xff\xff\xff\xff\xff" + b"abcd")
ws("negative length", b"\x81\xff\x80\0\0\0\0\0\0\0" + b"abcd")
ws("no mask", frame(1, b"=ok", mask=b""))
for r in [0x40, 0x20, 0x10]: ws(f"reserved {r}", frame(1, b"=ok", rsv=r))
ws("reserved ping", frame(9, b"", rsv=0x40))
for o in [3, 4, 5, 6, 7, 11, 12, 13, 14, 15]: ws(f"opcode {o}", frame(o, b"x"))
ws("ping", frame(9, b"hello"), E)
ws("ping 125", frame(9, b"h" * 125), E)
ws("ping 126", frame(9, b"h" * 126))
ws("ping cut", frame(9, b"h", fin=False))
ws("pong", frame(10, b"hello"), E)
ws("fragments", frame(1, b"=a", fin=False), frame(0, b"b", fin=False), frame(9, b"mid"), frame(0, b"c"))
ws("empty fragments", frame(1, b"", fin=False), frame(0, b"", fin=False), frame(0, b"=c"))
ws("fragments too long", frame(1, b"=" * 1000, fin=False), frame(0, b"b" * 24), 0.2, frame(1, b"=" * 1000, fin=False), frame(0, b"b" * 25))
ws("continue nothing", frame(0, b"x"))
ws("text in text", frame(1, b"=a", fin=False), frame(1, b"b"))
ws("bad utf-8", frame(1, b"=\xff\xfe"), E)
ws("two errors", b"\xf3\x05")
for c in [None, 1000, 1001, 1002, 1003, 1004, 1005, 1006, 1007, 1008, 1009, 1010, 1011, 1012, 1013, 1014, 1015, 1016, 2999, 3000, 4000, 4999, 5000, 0, 999]:
    ws(f"close {c}", frame(8, b"" if c is None else struct.pack(">H", c)), E)
ws("close reason", frame(8, b"\x03\xe8bye"), E)
ws("close 1 byte", frame(8, b"\x03"))
ws("close bad text", frame(8, b"\x03\xe8\xff"))
ws("close in fragments", frame(1, b"=", fin=False), frame(8, b"\x03\xe8"))
ws("end", end=True)
ws("byte by byte", *[x for b in frame(1, b"=slow") for x in (bytes([b]), 0.01)])
ws("half a message", frame(1, b"=slow")[:4], hold=2.5)


# The whole program: its files and addresses. The other cases ask for addresses it doesn't have, which
# is just as well.
# Files that both pages have, and some that neither has
PAGES = ["apple-touch-icon.png", "IBM-Plex-Mono-LICENSE.txt", "icon-192.png", "icon.svg",
         "index.html", "manifest.webmanifest", "service-worker.js", "", "nothing", "nothing.js", "a/b/icon.svg", "a/../icon.svg", "icon.svg/", "./icon.svg", "%69con.svg",
         "icon%2esvg", "%2e%2e/icon.svg", "..%2f..%2ficon.svg", "%2Fetc/passwd", "ICON.SVG", "icon.svg?x=1", "api", "api/", "api/x", "api//x", "/api/x", "API/x", "a/../api/x", "%61pi/x", "api%2fx", "apix", ".",
         "healthz/x", "a%00b", "%ff", "web/dist/icon.svg"]


# What the reviews tried
for path in ["/echo", "/late", "/item/exact"]:
    for name, headers, body in [
            ("length twice", ["Content-Length: 05", "Content-Length: 5"], b"hello"), ("same length twice", ["Content-Length: 5", "Content-Length: 5"], b"hello"),
            ("chunked and length", [CH, "Content-Length: 5"], b"5\r\nhello\r\n0\r\n\r\n"), ("chunked and bad length", [CH, "Content-Length: x"], b"5\r\nhello\r\n0\r\n\r\n"),
            ("chunked and short length", [CH, "Content-Length: 3"], b"5\r\nhello\r\n0\r\n\r\n"), ("chunked twice", [CH, CH], b"0\r\n\r\n"), ("gzip", ["Transfer-Encoding: gzip"], b"hello"),
            ("gzip, chunked", ["Transfer-Encoding: gzip, chunked"], b"0\r\n\r\n"), ("folded chunked", ["Transfer-Encoding:", " chunked"], b"0\r\n\r\n"),
            ("space before the colon", ["Content-Length : 5"], b"hello"), ("folded blank line", [CH, " "], b"0\r\n\r\n"), ("plus", ["Content-Length: +5"], b"hello"),
            ("minus", ["Content-Length: -5"], b"hello"), ("list", ["Content-Length: 5, 5"], b"hello"), ("huge", ["Content-Length: 9223372036854775808"], b"hello"),
            ("chunk space", [CH], b"5 ;a\r\nhello\r\n0\r\n\r\n"), ("chunk tab", [CH], b"5\t;a\r\nhello\r\n0\r\n\r\n"), ("chunk nul", [CH], b"5;\0\r\nhello\r\n0\r\n\r\n"),
            ("chunk vt", [CH], b"5;\x0b\r\nhello\r\n0\r\n\r\n"), ("long trailer", [CH], b"0\r\nA: " + b"b" * 5000 + b"\r\n\r\n"), ("long declared trailer", [CH, "Trailer: A"], b"0\r\nA: " + b"b" * 5000 + b"\r\n\r\n"),
            ("folded trailer", [CH], b"0\r\nA: b\r\n c\r\n\r\n"), ("bad trailer", [CH], b"0\r\n: b\r\n\r\n"), ("trailer framing", [CH, "Trailer: Content-Length"], b"0\r\nContent-Length: 5\r\n\r\n"),
            ("continue, x", ["Expect: 100-continue, x", "Content-Length: 5"], b"hello"), ("Continue", ["Expect: 100-Continue", "Content-Length: 5"], b"hello"), ("expect x", ["Expect: x", "Content-Length: 5"], b"hello")]:
        case(f"review {path} {name}", post(path, body, *headers), PING, end=True)
    for name, body in [("bare line ends", b"5\r\nhello\r\n0\r\n\n"), ("bare trailer", b"5\r\nhello\r\n0\r\nA: b\n\n")]: case(f"review {path} {name}", post(path, body, CH), hold=4)
case("review 1.0 chunked", req("POST /echo HTTP/1.0", "Origin: http://127.0.0.1:PORT", CH, body=b"0\r\n\r\n"), PING, end=True)
case("review 1.0 gzip", req("POST /echo HTTP/1.0", "Origin: http://127.0.0.1:PORT", "Transfer-Encoding: gzip", body=b"hello"), PING, end=True)
for h in ["127.0.0.1:PORT.", "127.0.0.1.:PORT", "LOCALHOST:PORT", "localhost.:PORT", "[0:0:0:0:0:0:0:1]:PORT", "[::1%lo]:PORT", "127.1:PORT", "0177.0.0.1:PORT", "2130706433:PORT", "127.0.0.1", "127.0.0.1:0PORT",
          "127.0.0.1.evil.example:PORT", "evil.example:PORT", "u@127.0.0.1:PORT", "127.0.0.1:PORT, evil", "0.0.0.0:PORT", "[::ffff:127.0.0.1]:PORT", "\t127.0.0.1:PORT ", "127.0.0.1:PORT\x0b"]:
    case(f"review host {h!r}", req("GET /healthz HTTP/1.1", host=h), PING, end=True)
    case(f"review whole address {h!r}", req(f"GET http://{h.strip()}/healthz HTTP/1.1", host=None), PING, end=True)
for name, headers in [("forwarded host", ["X-Forwarded-Host: 127.0.0.1:PORT", "Forwarded: host=127.0.0.1:PORT"]), ("second host", ["Host: 127.0.0.1:PORT"]), ("folded host", [" 127.0.0.1:PORT"])]:
    case(f"review {name}", req("GET /healthz HTTP/1.1", *headers, host="evil.example"), PING, end=True)
for name, headers in [("folded origin", ["Origin:", " http://127.0.0.1:PORT"]), ("origin folded on", ["Origin: http://127.0.0.1:PORT", " x"]), ("other name", ["Origin: http://[::1]:PORT"]), ("no-break space", ["Origin: http://127.0.0.1:PORT\xa0"])]:
    case(f"review {name}", req("POST /item/exact HTTP/1.1", *headers), PING, end=True)
for t in ["/..%2fmain.go", "/api%2fsecret", "/api%2fhome", "/a/../b?x=\xe9", '/a/../b?x="><script>', "/api/../healthz", "//evil.example/../a", "/%5cevil.example", "/cookies", "/COOKIES", "/refuse", "/api/%ff", "/%ff/../a"]:
    case(f"review target {t!r}", req(f"GET {t} HTTP/1.1", "Cookie: a=1", "cookie: b=2", "COOKIE:"), PING, end=True)
case("ws review nbsp upgrade", upgrade(("Connection", "\xa0Upgrade")), hold=1)
case("ws review two keys", UP[:-2] + f"Sec-WebSocket-Key: {KEY}\r\n\r\n".encode(), hold=1)
case("ws review spaced key", upgrade(("Sec-WebSocket-Key", f"  {KEY}\t")), hold=1)
case("ws 500 empty parts", UP, 0.1, frame(1, b"=a", fin=False) + frame(0, fin=False) * 500 + frame(0, b"b"), hold=1)
case("ws 50 pings", UP, 0.1, b"".join(frame(9, b"%d" % i) for i in range(50)) + frame(1, b"=a"), hold=1)
for n in [2 ** 63 - 1, 2 ** 63, 2 ** 64 - 1]: case(f"ws length {n}", UP, 0.1, b"\x81\xff" + struct.pack(">Q", n) + b"abcdef", hold=1)


def program_cases():
    for name in [n for n in CASES if n.startswith("ws ")]: del CASES[name]
    for path in PAGES:
        for method in ["GET", "HEAD", "POST", "OPTIONS"]:
            case(f"page {method} /{path}", req(f"{method} /{path} HTTP/1.1", "Origin: http://127.0.0.1:PORT"), PING)


async def talk(port, parts, hold, end):
    def fill(b): return b.replace(b"PORT", str(port).encode())
    reader, writer = await asyncio.open_connection("127.0.0.1", port, limit=1 << 22)
    begin, got, closed = time.monotonic(), bytearray(), None

    async def read():
        nonlocal closed
        try:
            while True:
                data = await reader.read(65536)
                if not data: break
                got.extend(data)
            closed = "closed"
        except ConnectionError:
            closed = "closed"      # whether it says so by a reset depends on timing
        return time.monotonic() - begin
    task = asyncio.create_task(read())
    try:
        for part in parts:
            if isinstance(part, (int, float)): await asyncio.sleep(part)
            else: writer.write(fill(part)); await writer.drain()
        if end: writer.write_eof()
    except (ConnectionError, OSError): pass
    try: when = await asyncio.wait_for(task, hold)
    except asyncio.TimeoutError: when = None
    writer.close()
    data = re.sub(rb"(?<!code )%d" % port, b"PORT", bytes(got))
    data = re.sub(rb"Date: [^\r]*GMT", b"Date: -", data).replace(b"script-src 'self';", b"script-src 'self' 'wasm-unsafe-eval';")
    if page and port == PORTS[0]: data = data.replace(page[0], page[1]).replace(b"Content-Length: %d\r\n" % len(page[0]), b"Content-Length: %d\r\n" % len(page[1]))
    return data, closed, when


def alike(a, b):
    if a[0] != b[0] or a[1] != b[1]: return False
    return a[2] is None or abs(a[2] - b[2]) < 0.5


def plainly(parts):
    """ODD-55. The same request, saying plainly whether the connection ends: `close` when any of its
    Connection headers has that word, else `keep-alive` when any has that. Go doesn't always see
    either. Blood must answer the first as Go answers the second."""
    if not parts or not isinstance(parts[0], bytes): return parts
    end = re.search(rb"\r?\n\r?\n", parts[0])
    if not end: return parts
    head, rest = parts[0][:end.start()], parts[0][end.start():]
    # A value may go on in a line that starts with a space.
    line = re.compile(rb"(?im)^connection:((?:[^\r\n]|\r?\n[ \t])*)(?:\r?\n|\Z)")
    words = [w for value in line.findall(head) for w in re.split(rb"[\s,]+", value.lower())]
    word = next((w for w in (b"close", b"keep-alive") if w in words), None)
    if not word: return parts
    head = line.sub(b"", head + b"\r\n") + b"Connection: " + word
    return (head + rest, *parts[1:])


def untagged(answer):
    """WEB-54, planned: a page file now has a tag, and says when its form depends on the browser.
    Everything else in the answer stays as it was. app/check/pages.py looks at the new parts."""
    return (re.sub(rb'(?m)^(Etag: "[0-9a-f]{32}"|Vary: Accept-Encoding)\r\n', b"", answer[0]), *answer[1:])


async def compare(name, spec, slots):
    """A reset can overtake an answer in either program, so a difference is tried three times."""
    global again
    async with slots:
        for attempt in range(3):
            again += attempt > 0
            go, blood = await asyncio.gather(*[talk(p, *spec) for p in PORTS], return_exceptions=True)
            if isinstance(go, Exception) or isinstance(blood, Exception): continue
            if alike(go, blood): return name, go, blood, "alike"
            known = untagged(blood)
            if alike(go, known): return name, go, blood, "page"
            plain = plainly(spec[0])
            if plain != spec[0] and alike(await talk(PORTS[0], plain, *spec[1:]), known): return name, go, blood, "planned"
    return name, go, blood, None


def changed(rng):
    """One written case with a few random changes."""
    name = rng.choice(list(CASES))
    parts, _, end = CASES[name]
    data = b"".join(p for p in parts if isinstance(p, bytes))[:20000]
    waits = data.startswith(UP)
    head, data = (UP, data[len(UP):]) if waits else (b"", data)
    data = bytearray(data)
    bits = [b"\r\n", b"\n", b" ", b":", b"\0", b"0", b",", b"\r\n\r\n", b"%", b"/", b"..", b"HTTP/1.1", b"chunked", b"\x81", b"\x89", b"\x88", b"\x80", b"\xff", b"Content-Length: 3\r\n"]
    for _ in range(rng.randint(1, 4)):
        at = rng.randint(0, len(data))
        what = rng.randint(0, 4)
        if what == 0 and at < len(data): data[at] = rng.randrange(256)
        elif what == 1: data[at:at + rng.randint(1, 6)] = b""
        elif what == 2: data[at:at] = rng.choice(bits)
        elif what == 3 and at < len(data): data[at] ^= 1 << rng.randrange(8)
        else: data[at:at] = data[at:at + rng.randint(1, 30)]
    data = bytes(data)
    return name, ((head, 0.1, data) if waits else (data,), 1.2, end or not waits)


def stops_reading(port):
    """Asks for more and more and reads none of it. Answers how long that goes on once nothing moves."""
    s = socket.socket()
    s.setsockopt(socket.SOL_SOCKET, socket.SO_RCVBUF, 4096)
    s.connect(("127.0.0.1", port))
    s.sendall(UP.replace(b"PORT", b"%d" % port))
    time.sleep(0.2)
    s.setblocking(False)
    data, at, moved = frame(1, b"=" + b"x" * 1000) * 20, 0, time.monotonic()
    while time.monotonic() - moved < 25:
        try: at, moved = (at + s.send(data[at:])) % len(data), time.monotonic()
        except BlockingIOError: time.sleep(0.05)
        except ConnectionError: break
    return time.monotonic() - moved


async def main():
    mode = sys.argv[3] if len(sys.argv) > 3 else ""
    if mode == "stops":
        # One after the other, because what the system still takes of an answer differs with time.
        async def one(port, n):
            await asyncio.sleep(n * 0.7)
            return await asyncio.to_thread(stops_reading, port)
        asyncio.get_running_loop().set_default_executor(ThreadPoolExecutor(40))
        times = await asyncio.gather(*[one(p, n) for p in PORTS for n in range(20)])
        for who, some in (("go", times[:20]), ("blood", times[20:])): print(f"{who}: 20 cut off after {min(some):.1f} to {max(some):.1f} s")
        return not all(9 < t < 11 for t in times)
    if mode == "program":
        program_cases()
        page.extend([(await talk(p, (req("GET / HTTP/1.1"),), 0.5, False))[0].split(b"\r\n\r\n", 1)[1] for p in PORTS])
        mode, extra = "", int(sys.argv[4]) if len(sys.argv) > 4 else 0
    else: extra = 0
    if mode == "idle": work = [("idle", ((PING,), 62, False)), ("idle in a head", ((PING, 58, PING[:4]), 6, False))]
    elif mode == "random":
        seed = int(sys.argv[5]) if len(sys.argv) > 5 else 1
        rng = random.Random(seed)
        work = [changed(rng) for _ in range(int(sys.argv[4]))]
    else: work = [(n, s) for n, s in CASES.items() if mode in n]
    rng = random.Random(7)
    work += [changed(rng) for _ in range(extra)]
    slots = asyncio.Semaphore(60)
    results = await asyncio.gather(*[compare(n, s, slots) for n, s in work])
    bad = [(i, r) for i, r in enumerate(results) if not r[3]]
    for i, (name, go, blood, _) in bad[:12]:
        print(f"DIFFERENT {name}")
        if mode == "random": print("   sent ", [p if not isinstance(p, bytes) else p[-300:] for p in work[i][1][0]])
        for who, r in (("go   ", go), ("blood", blood)):
            print(f"   {who}", r if isinstance(r, Exception) else (len(r[0]), r[0][:330] if len(r[0]) < 500 else r[0][:200] + b" ... " + r[0][-130:], r[1], r[2] and round(r[2], 2)))
    silent = [r[0] for r in results if r[3] and not r[1][0]]
    odd = [r[0] for r in results if r[3] == "planned"]
    if odd: print(f"{len(odd)} planned differences (ODD-55):", "" if mode == "random" else "; ".join(sorted({re.sub(" [0-9]+$", "", n) for n in odd})))
    pages = sum(r[3] == "page" for r in results)
    if pages: print(f"{pages} planned differences (WEB-54): alike but for the page file's tag")
    print(f"{len(results) - len(bad) - len(odd)} of {len(results) - len(odd)} others alike, {len(silent)} of them without an answer, {again} tried again", silent if mode != "random" else "")
    return bool(bad)


sys.exit(asyncio.run(main()))
