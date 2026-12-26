"""Code that forgets a handle, uses a permit twice or reaches behind the interface must not compile.

    misuse.py BLOOD BLOOD_SOURCES NEW_FOLDER      BLOOD: the compiler; about a minute
"""
import glob, os, re, shutil, subprocess, sys

BLOOD, SOURCES, FOLDER = sys.argv[1:4]
os.mkdir(FOLDER)
for name in ["core", "serve"]: shutil.copytree(f"{SOURCES}/{name}", f"{FOLDER}/{name}")
os.mkdir(f"{FOLDER}/misuse")
open(f"{FOLDER}/workspace.blood", "w").write('Workspace {\n    toolchain: "0.0.23"\n    members: ["core", "core/tables", "serve", "misuse"]\n}\n')
open(f"{FOLDER}/misuse/package.blood", "w").write('''Package {
    name: "misuse"
    entry: "misuse.main"
    caps: [.Clock, .Net, .Scheduler]
    deps: [ Dep { name: "core", caps: [] }, Dep { name: "serve", caps: [.Clock, .Net, .Scheduler] } ]
}
''')
JOIN = "fn use(bell: serve.Bell, move post: serve.Post) { let seat = bell.join(move post)"
ENTER = "needs { serve.Wire } { match r.enter(mut x, b, { mut _x, _to => .Some(true) }) { .Socket { to: _, who: _, permit } => { "
AFTER = " }, .Answered | .Open { .. } | .SignedIn { .. } => {} } }"
ASK = "fn use(r: serve.Routes<u64, u64>, b: serve.Boundary, mut x: serve.Exchange) "
OPEN = "let _ = serve.socket.open(mut x, move permit, serve.socket.Options { most_bytes: 9 })"
CASES = [
    ("a page that joins and leaves", JOIN + "; bell.leave(move seat) }", True),
    ("a forgotten seat", JOIN + " }", False),
    ("a forgotten post", "fn use(move _post: serve.Post) {}", False),
    ("a permit used once", ASK + ENTER + OPEN + AFTER, True),
    ("a permit given back", ASK + ENTER + "permit.release()" + AFTER, True),
    ("a permit used twice", ASK + ENTER + OPEN + "; " + OPEN + AFTER, False),
    ("a copied permit", ASK + ENTER + "let again = permit.clone(); again.release(); permit.release()" + AFTER, False),
    ("a forgotten permit", ASK + ENTER + AFTER, False),
    ("a permit that a match passes over", ASK + "needs { serve.Wire } { match r.enter(mut x, b, { mut _x, _to => .Some(true) }) { _ => {} } }", False),
    ("a permit made by hand", "fn use() { let p = serve.Permit { made_by_enter: true }; p.release() }", False),
    ("an origin made by hand", 'fn use() -> core.Origin { core.Origin { authority: "a", name: "a", value: "https://a" } }', False),
    ("an origin that was changed", 'fn use(mut o: core.Origin) { o.name = "evil" }', False),
    ("an address without a policy", "fn use(mut l: serve.RouteList<u64, u64>) { l.add(.Get, \"/\", 1) }", False),
    ("addresses that nobody compared", "fn use(l: serve.RouteList<u64, u64>) -> serve.Routes<u64, u64> { serve.Routes { all: l.all } }", False),
    ("an address taken without the check", "fn use(r: serve.Routes<u64, u64>) -> bool { r.all.len() > 0 }", False),
    ("the request behind its functions", "fn use(x: serve.Exchange) -> bool { x.head.close }", False),
    ("the connection behind its functions", "fn use(mut x: serve.Exchange) needs { serve.Wire } { x.link.push() }", False),
    ("the count of a room", "fn use(r: serve.Room) -> u64 { r.used.with { mut u => u.threads } }", False),
]
# Every function that takes something a handler holds, but isn't in the README, by its name.
X, R = "fn use(mut x: serve.Exchange) needs { serve.Wire } { ", "fn use(r: serve.Room) { "
for what, code in {
    "find_route": ASK + "needs { serve.Wire } { let _ = serve.find_route(r, mut x) }", "Routes.find": ASK + "needs { serve.Wire } { let _ = r.find(mut x) }",
    "known_route": ASK + '{ let _ = serve.known_route(r, "GET", "/") }', "look_up": ASK + '{ let _ = serve.look_up(r, "GET", "/", "") }',
    "judge": ASK + "{ let _ = serve.judge(b, r, serve.Head.new()) }", "Boundary.judge": ASK + "{ let _ = b.judge(r, serve.Head.new()) }",
    "finish_answer": X + "let _ = serve.finish_answer(mut x) }", "Exchange.finish": X + "let _ = x.finish() }", "linger": X + "serve.linger(mut x) }",
    "drain_out": X + "let _ = serve.drain_out(mut x) }", "drop_body": X + "let _ = serve.drop_body(mut x) }", "finish_socket": X + "serve.finish_socket(mut x) }",
    "open_socket": X + "let _ = serve.open_socket(mut x, serve.socket.Options { most_bytes: 9 }) }", "redirect": X + "serve.redirect(mut x, std.bytes.Bytes.new()) }",
    "take_socket": R + "let _ = serve.take_socket(r, 1, 3) }", "Room.take_socket": R + "let _ = r.take_socket(1, 3) }", "give_socket": R + "serve.give_socket(r, 1, 3) }",
    "let_in": R + "let _ = serve.let_in(r) }", "has_left": R + "let _ = serve.has_left(r) }", "is_tight": R + "let _ = serve.is_tight(r) }",
    "close_room": "fn use(move r: serve.Room) { serve.close_room(move r) }",
}.items(): CASES.append(("closed: " + what, code, False))


def listed():
    """Whatever another package can use is in the README, by its name."""
    readme = open(f"{SOURCES}/serve/README.md").read()
    missing = []
    for file in sorted(glob.glob(f"{SOURCES}/serve/*.blood")):
        if file.endswith("_tests.blood"): continue
        for line in open(file):
            m = re.match(r"(pub )?(shareable )?(linear )?(fn|struct|enum|const|bundle|service|layer) ([A-Za-z_.]+)", line)
            if m and not re.search(r"\b" + m[5].split(".")[-1] + r"\b", readme): missing.append(f"{os.path.basename(file)}: {m[5]}")
    print("FAIL  open, but not in the README: " + ", ".join(missing) if missing else "ok    everything that is open is in the README")
    return bool(missing)


failed = listed()
for what, code, right in CASES:
    open(f"{FOLDER}/misuse/main.blood", "w").write(f"namespace misuse\n\n{code}\n\npub fn main() -> u8 {{ 0 }}\n")
    r = subprocess.run([BLOOD, "check", "misuse"], cwd=FOLDER, capture_output=True, text=True)
    said = next((l for l in (r.stdout + r.stderr).splitlines() if "rejected" in l or "ok:" in l), (r.stdout + r.stderr)[:300])
    good = (r.returncode == 0) == right
    failed += not good
    print("ok   " if good else "FAIL ", what, "|", said[:170])
sys.exit(bool(failed))
