#!/usr/bin/env python3
"""Stops, breaks and restarts the program, and compares the stops with today's.

    stops.py GO_PROGRAM BLOOD_PROGRAM FOLDER PORT

Uses the seven ports from PORT on. About 15 seconds.
"""
import base64, os, random, signal, socket, subprocess, sys, time
from concurrent.futures import ThreadPoolExecutor

GO, BLOOD, FOLDER, PORT = sys.argv[1], sys.argv[2], sys.argv[3], int(sys.argv[4])
failed = []


def check(what, good, more=""):
    print(("ok   " if good else "FAIL ") + what, more, flush=True)
    if not good: failed.append(what)


class Program:
    def __init__(self, path, port, name):
        folder = f"{FOLDER}/{name}"
        env = {"TZ": "UTC", "PATH": folder}
        for key, place in {"HOME": "home", "XDG_CONFIG_HOME": "config", "XDG_DATA_HOME": "data", "XDG_RUNTIME_DIR": "run", "TMPDIR": "tmp"}.items():
            env[key] = f"{folder}/{place}"; os.makedirs(env[key], mode=0o700, exist_ok=True)
        self.port, self.log = port, open(f"{folder}/log", "w+")
        self.process = subprocess.Popen([path, "-no-sign-in", "-listen", f"127.0.0.1:{port}"], env=env, stdin=subprocess.DEVNULL, stdout=self.log, stderr=self.log, start_new_session=True)
        assert self.answers(5), open(f"{folder}/log").read()

    def answers(self, seconds):
        end = time.monotonic() + seconds
        while time.monotonic() < end:
            try:
                if self.get().endswith(b"ok\n"): return True
            except OSError: pass
            time.sleep(0.01)
        return False

    def connect(self, text=b""):
        s = socket.create_connection(("127.0.0.1", self.port), 5); s.sendall(text); return s

    def get(self):
        with self.connect(f"GET /healthz HTTP/1.1\r\nHost: 127.0.0.1:{self.port}\r\nConnection: close\r\n\r\n".encode()) as s:
            data = b""
            while part := s.recv(4096): data += part
            return data

    def slow_send(self):
        return self.connect(f"POST /nothing HTTP/1.1\r\nHost: 127.0.0.1:{self.port}\r\nOrigin: http://127.0.0.1:{self.port}\r\nContent-Length: 10\r\n\r\nabc".encode())

    def end(self, seconds=9):
        began = time.monotonic()
        try: code = self.process.wait(seconds)
        except subprocess.TimeoutExpired: self.process.kill(); return "still running", seconds
        return code, round(time.monotonic() - began, 1)

    def last_line(self):
        self.log.flush(); self.log.seek(0)
        return self.log.read().rstrip("\n").rsplit("\n", 1)[-1]

    def server(self):
        """The process that listens: the parent's only child."""
        pid = self.process.pid
        # `pgrep -P` is on a Mac too.
        return int(subprocess.run(["/usr/bin/pgrep", "-P", str(pid)], capture_output=True, text=True).stdout.split()[0])


def stop(program, how):
    p = Program(program[0], program[1], program[2] + how.replace(" ", "-"))
    held = None
    if how != "plain" and how != "idle": held = p.slow_send(); time.sleep(0.2)
    if how == "idle": held = p.connect(f"GET /healthz HTTP/1.1\r\nHost: 127.0.0.1:{p.port}\r\n\r\n".encode()); held.recv(4096)
    p.process.send_signal(signal.SIGINT if how == "plain" else signal.SIGTERM)
    if how == "finishes": time.sleep(0.5); held.sendall(b"defghij"); answer = held.recv(4096)[:12]
    elif how == "asked twice": time.sleep(0.5); p.process.send_signal(signal.SIGTERM); answer = b""
    elif how == "whole group": time.sleep(0.2); answer = b""
    else: answer = b""
    code, took = p.end()
    line = p.last_line()
    if held: held.close()
    return code, round(took), answer, line[20:] if "stopped" in line else ""


def stops(how, port):
    go, blood = [stop(x, how) for x in ((GO, port, "go-"), (BLOOD, port, "blood-"))]
    check(f"stop: {how}", go == blood, blood if go == blood else f"\n   go    {go}\n   blood {blood}")


def faults():
    p = Program(BLOOD, PORT + 3, "faults")
    slowest = 0
    for n in range(4):
        before = p.server()
        os.kill(before, [signal.SIGSEGV, signal.SIGABRT, signal.SIGKILL, signal.SIGBUS][n])
        began = time.monotonic()
        while p.process.poll() is None:
            try:
                if p.server() != before and p.answers(3): break
            except IndexError: pass
        slowest = max(slowest, time.monotonic() - began)
    check("starts again after four faults", p.process.poll() is None and p.answers(1), f"slowest {slowest * 1000:.0f} ms")
    os.kill(p.server(), signal.SIGSEGV)
    code, took = p.end(3)
    check("gives up at the fifth within a minute, and says so", code == 1 and "failed 5 times within a minute" in p.last_line(), p.last_line())


def orphan():
    p = Program(BLOOD, PORT + 4, "orphan")
    p.process.kill(); p.process.wait()
    time.sleep(0.5)
    try: p.get(); check("the server ends when the parent is killed", False)
    except OSError: check("the server ends when the parent is killed", True)
    # A signal to both, as from a service manager, is one request to stop.
    p = Program(BLOOD, PORT + 4, "both")
    held = p.slow_send(); time.sleep(0.2)
    os.killpg(p.process.pid, signal.SIGTERM); time.sleep(0.5)
    held.sendall(b"defghij"); answer = held.recv(4096)[:12]
    check("a signal to both processes counts once", p.end()[0] == 0 and answer.startswith(b"HTTP/1.1 "), answer)


def early():
    """A stop at any moment of the start, sent to both processes as from a service manager."""
    rng, wrong = random.Random(5), []
    folder = f"{FOLDER}/early"
    env = {key: folder for key in ["HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_RUNTIME_DIR", "TMPDIR", "PATH"]}
    os.makedirs(folder, mode=0o700, exist_ok=True)
    for _ in range(150):
        after = rng.uniform(0, 0.025)
        p = subprocess.Popen([BLOOD, "-no-sign-in", "-listen", f"127.0.0.1:{PORT + 5}"], env=env, stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE, start_new_session=True)
        time.sleep(after)
        os.killpg(p.pid, signal.SIGTERM)
        # -15 is a signal before the program could listen for one.
        try: code = p.wait(2)
        except subprocess.TimeoutExpired: code = "still running"
        time.sleep(0.01)
        try: os.killpg(p.pid, signal.SIGKILL); left = True
        except ProcessLookupError: left = False
        said = p.stderr.read().decode()
        if code not in (0, -15) or left or "starts again" in said: wrong.append((round(after * 1000), code, left, said[-120:]))
        p.wait()
    check("a stop at 150 moments of the start stops", not wrong, wrong[:5])


def stalled():
    p = Program(BLOOD, PORT + 6, "stalled")
    held = [p.connect(f"OPTIONS * HTTP/1.1\r\nHost: 127.0.0.1:{p.port}\r\nContent-Length: 10\r\n\r\nabc".encode()) for _ in range(5)]
    time.sleep(0.2)
    p.process.send_signal(signal.SIGTERM)
    code, took = p.end()
    check("a stop beside bodies that never come", code in (0, 1) and took < 6, (code, took))
    for s in held: s.close()


with ThreadPoolExecutor(8) as pool:
    work = [pool.submit(lambda: [stops(h, PORT) for h in ("plain", "idle", "finishes")]), pool.submit(stops, "asked twice", PORT + 1), pool.submit(stops, "never finishes", PORT + 2), pool.submit(faults), pool.submit(orphan), pool.submit(early), pool.submit(stalled)]
    for w in work: w.result()
print("failed:", failed or "nothing")
sys.exit(bool(failed))
