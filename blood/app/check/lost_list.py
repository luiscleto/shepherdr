#!/usr/bin/env python3
"""Starts today's Shepherdr and this one on the same shared files after their list was lost, shares more, starts again,
and puts the list back. Then starts them while a listed file can't be opened, or is gone. Compares the lists, the files' addresses, the disk and the log. A few seconds, without Herdr.

    lost_list.py GO_PROGRAM BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT

Run it under env -i. Uses two ports.
"""
import sys, os, shutil

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *

H, NAMES = HERDR["HOME"], ("go", "blood")
for name, size in (("a.txt", 5), ("b.txt", 95_000), ("new.txt", 4096)): open(f"{H}/{name}", "w").write("x" * size)
store = lambda name: f"{FOLDER}/{name}/data/shepherdr/shared"
saved = lambda name: json.load(open(f"{store(name)}/shared.json"))["files"] or []


def share(path, name, *files):
    subprocess.run([path, "share", *files], env=environment(name), cwd=H, check=True, capture_output=True, timeout=30)
    return saved(name)[-len(files):]


def runs(name, path, port, *files, delete=(), then=None):
    """One start. Answers its list, what each folder's address says, what it logged, and the new files."""
    log = f"{FOLDER}/{name}.log"; had = os.path.getsize(log) if os.path.exists(log) else 0
    p = Program(path, name, port); home = p.page("/api/home"); end = time.monotonic() + 5
    while not (got := [m for m in home.came if m.startswith('{"type":"shared"')]) and time.monotonic() < end: time.sleep(0.02)
    listed = [(f["id"], f["name"], f["size"]) for f in json.loads(got[-1])["files"]]
    answers = {i: p.get(f"/api/shared/{i}").split("\r\n")[0] for i in sorted(os.listdir(store(name))) if len(i) == 32}
    if then: then(); answers = [answers, {i: p.get(f"/api/shared/{i}").split("\r\n")[0] for i in answers}]
    new = share(path, name, *files) if files else []
    if delete: p.post("/api/shared/delete", body=json.dumps({"ids": list(delete), "linked": True}).encode())
    p.stop()
    said = [re.sub(r"^time=\S+ ", "", l).replace(store(name), "FOLDER") for l in open(log).read()[had:].splitlines() if "level=WARN" in l and "hared" in l]
    return listed, answers, said, new


def disk(name): return sorted(os.path.relpath(os.path.join(d, n), store(name)) for d, ds, ns in os.walk(store(name)) for n in ds + ns if "tickets" not in d and n != "tickets")


try:
    first = runs("first", GO, PORT, "a.txt", "b.txt")[3]; ids = " ".join(sorted(f["id"] for f in first)); old = open(f"{store('first')}/shared.json").read()
    kept = lambda count, size, ids: ["level=WARN msg=\"Shared files are kept that the list doesn't name, so they aren't shown. To show them again, stop Shepherdr and put the old shared.json back. "
        f"If you don't need them, delete their folders\" count={count} size=\"{size}\" folder=FOLDER ids=" + (f'"{ids}"' if " " in ids else ids)]
    for case, text in {"missing": None, "empty": '{"files":[],"version":1}', "null": '{"files":null,"version":1}'}.items():
        lost, second, back, new = [], [], [], []
        for i, (name, path) in enumerate(zip(NAMES, (GO, BLOOD))):
            shutil.copytree(store("first"), store(f"{name}-{case}"), dirs_exist_ok=True); name = f"{name}-{case}"; list_at = f"{store(name)}/shared.json"
            os.mkdir(f"{store(name)}/{'e' * 32}", 0o700); open(f"{store(name)}/{'c' * 32}", "w").write("not a folder"); open(f"{store(name)}/.incoming/{'d' * 32}", "w").write("half")
            if text is None: os.remove(list_at)
            else: open(list_at, "w").write(text)
            lost.append(runs(name, path, PORT + i, "new.txt")); new.append(lost[-1][3][0]["id"])
            second.append(runs(name, path, PORT + i)); check(f"{name}: nothing is gone", {f"{f['id']}/{f['name']}" for f in first + lost[-1][3]} <= set(disk(name)) and "e" * 32 not in disk(name) and f".incoming/{'d' * 32}" not in disk(name), disk(name))
            open(list_at, "w").write(old); back.append(runs(name, path, PORT + i))
        check(f"list {case}: both the same", lost[0][:3] == lost[1][:3], f"\n{lost[0]}\n{lost[1]}")
        check(f"list {case}: nothing is shown or given out, and it says so once", lost[1][0] == [] and all(" 404 " in lost[1][1][f["id"]] for f in first) and lost[1][2] == kept(2, "95 KB", ids), lost[1])
        for i, name in enumerate(NAMES):
            check(f"{name}, list {case}: a second start shows only the new file, and says the same", [f[1] for f in second[i][0]] == ["new.txt"] and second[i][2] == kept(2, "95 KB", ids), second[i])
            check(f"{name}, list {case}: put back, the files are shown and given out again", [f[1] for f in back[i][0]] == ["a.txt", "b.txt"] and all(" 200 " in back[i][1][f["id"]] for f in first) and back[i][2] == kept(1, "4.1 KB", new[i]), back[i])
    for i, (name, path) in enumerate(zip(NAMES, (GO, BLOOD))):
        name += "-deleted"; shutil.copytree(store("first"), store(name), dirs_exist_ok=True); runs(name, path, PORT + i, delete=[f["id"] for f in first]); again = runs(name, path, PORT + i)
        check(f"{name}: after the last file was deleted nothing stays, and nothing is said", disk(name) == [".incoming", "shared.json"] and again[0] == [] and again[2] == [], f"{disk(name)} {again}")
        # Stopped after the list was written, and before the folder moved.
        name = name.replace("deleted", "stopped"); shutil.copytree(store("first"), store(name), dirs_exist_ok=True); gone = first[1]["id"]; os.rename(f"{store(name)}/{gone}", f"{store(name)}/.incoming/{gone}.new"); again = runs(name, path, PORT + i)
        check(f"{name}: a share that was stopped leaves nothing", [f[1] for f in again[0]] == ["a.txt"] and disk(name) == sorted([".incoming", "shared.json", first[0]["id"], f"{first[0]['id']}/a.txt"]), f"{disk(name)} {again}")
    # A listed file that can't be opened, and is put right while Shepherdr runs. Then one that is gone.
    a, b = first; troubles = {"closed": (lambda at: os.chmod(at, 0), lambda at: os.chmod(at, 0o600)), "open to others": (lambda at: os.chmod(at, 0o644), lambda at: os.chmod(at, 0o600)),
        "its folder closed": (lambda at: os.chmod(os.path.dirname(at), 0), lambda at: os.chmod(os.path.dirname(at), 0o700)), "another size": (lambda at: open(at, "a").write("y"), lambda at: os.truncate(at, a["size"])),
        "a link": (lambda at: (os.rename(at, at + "x"), os.symlink("a.txtx", at)), lambda at: os.rename(at + "x", at))}
    for what, (spoil, mend) in troubles.items():
        got = []
        for i, (name, path) in enumerate(zip(NAMES, (GO, BLOOD))):
            name = f"{name}-{what.replace(' ', '-')}"; shutil.copytree(store("first"), store(name), dirs_exist_ok=True); at = f"{store(name)}/{a['id']}/a.txt"
            spoil(at); listed, (before, after), said, _ = runs(name, path, PORT + i, then=lambda: mend(at)); got.append((listed, before, after, said)); again = runs(name, path, PORT + i)
            check(f"{name}: listed, not given out, given out once it is put right", [f[1] for f in listed] == ["a.txt", "b.txt"] and " 404 " in before[a["id"]] and " 200 " in before[b["id"]] and " 200 " in after[a["id"]] and len(said) == 1 and f'count=1 size="5 B" folder=FOLDER ids={a["id"]} error=' in said[0] and again[2] == [], f"{got[-1]} {again}")
        check(f"{what}: both the same", got[0] == got[1], f"\n{got[0]}\n{got[1]}")
    got = []
    for i, (name, path) in enumerate(zip(NAMES, (GO, BLOOD))):
        name += "-gone"; shutil.copytree(store("first"), store(name), dirs_exist_ok=True); os.remove(f"{store(name)}/{a['id']}/a.txt"); os.rename(f"{store(name)}/{b['id']}/b.txt", f"{store(name)}/{b['id']}/other"); got.append((*runs(name, path, PORT + i)[:3], disk(name)))
        check(f"{name}: the entries go, and what else is in a folder stays", got[-1][0] == [] and a["id"] not in got[-1][3] and f"{b['id']}/other" in got[-1][3] and len(got[-1][2]) == 3, got[-1])
    check("gone: both the same", got[0] == got[1], f"\n{got[0]}\n{got[1]}")
finally:
    for p in Program.every: p.stop()
print("failed:", ", ".join(failed) or "nothing")
sys.exit(1 if failed else 0)
