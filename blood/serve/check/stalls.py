"""Requests whose body never comes. They must not keep others out.

    stalls.py PORT      about ten seconds; start the server with `prlimit --nofile=200`
"""
import socket, sys, time

PORT = int(sys.argv[1])
HOST = f"Host: 127.0.0.1:{PORT}\r\nOrigin: http://127.0.0.1:{PORT}\r\n"
HEADS = ["OPTIONS * HTTP/1.1\r\n%sContent-Length: 10\r\n\r\nabc", "OPTIONS * HTTP/1.1\r\n%sTransfer-Encoding: chunked\r\n\r\n5\r\nab",
         "GET /healthz HTTP/1.1\r\n%sContent-Length: 10\r\n\r\n", "POST /nothing HTTP/1.1\r\n%sTransfer-Encoding: chunked\r\n\r\n0\r\nA: b\r\n"]
failed = []


def check(what, good, more=""):
    print(("ok   " if good else "FAIL ") + what, more)
    if not good: failed.append(what)


for head in HEADS:
    held = [socket.create_connection(("127.0.0.1", PORT), 5) for _ in range(80)]
    for s in held: s.sendall((head % HOST).encode())
    time.sleep(0.3)
    # Until those are given up, a newcomer is told at once that there is no room.
    began, said = time.monotonic(), []
    while (not said or said[-1] == "503") and time.monotonic() < began + 7:
        with socket.create_connection(("127.0.0.1", PORT), 5) as s:
            s.settimeout(7)
            s.sendall(f"GET /healthz HTTP/1.1\r\n{HOST}\r\n".encode())
            try: said.append(s.recv(100)[9:12].decode())
            except OSError as e: said.append(type(e).__name__)
        time.sleep(0.1)
    check(f"served beside 80 of {head[:14]!r}", said[-1] == "200", f"after {time.monotonic() - began:.1f} s, {said.count('503')} times told to come again")
    for s in held: s.close()
    if failed: break
sys.exit(bool(failed))
