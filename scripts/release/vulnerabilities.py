#!/usr/bin/env python3
"""Asks osv.dev and GitHub whether a known vulnerability is in what ends up in the program.

    vulnerabilities.py [MUSL_VERSION]

There is no checker for Blood, so this has a short list of its own: Blood itself with every package
in blood/package.lock, bloodterm, and for Linux the musl that is linked in, by the version of Ubuntu's
package. GCC adds nothing but the few lines that start and end a program. Only names, versions and commits that are public anyway are sent. It fails for anything that
isn't in ACCEPTED, and also if it gets no proper answer: no news is only good news from a source that
answers. It can't find what nobody has reported.
"""
import json, os, re, sys, time, urllib.error, urllib.request

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.join(HERE, "../..")

# Read and found not to matter here, with the reason. That iconv and regcomp aren't in the program,
# package.sh sees from the linker's list each time it builds one for Linux.
ACCEPTED = {
    "CVE-2025-26519": "iconv, which isn't in the program",
    "CVE-2026-6042": "iconv, which isn't in the program",
    "CVE-2026-107891": "regcomp, which isn't in the program",
    "CVE-2026-40200": "qsort of more than seven million things; only musl's getaddrinfo calls it, with 48 addresses at most",
}


def fetch(address, body=None):
    headers = {"Content-Type": "application/json", "User-Agent": "release-check"}
    # GitHub answers more often to somebody it knows. The token goes nowhere else.
    if address.startswith("https://api.github.com/") and os.environ.get("GH_TOKEN"): headers["Authorization"] = "Bearer " + os.environ["GH_TOKEN"]
    for wait in (2, 8, None):
        try:
            with urllib.request.urlopen(urllib.request.Request(address, None if body is None else json.dumps(body).encode(), headers), timeout=30) as r: return json.load(r)
        except (OSError, ValueError) as e:
            if wait is None or isinstance(e, urllib.error.HTTPError) and e.code < 500 and e.code != 429: sys.exit(f"no answer from {address}: {e}")
            time.sleep(wait)


def osv(**question):
    found, page = [], {}
    while True:
        answer = fetch("https://api.osv.dev/v1/query", {**question, **page}); found += answer.get("vulns", [])
        if not answer.get("next_page_token"): return [(v["id"], v.get("summary") or v.get("details", "")) for v in found]
        page = {"page_token": answer["next_page_token"]}


def number(version): return tuple(int(n) for n in version.split("."))


def touches(limits, version):
    """Whether `>= 0.0.16, <= 0.0.22` has this version. What can't be read counts as yes."""
    for limit in (limits or "").split(","):
        m = re.fullmatch(r"\s*(<=|>=|<|>|=)\s*v?(\d+(?:\.\d+)*)\s*", limit)
        if not m: return True
        a, b = number(version), number(m[2])
        if not {"<=": a <= b, ">=": a >= b, "<": a < b, ">": a > b, "=": a == b}[m[1]]: return False
    return True


def advisories(repository, version):
    """What the project itself has published."""
    found, page = [], 1
    while True:
        answer = fetch(f"https://api.github.com/repos/{repository}/security-advisories?state=published&per_page=100&page={page}")
        found += [(a["cve_id"] or a["ghsa_id"], a["summary"]) for a in answer if not a["vulnerabilities"] or any(touches(v["vulnerable_version_range"], version) for v in a["vulnerabilities"])]
        print(f"      {repository} has published {len(answer)}")
        if len(answer) < 100: return found
        page += 1


def read(name): return open(os.path.join(ROOT, name)).read()


blood = re.search(r'toolchain: "([\d.]+)"', read("blood/workspace.blood"))[1]
bloodterm = re.search(r"^version=([\d.]+)$", read("blood/page/bloodterm/files.sh"), re.M)[1]
packages = re.findall(r'name: "([^"]+)"\s+url: "([^"]+)"\s+version: "([^"]+)"(?:\s+ref: "[^"]+")?\s+commit: "([0-9a-f]{40})"', read("blood/package.lock"))
assert len(packages) == read("blood/package.lock").count("LockedDep {"), "package.lock has something that this can't read"
elsewhere = sorted({url for _, url, _, _ in packages} - {"https://github.com/anomalyco/blood.git"})
assert not elsewhere, f"packages from {elsewhere} need a line here"

assert touches(">= 0.0.16, <= 0.0.22", "0.0.22") and not touches("<= 0.0.22", "0.0.23") and touches("odd", "1.0")
if not osv(package={"name": "musl", "ecosystem": "Debian:12"}, version="1.2.3-1"): sys.exit("osv.dev doesn't name a fault that it has to know")

found = []
for commit in sorted({commit for *_, commit in packages}):
    print(f"ask   Blood's packages {', '.join(name for name, _, _, c in packages if c == commit)} at {commit}"); found += osv(commit=commit)
print(f"ask   Blood {blood}"); found += advisories("anomalyco/blood", blood)
print(f"ask   bloodterm {bloodterm}"); found += advisories("luiscleto/bloodterm", bloodterm)
if len(sys.argv) > 1: print(f"ask   musl {sys.argv[1]}"); found += osv(package={"name": "musl", "ecosystem": "Ubuntu:24.04:LTS"}, version=sys.argv[1])

bad = 0
for id, words in sorted(set(found)):
    reason = next((why for known, why in ACCEPTED.items() if id.endswith(known)), None); bad += reason is None
    print("known" if reason else "FAIL ", id, "-", reason or words[:300])
print("nothing that isn't known and accepted" if not bad else f"{bad} to look at")
sys.exit(bool(bad))
