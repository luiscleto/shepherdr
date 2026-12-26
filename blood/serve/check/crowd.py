#!/usr/bin/env python3
"""Fills a check server with WebSockets, good and bad, and sees that everyone else is still served.

    crowd.py PORT PID PAGES TERMINALS      as many as the server says it takes; about half a minute
"""
import asyncio, base64, os, statistics, sys, time

PORT, PID, MOST, TERMINALS = map(int, sys.argv[1:5])
KEY = base64.b64encode(b"0123456789abcdef").decode()
failed = []


def check(what, good, more=""):
    print(("ok   " if good else "FAIL ") + what, more, flush=True)
    if not good: failed.append(what)


def text(data): return bytes([0x81, 0x80 | len(data), 0, 0, 0, 0]) + data


async def open_socket(path="/api/home"):
    reader, writer = await asyncio.open_connection("127.0.0.1", PORT, limit=1 << 20)
    writer.write((f"GET {path} HTTP/1.1\r\nHost: 127.0.0.1:{PORT}\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n"
                  f"Sec-WebSocket-Version: 13\r\nSec-WebSocket-Key: {KEY}\r\nOrigin: http://127.0.0.1:{PORT}\r\n\r\n").encode())
    head = await asyncio.wait_for(reader.readuntil(b"\r\n\r\n"), 10)
    return int(head.split()[1]), reader, writer


async def message(reader):
    """The next message's opcode and data."""
    a, b = await reader.readexactly(2)
    n = b & 127
    if n == 126: n = int.from_bytes(await reader.readexactly(2), "big")
    if n == 127: n = int.from_bytes(await reader.readexactly(8), "big")
    return a & 15, await reader.readexactly(n)


async def get(path="/healthz"):
    began = time.monotonic()
    reader, writer = await asyncio.wait_for(asyncio.open_connection("127.0.0.1", PORT), 10)
    writer.write(f"GET {path} HTTP/1.1\r\nHost: 127.0.0.1:{PORT}\r\nConnection: close\r\n\r\n".encode())
    data = await asyncio.wait_for(reader.read(), 10)
    writer.close()
    return data, time.monotonic() - began


async def requests(what, n=200, most=0.5):
    times = []
    for _ in range(n // 10):
        for data, took in await asyncio.gather(*[get() for _ in range(10)]):
            if not data.endswith(b"\r\n\r\nok\n"): return check(what, False, data[:100])
            times.append(took)
    check(what, max(times) < most, f"median {statistics.median(times) * 1000:.1f} ms, longest {max(times) * 1000:.1f} ms")


def files(): return len(os.listdir(f"/proc/{PID}/fd"))


async def refused():
    """A body over the limit. The client reads the answer and goes."""
    reader, writer = await asyncio.wait_for(asyncio.open_connection("127.0.0.1", PORT), 10)
    writer.write(f"POST /small HTTP/1.1\r\nHost: 127.0.0.1:{PORT}\r\nOrigin: http://127.0.0.1:{PORT}\r\nContent-Length: 1001\r\n\r\n".encode() + b"x" * 1001)
    data = await asyncio.wait_for(reader.read(), 10)
    writer.close()
    return data.startswith(b"HTTP/1.1 413")


async def held(): return int((await get("/count"))[0].split(b"\r\n\r\n")[1].split()[0])


async def until_held(n, seconds=5):
    end = time.monotonic() + seconds
    while time.monotonic() < end:
        if await held() == n: return True
        await asyncio.sleep(0.05)
    return False


async def main():
    await requests("requests to an empty server")
    empty = files()
    began = time.monotonic()
    right = await asyncio.gather(*[refused() for _ in range(260)])
    took = time.monotonic() - began
    check("260 clients that are refused and leave", all(right) and took < 0.3, f"in {took * 1000:.0f} ms")
    await asyncio.sleep(0.05)
    check("their files are given back at once", files() <= empty + 3, f"{files() - empty} more than before")

    # Terminals cost more than pages: a second thread and more files.
    limit = int([l for l in open(f"/proc/{PID}/limits") if l.startswith("Max open files")][0].split()[3])
    crowd = []
    for _ in range(0, TERMINALS, 20): crowd += await asyncio.gather(*[open_socket("/api/terminal") for _ in range(min(20, TERMINALS - len(crowd)))])
    check(f"{TERMINALS} terminals open", all(s == 101 for s, _, _ in crowd))
    more = await asyncio.gather(*[open_socket("/api/terminal") for _ in range(10)])
    check("the next ten are refused", all(s == 503 for s, _, _ in more), sorted({s for s, _, _ in more}))
    for _, _, w in more: w.close()
    kept = [await asyncio.open_connection("127.0.0.1", PORT) for _ in range(20)]
    await requests("requests beside them")
    check("files are left", files() < limit - 8, f"{files()} of {limit}")
    for _, _, w in crowd: w.close()
    for _, w in kept: w.close()
    check("they give their places back", await until_held(0))

    # As many pages as fit, and then no more.
    began = time.monotonic()
    crowd = []
    for _ in range(0, MOST, 20): crowd += await asyncio.gather(*[open_socket() for _ in range(min(20, MOST - len(crowd)))])
    check(f"{MOST} WebSockets open", all(s == 101 for s, _, _ in crowd), f"in {time.monotonic() - began:.2f} s")
    more = await asyncio.gather(*[open_socket() for _ in range(10)])
    check("the next ten are refused", all(s == 503 for s, _, _ in more), sorted({s for s, _, _ in more}))
    for _, _, w in more: w.close()
    await requests("requests beside a full house")
    await asyncio.gather(*[message(r) for _, r, _ in crowd])

    # A change reaches everyone; clients that never read hold nobody up.
    began = time.monotonic()
    await get("/count")
    got = await asyncio.gather(*[asyncio.wait_for(message(r), 3) for _, r, _ in crowd])
    check("a change reaches all of them", len(got) == MOST, f"in {(time.monotonic() - began) * 1000:.0f} ms")
    for _, _, w in crowd[:-20]: w.close()
    check("closed ones give their place back", await until_held(20))

    # Clients that ask for a lot and read none of it.
    slow = [await open_socket("/api/terminal") for _ in range(20)]
    for _, r, w in slow:
        r._transport.pause_reading()
        w.write(text(b"5000"))
    await asyncio.sleep(1)
    began = time.monotonic()
    _, reader, writer = await open_socket("/api/terminal")
    writer.write(text(b"2000"))
    events = 0
    while events < 2000:
        kind, data = await asyncio.wait_for(message(reader), 5)
        if kind == 1:
            events += 1
            if not data.startswith(b"event %d " % events): check("events in order", False, data[:30]); break
    check("2000 events of 10 KB beside 20 that read nothing", events == 2000, f"in {time.monotonic() - began:.2f} s")
    await requests("requests beside them")
    check("those that read nothing are closed", await until_held(22, 14), f"after {time.monotonic() - began + 1:.1f} s, then {await held()} threads")

    # One that answers pings stays, one that doesn't is closed.
    _, silent, _ = await open_socket("/api/terminal")
    began = time.monotonic()

    async def answer():
        while True:
            kind, _ = await message(reader)
            if kind == 9: writer.write(bytes([0x8A, 0x80, 0, 0, 0, 0]))
    answering = asyncio.create_task(answer())
    await asyncio.wait_for(silent.read(-1), 10)
    took = time.monotonic() - began
    check("one that answers no ping is closed", 5.5 < took < 7, f"after {took:.1f} s")
    await asyncio.sleep(2)
    check("one that answers stays", not answering.done())

    # Connections that send nothing, and half a request, for as long as they may.
    lazy = [await asyncio.open_connection("127.0.0.1", PORT) for _ in range(300)]
    for _, w in lazy[::2]: w.write(b"GET /healthz HT")
    # With four processors they take every thread, and are let go after a quarter of a second.
    await requests("requests beside 300 connections that send nothing", 50, 0.6)
    for _, w in lazy: w.close()
    # The same with connections that are kept for a next request that doesn't come.
    lazy = [await asyncio.open_connection("127.0.0.1", PORT) for _ in range(300)]
    for _, w in lazy: w.write(f"GET /healthz HTTP/1.1\r\nHost: 127.0.0.1:{PORT}\r\n\r\n".encode())
    await requests("requests beside 300 connections that are kept", 50, 0.6)
    for _, w in lazy: w.close()
    await requests("requests after them")
    answering.cancel()
    for _, _, w in slow + crowd + [(0, 0, writer)]: w.close()
    check("everything is given back", await until_held(0))
    print("failed:", failed or "nothing")
    return bool(failed)


sys.exit(asyncio.run(main()))
