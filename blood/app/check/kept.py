#!/usr/bin/env python3
"""A message with files that isn't sent yet, on a phone: it stays while Shared files or Tickets
shows, is sent whole afterwards, and Home forgets it. On today's page and on this one.

    kept.py GO_PROGRAM BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT CHROMIUM

Uses three ports. NEW_FOLDER's path must be short. Half a minute.
"""
import os, sys, zlib

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *
from browser import Browser


def png():
    part = lambda kind, data: struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))
    return b"\x89PNG\r\n\x1a\n" + part(b"IHDR", struct.pack(">IIBBBBB", 4, 4, 8, 2, 0, 0, 0)) + part(b"IDAT", zlib.compress((b"\0" + b"\xc0\x20\x20" * 4) * 4)) + part(b"IEND", b"")


def agent(name):
    path = f"{FOLDER}/bin/{name}.sh"; open(path, "w").write(f"#!/bin/sh\n/usr/bin/stty raw -echo\nprintf '\\033]7501;state=idle:app=claude-code\\007'\nexec /usr/bin/cat >{FOLDER}/got-{name}\n"); os.chmod(path, 0o755)
    return ask("terminal.run", cwd=HERDR["HOME"], argv=[path], keep=True, no_notify=True, no_parent=True)["address"]


BOX = "document.querySelector('.reader-composer textarea, textarea[aria-label=\"Message\"]')"
STATE = f"""(() => {{ const box = {BOX}; return box && [box.value, !!box.offsetParent, [...document.querySelectorAll('.reader-file-chip')].map((c) => c.innerText.trim()),
  [...document.querySelectorAll('.reader-file-chip img')].map((i) => i.naturalWidth)] }})()"""


def opened(tab): return [e["params"]["backendNodeId"] for e in tab.events if e["method"] == "Page.fileChooserOpened"]


def soon(look, seconds=5):
    end = time.monotonic() + seconds
    while time.monotonic() < end and not look(): time.sleep(0.05)
    return look()


def story(name, p, first, second):
    told = []; tab = chromium.tab(phone=True)
    def at(pane):
        tab.js(f"location.hash = '#terminal={pane}&herdr=core'"); assert tab.until(f"!!{BOX}"), tab.text(); time.sleep(0.6)
    def write(text, *files):
        if not tab.js(f"!!{BOX}.offsetParent"): tab.press("Message" if name == "go" else "Msg")
        tab.until(f"!!{BOX}.offsetParent && !{BOX}.disabled"); tab.js(f"{BOX}.focus()"); tab.call("Input.insertText", text=text)
        if files:
            tab.call("DOM.enable"); tab.call("Page.setInterceptFileChooserDialog", enabled=True); tab.events.clear(); tab.press("Add files"); tab.press("Files")
            assert tab.until("true") and soon(lambda: tab.js("1") and opened(tab)), "no picker"
            tab.call("DOM.setFileInputFiles", files=[f"{FOLDER}/{f}" for f in files], backendNodeId=opened(tab)[0])
            tab.until(f"document.querySelectorAll('.reader-file-chip').length === {len(files)}")
        time.sleep(0.4)
    def note(what): told.append((what, tab.js(STATE)))
    def show(where, words):
        tab.js(f"location.hash = '{where}'"); assert tab.until(f"!{BOX} && document.body.innerText.toLowerCase().includes('{words}')"), tab.text(); time.sleep(0.3)
    tab.open(p.origin + "/"); tab.until("document.body.innerText.includes('Engine')"); at(first); write("Look at these", "a.txt", "p.png"); note("written")
    tab.shot(f"{FOLDER}/{name}-written.png")
    show("#shared", "shared files"); at(first); note("after Shared files"); tab.shot(f"{FOLDER}/{name}-back.png")
    show("#tickets", "tickets"); at(second); note("another terminal has none of it")
    show("#shared", "shared files"); at(first); note("after Tickets and another terminal")
    tab.press("Send text and files"); sent = tab.until("document.querySelectorAll('.reader-file-chip').length === 0", 10); time.sleep(0.6); note(f"sent: {sent}")
    got = open(f"{FOLDER}/got-{name}-1", "rb").read().decode(); told.append(("the agent got", re.sub(r"[0-9a-f]{32}", "-", got).replace(f"/{name}/", "/-/")))
    told.append(("whole files", [open(f, "rb").read() == open(f"{FOLDER}/{os.path.basename(f)}", "rb").read() for f in re.findall(r"- (/[^\r]+)", got)]))
    show("#shared", "shared files"); at(first); note("what was sent doesn't come back")
    write("Never mind", "a.txt"); note("written again"); show("#shared", "shared files"); tab.js("location.hash = ''"); tab.until("document.body.innerText.includes('Engine')"); time.sleep(0.4)
    at(first); note("Home forgets it")
    told.append(("thrown", len(tab.thrown())))
    return told


open(f"{FOLDER}/a.txt", "w").write("one\n" * 50_000); open(f"{FOLDER}/p.png", "wb").write(png())
hc("server", "start"); chromium = None
try:
    panes = {n: (agent(n + "-1"), agent(n + "-2")) for n in ("go", "blood")}
    layout(*(space(n[0], "Engine", HERDR["HOME"], *panes[n]) for n in panes))
    programs = {n: Program(path, n, PORT + i) for i, (n, path) in enumerate((("go", GO), ("blood", BLOOD)))}; chromium = Browser(sys.argv[6], f"{FOLDER}/chromium", PORT + 2); time.sleep(1)
    a, b = (story(n, programs[n], *panes[n]) for n in ("go", "blood"))
    for (what, x), (_, y) in zip(a, b): check(what, x == y, f"\n    go    {x!r}\n    blood {y!r}")
    whole = ["Look at these", True]
    for t in (a, b):
        d = dict(t); check("it was kept, and forgotten", d["written"][:2] == d["after Shared files"][:2] == d["after Tickets and another terminal"][:2] == whole and len(d["after Shared files"][2]) == 2 and d["after Shared files"][3] == [4] and d["Home forgets it"][0] == "" and d["Home forgets it"][2] == [] and d["whole files"] == [True, True], json.dumps(t, indent=1))
finally:
    if chromium: chromium.stop()
    for p in Program.every: p.stop()
    hc("server", "stop")
print("failed:", failed or "nothing")
sys.exit(bool(failed))
