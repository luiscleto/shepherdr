"""A terminal's output as bytes through the whole program, beside the same output as text.

output.py GO BLOOD HERDR_CORE NEW_FOLDER PORT
"""
import sys

sys.dont_write_bytecode = True
import os; sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *

LINES = b"".join(b"line %d \x1b[3%dmwith colour\x1b[0m and \xe2\x9c\xbb more\n" % (i, i % 8) for i in range(9000)) + b"all of it\n"
until = lambda ok, seconds=20: any(ok() or time.sleep(0.05) for _ in range(int(seconds * 20)))
hc("server", "start")
try:
    open(f"{HERDR['HOME']}/lines", "wb").write(LINES)
    pane = ask("terminal.run", cwd=HERDR["HOME"], argv=["/bin/sh", "-c", f"stty -echo; while read x; do [ $x = go ] && /usr/bin/cat lines || echo said $x; done"], keep=True, no_notify=True, no_parent=True)["address"]
    layout(space("a", "a", HERDR["HOME"], pane)); program = Program(BLOOD, "blood", PORT); home = program.page("/api/home"); assert until(lambda: any(f'"{pane}"' in m for m in home.states()))
    id = next(t["terminal_id"] for w in json.loads(home.states()[-1])["core"]["home"]["workspaces"] for b in w["tabs"] for t in b["terminals"])
    at = f"/api/terminal?herdr=core&pane={pane}&terminal={id}&cols=80&rows=24&mode="
    text, short, typed = pages = [program.page(at + way) for way in ("observe", "observe&output=bytes", "control&output=bytes")]
    assert until(lambda: any("controller" in m for m in typed.came)); time.sleep(0.5)
    say = lambda t: typed.say(type="terminal.input", text=t + "\n", request_id=len(typed.came) + 1)
    for n in range(20): say(f"small{n}"); assert until(lambda: typed.drawn().endswith(b"said small%d\r\n" % n))
    time.sleep(0.3); check("small pieces are as they were", short.sizes and not any(p for _, p in short.sizes + typed.sizes), short.sizes)
    before = len(short.sizes); say("go"); assert until(lambda: all(p.drawn().endswith(b"all of it\r\n") for p in pages))
    said = [p.drawn().split(b"said small19\r\n")[-1] for p in pages]; burst = short.sizes[before:]
    check("every byte arrives in order", said[0] == said[1] == said[2] and said[0].count(b"line ") == 9000, [len(s) for s in said])
    first = next((i for i, (_, p) in enumerate(burst) if p), len(burst)); check("a burst right after the opening is packed, but not its start", first < len(burst) and sum(n for n, _ in burst[:first]) > 16000 and sum(n for n, _ in burst) < len(said[0]), burst[:9]); check("a page that doesn't ask gets text only", not text.sizes)
    print(f"  {len(said[0])} bytes took {sum(n for n, _ in burst)}, in {len(burst)} messages, {sum(p for _, p in burst)} of them packed")
    time.sleep(0.3); before = [len(p.sizes) for p in pages]; had = [len(p.drawn()) for p in pages]; say("go"); assert until(lambda: all(len(p.drawn()) >= n + len(said[0]) for p, n in zip(pages, had)))
    check("the same again isn't, because it is no opening", not any(k for p, n in zip(pages, before) for _, k in p.sizes[n:]))
finally:
    for p in Program.every: p.stop()
    hc("server", "stop")
print("failed:", failed or "nothing")
sys.exit(bool(failed))
