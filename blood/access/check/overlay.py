"""Lays the Go files of this check over today's module, without changing it.

    python3 access/check/overlay.py FOLDER     (from blood/)

writes FOLDER/overlay.json for `go test -overlay`. The clock of today's program is then the test's.
"""
import json
import os
import sys

root = os.path.dirname(os.getcwd())
out = os.path.abspath(sys.argv[1])
os.makedirs(out, exist_ok=True)
replace = {}


def changed(path, name, *changes):
    with open(path) as file:
        text = file.read()
    for old, new in changes:
        if old not in text:
            sys.exit(f"{path} has no {old!r} any more")
        text = text.replace(old, new)
    with open(os.path.join(out, name), "w") as file:
        file.write(text)
    return os.path.join(out, name)


for base in ("oracle/_record/go", "access/check/_go"):
    for folder, _, files in os.walk(base):
        for name in files:
            if not name.endswith(".go"):
                continue
            path = os.path.abspath(os.path.join(folder, name))
            if name == "passkeys_forged_record_test.go":
                # Today's key check has this name as well.
                path = changed(path, name, ("edPrime", "forgedEdPrime"))
            replace[os.path.join(root, os.path.relpath(folder, base), name)] = path

manager = os.path.join(root, "internal/access/manager.go")
replace[manager] = changed(
    manager,
    "manager.go",
    ("func (realClock) Now() time.Time {", "func (realClock) Now() time.Time {\n\tif SideNow != nil {\n\t\treturn SideNow()\n\t}\n\t"),
    ("time.NewTicker(time.Second)", "time.NewTicker(time.Hour)"),
)
with open(os.path.join(out, "overlay.json"), "w") as file:
    json.dump({"Replace": {os.path.normpath(k): v for k, v in replace.items()}}, file)
