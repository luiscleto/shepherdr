#!/usr/bin/env python3
"""Runs today's Shepherdr and this one beside each other while the Herdr app's window opens, closes
and hangs, and at starts with apps that can't be used. A small script stands in for herdr-app.

    window.py GO_PROGRAM BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT

Uses two ports. NEW_FOLDER's path must be short, because sockets go below it. About a minute.
"""
import json, os, re, signal, subprocess, sys, time

sys.dont_write_bytecode = True

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *

APP = f"{FOLDER}/app"
COMMANDS = {"space.new": ["name", "folder"], "pane.split": ["direction", "pane"], "space.rename": ["id", "name"], "tab.rename": ["id", "name"], "tab.new": ["space"], "tab.move": ["id", "index"]}
os.mkdir(APP)
with open(f"{FOLDER}/bin/herdr-app", "w") as f: f.write(f"""#!/bin/sh
who=${{HOME#{FOLDER}/}}
read -r mode < {APP}/mode
echo "$1 $mode" >> {APP}/${{who%%/*}}
case "$1 $mode" in
--version*) read -r version < {APP}/version; echo "$version" ;;
commands*) exec /usr/bin/cat {APP}/commands ;;
"status open") echo '{{}}' ;;
"status hung") exec /usr/bin/sleep 30 ;;
"status "*) echo "herdr-app: no Herdr window at /x" >&2; exit 2 ;;
*) exit 9 ;;
esac
""")
os.chmod(f"{FOLDER}/bin/herdr-app", 0o700)
NAMES = ["go", "blood"]


def put(name, text):
    """In one step, so that the stand-in never reads half of it."""
    open(f"{APP}/new", "w").write(text + "\n"); os.replace(f"{APP}/new", f"{APP}/{name}")


def listed(commands): return json.dumps([{"name": n, "args": [{"name": a} for a in args]} for n, args in commands.items()])
def asked(name): return open(f"{APP}/{name}").read().split("\n")[:-1] if os.path.exists(f"{APP}/{name}") else []
def starts(custom=False): return [Program(path, name, PORT + i, custom=custom) for i, (path, name) in enumerate([(GO, "go"), (BLOOD, "blood")])]
def stop(programs): check("both stop with 0", [p.stop() for p in programs] == [0, 0])


def logged(name, since=0):
    lines = open(f"{FOLDER}/{name}.log").read().splitlines()[since:]
    return [re.sub(r"^time=\S+ ", "", l) for l in lines if "erdr app" in l]


for name in NAMES:
    env = environment(name); os.makedirs(f"{env['XDG_RUNTIME_DIR']}/herdr-core", mode=0o700)
    os.symlink(SOCKET, f"{env['XDG_RUNTIME_DIR']}/herdr-core/default.sock")
put("mode", "open"); put("version", "herdr-app 0.1.21"); put("commands", listed(COMMANDS))

# What the log says at a start.
for what, version, commands, custom in [
    ("an app that is too old", "herdr-app 0.1.9", COMMANDS, False), ("a newer app", "herdr-app 0.1.22", COMMANDS, False), ("an unknown version", "herdr-app <x>", COMMANDS, False),
    ("a missing command", "herdr-app 0.1.21", {k: v for k, v in COMMANDS.items() if k != "tab.new"}, False),
    ("a missing argument", "herdr-app 0.1.21", COMMANDS | {"tab.move": ["id"]}, False), ("a custom socket", "herdr-app 0.1.21", COMMANDS, True),
]:
    put("version", version); put("commands", listed(commands))
    before = [len(open(f"{FOLDER}/{n}.log").read().splitlines()) if os.path.exists(f"{FOLDER}/{n}.log") else 0 for n in NAMES]
    stop(starts(custom)); a, b = (logged(n, at) for n, at in zip(NAMES, before))
    check(f"start with {what}", a == b and len(a) == 1, f"\n  go    {a}\n  blood {b}")
put("version", "herdr-app 0.1.21"); put("commands", listed(COMMANDS))

hc("server", "start")
work = f"{HERDR['HOME']}/work"; os.makedirs(work)
agent = run(work, "agent.sh", "claude-code", "working", "Paint the lantern"); time.sleep(0.5)
layout(space("a", "lantern", work, agent)); time.sleep(0.5)
for name in NAMES: put(name, "-")
programs = starts()
try:
    homes = [p.page("/api/home") for p in programs]
    # When the window was opened differs by itself.
    last = lambda i: re.sub(r"\d{4}-\d\d-\d\dT[\d:.]+Z", "-", homes[i].states()[-1]) if homes[i].states() else ""

    def window(i):
        """Home names only a closed window. An open one shows in what Home offers."""
        home = json.loads(last(i))["core"]["home"] if last(i) else {}
        return home.get("app_window") or ("open" if home.get("actions") else "none")

    def both_show(what, word, seconds):
        """Both say `word` within some seconds, and the same Home. Tells how long each took."""
        began, took = time.monotonic(), [None, None]
        while None in took and time.monotonic() < began + seconds:
            for i in 0, 1:
                if took[i] is None and window(i) == word: took[i] = round(time.monotonic() - began, 1)
            time.sleep(0.05)
        time.sleep(0.3)
        check(f"{what} {took}", None not in took and last(0) == last(1), f"\n  go    {last(0):.1500}\n  blood {last(1):.1500}")

    both_show("the window is open", "open", 3)
    put("mode", "closed"); both_show("it closes", "closed", 6)
    put("mode", "open"); both_show("it opens again", "open", 6)
    put("mode", "hung"); before = time.monotonic()
    while time.monotonic() < before + 5.5: time.sleep(0.05)    # both are waiting for its answer, or gave up
    for i in range(6):
        tell(agent, f"title step {i}"); sent = time.monotonic()
        while time.monotonic() < sent + 2 and not all(f"step {i}" in last(n) for n in (0, 1)): time.sleep(0.02)
        took = round(time.monotonic() - sent, 1); check(f"Home goes on while the window hangs, {took} s", took < 1)
    both_show("a window that hangs counts as closed", "closed", 8)

    put("mode", "open"); both_show("it answers again", "open", 9)
    before, began = [len(asked(n)) for n in NAMES], time.monotonic()
    while time.monotonic() < began + 11: tell(agent, f"title busy {time.monotonic()}")
    counts = [len(asked(n)) - b for n, b in zip(NAMES, before)]
    check(f"news from Herdr Core doesn't ask the window: {counts} questions in 11 s", all(2 <= c <= 3 for c in counts))
    check("only what it may run", all(set(l.split(" ")[0] for l in asked(n)[1:]) == {"--version", "commands", "status"} for n in NAMES))

    # A new connection to Herdr Core asks at once.
    put("mode", "closed"); hc("server", "stop"); hc("server", "start")
    end = time.monotonic() + 6
    while time.monotonic() < end and not all('"live"' in last(i) and window(i) == "closed" for i in (0, 1)): time.sleep(0.05)
    check("after a restart of Herdr Core", last(0) == last(1) and window(0) == "closed", f"\n  go    {last(0):.900}\n  blood {last(1):.900}")
finally:
    stop(programs)
    try: hc("server", "stop")
    except subprocess.SubprocessError: pass
for n in NAMES: print(f"-- log of {n}", *logged(n), sep="\n")
print("failed:", failed or "nothing")
sys.exit(bool(failed))
