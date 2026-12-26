"""Opens and closes connections in bursts, as fast as it can, so that workers end and are taken at once.

    bursts.py PORT SECONDS
"""
import multiprocessing, socket, sys, time
from concurrent.futures import ProcessPoolExecutor

PORT, SECONDS = int(sys.argv[1]), float(sys.argv[2])
ASK = f"GET /healthz HTTP/1.1\r\nHost: 127.0.0.1:{PORT}\r\nConnection: close\r\n\r\n".encode()


def bursts(size):
    end, opened = time.monotonic() + SECONDS, 0
    while time.monotonic() < end:
        many = [socket.create_connection(("127.0.0.1", PORT), 5) for _ in range(size)]
        for s in many: s.sendall(ASK)
        for s in many:
            s.settimeout(5)
            if not s.recv(4096).startswith(b"HTTP/1.1 200"): raise SystemExit("a request was not answered")
            s.close()
        opened += size
    return opened


with ProcessPoolExecutor(8, multiprocessing.get_context("fork")) as pool: print(sum(pool.map(bursts, [8, 12, 16, 20, 24, 9, 17, 31])), "connections, all answered")
