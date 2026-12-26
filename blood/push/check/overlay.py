"""Lays the Go files of this check over today's module, without changing it.

    python3 push/check/overlay.py FOLDER     (from blood/)

writes FOLDER/overlay.json for `go test -overlay ./internal/notifications`.
"""
import json
import os
import sys

root = os.path.dirname(os.getcwd())
out = os.path.abspath(sys.argv[1])
os.makedirs(out, exist_ok=True)
base = "push/check/_go"
files = {os.path.join(root, "internal/notifications", name): os.path.abspath(os.path.join(base, name)) for name in os.listdir(base)}
with open(os.path.join(out, "overlay.json"), "w") as file:
    json.dump({"Replace": files}, file)
