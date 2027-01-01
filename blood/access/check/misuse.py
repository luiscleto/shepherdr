"""What another package can do with `access`: only what its README lists.

    misuse.py BLOOD NEW_FOLDER      from blood/. BLOOD: the compiler; a few seconds

An item with neither `pub` nor `priv` is public in Blood 0.0.30. So none is left without, every
public one is in the README, every private one is refused from outside, and so are the mistakes
that the types are there for.
"""
import glob, os, re, shutil, subprocess, sys

BLOOD, FOLDER = sys.argv[1:3]
os.mkdir(FOLDER)
for name in ["core", "access"]: shutil.copytree(name, f"{FOLDER}/{name}")
# Only what `access` itself takes from outside. The rest needs grants that aren't here.
lock = re.sub(r'    LockedDep \{\n      name: "(?!tls")[^"]*"\n.*?\n    \}\n', "", open("package.lock").read(), flags=re.S)
open(f"{FOLDER}/package.lock", "w").write(lock)
os.mkdir(f"{FOLDER}/misuse")
open(f"{FOLDER}/workspace.blood", "w").write('Workspace {\n    toolchain: "0.0.30"\n    members: ["core", "core/folder", "core/owner", "core/private", "core/tables", "access", "misuse"]\n}\n')
RIGHTS = "[.Clock, .Env, .Fs, .Random]"
open(f"{FOLDER}/misuse/package.blood", "w").write(f'''Package {{
    name: "misuse"
    entry: "misuse.main"
    caps: {RIGHTS}
    deps: [ Dep {{ name: "access", caps: {RIGHTS} }}, Dep {{ name: "core.owner", caps: [] }} ]
}}
''')

failed = 0
def report(good, what, more=""):
    global failed
    failed += not good
    print("ok   " if good else "FAIL ", what, more)

def compile(code):
    """Compiles it as another package. Gives whether that went well, and what was refused in which line."""
    open(f"{FOLDER}/misuse/main.blood", "w").write(f"namespace misuse\n\n{code}\n\npub fn main() -> u8 {{ 0 }}\n")
    r = subprocess.run([BLOOD, "check", "misuse"], cwd=FOLDER, capture_output=True, text=True)
    said = r.stdout + r.stderr
    refused = {int(line): why for why, line in re.findall(r"rejected (.*) at misuse/main\.blood:(\d+):", said)}
    if r.returncode and not refused: sys.exit("the compiler failed otherwise:\n" + said[:2000])
    return r.returncode == 0, refused

# Every item, by what it says of itself
items, types = [], {}
for path in sorted(glob.glob("access/**/*.blood", recursive=True)):
    if path.startswith("access/check/") or path.endswith("package.blood"): continue
    text = open(path).read()
    space = re.search(r"^namespace (\S+)", text, re.M)[1]
    for m in re.finditer(r"^(pub |priv )?((?:linear |shareable )*)(fn|struct|enum|const|layer|service|trait|type) ([A-Za-z_][\w.]*)(<?)", text, re.M):
        items.append((path, space, (m[1] or "").strip(), m[3], m[4]))
        if m[3] != "fn": types[f"{space}.{m[4]}"] = (m[1] or "").strip(), m[3], "<u64>" if m[5] else ""
bare = [f"{i[0]}: {i[4]}" for i in items if not i[2]]
report(not bare, f"none of {len(items)} items is without `pub` or `priv`", ", ".join(bare))

readme = open("access/README.md").read()
missing = [name for _, space, seen, _, name in items if seen == "pub" and space == "access"
           and not re.search(r"(?<!\w)" + re.escape(name.split(".")[-1]) + r"\b", readme)]
report(not missing, "every public item of `access` is in the README", ", ".join(missing))

def attempt(space, kind, name):
    whole = f"{space}.{name}"
    if kind in ("struct", "enum", "service", "trait"): return f"_x: {whole}{types[whole][2]}", ""
    if kind == "layer": return "", f"provide {{ {whole}() }} {{}}"
    if kind == "const": return "", f"let _ = {whole}"
    of = whole.rpartition(".")[0]
    # A path into a generic type is refused for other reasons. `new` is the one that has no value to ask.
    if types.get(of, ("", "", ""))[2] and types[of][0] == "pub" and not name.endswith(".new"): return f"move x: {of}<u64>", f"x.{name.split('.')[-1]}()"
    return "", f"{whole}()"

def hidden(left):
    """Those of the items that aren't there for another package."""
    out = []
    while left:     # the compiler looks up names first, and methods only once those are all known
        _, refused = compile("\n".join("fn try_%d(%s) { %s }" % (n, *attempt(i[1], i[3], i[4])) for n, i in enumerate(left)))
        # Not there, which is another thing than called wrongly.
        now = [n for n in range(len(left)) if re.match(r"unbound_name|trait_impl: no trait impl providing|dot_call: no method|unknown_field: no variant", refused.get(n + 3, ""))]
        if not now: break
        out += [left[n] for n in now]
        left = [i for n, i in enumerate(left) if n not in now]
    return out
items = [i for i in items if not i[0].endswith("_tests.blood")]
private, public = [i for i in items if i[2] == "priv"], [i for i in items if i[2] == "pub"]
gone = hidden(private)
report(private and len(gone) == len(private), f"{len(private)} private items can't be used", ", ".join(i[4] for i in private if i not in gone))
# The same attempts have to find what is public, or the line above says nothing.
gone = hidden(public)
report(public and not gone, f"{len(public)} public items can", ", ".join(i[4] for i in gone))

DOOR = '''struct Door { n: u64 }
impl access.Page for Door {
    fn hang_up(p: Door) {}
    fn release(move p: Door) {}
}
layer OpenPages(doors: access.Doors<Door>): access.Pages {
    fn hang_up(pages: Vec<u64>) -> access.HungUp { doors.hang_up(pages) }
}
'''
PAGE = "fn page(doors: access.Doors<Door>, m: access.Manager, caller: access.Caller) needs { std.sys.Clock } {\n    let who = caller.identity() ?? return\n    let seat = doors.enter(m, who, Door { n: 1 }) ?? return\n    let _ = seat.send({ => true })\n"
# What it is, and the reason that the compiler gives, or `None` for what is right
CASES = [
    ("a program as the README has it, whose start fails after `open`", DOOR + PAGE + '''    doors.leave(m, move seat)
}
fn start(set: access.Settings, fails_later: bool) needs { core.owner.Owner, std.sys.Clock, std.sys.Fs, std.sys.Random } fails { access.Broken } {
    let doors = access.Doors.new<Door>()
    defer doors.close()
    let (m, _link) = access.Manager.open(set)?
    if !fails_later { run(doors, m) }
    end(doors, move m)
}
fn run(doors: access.Doors<Door>, m: access.Manager) needs { core.owner.Owner, std.sys.Clock, std.sys.Fs, std.sys.Random } {
    provide { OpenPages(doors), access.NoNotices() } {
        let caller = m.enter([]) { _ => } ?? return
        let _ = m.answer(.Devices, caller, [], .None)
        let _ = m.answer_open(.SignInBegin, [], .None)
    }
}
fn end(doors: access.Doors<Door>, move m: access.Manager) needs { std.sys.Fs } {
    let stopped = provide { OpenPages(doors) } { m.stop() }
    m.close(move stopped)
}''', None),
    ("a page that forgets to leave", DOOR + PAGE + "}", "linear_not_consumed"),
    ("pages that nobody ends", "layer Mine(): access.Pages { fn hang_up(pages: Vec<u64>) -> access.HungUp { access.HungUp { ended: 0 } } }", "privacy_violation"),
    ("closing without a stop", "fn use(move m: access.Manager) needs { std.sys.Fs } { m.close() }", "argument_arity_mismatch"),
    ("a stop made by hand", "fn use(move m: access.Manager) needs { std.sys.Fs } { m.close(access.Stopped { ended: 1 }) }", "privacy_violation"),
    ("a stop without a close", DOOR + "fn use(doors: access.Doors<Door>, m: access.Manager) { let stopped = provide { OpenPages(doors) } { m.stop() } }", "linear_not_consumed"),
    ("a caller made by hand", "fn use() -> access.Caller { access.Caller { who: .None } }", "privacy_violation"),
    ("a sign-in made by hand", 'fn use() -> access.Identity { access.Identity { digest: "", trust_id: "" } }', "privacy_violation"),
    ("the digest of a sign-in", "fn use(who: access.Identity) -> str { who.digest.clone() }", "sealed_field_read"),
    ("the gate of a page", "fn use(s: access.Seat) { let _ = s.gate }", "sealed_field_read"),
    ("the state of a manager", "fn use(m: access.Manager) { let _ = m.live }", "sealed_field_read"),
    ("an address that was changed", 'fn use(mut o: access.Origin) { o.name = "evil" }', "sealed_field_write"),
    ("the right to call the system", "fn use(fd: std.os.Fd) { provide { std.os.Libc } { let _ = try fd.fstat() } }", "service_wiring"),
    ("an open address with the type of the others", "fn use(m: access.Manager) needs { core.owner.Owner, access.Pages, access.Notices, std.sys.Clock, std.sys.Fs, std.sys.Random } { let _ = m.answer_open(access.Act.Revoke, [], .None) }", "type_mismatch"),
]
for what, code, reason in CASES:
    good, refused = compile(code)
    why = "; ".join(refused.values()) or "compiles"
    report(good if reason is None else not good and why.startswith(reason), what, "| " + why[:120])
sys.exit(bool(failed))
