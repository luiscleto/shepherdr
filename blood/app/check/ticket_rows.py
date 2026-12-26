#!/usr/bin/env python3
"""The rows of docs/bloodhound/parity/tickets.md, many at a time. Today's Shepherdr and this one each get a
Herdr Core, a Herdr TUI and agents of their own and go through the same steps; every answer must be equal.
Then each opens the folder that the other one wrote, and must say the same about it. About a minute.

    ticket_rows.py GO_PROGRAM BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT HERDR

Uses two ports. NEW_FOLDER's path must be short. Every step names its rows; the last line lists them.
"""
import difflib, json, os, re, shlex, socket, subprocess, sys, time, traceback

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))


def together():
    """Runs both sides at once and compares what they wrote down."""
    go, blood, core, folder, port, herdr = sys.argv[1:7]; os.makedirs(folder)
    sides = [subprocess.Popen([sys.executable, __file__, mine, other, core, f"{folder}/{name}", str(int(port) + i), herdr, "alone"], stdout=open(f"{folder}/{name}.txt", "w"), stderr=subprocess.STDOUT)
             for i, (name, mine, other) in enumerate((("a", go, blood), ("b", blood, go)))]
    for s in sides: s.wait()
    logs = [json.load(open(f"{folder}/{n}/log.json")) if os.path.exists(f"{folder}/{n}/log.json") else [] for n in "ab"]
    good, bad, equal = set(), set(), 0
    # A step that one side doesn't have mustn't shift the ones after it.
    pairs = []; keys = [[json.dumps(step[:2]) for step in log] for log in logs]
    for what, i, j, k, l in difflib.SequenceMatcher(None, *keys, autojunk=False).get_opcodes():
        pairs += zip(range(i, j), range(k, l)) if what == "equal" else [(x, None) for x in range(i, j)] + [(None, x) for x in range(k, l)]
    for pair in pairs:
        one, other = (log[i] if i is not None else [[], "nothing", "", False] for log, i in zip(logs, pair))
        fine = one == other and one[3]; equal += fine; (good if fine else bad).update(one[0] or other[0])
        if fine: continue
        x, y = json.dumps(one[1:3], ensure_ascii=False), json.dumps(other[1:3], ensure_ascii=False)
        at = max(next((k for k, (p, q) in enumerate(zip(x, y)) if p != q), 0) - 120, 0)
        print(f"FAIL  {' '.join(one[0])} {one[1]!r:.200}\n    today …{x[at:at + 500]}\n    ours  …{y[at:at + 500]}" if one != other else f"FAIL  {' '.join(one[0])} {one[1]!r:.200}: both say {one[2]!r:.900}")
    for n in "ab":
        said = open(f"{folder}/{n}.txt").read()
        if said.strip(): print(f"{n}: {said[-2500:]}")
    row = lambda r: (r.split("-")[0], int(r.split("-")[1]))
    print(f"{equal} steps equal, {len(pairs) - equal} not. Rows: {' '.join(sorted(good - bad, key=row))}")
    print("failed: " + (" ".join(sorted(bad, key=row)) or "nothing")); return bool(bad) or not equal


if sys.argv[-1] != "alone": sys.exit(together())

sys.argv.pop()
from tools import *
from stand_in import Agent, until

HERDR_TUI = sys.argv[6]; log = []


class Outside:
    """Somebody who runs the command outside both Herdrs"""
    def __init__(self, program): self.program = program

    def run(self, *words, env={}, **more):
        r = subprocess.run([self.program, *[w.encode(errors="surrogateescape") for w in words]], env={**HERDR, "XDG_RUNTIME_DIR": f"{FOLDER}/x/run", **env}, cwd=HERDR["HOME"], stdin=subprocess.DEVNULL, capture_output=True, timeout=20, **more)
        return r.returncode, r.stdout.decode(errors="surrogateescape"), r.stderr.decode(errors="surrogateescape")


def did(rows, what, got, has=""):
    """One step: its rows, what was done, what came of it, and words that must be in it."""
    log.append([[r if "-" in r else "TICK-" + r for r in rows.split()], what, got, has.lower() in " ".join(words_of(got)).lower()])


def words_of(value): return [value] if type(value) is str else [w for v in (value.values() if type(value) is dict else value) for w in words_of(v)] if type(value) in (list, tuple, dict) else [str(value)]


def t(rows, who, words, has="", more=()):
    """`shepherdr ticket`; `words` as in a shell, `more` as they are"""
    words = [*shlex.split(words), *more]; got = who.run("ticket", *words); did(rows, words, got, has); return got


def answer(whole):
    """The status, the headers and the text of an answer, which may come in chunks"""
    status, _, rest = whole.partition("\r\n"); headers, _, text = rest.partition("\r\n\r\n")
    if "chunked" in headers:
        data, text = text.encode(), b""
        while (size := int((line := data.partition(b"\r\n"))[0], 16)): text += line[2][:size]; data = line[2][size + 2:]
        text = text.decode()
    return status, headers, text


def page(rows, name, body, has=""):
    status, headers, text = answer(p.post("/api/tickets/" + name, body=json.dumps(body).encode()))
    did(rows, [name, body], [status, re.search("Cache-Control: .*", headers + "\nCache-Control: none")[0].strip(), text], has); return json.loads(text) if text[:1] == "{" else {}


def one(n): return json.loads(answer(p.get(f"/api/tickets/{n}"))[2])["ticket"]
def number(got): return int(re.search(r"#(\d+)", got[1])[1])
def lists(query="?tickets=5", program=None, seconds=0.4):
    c = (program or p).page("/api/home" + query); time.sleep(seconds); c.close(); return [m for m in c.came if m.startswith('{"type":"tickets"')]
def shown(rows, program=None): m = lists(program=program); did(rows, "the page's list", json.loads(m[-1]) if m else "none", "tickets"); return json.loads(m[-1])


def seen():
    """The terminals that Home shows, by their pane"""
    c = p.page("/api/home"); until(c.states); state = json.loads(c.states()[-1]); c.close()
    return {x["pane_id"]: {"herdr": h, "pane_id": x["pane_id"], "terminal_id": x["terminal_id"]} for h in ("core", "tui") for w in state[h]["home"]["workspaces"] for v in [w, *w.get("worktrees", [])] for tab in v["tabs"] for x in tab["terminals"]}


def app(*spaces):
    """The Herdr app's spaces: an ID, a name and tabs of a name and terminals"""
    block = lambda x: {"type": "block", "id": f"pa-{x}", "content": {"terminal": x}}
    tab = lambda s, i, name, xs: {"id": f"tb-{s}{i}", "name": name, "root": {"type": "row", "id": f"r-{s}{i}", "children": [block(x) for x in xs]}}
    layout(*({"id": s, "name": name, "folder": HERDR["HOME"], "tabs": [tab(s, i, *x) for i, x in enumerate(tabs)]} for s, name, tabs in spaces)); time.sleep(1)


def reading():
    """TICK-01 to 14: what the command itself says, right or wrong"""
    names = "ask new edit drop pause wait show list projects new-project comment watch unwatch agents assign waits-on link start finish".split()
    for words in ["", "help", "-h", "-help", "--help", "x", "'x \"y'"]: t("01 05", x, words, "shepherdr ticket" if words else "Usage")
    for n in names: t("02", x, f"{n} --help", "-socket PATH"); t("02 05", x, f"{n} 1 2 --help"); t("06 07", x, f"{n} --nope", "not defined"); t("06", x, f"{n} --json --nope", '{"error"'); t("06", x, f"{n} --nope --json", "Flag provided"); t("08", x, n)
    for words in ["ask --title", "new --title a --waits-on x", "new --title a --waits-on 0", "ask ---x", "ask --=x", "ask '-x\"y'", "ask --review=maybe", "list --ready=x", "ask \"--ti\u202e\"", "ask '-“x”'"]: t("05 06 07", x, words, "Usage")
    for w in ["#1", "+1", "01", "0", "-1", "##1", "x", "1x", "", "99999999999999999999", "１", "#+1"]: t("08", x, "show", more=["--", w]); t("08", x, "watch", more=["--", w])
    for words in ["new x", "list x", "projects x", "agents x", "new-project", "show", "ask 1 2", "comment 1", "comment 1 ' '", "assign 1", "assign 1 a b", "assign 1 'a b'", "assign 1 ''", "waits-on 1", "waits-on 1 x", "link 1", "start 1 2", "watch 1 2"]: t("05 08", x, words, "Usage")
    for words in ["new --body x", "new --title x --for none", "new --title x --for 'a b'", "edit 1", "list --state x", "list --state 'a\"b'", "list --kind x", "list --assignee 'a b'"]: t("05 10 54", x, words, "Usage")
    t("54", x, "list --assignee ''", "No tickets")
    t("09", x, "show " + " ".join(map(str, range(1, 22))), "at most 20"); t("09", x, "show " + "1 " * 30, "no ticket")
    t("03 28", x, "ask --title a --title '' --review", "title is empty"); t("05 28", x, "ask --title a --option b --option 'c\td'", "one line"); t("05 28", x, "ask --title '' --review --json", "error")
    for v in ["a" * 120, "a" * 121, "é" * 120, "é" * 121, "😀" * 121, " \u00a0a\u3000 ", "\u200b", "a\u200db", "a\u200bb", "a\u2028b", "a\u0085b", "\u2800", "a\u2800b", "\ufe0f", "a\ufe0f", "a\ufe01b", "\udcff", "a\udcffb", "\U000e0041x", "x\u00ady", "\u115f", "\u3164a", "\x7f"]:
        t("28 29", x, "new --json --title", more=[v]); t("28 29", x, "new-project", more=["--", v]); t("28 29", x, "ask --title a --option A --option", more=[v])
    for v in ["a" * 8192, "a" * 8193, "é" * 4097, "a\r\nb\rc\u2028d\u2029e", "\x01\x1ba\tb\x00c".replace("\0", ""), " \n a \n ", "\u200b\n", "\udcff\udcfea\udcff", "a\u200bb\u200dc"]:
        got = t("30", x, "new --title a --body", more=[v]); got[0] or t("30 16", x, f"show {number(got)}")
        t("30", x, "comment 1", more=[v])
    for a_, b_ in [("A", "a"), ("A b", "a  B"), ("ﬁ", "fi"), ("Å", "A\u030a"), ("ß", "ss"), ("ẞ", "ß"), ("a\u200d", "a"), ("a\ufe0f", "a"), ("K", "k"), ("ſ", "s"), ("Σ", "ς"), ("İ", "i"), ("ı", "I"), ("①", "1"), ('"a"', "“a”"), ("A", "А")]: t("32", x, "ask --title a", more=["--option", a_, "--option", b_])
    t("32", x, "ask --title a --option a", "2 to 5"); t("32", x, "ask --title a" + "".join(f" --option {i}" for i in range(6)), "2 to 5"); t("32", x, "ask --title a --review --option a --option b", "not both"); t("32", x, "ask --title a", "options")
    for words in ["- list --title x", "new --title x --body -y", "new --title x --body '- a'", "comment 1 '- a = b' --json", "comment 1 '-a = b'", "comment 1 '-a=b c'", "comment 1 -- --json -x", "comment --json 1 a -- b --json", "comment 1 -"]: t("04 05 09", x, words)
    for w in ["me", "none", "t999999"]: t("24", x, f"new --title x --for {w}")
    for words in ["watch 1", "unwatch 1", "assign 1 me", "assign 1 t999999", "new-project Moon", "new --title x --project Moon", "waits-on 1 2", "list --space", "list --watching", "agents --space", "start 1", "projects", "list --assignee me"]: t("24", x, words)
    t("11", x, "list -socket /nowhere/s", "isn't running"); t("11", x, f"list -socket {FOLDER}/x"); t("12", x, "list --json", '"hidden":0'); t("12", x, "projects --json", '{"projects":[]}')


def questions():
    """TICK-13 to 18, 26, 27, 31, 38 to 40, 82, 85: questions and their answers"""
    q = number(t("13 38", a, "ask --title 'Which <b>&?' --body 'Some\r\n| **bold**\n- #1' --option 'A. “Day”' --option 'B. \"Day2\"'", "is waiting for the person")); t("15 16 17", a, f"show {q}", "asked the question"); t("15 18", b, f"show {q} {q}", "harbor / 1"); t("12 19 23", b, f"show {q} --json", 'terminal \\"'); t("15 18", x, f"show {q}")
    for who, words in [(b, "--title x"), (x, "--title x"), (a, ""), (a, "--title 'Which <b>&?'"), (a, "--project Moon"), (a, "--title New"), (a, "--review"), (a, "--option C --option D"), (a, "--body ''")]: t("13 38", who, f"ask {q} {words}")
    t("17 38", a, f"show {q}", "changed the question"); t("38", b, f"drop {q}", "only the terminal"); r = one(q)["revision"]
    choose = {"number": q, "revision": r, "answer": "choice", "option": "C", "key": "a" * 32}
    for change in [{"revision": 1}, {"option": "c"}, {"option": ""}, {"answer": "approved"}, {"answer": "changes"}, {"answer": "x"}, {"number": 9999}]: page("39 82", "answer", {**choose, **change}, '"reason"')
    page("31 39 82 85", "answer", {**choose, "text": " \u200bGo\x01\r\non\u2028\tthen "}, "finished"); page("40", "answer", choose, "finished"); page("39 82", "answer", {**choose, "key": "b" * 32}, "already_answered"); page("39 82", "answer", {**choose, "key": "", "number": q, "answer": "x"})
    t("26 13", a, f"wait {q}", "answered"); t("26 12", a, f"wait {q} --json", "answer"); t("15 16 17", b, f"show {q}", "Note from the person"); t("38", a, f"ask {q} --title x", "open a new ticket"); t("38", a, f"drop {q}")
    r1 = number(t("13", a, "ask --title Look --review")); page("39", "answer", {"number": r1, "revision": 1, "answer": "changes"}, "needs a note"); page("39", "answer", {"number": r1, "revision": 1, "answer": "choice", "option": "x"}, "isn't an answer")
    page("39 85", "answer", {"number": r1, "revision": 1, "answer": "changes", "text": "Not yet"}, '"open"'); t("26", a, f"wait {r1}", "Asked for changes"); t("38 13", a, f"ask {r1} --title 'Look again'", "updated and waiting"); page("39", "assign", {"number": r1, "to": "terminal", "terminal": at[a]})
    page("39 85", "answer", {"number": r1, "revision": 2, "answer": "approved", "text": "Fine"}, '"open"'); t("17", a, f"show {r1}", "asked again"); t("41", a, f"start {r1}", "is Started"); t("41", a, f"finish {r1}", "is Finished")
    d = number(t("13", a, "ask --title Gone --review")); waits = [(w, subprocess.Popen([p.path, "ticket", "wait", str(n), *w], env={**HERDR, "XDG_RUNTIME_DIR": f"{FOLDER}/x/run"}, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)) for n in (d, r1) for w in ((), ("--change",))]
    e = number(t("13", a, "ask --title 'Gone too' --review")); gone = subprocess.Popen([p.path, "ticket", "wait", str(e)], env={**HERDR, "XDG_RUNTIME_DIR": f"{FOLDER}/x/run"}, stdout=subprocess.PIPE, stderr=subprocess.STDOUT); time.sleep(0.5)
    t("13 38", a, f"drop {d}", "Withdrew your question"); page("26 82", "delete", {"number": e}, "{}"); page("40", "comment", {"number": r1, "text": "\u200bx\u2028y\r\nz ", "key": "c" * 32}); page("40", "comment", {"number": r1, "text": "again", "key": "c" * 32})
    for w, c in waits: did("26 27", ["wait", *w], [c.communicate(timeout=9)[0].decode(), c.returncode])
    did("26", "wait on a deleted one", [gone.communicate(timeout=9)[0].decode(), gone.returncode], "was deleted"); t("26 38", a, f"wait {d}", "Dropped without an answer"); t("43", a, f"show {e}", "no ticket"); t("16 31", a, f"show {r1}")


def tasks():
    """TICK-13, 17, 41 to 51, 54: tasks from their start to their end"""
    n = number(t("13 41", a, "new --title Paint --body 'Two coats' --for me", "assigned to this terminal")); t("13", b, "new --title Sand", "assigned to nobody"); t("13", c, "new --title Ask --for you", "assigned to the person"); t("13 24", x, "new --title Out", "Outside Herdr")
    for who, words in [(b, "start"), (b, "finish"), (b, "pause"), (a, "pause"), (a, "ask N --review"), (a, "start"), (a, "start"), (b, "ask N --review"), (a, "ask N"), (a, "ask N --title x --review"), (a, "ask N --review --body 'Look here'"), (a, "ask N --review"), (a, "finish"), (a, "pause"), (a, "start"), (a, "pause"), (a, "pause"), (a, "start"), (a, "wait")]:
        t("13 41 42", who, words.replace("N", str(n)) if "N" in words else f"{words} {n}")
    t("15 17 42", b, f"show {n}", "took the review back"); t("42", a, f"ask {n} --review --body Again"); page("39 42", "answer", {"number": n, "revision": one(n)["revision"], "answer": "changes", "text": "More"}, "started"); t("42 26", a, f"wait {n}", "Asked for changes")
    t("42", a, f"ask {n} --review"); page("42 48", "assign", {"number": n, "to": "terminal", "terminal": at[b]}, '"open"'); t("45", a, f"assign {n} me", "assigned to"); t("45", c, f"assign {n} me"); t("41", b, f"start {n}"); t("42", b, f"ask {n} --review --body Done?"); page("39 42 85", "answer", {"number": n, "revision": one(n)["revision"], "answer": "approved"}, "finished"); t("15 17 48", c, f"show {n}", "asked the person to review")
    for words in ["start", "pause", "finish", "drop", "edit --title x", "watch", "comment"]: t("41 43 44", b, f"{words.split()[0]} {n} {'x' if words == 'comment' else ' '.join(words.split()[1:])}")
    # Who may assign, change and drop
    n = number(t("45", a, "new --title Tiles")); t("45", c, f"assign {n} me", "this terminal"); t("45", b, f"assign {n} me"); t("43 44", b, f"edit {n} --title x", "only the terminal"); t("44", a, f"edit {n} --title Tiles", "nothing in"); t("13 44", a, f"edit {n} --title 'Blue tiles' --body Now", "Changed task")
    t("45", a, f"assign {n} {b.address}", "is assigned to"); t("45", a, f"assign {n} {c.address}"); t("41", c, f"start {n}"); t("45", a, f"assign {n} me"); t("43", a, f"drop {n}", "somebody else has started"); t("44", a, f"edit {n} --title Tiles2"); t("46", a, f"assign {n} none"); t("46 13", c, f"assign {n} none", "assigned to nobody"); t("46", c, f"assign {n} none"); t("43", a, f"drop {n}", "somebody else"); t("43", b, f"drop {n}")
    page("43 82", "finish", {"number": n}, "finished"); page("43 82", "finish", {"number": n}, "reason"); page("43 82", "drop", {"number": n}, "reason"); n = number(t("43", a, "new --title Short")); t("43 13", a, f"drop {n}", "is Dropped"); t("43", a, f"drop {n}")
    for w in ["harbor", "claude-code", "t999999", b.address + "x", "'\"x\u202e'", plain, u.address, w1.address]: t("47", a, f"new --title For --for {w}")
    # Watching
    n = number(t("49", a, "new --title Watched")); t("13 49", b, f"watch {n}", "watches"); t("49", b, f"watch {n}"); t("13 49", b, f"unwatch {n}", "doesn't watch"); t("49", b, f"unwatch {n}"); t("13 24", u, f"watch {n}", "won't be woken"); t("49", b, f"watch {n}")
    handle = next(w["from"]["source"] for w in one(n)["watchers"] if w["from"].get("agent") == "codex"); page("49 82", "watchers/add", {"number": n, "terminal": at[b]}, "already watches"); page("49", "watchers/remove", {"number": n, "watcher": handle}, "removed"); page("49", "watchers/remove", {"number": n, "watcher": handle}, "isn't watching")
    t("49", b, f"watch {n}", "only they can add it back"); t("47 49", a, f"assign {n} {b.address}", "removed that terminal"); t("49", b, f"assign {n} me"); page("49", "watchers/add", {"number": n, "terminal": at[b]}, "person"); t("15 17", b, f"show {n}", "added by the person"); page("82", "watchers/add", {"number": n, "terminal": {**at[b], "terminal_id": "x"}}, "isn't there now")
    # The person's own task
    mine = page("40 44 81 82", "new", {"title": "Mine", "text": "Text ", "to": "person", "key": "d" * 32}, "Mine")["ticket"]["number"]; page("40 83", "new", {"title": "Other", "to": "person", "key": "d" * 32}, "Mine"); page("44", "edit", {"number": mine, "title": "Mine", "text": "Text "}, "Mine"); page("44", "edit", {"number": mine, "title": "Mine too", "text": ""}, "Mine too"); page("44 82", "edit", {"number": n, "title": "x", "text": ""}, "you created")
    page("45", "assign", {"number": mine, "to": "terminal", "terminal": at[a]}); t("45", a, f"assign {mine} {b.address}", "is assigned to"); t("45", a, f"assign {mine} me", "the person"); t("45", a, f"assign {mine} none"); page("48", "assign", {"number": mine, "to": "nobody"}); page("48", "assign", {"number": mine, "to": "person"}); t("44", a, f"edit {mine} --title x")
    page("83", "new", {"title": "No send", "to": "terminal", "terminal": at[a], "key": "e" * 32}, "No send"); line = {"source": next(w["from"]["source"] for w in one(n)["watchers"] if w["from"].get("agent") == "claude-code"), "text": "Shepherdr: ticket N is assigned to you. Read it with: shepherdr ticket show N"}
    page("83", "new", {"title": "No send", "to": "terminal", "terminal": at[a], "key": "e" * 32, "send": line}, "without sending it"); page("70", "new", {"title": "Nobody there", "to": "terminal", "terminal": {**at[a], "pane_id": "t999999"}, "key": "f" * 32}, "isn't there"); page("70", "new", {"title": "Nobody there", "to": "terminal", "terminal": {**at[a], "pane_id": "t999999"}, "key": "f" * 32, "send": line}, "not_sent"); page("83", "new", {"title": "Nobody there", "to": "terminal", "terminal": {**at[a], "pane_id": "t999999"}, "key": "f" * 32, "send": line}, "not_sent")


def waiting():
    """TICK-35, 36, 50 to 54: waits, links, limits and lists"""
    ns = [number(t("50", a, f"new --title W{i}")) for i in range(4)]; w, m, o, z = ns; n = z
    for who, words in [(a, f"{w} {w}"), (a, f"{w} 9999"), (a, f"{w} {o} {m} {m}"), (b, f"{w} {z}"), (x, f"{w} {z}"), (a, f"{m} {o}"), (a, f"{o} {w}"), (a, f"{w} {z} 9999"), (a, f"--remove {w} {z}"), (a, f"1 {z}")]: t("13 50", who, "waits-on " + words)
    t("13 50", a, f"assign {w} me"); t("13 50", a, f"start {w}", "still waits on"); t("15", a, f"show {w} {o}", "Unblocks"); page("50 82", "waits-on/add", {"number": w, "ticket": z}, "waits_on"); page("50 82", "waits-on/add", {"number": z, "ticket": w}, "already waits"); page("50", "waits-on/remove", {"number": w, "ticket": z}); page("50 82", "waits-on/remove", {"number": w, "ticket": z})
    for words in ["", "--ready", "--state open --state started", "--state for-you", "--assignee me", "--assignee you", "--assignee none", f"--assignee {b.address}", "--kind task", "--kind decision --all", "--kind review --all", "--all", "--space", "--watching", "--watching --space", "--state dropped", "--state paused", "--project Nope"]:
        for who in (a, c): t("14 54", who, "list " + words)
        t("12 54", a, f"list --json {words}")
    page("51", "drop", {"number": m}); page("51", "finish", {"number": o}); t("51 17 50", a, f"show {w}", "nothing holds this up now"); page("51 50", "waits-on/add", {"number": w, "ticket": z}); page("51 43", "delete", {"number": z}, "{}"); t("51 50", a, f"show {w}")
    # Files
    with open(f"{HERDR['HOME']}/a “b”\u202e.txt", "w") as f: f.write("text")
    with open(f"{HERDR['HOME']}/pic.png", "wb") as f: f.write(b"not a picture")
    got = a.shell(shlex.join([p.path, "share", "--ticket", str(w), f"{HERDR['HOME']}/a “b”\u202e.txt", f"{HERDR['HOME']}/pic.png", f"{HERDR['HOME']}/none"])); did("", "share --ticket", got, "Linked to ticket"); ids = re.findall(r"ID ([0-9a-f]{32})", got[1])
    for i, more in enumerate((ids[0], f"https://x.example/#shared={ids[1]}", f"{ids[0]} {ids[1]}", "x", f"{ids[0]} {'0' * 32}", f"a/#shared={ids[0]}/#shared=x")): t("13 52", b, f"link {n if i > 4 else w} {more}") if i != 2 else t("13 52", b, f"link {ns[0]} {more}")
    t("15 17 33 53", b, f"show {w}", "linked and shared by"); page("53 86", "comment", {"number": w, "text": "round"}); t("53", b, "link 1 " + ids[0])
    # Limits
    did("35", "20 questions", a.shell(f"i=0; while [ $i -lt 21 ]; do {a.program} ticket ask --title Q$i --review; i=$((i+1)); done", 40), "the most there can be"); did("35", "20 questions from outside", x.run("ticket", "ask", "--title", "Q", "--review"))
    did("35", "50 tasks", b.shell(f"i=0; while [ $i -lt 51 ]; do {a.program} ticket new --title T$i; i=$((i+1)); done", 60), "the most there can be"); first = number(t("35", c, "new --title Many"))
    did("35 50", "20 waits", c.shell(f"i=1; while [ $i -lt 24 ]; do {a.program} ticket waits-on {first} $((i+{first - 24})); i=$((i+1)); done", 30), "at most 20")
    for i in range(20): did("35 52", "share for 20", c.shell(shlex.join([p.path, "share", "--ticket", str(first), f"{HERDR['HOME']}/pic.png"]))[0])
    did("35 52", "a 21st file", c.shell(shlex.join([p.path, "share", "--ticket", str(first), f"{HERDR['HOME']}/pic.png"])), "Nothing was shared"); t("35 52", c, f"link {first} {ids[0]}", "at most 20")
    full = number(t("36", c, "new --title Full --for me")); did("36", "a full ticket", c.shell(f"t=\"$(printf '%08000d' 0)\"; while {a.program} ticket comment {full} \"$t\"; do :; done", 40), "has no room")
    for words in ["comment N x", "edit N --body " + "y" * 8000, "start N", "pause N", "ask N --review --body z", "watch N", "unwatch N", f"assign N {b.address}", "assign N you"]: t("36", c, words.replace("N", str(full)))
    page("36 85", "comment", {"number": full, "text": "The person is never limited"}, '"full":true'); t("36", c, f"drop {full}")
    did("20", "agents", sorted(t("20", a, "agents")[1].splitlines())); t("20", b, "agents --space", "this terminal"); t("20 12", a, "agents --json", "agents"); t("20", plainly, "agents --space"); t("20", u, "agents --space")


def projects():
    """PROJ-01 to 20"""
    for who, name in [(a, "Moon"), (a, "moon"), (a, "“Moon”"), (a, "'Moon'"), (a, '"Moon"'), (b, "Moon base"), (u, "Tide"), (x, "Sun"), (plainly, "Sun"), (a, "a" * 41), (a, "é" * 40)]: t("PROJ-01 PROJ-02 PROJ-15", who, "new-project", more=[name])
    for name in ["No project", "no  project", "N0 pr0ject", "All pr\u043ejects and spaces", "Closed \u0455paces", "FOLLOW ITS WORKSPACE", "Foɪɪow its space", "No pro\u0301ject", "ＮＯ project", "Closed workspaces ", "No \u200cproject", "Νo project", "No projects", "Closed"]: t("PROJ-03 PROJ-04", b, "new-project", more=[name])
    t("PROJ-08", a, "new-project Sixth"); t("PROJ-08", a, "new-project Seventh", "already in 5"); t("PROJ-15 12", a, "projects", "includes this space"); t("PROJ-15", c, "projects"); t("PROJ-15 12", x, "projects --json", "projects"); t("PROJ-15", u, "projects")
    for who, name in [(a, "MOON"), (a, "Tide"), (a, "Nope"), (c, "Moon"), (u, "Tide"), (plainly, "Moon"), (x, "Moon")]: t("PROJ-14", who, f"new --title In --project '{name}'")
    t("PROJ-14", a, "ask --title In --review --project 'moon base'"); t("PROJ-14 54", c, "list --project Moon", "Moon"); t("PROJ-14 54", x, "list --project Nope", "there's no project"); t("14", c, "list --project Moon --space"); inside = number(t("PROJ-13", a, "new --title Follows")); t("PROJ-13 15", a, f"show {inside}", "Project: ")
    m = shown("84 85 PROJ-12 PROJ-16 PROJ-19 PROJ-20 HOME-13"); did("PROJ-12", "an empty Core space", [s["name"] for s in m["spaces"]]); key = {s["name"]: s["key"] for s in m["spaces"]}
    save = lambda rows, has="", **more: page(rows, "projects/save", {"id": "", "revision": 0, "name": "", "spaces": [], **more}, has); name = {q["name"]: q for q in m["projects"]}
    save("PROJ-17 PROJ-01", "{}", name="Élan", spaces=[key["empty"], key["lantern"]]); save("PROJ-17", "{}", name="a"); save("PROJ-17", "{}", name="B"); save("PROJ-02 PROJ-17", "looks the same", name="b"); save("PROJ-03 PROJ-17", "itself", name="No project"); save("PROJ-17", "has closed", name="x", spaces=["0" * 16]); save("PROJ-01 PROJ-17", name=" \u200b"); save("PROJ-17", "deleted", id="0" * 16, name="x")
    moon = name["Moon"]; save("PROJ-17", "stale", id=moon["id"], revision=moon["revision"] + 1, name="Moon"); save("PROJ-17", "{}", id=moon["id"], revision=moon["revision"], name="Moon", spaces=moon["spaces"]); save("PROJ-17", "{}", id=moon["id"], revision=moon["revision"], name="Moon 2", spaces=[*moon["spaces"], key["lantern"]]); save("PROJ-17", "stale", id=moon["id"], revision=moon["revision"], name="Moon 3")
    m = shown("84 PROJ-16 PROJ-17"); page("PROJ-18", "move", {"number": inside, "project": moon["id"]}, moon["id"]); page("PROJ-18", "move", {"number": inside, "project": moon["id"]}); page("PROJ-18", "move", {"number": inside, "project": "0" * 16}, "was deleted"); t("PROJ-18 17 PROJ-13", c, f"show {inside}", "to the project"); page("PROJ-18", "move", {"number": inside, "project": ""}); t("PROJ-18 17", c, f"show {inside}", "out of the project")
    page("PROJ-18", "move", {"number": inside, "project": moon["id"]}); page("PROJ-17 PROJ-18", "projects/delete", {"id": moon["id"], "revision": 1}, "stale"); page("PROJ-17 PROJ-18", "projects/delete", {"id": moon["id"], "revision": 2}, "{}"); page("PROJ-17", "projects/delete", {"id": moon["id"], "revision": 2}, "not_found"); t("PROJ-18", c, f"show {inside}")
    page("PROJ-20 81", "new", {"title": "From a menu", "to": "nobody", "space": key["empty"]}, key["empty"]); page("PROJ-20", "new", {"title": "From a menu", "to": "nobody", "space": "0" * 16}, "has closed"); page("PROJ-20", "new", {"title": "For c", "to": "terminal", "terminal": at[c], "space": key["empty"]}, key["lantern"]); page("PROJ-18", "new", {"title": "In one", "to": "nobody", "project": moon["id"]}, "was deleted")
    # A worktree of the Herdr TUI is in its workspace's projects.
    t("PROJ-13 PROJ-12", tree, "projects", "Tide"); inside = number(t("PROJ-13", tree, "new --title 'In a worktree'")); t("PROJ-13", tree, f"show {inside}", "Tide"); shown("84 HOME-13 PROJ-12 PROJ-19")


def pages():
    """TICK-79 to 81, 89: what the page's requests may have"""
    for name, body in {"answer": {"number": 1, "revision": 1, "answer": "approved"}, "new": {"title": "x", "to": "nobody"}, "assign": {"number": 1, "to": "person"}, "watchers/add": {"number": 1}, "comment": {"number": 1, "text": "x"}, "waits-on/add": {"number": 1, "ticket": 1}, "finish": {"number": 9999}, "move": {"number": 9999, "project": ""}, "move-tickets": {"gone": "0" * 24, "to": {**at[a], "agent": "x"}, "numbers": [1], "key": "0" * 32}}.items():
        for change in [{"key": "A" * 32}, {"key": "0" * 31}, {"terminal": at[a]}, {"ticket": 2}, {"send": {"source": "", "text": ""}}, {"send_offered": True}, {"number": 0}, {"number": -1}, {"number": 1.5}, {"to": "x"}, {"NUMBER": 9999}, {"extra": 1}, {"numbers": [1, 1]}, {"numbers": []}, {"gone": "x"}]: page("80 81 87", name, {**body, **change})
    for on in (False, None, 1, True): page("89", "assigning", {"on": on}); page("89", "waking", {"on": on}); t("89 13 47", a, f"new --title Off{on} --for {b.address}"); t("13 89", c, "watch 1")
    page("89", "waking", {}, "invalid_request"); page("89", "waking", {"on": False})
    did("84 WEB-69", "who gets the list", [len(lists(q)) for q in ("", "?tickets=4", "?tickets=5", "?tickets=5&x=1", "?tickets=05")])
    c_ = p.page("/api/home?tickets=5"); time.sleep(0.5); t("84", a, "comment 1 list"); time.sleep(0.6); page("84", "projects/delete", {"id": "x", "revision": 1}); time.sleep(0.3); c_.close(); did("84 HOME-12 WEB-69", "a change sends the list once more", [json.loads(m)["type"] for m in c_.came if m.startswith('{"type":"tickets"')], "tickets")
    # Home shows a turn that nobody has seen as done, whether Core says done or idle. What an answer types follows Core.
    d = Agent("x", p.path, "d", False); n = number(t("84", d, "ask --title Own --review")); ask("terminal.label", terminal=d.address, labels={"herdr.seen": "0"}); d.says("working"); d.says("done"); time.sleep(0.6); c_ = p.page("/api/home?tickets=5"); time.sleep(0.5); forms = []
    for status in ("idle", "done"):
        had = len(c_.came); d.says(status); until(lambda: any(m.startswith('{"type":"tickets"') for m in c_.came[had:]), 3); time.sleep(0.3)
        forms.append([[r["reply"]["form"] for r in json.loads(m)["tickets"] if r["number"] == n] if m.startswith('{"type":"tickets"') else "Home" for m in c_.came[had:] if "heartbeat" not in m])
    c_.close(); did("84 HOME-12", "an agent's own status sends the list once more, and not Home", forms, "whole")


def socket_line(line, more=b""):
    with socket.socket(socket.AF_UNIX) as c:
        c.settimeout(4); c.connect(f"{FOLDER}/x/run/shepherdr/share.sock"); c.sendall(b'{"claim":{}}\n' + line + b"\n" + more); got = b""
        try:
            while part := c.recv(65536): got += part
        except OSError as e: got += type(e).__name__.encode()
    return got.decode()


def requests():
    """TICK-21, 22, 25, 34, 37: requests as another version would send them, and what no request can do"""
    ops = ["answer", "delete", "move", "move-tickets", "finish-all", "rename-project", "projects/save", "projects/delete", "waking", "assigning", "watchers/remove", "unwatch-other", "files", "read-file", "delete-file", "", "Show", "ASK"]
    for op in ops: did("21 25", op, socket_line(json.dumps({"size": -1, "ticket": {"op": op, "number": 1, "numbers": [1], "on": False, "text": "x"}}).encode()), "doesn't have that ticket command")
    script = "import json, os, socket, sys; c = socket.socket(socket.AF_UNIX); c.connect(os.environ['XDG_RUNTIME_DIR'] + '/shepherdr/share.sock'); c.sendall(json.dumps({'claim': {'core': {'socket': os.environ['HC_TERMINAL_SOCKET'], 'terminal': os.environ['HC_TERMINAL_ID']}}}).encode() + b'\\n' + json.dumps({'size': -1, 'ticket': {'op': sys.argv[1], 'number': 1, 'to': 'x'}}).encode() + b'\\n'); print(c.makefile().read())"
    for op in ops[:15]: did("25", ["as an agent", op], a.shell(shlex.join(["/usr/bin/python3", "-c", script, op])), "doesn't have that ticket command")
    for ticket in [{"op": "show", "numbers": [1]}, {"op": "show", "numbers": [1], "extra": {"a": 1}}, {"OP": "show", "Numbers": [1]}, {"op": "show", "numbers": "1"}, {"op": 1}, [], "x", None, {"op": "show"}, {"op": "show", "numbers": [0]}, {"op": "show", "numbers": list(range(1, 23))}, {"op": "ask"}, {"op": "ask", "question": {"title": "a\u202eb", "review": True}}, {"op": "ask", "question": {"title": "a", "options": ["x", "X"]}}, {"op": "new", "question": {"title": "x", "review": True}}, {"op": "new", "question": {}}, {"op": "new", "question": {"title": "x"}, "to": "none"}, {"op": "comment", "number": 1, "text": " "}, {"op": "comment", "number": 1, "text": "y" * 8193}, {"op": "comment", "number": -1, "text": "y"}, {"op": "list", "filter": {"states": ["x"]}}, {"op": "list", "filter": {"assignee": "a b"}}, {"op": "list", "filter": {"kind": "x"}}, {"op": "agents"}, {"op": "projects"}, {"op": "wait", "number": 1}, {"op": "link", "number": 1, "files": []}, {"op": "assign", "number": 1, "to": ""}, {"op": "waits-on", "number": 1, "numbers": []}, {"op": "edit", "number": 1}, {"op": "new-project", "project": "a\nb"}]:
        did("21 22", ticket, socket_line(json.dumps({"size": -1, "ticket": ticket}).encode()))
    other = Outside(sys.argv[2])
    for words in ("list --all", "show 1", "show 1 --json", "new --title 'By another version' --body x", "comment 1 y", "agents", "projects --json", "wait 1", "list --kind task --json"): t("11 21 22", other, words)
    marks = '"\'“”„‟«»‹›‘’‚‛「」『』〝〞〟＂＇❛❜❝❞❟❠❮❯🙶🙷🙸ʺ˝ˮ˵˶״″‶⁗〃‵`´'; n = number(t("34", tree, "new --title", more=[marks])); t("34 14", x, "list"); t("34 15", x, f"show {n}"); m = number(t("34", tree, "new --title Marks")); t("34 15", tree, f"waits-on {m} {n}"); t("34 15", x, f"show {m}", "waiting on"); t("34", tree, "new-project", more=[marks[:40]]); t("34 PROJ-14", tree, "new --title x --project Nope")
    for words in ("new --title Pausing --for me", "new --title Going --for me", "ask --title Asked --review"): n = number(t("37", tree, words)); "Asked" in words or t("37", tree, f"start {n}"); "Pausing" in words and t("37", tree, f"pause {n}")
    for state in ("Open", "Started", "Paused", "For you", "Finished", "Dropped"): t("37 54", b, f"list --state {state.lower().replace(' ', '-')}", f"  {state}")


def closing():
    """TICK-46, 57, 87, 88: terminals that close, and moving their tickets"""
    n = number(t("88", c, "new --title Left --for me")); m = number(t("88", c, "ask --title 'Left too' --review")); over = number(t("88", c, "new --title Over")); t("88", c, f"finish {over}"); t("88", c, f"drop {over}"); k = number(t("46", a, f"new --title Stranded --for {c.address}")); t("88", c, f"start {k}"); t("88", c, f"start {n}"); t("46", a, f"assign {k} none")
    handle = one(n)["assignee"]["who"]["from"]["source"]; move = {"gone": handle, "to": {**at[b], "agent": "codex"}, "numbers": [n, m, over, 9999, 1], "key": "1" * 32}; page("87 88", "move-tickets", move, "not_gone")
    ask("terminal.kill", terminal=c.address); until(lambda: any(e["what"] == "watcher_closed" for e in one(n)["trail"]), 12); time.sleep(0.5)
    did("46 57", "stranded", one(k)); shown("84 57 HOME-12 HOME-14"); page("87 88", "move-tickets", {**move, "to": {**move["to"], "agent": "claude-code"}}, "other_agent"); page("87 88", "move-tickets", {**move, "to": {**at[b], "pane_id": "t999999", "agent": "codex"}}, "target_gone"); page("87 88", "move-tickets", move, '"moved":['); page("87 88", "move-tickets", move); page("87 88", "move-tickets", {**move, "key": "2" * 32}, "already_moved")
    t("88 17 15", b, f"show {n} {m}", "moved the ticket from"); t("46 17", a, f"assign {k} none", "assigned to nobody"); t("46 17 57", a, f"show {k}", "had closed"); shown("84 88 PROJ-10")


def broken_off():
    """PROJ-08, PROJ-10, HOME-14: fifty projects, a Herdr TUI workspace that closes, and a Herdr TUI that starts again"""
    global herdr
    for i in range(50):
        if page("PROJ-08", "projects/save", {"id": "", "revision": 0, "name": f"P{i}", "spaces": []}).get("reason"): break
    did("PROJ-08", "the limit is reached", i < 49, "True"); spaces = lambda: [[s["name"], s["herdr"], s["closed"] if "closed" in s else False] for s in json.loads(lists()[-1])["spaces"] if s["herdr"] == "tui"]
    tui("pane.close", pane_id=tree.address); until(lambda: any(s[2] for s in spaces())); did("PROJ-10", "a closed workspace", spaces(), "true"); tui("workspace.create", cwd=f"{HERDR['HOME']}/repo", label="fix", focus=False); time.sleep(1); shown("PROJ-10 84 HOME-13")
    herdr.terminate(); herdr.wait(); time.sleep(1.5); shown("HOME-14 PROJ-10"); herdr = start_tui(HERDR_TUI); time.sleep(3); shown("HOME-14 PROJ-10"); t("PROJ-15", a, "projects"); did("PROJ-10", "after the break", spaces())


def folders():
    """TICK-55 to 64, 58 to 60, PROJ-05 to 10: what is on the disk, and the other program in the same folder"""
    global p
    D = f"{FOLDER}/x/data/shepherdr/shared/tickets"; app(*[s for s in SPACES if s[0] not in ("sp-c", "sp-e")]); t("PROJ-10 PROJ-09", a, "projects"); shown("PROJ-10 PROJ-20 PROJ-16"); p.stop(); before = {}
    def disk(rows, what): did(rows, what, [[n, oct(os.lstat(f"{D}/{n}").st_mode), os.lstat(f"{D}/{n}").st_nlink, open(f"{D}/{n}").read() if os.path.getsize(f"{D}/{n}") < 40000 else os.path.getsize(f"{D}/{n}") // 9000] for n in sorted(os.listdir(D), key=lambda n: (len(n), n))], "last.json")
    did("58", "the folder", [oct(os.stat(D).st_mode), len(os.listdir(D))]); disk("58 59 61 63 PROJ-06 PROJ-09", "every file")
    says = lambda who: [who.run("ticket", *words.split()) for words in ("list --all --json", "projects", "show 1 2 3", "show 1 --json", "list --watching", "agents")]
    def start(path): global p; p = Program(path, "x", PORT); time.sleep(1); [setattr(w, "program", path) for w in (a, b, x, u, tree, plainly)]
    start(sys.argv[2]); did("55 56 59 PROJ-06", "the other program says", says(a)); shown("55 56 59 84"); t("59 40", a, "comment 1 'From the other one'"); page("40", "comment", {"number": 1, "text": "x", "key": "9" * 32}); page("40", "comment", {"number": 1, "text": "x", "key": "9" * 32}); p.stop(); disk("59 PROJ-06", "after the other one")
    start(sys.argv[1]); did("55 56 59", "and the first again", says(b)); shown("55 59"); p.stop()
    # What a Shepherdr that stopped left half done, and a ticket that woke agents ten times
    def put(name, value):
        with open(f"{D}/{name}", "w") as f: f.write(value if type(value) is str else json.dumps(value))
        os.chmod(f"{D}/{name}", 0o600)
    two = {i: json.load(open(f"{D}/{i}.json")) for i in (1, 3)}; me = next(e["whom"] for v in two.values() for e in v["trail"] if e.get("whom", {}).get("terminal", {}).get("agent") == "claude-code"); at_ = two[1]["trail"][0]["at"]; woken = [{"at": at_, "who": {"kind": "shepherdr"}, "what": "woke", "whom": me}] * 10
    watch = [{"terminal": me["terminal"], "why": "itself", "since": at_}]; two[1].update(watchers=watch, trail=two[1]["trail"] + woken); two[3].update(watchers=watch, wakes=[{"terminal": me["terminal"], "since": at_, "tried": True}], trail=two[3]["trail"] + [{"at": at_, "who": {"kind": "person"}, "what": "answered", "answer": {"kind": "approved", "at": at_}, "send": True, "whom": me}])
    for i, v in two.items(): put(f"{i}.json", v)
    start(sys.argv[1]); did("64", "nothing is typed again", [x.run("ticket", "show", "3"), a.typed()], "couldn't confirm"); page("76", "waking", {"on": True}, "{}"); t("76", b, "comment 1 'The eleventh'"); until(lambda: one(1).get("waking_stopped"), 14); did("76", "it stopped waking", [one(1), x.run("ticket", "show", "1"), a.typed()], "didn't wake"); page("76", "waking", {"on": False}); p.stop()
    # Files somebody damaged
    whole = json.load(open(f"{D}/1.json")); high = json.load(open(f"{D}/last.json"))["last"]
    bad = {high + i + 1: {**whole, "number": high + i + 1, **more} for i, more in enumerate([{"extra": 1}, {"version": 2}, {"number": 1}, {"state": "x"}, {"trail": []}, {"asked_by": {"kind": "agent"}}, {"project": "Old words"}, {"kind": "x"}])}
    for k, v in bad.items(): put(f"{k}.json", v)
    put(".ticket-123", "left over"); os.symlink("nowhere", f"{D}/waking.json.x"); os.path.exists(f"{D}/waking.json") and os.remove(f"{D}/waking.json"); os.symlink("nowhere", f"{D}/waking.json"); put("assigning.json", ' {"on" : true , "version":1}\n')
    spaces = json.load(open(f"{D}/projects.json")); spaces["projects"][0]["name"] = "Two\nlines " + "é" * 60; spaces["spaces"][0]["name"] = "\u200b"; put("projects.json", spaces)
    start(sys.argv[1]); [t("60 62", a, f"show {k}") for k in bad]; t("60 61", a, "new --title Next"); shown("63 PROJ-05"); t("PROJ-05", a, "projects"); did("58", "leftovers", sorted(n for n in os.listdir(D) if not n[0].isdigit())); p.stop()
    for name, value, rows in [("projects.json", {"version": 2}, "PROJ-07"), ("projects.json", {"version": 1, "projects": [], "spaces": [], "x": 1}, "PROJ-07"), ("assigning.json", {"version": 1}, "63"), ("assigning.json", '{"version":1,"on":true} x', "63"), ("1.json", "{", "60")]:
        put(name, value); start(sys.argv[1]); [t(rows, a, words) for words in ("projects", "new-project Q", "new --title Q", f"new --title Q --for {b.address}", "show 1", "list --project Q")]; shown(rows); page(rows, "projects/save", {"id": "", "revision": 0, "name": "Q", "spaces": []}); p.stop(); did(rows, "left alone", open(f"{D}/{name}").read())
    lines = [re.sub(r"^time=\S+ ", "", line) for line in open(f"{FOLDER}/x.log") if "level=INFO" not in line]; did("58 60 63 PROJ-07", "the log", lines)
    put("last.json", "{"); start(sys.argv[1]); t("61", a, "list", "tickets are off"); did("61", "sharing still works", a.shell(shlex.join([p.path, "share", f"{HERDR['HOME']}/pic.png"])), "Shared"); did("", "share --ticket", a.shell(shlex.join([p.path, "share", "--ticket", "1", f"{HERDR['HOME']}/pic.png"]))); did("79", "no address", p.post("/api/tickets/waking").split("\r\n")[0])


def calm(value):
    """Both sides' IDs, by the order they are first seen in, and times and places without what differs."""
    known = {}
    def text(v):
        for old, new in ((sys.argv[1], "PROGRAM"), (sys.argv[2], "PROGRAM"), (FOLDER, "FOLDER"), (f"127.0.0.1:{PORT}", "HOST")): v = v.replace(old, new)
        v = re.sub(r"\d{4}-\d\d-\d\d[T ]\d\d:\d\d:\d\d(\.\d+)?Z?|\b1[78]\d{11}\b", "TIME", v)
        v = re.sub(r"(?<![0-9A-Za-z])(?:[0-9a-f]{64}|[0-9a-f]{32}|[0-9a-f]{24}|[0-9a-f]{16}|t(?=[0-9a-z]*\d)[0-9a-z]{4,}|term_[0-9a-z]+)(?![0-9A-Za-z])", lambda m: known.setdefault(m[0], f"<{len(known)}>") if m[0] != "t999999" and len(set(m[0])) > 1 else m[0], v)
        return re.sub(r'("(?:pid|start)": ?)\d+', r"\1N", re.sub(r"> +\"", '> "', v))
    # `gone` is in the order of the handles, which are chance.
    walk = lambda v: text(v) if type(v) is str else {walk(k): sorted(walk(x)) if k == "gone" and type(x) is list else walk(x) for k, x in v.items()} if type(v) is dict else [walk(x) for x in v] if type(v) in (list, tuple) else "TIME" if type(v) is int and v > 1.7e12 else v
    return walk(value)


PARTS = [reading, questions, tasks, waiting, projects, pages, requests, closing, broken_off, folders]
herdr = None; os.symlink("/usr/bin/git", f"{FOLDER}/bin/git"); hc("server", "start")
try:
    herdr = start_tui(HERDR_TUI); p = Program(GO, "x", PORT); a, b, c, plainly = (Agent("x", GO, n, False, kind) for n, kind in (("a", "claude-code"), ("b", "codex"), ("c", "claude-code"), ("plain", "claude-code")))
    plain = run(HERDR["HOME"], "lines.sh"); x = Outside(GO)
    repo = f"{HERDR['HOME']}/repo"; subprocess.run(["git", "init", "-q", repo], executable="/usr/bin/git", env=HERDR, check=True); subprocess.run(["git", "-C", repo, "-c", "user.name=x", "-c", "user.email=x@localhost", "commit", "-q", "--allow-empty", "-m", "x"], executable="/usr/bin/git", env=HERDR, check=True)
    made = tui("workspace.create", cwd=repo, label="shop", focus=False); u = Agent("x", GO, "u", True, pane=made["root_pane"]["pane_id"]); grown = tui("worktree.create", workspace_id=made["workspace"]["workspace_id"], branch="fix", focus=False)
    w1 = tree = Agent("x", GO, "tree", True, pane=grown["root_pane"]["pane_id"])
    SPACES = [("sp-a", "harbor", [("", [a.address, plain]), ("the \"art\"", [b.address])]), ("sp-c", "lantern", [("", [c.address])]), ("sp-e", "empty", [])]; app(*SPACES); page("89", "waking", {"on": False}, "{}")
    shells = seen(); at = {w: shells[w.address] for w in (a, b, c, u, tree)}
    for part in PARTS:
        began = time.monotonic()
        try: part(); print(f"{part.__name__}: {time.monotonic() - began:.0f} s", file=sys.stderr)
        except Exception: print(f"{part.__name__}: {traceback.format_exc()[-1500:]}"); did("TICK-0", f"{part.__name__} goes to its end", str(sys.exc_info()[1])[:300], "yes")
finally:
    for q in Program.every: q.stop()
    if herdr: herdr.terminate(); herdr.wait()
    hc("server", "stop")
with open(f"{FOLDER}/log.json", "w") as f: json.dump(calm(log), f)
