#!/usr/bin/env python3
"""Starts today's program and the Blood one with the same arguments and compares what they print
and how they end.

    commands.py GO_PROGRAM BLOOD_PROGRAM FOLDER PORT

FOLDER is an empty one for homes and links. PORT and the one after it must be free.
"""
import os, re, signal, socket, subprocess, sys, time
from concurrent.futures import ThreadPoolExecutor

GO, BLOOD, FOLDER, PORT = sys.argv[1], sys.argv[2], sys.argv[3], int(sys.argv[4])
PLACES = {"HOME": "home", "XDG_CONFIG_HOME": "config", "XDG_DATA_HOME": "data", "XDG_RUNTIME_DIR": "run", "TMPDIR": "tmp"}
for name in ["one", "two"]: os.makedirs(f"{FOLDER}/{name}", mode=0o700, exist_ok=True)
# Both are started under one name, because the help shows it.
names = []
for folder, program in (("one", GO), ("two", BLOOD)):
    link = f"{FOLDER}/{folder}/shepherdr"
    if not os.path.islink(link): os.symlink(program, link)
    names.append(link)

N = ["-no-sign-in"]
CASES = [
    (["--version"], {}), (["-version"], {}), (["-version=false", "x"], {}), (["-version=1", "-log-level", "x", "y"], {}), (["-version", "-nothing"], {}),
    (["-h"], {}), (["-help"], {}), (["--help"], {}), (["-h=1"], {}), (["--skill"], {}), (["-skill", "-version"], {}),
    (["-nothing"], {}), (["--nothing=3"], {}), (["-listen"], {}), (["---listen", "x"], {}), (["-=x"], {}), (["--=x"], {}), (["-"], {}), (N + ["--", "-version"], {}),
    (["-version=maybe"], {}), (["-no-sign-in=x\ty"], {}), (["-version="], {}), (["-no-sign-in", "false"], {}),
    ([":server"], {}), ([":server"] + N, {}), (["x"], {}), (["x y\"é"], {}), ([""], {}), (["-log-level", "debug", "share"], {}), (["-log-level=error", "ticket"], {}),
    (["-listen", "x", "access"], {}), (["-no-sign-in", "access"], {}), (["-share-dir", "/x", "access"], {}), (["-reset-notifications", "access"], {}),
    (["-log-level", "INFO"], {}), (["-log-level", ""], {}), (["-log-level", "x", "y"], {}), (["-log-level", "x", "-log-level", "info", "y"], {}),
    (N + ["-public-origin", "x"], {}), (N + ["-session-lifetime", "x"], {}), (["-no-sign-in-origin", "x", "-public-origin", "x"], {}), (["-no-sign-in-origin", "x"], {}),
    (N + ["-listen", "0.0.0.0:1"], {}), (N + ["-listen", "x"], {}), (N + ["-listen", ""], {}), (N + ["-listen", ":80"], {}), (N + ["-listen", "[::1]"], {}), (N + ["-listen", "[::1"], {}), (N + ["-listen", "::1:80"], {}),
    (N + ["-listen", "[::1]x:80"], {}), (N + ["-listen", "[::1]:80:80"], {}), (N + ["-listen", "a[b:80"], {}), (N + ["-listen", "a]b:80"], {}), (N + ["-listen", "[a[]:80"], {}), (N + ["-listen", "[::2]:80"], {}), (N + ["-listen", "[::1%lo]:80"], {}),
    (N + ["-listen", "LOCALHOST:80"], {}), (N + ["-listen", "127.1:80"], {}), (N + ["-listen", "127.0.0.01:80"], {}), (N + ["-listen", "8.8.8.8:80"], {}),
    *[(N + ["-listen", f"127.0.0.1:{p}"], {}) for p in ["-1", "-0", "+1", "+x", "+", "-", "1x", "0001", "99999999999999999999", "99999999999999999999x", "65535x"]], (N + ["-listen", "127.0.0.1:x"], {}), *[(N + ["-listen", f"localhost:{p}"], {}) for p in ["http", "HTTPS", "gopher", "submissions", "domain", "http ", "80/tcp", "www", "imap2", "nosuch", "tcpmux", "kerberos", "sunrpc"]], (N + ["-listen", "127.0.0.1:65536"], {}), (N + ["-listen", "127.0.0.1:1"], {}), (N + ["-listen", "[::1]:1"], {}), (N + ["-listen", "[::ffff:127.0.0.1]:1"], {}), (N + ["-listen", "localhost:1"], {}), (N + ["-listen", f"127.0.0.1:{PORT}"], {}),
    (N + ["-listen", "x", "-herdr-socket", "y"], {}), (N + ["-herdr-socket", "y", "-herdr-core-socket", "z"], {}), (N + ["-herdr-core-socket", "z"], {}), (N + ["-herdr-core-socket", ""], {}), (N + ["-herdr-socket", ""], {}),
    (N + ["-share-dir", "x"], {}), (N + ["-share-dir", "x", "-share-socket", "x"], {}), (N + ["-share-socket", "x"], {}), (N + ["-share-socket="], {}),
    (["-version"], {"HOME": None, "XDG_CONFIG_HOME": None}), (["-h"], {"HOME": None, "XDG_CONFIG_HOME": None}), (["-version"], {"XDG_CONFIG_HOME": None}), (["-h"], {"XDG_CONFIG_HOME": None, "TMPDIR": None}), (["-h"], {"XDG_CONFIG_HOME": "/a/../b//c/"}),
    (["-h"], {"XDG_CONFIG_HOME": "rel"}), (N, {"XDG_CONFIG_HOME": "rel"}), (["-log-level", "x"], {"XDG_CONFIG_HOME": "rel"}), (N + ["-listen", "x"], {"HOME": None, "XDG_DATA_HOME": None}), (N + ["-listen", "x"], {"HOME": None, "XDG_DATA_HOME": "rel"}),
]
# Texts that aren't valid UTF-8, beside others that are and end in the same letters. No Shepherdr runs to ask. This one prints such a
# word with U+FFFD, and of two mistakes at once it can name the other, so neither is here.
BAD, TWO = "\udcffa", ["--option", "a", "--option", "b"]
CASES += [(["ticket", *words], {}) for words in [
    ["ask", "--title", "a", "--body", BAD, *TWO], ["ask", "--title=a", "--project=a", "--body=" + BAD, *TWO], ["ask", "--title", BAD, "--body", "a", *TWO], ["ask", "--title=" + BAD, *TWO], ["ask", "--title", "a", "--option", BAD, "--option", "b"],
    ["ask", "--title", BAD, "--title", "a", "--review"], ["ask", "--title", "a", "--title", BAD, "--review"], ["ask", "--title", "a", "--project", BAD, "--review"], ["ask", "--title", "a", "--project", BAD, "--project", "a", "--review"],
    ["ask", "--title", "a", "--review", "--option", BAD], ["ask", "--title", "a", "--option", BAD], ["ask", "--title", "a", "--option", "", "--option", BAD], ["ask", "--title", " \udcff ", "--review"],
    ["new", "--title", "a", "--for", BAD], ["new", "--title", "a", "--body", BAD], ["edit", "1", "--body", BAD, "--title", "a"], ["edit", "1", "--title", BAD], ["new-project", "a", BAD], ["new-project", "--", BAD], ["new-project", "a", "\ufffda"],
    ["list", "--project", BAD], ["list", "--project", BAD, "--project", "a"], ["list", "--project", "a", "--state", BAD], ["comment", "1", BAD], ["assign", "1", BAD], ["ask", "--json", "--title", BAD, "--review"],
]]
for o in ["", "https://a", "https://a.b:8443", "https://A", "http://a", "https://a/", "https://a:443", "https://a:080", "https://a:0", "https://a:65536", "https://a:", "https://localhost", "https://x.localhost", "https://127.0.0.1", "https://127.1",
          "https://0x7f.1", "https://1.2.3.4.5", "https://0x.1", "https://08.1", "https://4294967296", "https://a-.b", "https://-a", "https://a..b", "https://a.", "https://é", "https://a_b", "https://[::1]", "https://u@a", "https://a?b", "https://a#", "https://" + "a" * 64, " https://a"]:
    CASES.append((N + ["-no-sign-in-origin", o, "-listen", "x"], {}))
for name in ["upload-limit", "share-limit", "share-total", "upload-min-rate", "herdr-reply-limit"]:
    for v in ["", "x", "0", "1", "-1", "+8KiB", "8KB", "8 KiB", "8kib", "1.5GiB", "9999999999GiB", "8589934591GiB", "8589934592GiB", "9223372036854775807", "9223372036854775808", "1023KiB", "1024KiB", "none", "None", "1_000", "KiB", "1KiBKiB"]:
        CASES.append((N + [f"-{name}", v, "-listen", "x"], {}))
for v in ["", "x", "30", "1s", "999ms", "1000ms", "1m30s", "1.5h", "-5s", "0", "1 s", "1d", "1s1", "9999999h", "2562047h", "1000000us", "1000000µs", ".5m", "+2s"]:
    CASES.append((N + ["-request-body-time", v, "-listen", "x"], {}))
order = [["-log-level", "x"], ["y"], ["-no-sign-in-origin", "z"], ["-upload-limit", "x"], ["-share-limit", "x"], ["-share-total", "x"], ["-share-dir", "x"], ["-share-socket", "x"], ["-upload-min-rate", "x"], ["-request-body-time", "x"], ["-herdr-reply-limit", "x"], ["-vapid-contact", "x"], ["-listen", "x"], ["-herdr-socket", "x"], ["-herdr-core-socket", "x"]]
for i, a in enumerate(order):
    for b in order[i + 1:]:
        first, second = (b, a) if a == ["y"] else (a, b)
        CASES.append((N + first + second, {}))

S = ["-public-origin", "https://a.example"]
CASES += [(c, {}) for c in [[], ["-listen", "x"], ["-session-lifetime", "7d"], ["-session-lifetime", "7d", "-listen", "x"], ["access"], ["access", "x"], ["access", "devices"], ["access", "invite", "x"], ["access", "-x"], S + ["-listen", f"127.0.0.1:{PORT}"]]]
for o in ["", "x", "https://a", "https://a/", "https://A.b", "https://a.b:443", "https://1.2.3.4", "https://a.0x1", "https://a.localhost"]: CASES.append((["-public-origin", o], {}))
for v in ["", "0d", "1", "366d", "None", "01d", "+1d", "d"]: CASES.append((S + ["-session-lifetime", v], {}))

CASES = [c for i, c in enumerate(CASES) if c not in CASES[:i]]

# With the token and the picture of an invitation, which are new each time.
STAMP = re.compile(r"(?<=#trust=)\S+|(?:[█▀▄ ]{20,}\n)+|\d{4}/\d\d/\d\d \d\d:\d\d:\d\d|\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}")


# The option that only Blood has, and what the same line does with the switch that both have, or without it. These two run with Blood.
OWN = "-no-output-compression"
OWN = [(N + [OWN, "-listen", "x"], N + ["-listen", "x"]), (N + [OWN, "-" + OWN, OWN, "-listen", "x"], N + ["-listen", "x"]), (N + [OWN + "=false", "-listen", "x"], N + ["-listen", "x"]), (N + [OWN + "=1", "-listen", "x"], N + ["-listen", "x"]),
       ([OWN], []), *[([w.replace(N[0], OWN) for w in c], c) for c in ([N[0] + "=maybe"], [N[0] + "="], [N[0], "false"], [N[0], "access"], [N[0], N[0], "access"], [N[0] + "=false", "access"], [N[0] + "=false", "access", "x"], [N[0], "share", "x"], [N[0], "ticket", "list"],
       ["share", N[0], "x"], ["ticket", N[0], "list"], ["ticket", "list", N[0]], ["access", N[0]])]]


def run(case, i, place=""):
    """Each case has folders of its own, because a start locks them. Both programs get the same names."""
    args, change = case
    folder = f"{FOLDER}/{place or f'case{CASES.index(case)}'}"
    base = {name: f"{folder}/{place}" for name, place in PLACES.items()}
    if i and not place: os.rename(folder, folder + "-go")
    for path in base.values(): os.makedirs(path, mode=0o700, exist_ok=True)
    env = {k: v for k, v in {**base, "TZ": "Europe/Amsterdam", "PATH": f"{FOLDER}/nothing", **change}.items() if v is not None}
    try: r = subprocess.run(["shepherdr", *args], executable=names[i], env=env, capture_output=True, text=True, timeout=10, stdin=subprocess.DEVNULL)
    except subprocess.TimeoutExpired: return "still running"
    # Only Blood has this option.
    return r.returncode, STAMP.sub("TIME", r.stdout), re.sub(r"  -no-output-compression\n    \t.+\n", "", STAMP.sub("TIME", r.stderr))


# Starts that work: what they log, and which addresses answer.
L = ["-listen", f"127.0.0.1:{PORT + 1}"]
STARTS = [(N + L, {}), (N + L + ["-log-level", "debug"], {}), (N + L + ["-log-level", "warn"], {}), (N + L + ["-log-level", "error"], {}), (N + ["-listen", f"localhost:{PORT + 1}"], {}), (N + ["-listen", f"[::1]:{PORT + 1}"], {}),
          (N + ["-listen", f"[::ffff:127.0.0.1]:{PORT + 1}"], {}), (N + L + ["-no-sign-in-origin", "https://a.example:8443"], {}), (N + L + ["-no-sign-in-origin", "https://a.example"], {}), (N + L, {"XDG_RUNTIME_DIR": None}), (N + L + ["-herdr-core-socket", "/x y/é=\"z"], {}),
          (N + L + ["-upload-limit", "none", "-share-limit", "5", "-share-total=7KiB", "-upload-min-rate", "none", "-request-body-time", "90s", "-herdr-reply-limit", "1GiB", "-herdr-socket", "/a//b/../c"], {}), (S + L, {}), (S + L + ["-session-lifetime", "none"], {}), (["-public-origin", "https://a.example:8443"] + L, {})]


def start(case, i):
    args, change = case
    folder = f"{FOLDER}/start{STARTS.index(case)}-{i}"
    base = {name: f"{folder}/{place}" for name, place in PLACES.items()}
    for path in base.values(): os.makedirs(path, mode=0o700, exist_ok=True)
    env = {k: v for k, v in {**base, "TZ": "America/New_York", "PATH": f"{FOLDER}/nothing", **change}.items() if v is not None}
    host = "::1" if "[::1]" in "".join(args) else "127.0.0.1"
    with open(f"{folder}/log", "w+") as log:
        p = subprocess.Popen(["shepherdr", *args], executable=names[i], env=env, stdout=log, stderr=log, stdin=subprocess.DEVNULL)
        answers = []
        for at in [f"{host}:{PORT + 1}", f"localhost:{PORT + 1}", f"[::1]:{PORT + 1}", "a.example:8443", "a.example", f"a.example:{PORT + 1}"]:
            for origin in ["", f"http://{at}", f"https://{at}", "https://a.example"]:
                end = time.monotonic() + 5
                while True:
                    try: s = socket.create_connection((host, PORT + 1), 5); break
                    except OSError:
                        if time.monotonic() > end: p.kill(); return "never answered"
                        time.sleep(0.005)
                method = "DELETE" if origin else "GET"
                s.sendall(f"{method} /healthz HTTP/1.1\r\nHost: {at}\r\nConnection: close\r\n{'Origin: ' + origin if origin else 'A: b'}\r\n\r\n".encode())
                answers.append(s.recv(20)[9:12].decode()); s.close()
        p.send_signal(signal.SIGTERM); code = p.wait(9)
        log.seek(0)
        said = log.read()
    return code, answers, re.sub(r"share_command=.*", "share_command=", STAMP.sub("TIME", said.replace(folder, "FOLDER")))


taken = socket.socket(); taken.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1); taken.bind(("127.0.0.1", PORT)); taken.listen()
with ThreadPoolExecutor(8) as pool: go = list(pool.map(lambda c: run(c, 0), CASES))
with ThreadPoolExecutor(8) as pool: blood = list(pool.map(lambda c: run(c, 1), CASES))
for c in STARTS: go.append(start(c, 0)); blood.append(start(c, 1))
CASES += STARTS
for n, (own, like) in enumerate(OWN):
    CASES.append((own, {}))
    for all, args, place in ((go, like, f"like{n}"), (blood, own, f"own{n}")): all.append([str(x).replace(place, "").replace("no-output-compression", "SWITCH").replace("no-sign-in", "SWITCH") for x in run((args, {}), 1, place)])
bad = [(c, g, b) for c, g, b in zip(CASES, go, blood) if g != b]
for c, g, b in bad[:30]: print("DIFFERENT", c, "\n   go   ", str(g)[:1500], "\n   blood", str(b)[:1500])
print(f"{len(CASES) - len(bad)} of {len(CASES)} command lines alike")
sys.exit(bool(bad))
