"""Can running output be packed, and does its length then give away what is in it? Small screens that are drawn again and again, a long file, and a
server's log in which somebody else's words stand beside a secret: a guesser tries each letter and sees only the lengths of the messages.

guessing.py GO BLOOD HERDR_CORE NEW_FOLDER PORT [LETTERS] [WORDS] [WAIT]

LETTERS are how many it looks for, about 4 s each. A line of the log has WORDS words of about 11 bytes. WAIT is how many seconds after the opening the
guesser begins. It uses two ports. By chance one of 36 letters is right.
"""
import random, statistics, string, sys

sys.dont_write_bytecode = True
LETTERS, WORDS, WAIT = [float(sys.argv[6 + i]) if len(sys.argv) > 6 + i else usual for i, usual in enumerate((3, 110, 0.5))]
import os; sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *

PROGRAM = r'''
import os, random, sys, time, socket
def put(b):
    while b: b = b[os.write(1, b):]
if sys.argv[1] == "screen":
    rate, size = float(sys.argv[2]), int(sys.argv[3]); r = random.Random(1); sys.stdin.readline(); began = time.monotonic(); n = 0
    while time.monotonic() - began < 3:
        put(("\x1b[H" + "".join(f"\x1b[3{r.randrange(8)}mcell{r.randrange(999)} " for _ in range(size // 13))).encode()[:size]); n += 1; time.sleep(max(0, began + n / rate - time.monotonic()))
    put(b"over"); time.sleep(1000)
elif sys.argv[1] == "file":
    sys.stdin.readline(); time.sleep(11); put(b"a line of a long file, and one more\r\n" * 60000 + b"over"); time.sleep(1000)
else:
    s = socket.create_server(("127.0.0.1", int(sys.argv[2])), backlog=5); secret = open("secret", "rb").read(); c = s.accept()[0].makefile("rwb")
    for line in c: put(b"GET /search?q=" + line.strip() + b" cookie: session=" + secret + b"\r\n"); c.write(b"\n"); c.flush()
'''
until = lambda ok, seconds=25: any(ok() or time.sleep(0.02) for _ in range(int(seconds * 50)))
letters, r = string.ascii_lowercase + string.digits, random.Random(); secret = "".join(r.choice(letters) for _ in range(12))
hc("server", "start")
try:
    for name, text in (("program.py", PROGRAM), ("secret", secret)): open(f"{HERDR['HOME']}/{name}", "w").write(text)
    start = lambda *argv: ask("terminal.run", cwd=HERDR["HOME"], argv=[sys.executable, "-I", "program.py", *argv], keep=True, no_notify=True, no_parent=True)["address"]
    cases = {f"a screen of {size} bytes, {rate} times a second": start("screen", str(rate), str(size)) for rate, size in ((30, 4000), (60, 4000), (60, 1500), (100, 1500))}; cases["2 MB of a file, 11 s after the opening"] = start("file"); log = start("log", str(PORT + 1))
    layout(space("a", "a", HERDR["HOME"], *cases.values(), log)); program = Program(BLOOD, "blood", PORT); home = program.page("/api/home"); assert until(lambda: any(f'"{log}"' in m for m in home.states()))
    ids = {t["pane_id"]: t["terminal_id"] for w in json.loads(home.states()[-1])["core"]["home"]["workspaces"] for b in w["tabs"] for t in b["terminals"]}
    at = lambda t, mode: f"/api/terminal?herdr=core&pane={t}&terminal={ids[t]}&cols=120&rows=40&mode={mode}&output=bytes"
    pages = {name: program.page(at(pane, "control")) for name, pane in cases.items()}
    for p in pages.values(): assert until(lambda: any("controller" in m for m in p.came))
    time.sleep(0.4)
    for p in pages.values(): p.say(type="terminal.input", text="\r", request_id=1)
    for name, p in pages.items(): assert until(lambda: p.drawn()[-9:].endswith(b"over")), name; n = sum(k for _, k in p.sizes); check(f"{name}: nothing is packed", n == 0, f"{n} of {len(p.sizes)}"); p.close()
    p = program.page(at(log, "observe")); time.sleep(WAIT); c = socket.create_connection(("127.0.0.1", PORT + 1)).makefile("rwb"); total = 0
    pad = " ".join(r.choice(["alpha", "beta", "gamma", "delta", "omega"]) + str(r.randrange(10**6)) for _ in range(int(WORDS)))
    def said(words):
        """Sends a request each 8 ms, and answers the lengths of the messages in their order."""
        global total; before, began = len(p.sizes), time.monotonic()
        for i, w in enumerate(words): c.write(f"{w} {pad}\n".encode()); c.flush(); time.sleep(max(0, began + (i + 1) * 0.008 - time.monotonic()))
        total += len(words); time.sleep(0.015); return p.sizes[before:]
    first, right, unusable, began = len(p.sizes), 0, 0, time.monotonic(); said(["warm"] * 60)
    for i in range(int(LETTERS)):
        score = {x: [] for x in letters}
        for n in range(6):
            salt = "".join(r.choice("!?~#;^%&") for _ in range(n)); order = r.sample(letters, 36); got = said(["warm"] * 40 + [f"{salt}session={secret[:i]}{x}{salt}" for x in order])
            if len(got) != 76: unusable += 1; continue
            for x, (size, _) in zip(order, got[40:]): score[x].append(size)
        mean = {x: statistics.mean(v) if v else 9999 for x, v in score.items()}; best = [x for x in letters if mean[x] == min(mean.values())]; right += (secret[i] in best) / len(best)
    n = sum(k for _, k in p.sizes[first:]); print(f"  the guesser: {right:.1f} of {LETTERS:.0f} letters right, by chance {LETTERS / 36:.1f}; {total} lines of {len(pad) + 50} bytes in {time.monotonic() - began:.0f} s, {n} packed, {unusable} rounds unusable")
    check("no line of the log is packed", n == 0, n)
finally:
    for p in Program.every: p.stop()
    hc("server", "stop")
print("failed:", failed or "nothing")
sys.exit(bool(failed))
