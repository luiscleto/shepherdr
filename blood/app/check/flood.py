"""Two terminals print as fast as they can while somebody types in a third, on both programs in turn.

flood.py GO BLOOD HERDR_CORE NEW_FOLDER PORT [SECONDS] [ROUNDS] [MORE_BLOOD_PROGRAMS...]
"""
import multiprocessing, statistics, sys

multiprocessing = multiprocessing.get_context("fork")

sys.dont_write_bytecode = True
seconds, rounds, more = float(sys.argv[6]) if len(sys.argv) > 6 else 8, int(sys.argv[7]) if len(sys.argv) > 7 else 6, sys.argv[8:]
import os; sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *
from draft import Draft


def watch(program, path, stop, answer):
    """Takes the output and only counts it."""
    s = program.raw("GET", path, "Upgrade: websocket", "Connection: Upgrade", "Sec-WebSocket-Version: 13", "Sec-WebSocket-Key: AAAAAAAAAAAAAAAAAAAAAA==")
    f, total, messages = s.makefile("rb", 1 << 20), 0, 0
    while f.readline() != b"\r\n": pass
    while not stop.is_set():
        a, b = f.read(2); n = b & 127
        if n == 126: n, = struct.unpack(">H", f.read(2))
        elif n == 127: n, = struct.unpack(">Q", f.read(8))
        data = f.read(n)
        if a & 15 == 9: s.sendall(bytes([138, 128 | n]) + b"\0\0\0\0" + data)
        elif a & 15 == 8: break
        else: total += n; messages += 1
    answer.put((total, messages)); s.close()


class Direct(Draft):
    """Somebody who types at Herdr Core itself, without Shepherdr."""
    came = 0

    def drain(self):
        try:
            while True:
                channel, kind, _ = self.read()
                if channel == self.channel and kind == 0: self.came += 1
        except Exception: pass


def machine():
    """The seconds that all processors have worked, and all their seconds."""
    f = [int(x) for x in open("/proc/stat").readline().split()[1:9]]; return sum(f) - f[3] - f[4], sum(f)


def usage(pids):
    """Memory in MB, and since the start: seconds in the program, seconds in the system, and how often a thread slept."""
    memory, used = 0, [0, 0, 0]
    for pid in pids:
        memory += sum(int(line.split()[1]) for line in open(f"/proc/{pid}/smaps_rollup") if line.startswith("Pss:"))
        fields = open(f"/proc/{pid}/stat").read().rsplit(")", 1)[1].split()
        for i in (0, 1): used[i] += int(fields[11 + i]) / os.sysconf("SC_CLK_TCK")
        for task in os.listdir(f"/proc/{pid}/task"): used[2] += int(re.search(r"\nvoluntary_ctxt_switches:\s+(\d+)", open(f"/proc/{pid}/task/{task}/status").read())[1])
    return memory / 1024, used


def measure(path, name):
    program = Program(path, name, PORT)
    home = program.page("/api/home")
    while not any(t in m for m in home.states() for t in [f'"{echo}"']): time.sleep(0.02)
    ids = {t["pane_id"]: t["terminal_id"] for w in json.loads(home.states()[-1])["core"]["home"]["workspaces"] for b in w["tabs"] for t in b["terminals"]}
    at = lambda t, cols, rows, mode: f"/api/terminal?herdr=core&pane={t}&terminal={ids[t]}&cols={cols}&rows={rows}&mode={mode}&output=bytes"
    stop, answer = multiprocessing.Event(), multiprocessing.Queue()
    readers = [multiprocessing.Process(target=watch, args=(program, at(t, 120, 40, "observe"), stop, answer)) for t in floods]
    for r in readers: r.start()
    typed = program.page(at(echo, 80, 24, "control"))
    direct = Direct(SOCKET, echo_too); time.sleep(1)
    pids = [program.process.pid, *map(int, open(f"/proc/{program.process.pid}/task/{program.process.pid}/children").read().split())]
    (_, before), began, waits, at_core, most, (worked, all_of_it) = usage(pids), time.monotonic(), [], [], 0, machine()
    number = 0
    while time.monotonic() - began < seconds:
        number += 1; seen, sent = len(typed.came), time.monotonic()
        typed.say(type="terminal.input", text="x", request_id=number)
        while not any('"terminal.frame"' in m for m in typed.came[seen:]) and time.monotonic() - sent < 2: time.sleep(0.0001)
        waits.append((time.monotonic() - sent) * 1000)
        seen, sent = direct.came, time.monotonic(); direct.type("x")
        while direct.came == seen and time.monotonic() - sent < 2: time.sleep(0.0001)
        at_core.append((time.monotonic() - sent) * 1000)
        if number % 10 == 0: most = max(most, usage(pids)[0])
        time.sleep(0.03)
    took = time.monotonic() - began; used = [b - a for a, b in zip(before, usage(pids)[1])]
    a, b = machine(); busy = (a - worked) / (b - all_of_it)
    stop.set(); got = [answer.get(timeout=5) for _ in readers]
    for r in readers: r.join()
    typed.close(); direct.s.close(); home.close(); program.stop()
    each = sum(g[1] for g in got) * took / (took + 1)
    return waits, sum(g[0] for g in got) / (took + 1) / 1e6, sum(g[1] for g in got) / (took + 1), [u / each * 1e6 for u in used[:2]] + [used[2] / each], most, busy, at_core


hc("server", "start")
try:
    start = lambda *argv: ask("terminal.run", cwd=HERDR["HOME"], argv=list(argv), keep=True, no_notify=True, no_parent=True)["address"]
    floods = [start("/bin/sh", "-c", r"while :; do i=$((i+1)); printf 'line %d \033[3%dmsome coloured output\033[0m and more\r\n' $i $((i%8)); done") for _ in range(2)]
    echo, echo_too = start("/usr/bin/cat"), start("/usr/bin/cat")
    layout(space("a", "a", HERDR["HOME"], *floods, echo, echo_too)); time.sleep(0.5)
    programs = [("today", GO), ("blood", BLOOD)] + [(f"blood{i + 2}", p) for i, p in enumerate(more)]
    results = {name: [] for name, _ in programs}
    for n in range(rounds):
        for name, path in programs[n % len(programs):] + programs[:n % len(programs)]: results[name].append(measure(path, name))
    for name, runs in results.items():
        part = lambda r, p: sorted(r[0])[int(len(r[0]) * p)]
        spread = lambda what, values, form="%.1f": print(f"  {what:34}" + form % statistics.median(values) + f" ({', '.join(form % v for v in sorted(values))})")
        print(f"{name}, {len(runs)} runs with {sum(len(r[0]) for r in runs)} keys: the middle run, and all of them in order")
        spread("key to answer, middle, ms", [part(r, .5) for r in runs]); spread("key to answer, 95% within, ms", [part(r, .95) for r in runs]); spread("slowest key, ms", [max(r[0]) for r in runs], "%.0f")
        spread("typed at Core itself, middle, ms", [part((r[6],), .5) for r in runs]); spread("typed at Core itself, 95%, ms", [part((r[6],), .95) for r in runs])
        spread("output, MB/s", [r[1] for r in runs]); spread("messages/s", [r[2] for r in runs], "%.0f"); spread("a message, µs in the program", [r[3][0] for r in runs]); spread("a message, µs in the system", [r[3][1] for r in runs]); spread("a message, sleeps", [r[3][2] for r in runs], "%.2f"); spread("memory, MB", [r[4] for r in runs])
        print("  run by run, 95% ms at how busy the machine was: " + ", ".join(f"{part(r, .95):.1f} at {r[5]:.0%}" for r in runs), flush=True)
finally:
    for p in Program.every: p.stop()
    hc("server", "stop")
