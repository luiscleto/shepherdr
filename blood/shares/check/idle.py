#!/usr/bin/env python3
"""How long `shepherdr ticket list` takes while other connections to the agents' socket say nothing.

    idle.py PROGRAM NEW_FOLDER PORT [COUNT]

Runs PROGRAM alone, without a Herdr. NEW_FOLDER's path must be short. Some seconds.
"""
import os, resource, signal, socket, subprocess, sys, time

program, folder, port, count = os.path.abspath(sys.argv[1]), os.path.abspath(sys.argv[2]), sys.argv[3], int((sys.argv + ["150"])[4])
os.makedirs(f"{folder}/run", 0o700); env = {"HOME": folder, "XDG_RUNTIME_DIR": f"{folder}/run", "TMPDIR": folder, "PATH": os.environ["PATH"]}
resource.setrlimit(resource.RLIMIT_NOFILE, (4096, 4096)); path = f"{folder}/run/shepherdr/share.sock"
server = subprocess.Popen([program, "-no-sign-in", "-listen", f"127.0.0.1:{port}"], env=env, stdout=open(f"{folder}/log", "w"), stderr=subprocess.STDOUT)
idle = []
try:
    end = time.monotonic() + 10
    while not os.path.exists(path) and time.monotonic() < end: time.sleep(0.05)
    for _ in range(count):
        s = socket.socket(socket.AF_UNIX); s.settimeout(5); s.connect(path); idle.append(s)
    start = time.monotonic()
    done = subprocess.run([program, "ticket", "list"], env=env, capture_output=True, text=True, timeout=30)
    print(f"{count} idle: answered with {done.returncode} after {time.monotonic() - start:.2f} s", (done.stdout + done.stderr).strip()[:80])
    idle[0].settimeout(15); idle[0].recv(1); print(f"an idle one is given up after {time.monotonic() - start:.1f} s")
finally:
    for s in idle: s.close()
    server.send_signal(signal.SIGTERM); print("stopped with", server.wait(10))
