"""A client that sends a large body which no handler reads still gets its answer.

    unread.py PORT      five seconds; PORT is check's. Go's server breaks many of these connections.
"""
import collections, concurrent.futures, itertools, socket, sys, time

PORT = int(sys.argv[1])


def ask(path, how, size, extra):
    try:
        with socket.create_connection(("127.0.0.1", PORT)) as s:
            s.settimeout(5)
            s.sendall(f"{path} HTTP/1.1\r\nHost: 127.0.0.1:{PORT}\r\nOrigin: http://127.0.0.1:{PORT}\r\n{extra}Content-Length: {size}\r\n\r\n".encode())
            for at in range(0, size // 2 if how == "half" else size, 30_000):
                s.sendall(b"x" * min(30_000, size - at))
                if how == "slowly": time.sleep(0.005)
            time.sleep(0.1)
            got = b""
            while part := s.recv(65_536): got += part
            return got.split(b"\r\n")[0].decode()
    except OSError as e: return type(e).__name__


bad = 0
with concurrent.futures.ThreadPoolExecutor(12) as pool:
    for path, how, size, extra in itertools.product(["POST /small", "GET /item/x/part"], ["at once", "slowly", "half"], [300_000, 2_000_000], ["", "Connection: close\r\n"]):
        said = collections.Counter(pool.map(lambda _: ask(path, how, size, extra), range(12)))
        good = list(said) == ["HTTP/1.1 413 Request Entity Too Large" if path == "POST /small" else "HTTP/1.1 200 OK"]
        bad += not good
        if not good: print("FAIL ", path, how, size, extra.strip(), dict(said))
print("ok    every unread body got its answer" if not bad else f"{bad} kinds failed")
sys.exit(bool(bad))
