"""Builds today's side of this check without changing today's module.

    python3 shares/check/build.py FOLDER     (from blood/)

writes the program FOLDER/side.
"""
import json
import os
import subprocess
import sys

root = os.path.dirname(os.getcwd())
out = os.path.abspath(sys.argv[1])
here = os.path.abspath("shares/check/_go")
places = {
    "side/main.go": "internal/side/main.go",
    "shares/side_open.go": "internal/shares/side_open.go",
    "server/side_open.go": "internal/server/side_open.go",
}
with open(os.path.join(out, "overlay.json"), "w") as file:
    json.dump({"Replace": {os.path.join(root, to): os.path.join(here, name) for name, to in places.items()}}, file)
sys.exit(subprocess.run(["go", "build", "-overlay", os.path.join(out, "overlay.json"), "-o", os.path.join(out, "side"), "./internal/side"], cwd=root).returncode)
