#!/usr/bin/env python3
"""Waits until Home says that both Herdrs are live and the Herdr Core has the expected version.

    home_live.py PORT CORE_VERSION
"""
import json, socket, struct, sys, time

port, version = int(sys.argv[1]), sys.argv[2]
end = time.monotonic() + 20
s = socket.create_connection(("127.0.0.1", port), 10)
s.sendall((f"GET /api/home HTTP/1.1\r\nHost: 127.0.0.1:{port}\r\nOrigin: http://127.0.0.1:{port}\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"
           "Sec-WebSocket-Version: 13\r\nSec-WebSocket-Key: AAAAAAAAAAAAAAAAAAAAAA==\r\n\r\n").encode())
f = s.makefile("rb")
assert b" 101 " in f.readline()
while f.readline() != b"\r\n": pass
seen = {}
while True:
    s.settimeout(max(0.1, end - time.monotonic()))
    try:
        kind, size = f.read(2)
        if size == 126: size, = struct.unpack(">H", f.read(2))
        elif size == 127: size, = struct.unpack(">Q", f.read(8))
        data = f.read(size)
    except (OSError, ValueError):
        sys.exit("Home didn't show both Herdrs live. It last said: " + json.dumps({k: {n: v.get(n) for n in ("connection", "has_home", "herdr_version", "detail")} for k, v in seen.items()}))
    if kind & 15 != 1: continue
    message = json.loads(data)
    if "core" not in message: continue
    seen = {"tui": message["tui"], "core": message["core"]}
    core = seen["core"]
    if message["epoch"] and seen["tui"]["connection"] == "live" and core["connection"] == "live" and core["has_home"] and core["herdr_version"] == version: break
print("both Herdrs are live, Herdr Core", version)
