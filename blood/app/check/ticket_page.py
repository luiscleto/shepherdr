#!/usr/bin/env python3
"""Tickets in a real browser. An agent asks, the person answers on the page, the agent gets it, and both
comment. The person makes new tickets for agents, uses every sheet of a ticket, moves the tickets of a
terminal that closed, and edits projects. On today's Shepherdr and on this one, at computer and phone size, for an agent in
Herdr Core and one in the Herdr TUI. Compares what the pages say at each step.

    ticket_page.py GO_PROGRAM BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT CHROMIUM HERDR [PART...]

Uses three ports. NEW_FOLDER's path must be short. BLOOD_PROGRAM has the page in it. The parts are
answers, new, sheets, moving, projects and waking, half a minute to a minute and a half each; two runs with other folders and ports can go side by side.
"""
import json, os, re, sys, time, traceback, urllib.request
from concurrent.futures import ThreadPoolExecutor

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *
from browser import Browser
from person import TOP, Person, compare
from stand_in import Agent, until

PARTS = sys.argv[8:] or ["answers", "new", "sheets", "moving", "projects", "waking"]


def way(p, server, core, in_tui):
    try:
        for name in PARTS: {"answers": answers, "new": new_tickets, "sheets": sheets, "moving": moving, "projects": projects, "waking": waking}[name](p, server, core, in_tui)
        p.check("the page threw nothing", not p.tab.thrown(), p.tab.thrown())
    except Exception: p.check("the way goes to its end", False, traceback.format_exc()[-1800:])


def answers(p, server, core, in_tui):
    """An agent's question, its answer, and comments"""
    numbers = {}
    for a, kind in ((core, "--option 'A. Day' --option 'B. Night'" if p.kind == "computer" else "--review"), (in_tui, "--review" if p.kind == "computer" else "--option 'A. Day' --option 'B. Night'")):
        numbers[a.name] = int(re.search(r"\d+", a.ticket(f"ask --title 'Which for {a.name}?' --body 'Some **bold** words.' {kind}"))[0])
    p.tab.open(server.origin + "/"); p.look("home", "claude-code"); p.tap("Tickets"); p.look("list", f"Which for {core.name}?")
    for a in (core, in_tui):
        state = lambda: json.load(urllib.request.urlopen(f"{server.origin}/api/tickets/{n}", timeout=10))["ticket"]
        n = numbers[a.name]; decides = (a is core) == (p.kind == "computer"); where = "core" if a is core else "tui"
        p.tab.js(f"location.hash = '#tickets'"); p.tap(f"Which for {a.name}?"); p.look(f"{where} asked", "bold")
        p.tap("A. Day" if decides else "Ask for changes"); p.write(0, "Go on"); p.look(f"{where} chosen", "Send to" if a is core else "type into Herdr TUI")
        p.tap("Send to" if a is core else "Save"); p.tab.until(f"document.body.innerText.includes('Your answer to #{n}')"); until(lambda: state().get("delivery", {}).get("result") != "sending"); p.look(f"{where} answered", f"Your answer to #{n} is saved")
        text = f"[Shepherdr] Ticket #{n} was answered.\n" + ("Choice:\n  | A. Day\n" if decides else "Changes asked\n") + f"Note from the person:\n  | Go on\nDetails: shepherdr ticket show {n}"
        if a is core: p.check("the agent gets the answer", until(lambda: text in a.typed()), repr(a.typed()))
        else: time.sleep(1); p.check("nothing is typed in the Herdr TUI", a.typed() == "", repr(a.typed()))
        shown = a.ticket(f"show {n}"); p.check(f"{where}: the agent reads the answer", "Go on" in shown and ("A. Day" if decides else "hanges") in shown, shown)
        p.tab.js(f"location.hash = '#ticket={n}'"); p.look(f"{where} afterwards", "Go on")
        # For half a second after a ticket opens, the page takes a tap for the rest of a double one.
        time.sleep(0.5)
        if p.kind == "phone": p.tap("Trail"); p.look(f"{where} trail", "asked you to")
        a.ticket(f"comment {n} 'On it now'"); p.look(f"{where} the agent comments", "On it now")
        had = a.typed(); boxes = p.tab.js("[...document.querySelectorAll('textarea')].filter(e => e.offsetParent).length"); p.write(boxes - 1, "Thanks"); p.tap("Add comment")
        p.check(f"{where}: the comment is saved", until(lambda: any(e.get("text") == "Thanks" for e in state()["trail"])), state()["trail"][-1]); p.look(f"{where} commented", "Thanks")
        if a is core: p.check("the comment wakes the agent", until(lambda: f"ticket {n} changed" in a.typed()[len(had):], 16), repr(a.typed()[len(had):]))
        p.look(f"{where} at the end", "Thanks")


def new_tickets(p, server, core, in_tui):
    """From the list for the agent in Herdr Core, with a line typed for it, and from Home for the other."""
    state = lambda n: json.load(urllib.request.urlopen(f"{server.origin}/api/tickets/{n}", timeout=10))["ticket"]
    p.tab.open(server.origin + "/"); p.tab.until("(document.body?.innerText ?? '').includes('claude-code')")
    for a, where, start in ((core, "core", "#tickets"), (in_tui, "tui", "")):
        p.tab.js(f"location.hash = '{start}'"); time.sleep(0.7)
        if a is in_tui: p.tap("Herdr TUI"); p.tap(f"Actions for {p.side} {a.name}"); p.look("menu of a space", "New ticket"); time.sleep(0.6)
        # Only the menu: its row stands elsewhere on each page.
        if a is in_tui: p.seen["menu of a space"] = p.tab.js("[...document.querySelectorAll('[role=menu]')].filter(e => e.getClientRects().length).map(e => e.innerText).join()")
        p.tap("New ticket"); p.look(f"new for {where}", "Create ticket")
        if a is core: p.tap("Create ticket"); p.look("new without a title", "Give it a title.")
        p.write(0, f"Paint {where}", "input[type=text]"); p.write(0, "Two coats")
        # From a space with one agent, the ticket is for that one already.
        p.tap("Nobody yet" if a is core else f"{p.side} {a.name}"); p.look(f"new for {where} whom", "You"); time.sleep(0.6)
        p.tap(f"{p.side} {a.name}"); p.look(f"new for {where} chosen", "Create and send" if a is core else "Nothing is typed into its terminal"); time.sleep(0.6)
        had = a.typed(); p.tap("Create and send" if a is core else "Create ticket")
        p.look(f"new for {where} created", "created"); n = int(re.search(r"#(\d+) created", p.tab.text())[1]); t = state(n)
        p.check(f"new for {where}: it is as written", (t["title"], t.get("body"), t["assignee"]["who"]["from"]["agent"]) == (f"Paint {where}", "Two coats", "claude-code" if a is core else "claude"), t)
        line = f"Shepherdr: ticket {n} is assigned to you. Read it with: shepherdr ticket show {n}"
        if a is core: p.check("the agent gets the line", until(lambda: line in a.typed()[len(had):]), repr(a.typed()[len(had):]))
        else: time.sleep(1); p.check("nothing is typed in the Herdr TUI for a new ticket", a.typed() == "", repr(a.typed()))
        shown = a.ticket(f"show {n}"); p.check(f"new for {where}: the agent reads it", "Two coats" in shown, shown)
        # Once the notice says how sending went, it takes no tap for 0.6 s, on both pages.
        if a is core: p.check("the notice says who got it", p.tab.until("document.body.innerText.includes('created and sent to')")); time.sleep(0.7)
        p.tap(f"Open ticket #{n}"); p.look(f"new for {where} opened", "Two coats")
        a.ticket(f"start {n}"); p.look(f"new for {where} started", "Started"); a.ticket(f"finish {n}"); p.look(f"new for {where} finished", "Finished")


def sheets(p, server, core, in_tui):
    """The filter, the menu, and every sheet of a task the person made. Each change is also looked at on the server."""
    def get(n): return json.load(urllib.request.urlopen(f"{server.origin}/api/tickets/{n}", timeout=10))["ticket"]
    def post(name, **body): return json.loads(server.post(f"/api/tickets/{name}", body=json.dumps(body).encode()).partition("\r\n\r\n")[2])["ticket"]["number"]
    def went(what, good): p.check(what, until(good), get(n)); time.sleep(0.6)
    def pick(button, words, step): p.tap(button); p.look(step, "Cancel"); time.sleep(0.6); p.tap(words); time.sleep(0.6)
    kind = p.kind; core.ticket(f"new-project 'Moon {kind}'"); in_tui.ticket(f"new-project 'Tide {kind}'"); inside = int(re.search(r"\d+", core.ticket(f"new --title 'Buy {kind} paint'"))[0])
    n = post("new", title=f"Paint the {kind} door", text="Two *coats*", to="person", key="")
    p.tab.open(server.origin + "/"); p.tab.until("(document.body?.innerText ?? '').includes('claude-code')")
    # A wake comes ten seconds or more after a change, so what the page says of it would be chance here.
    server.post("/api/tickets/waking", body=b'{"on":false}')
    # The filter
    p.tab.js("location.hash = '#tickets'"); p.look("sheets list", f"Paint the {kind} door")
    p.tap("Show: "); p.look("filter", f"Moon {kind}"); time.sleep(0.6); p.tap(f"Moon {kind}"); p.look("filter project", f"Moon {kind}"); p.tap("All tickets"); p.look("filter project all", f"Buy {kind} paint")
    p.check("the filter is in the address", re.fullmatch(r"#tickets&project=[0-9a-f]{16}(&list=all)?", p.tab.js("location.hash")), p.tab.js("location.hash"))
    for words in ("No project", "Assigned to you", "Assigned to nobody"): p.tap("Show: "); time.sleep(0.6); p.tap(words); p.look(f"filter {words}")
    p.tap("Show: "); time.sleep(0.6); p.tap("All projects and spaces"); p.look("filter none", f"Buy {kind} paint"); p.tap("For you"); p.look("for you", f"Paint the {kind} door")
    # The sheets of one task
    p.tab.js(f"location.hash = '#ticket={n}'"); p.look("task", "coats"); time.sleep(0.6)
    p.tap("Change who"); p.look("assign", "Nobody"); time.sleep(0.6); [p.tab.call("Input.dispatchKeyEvent", type=t, key="Escape", code="Escape", windowsVirtualKeyCode=27) for t in ("keyDown", "keyUp")]; p.look("assign left with Escape", "coats"); p.check("Escape closes the sheet", p.tab.js(f"{TOP} === document"))
    pick("Change who", f"{p.side} {core.name}", "assign again"); went("it is assigned", lambda: (get(n).get("assignee") or {}).get("who", {}).get("from", {}).get("agent") == "claude-code"); p.look("assigned", "Assigned by you")
    if kind == "phone": p.tap("Watchers"); p.look("watchers", "Add a watcher"); time.sleep(0.6)
    pick("Add a watcher", f"{p.side} {in_tui.name}", "add a watcher"); went("it is watched", lambda: any(w["from"]["herdr"] == "tui" for w in get(n)["watchers"])); p.look("watched")
    p.tap(f"Remove {p.side} {in_tui.name}"); went("the watcher is gone", lambda: not any(w["from"]["herdr"] == "tui" for w in get(n)["watchers"])); p.look("unwatched")
    pick("Add a ticket this waits on", f"Buy {kind} paint", "wait on"); went("it waits", lambda: get(n)["waits_on"] == [inside]); p.look("waits", f"Buy {kind} paint")
    p.tap(f"Stop waiting on #{inside}"); went("it waits no more", lambda: get(n)["waits_on"] == []); p.look("waits no more")
    pick("Change the project", f"Moon {kind}", "project"); went("it is in the project", lambda: len(get(n)["projects"]) == 1); p.look("in a project", "Put here by")
    p.tap("More for this ticket"); p.look("menu", "Delete"); time.sleep(0.6); p.tap("Edit"); p.look("edit", "Edit task")
    p.write(0, f"Paint the {kind} gate", "input", over=True); p.tap("Save"); went("it is edited", lambda: get(n)["title"] == f"Paint the {kind} gate"); p.look("edited", f"Paint the {kind} gate")
    p.tap("Change who"); time.sleep(0.6); p.tap("Nobody"); went("it is nobody's", lambda: not get(n).get("assignee")); p.look("nobody's", "Nobody yet")
    if kind == "phone": p.tap("Trail"); p.look("trail of all that", "You changed")
    p.tap("More for this ticket"); time.sleep(0.6); p.tap("Drop"); p.look("drop", "Drop ticket"); p.tap("Cancel"); time.sleep(0.4); p.check("Cancel drops nothing", get(n)["state"] == "open"); p.tap("More for this ticket"); time.sleep(0.6); p.tap("Drop"); time.sleep(0.6); p.tap("Drop ticket"); went("it is dropped", lambda: get(n)["state"] == "dropped"); p.look("dropped", "Dropped")
    p.tap("More for this ticket"); time.sleep(0.6); p.tap("Delete"); p.look("delete", "Delete ticket"); p.tap("Delete ticket"); p.check("it is deleted", until(lambda: " 404 " in server.get(f"/api/tickets/{n}").split("\r\n")[0])); time.sleep(0.6); p.look("deleted")
    core.ticket(f"drop {inside}")
    server.post("/api/tickets/waking", body=b'{"on":true}')


def moving(p, server, core, in_tui):
    """An agent's terminal closes, and the person gives its question and its task to another agent."""
    lost = Agent(p.side, server.path, f"{p.kind}-lost", False); time.sleep(1.5); get = lambda n: json.load(urllib.request.urlopen(f"{server.origin}/api/tickets/{n}", timeout=10))["ticket"]
    asked, work = (int(re.search(r"\d+", lost.ticket(words))[0]) for words in (f"ask --title 'Left by {p.kind}?' --review", f"new --title 'Work left by {p.kind}' --for me")); lost.ticket(f"start {work}")
    p.tab.open(f"{server.origin}/#ticket={asked}"); p.look("before it closes", f"Left by {p.kind}?"); ask("terminal.kill", terminal=lost.address)
    p.check("its watch ends", until(lambda: any(e["what"] == "watcher_closed" for e in get(asked)["trail"]), 12)); p.look("closed", "Move its tickets"); time.sleep(0.6)
    p.tap("Move its tickets"); p.look("move", "Give them to"); time.sleep(0.6); p.tap(f"{p.side} {core.name}"); p.look("move to", "Move 2 tickets"); time.sleep(0.6); p.tap("Move 2 tickets")
    p.check("both have the other agent now", until(lambda: [((get(n).get("assignee") or {}).get("who") if n == work else get(n)["asked_by"])["from"].get("current", {}).get("pane_id") for n in (asked, work)] == [core.address] * 2), [get(asked), get(work)]); p.look("moved")
    if p.kind == "phone": time.sleep(0.6); p.tap("Trail"); p.look("trail of the move", "moved")
    shown = core.ticket(f"show {asked} {work}"); p.check("the agent reads that it was moved", shown.count("moved the ticket from") == 2, shown)
    p.tab.js(f"location.hash = '#ticket={work}'"); p.look("the task moved", "Started"); core.ticket(f"finish {work}"); core.ticket(f"drop {asked}"); time.sleep(0.5)


def projects(p, server, core, in_tui):
    """A project an agent created, and one the person makes, links to a space, renames and deletes"""
    kind = p.kind; core.ticket(f"new-project 'Harbour {kind}'"); boxes = "[...document.querySelectorAll('[role=dialog] input[type=checkbox]')]"
    p.tab.open(server.origin + "/#tickets"); p.look("projects list", "All tickets"); p.tap("Show: "); time.sleep(0.6); p.tap("Edit projects"); p.look("edit projects", "Created by"); time.sleep(0.6)
    p.tap("New project"); p.look("new project", "Spaces"); time.sleep(0.6); p.tap("Save"); p.look("new project without a name", "Give it a name.")
    p.write(0, f"Lantern {kind}", "input[type=text]"); p.tap(f"{p.side} {core.name}"); p.check("the space is ticked", p.tab.js(f"{boxes}.filter(e => e.checked).length") == 1); p.look("new project filled in"); p.tap("Save"); p.look("project created", f"Lantern {kind}")
    said = lambda: core.ticket("projects"); p.check("the agent has it", until(lambda: f'"Lantern {kind}"  includes this space; created by the person' in said()), said()); time.sleep(0.6)
    n = int(re.search(r"\d+", core.ticket(f"new --title 'In the lantern {kind}' --project 'Lantern {kind}'"))[0])
    p.tap(f"Lantern {kind}"); p.look("project opened", "Delete project"); time.sleep(0.6); p.write(0, f"Harbour {kind}", "input[type=text]", over=True); p.tap("Save"); p.look("a name that is taken", "looks the same")
    p.write(0, f"Beacon {kind}", "input[type=text]", over=True); p.tap("Save"); p.look("project renamed", f"Beacon {kind}"); p.check("the agent sees the new name", until(lambda: f'"Beacon {kind}"' in said()), said()); time.sleep(0.6)
    p.tap(f"Beacon {kind}"); time.sleep(0.6); p.tap("Delete project"); p.look("delete project", "Cancel"); time.sleep(0.6); p.tap("Delete project"); p.check("it is deleted", until(lambda: f'"Beacon {kind}"' not in said()), said()); time.sleep(0.6); p.look("project deleted")
    p.tab.js(f"location.hash = '#ticket={n}'"); p.look("its ticket is still there", f"In the lantern {kind}"); core.ticket(f"drop {n}"); time.sleep(0.5)


def waking(p, server, core, in_tui):
    """Whom a comment wakes, as agents come, change and go"""
    more = Agent(p.side, server.path, f"{p.kind}-more", False); time.sleep(1.5); n = p.asked = int(re.search(r"\d+", core.ticket(f"ask --title 'Wake whom, {p.kind}?' --review"))[0])
    def look(step, words): p.look(step, words); time.sleep(0.4)
    p.tab.open(f"{server.origin}/#ticket={n}"); look("one watcher", "A comment wakes"); p.kind == "phone" and p.tap("Watchers")
    in_tui.ticket(f"watch {n}"); look("a watcher in the Herdr TUI", "Shepherdr doesn't wake Herdr TUI terminals" if p.kind == "computer" else "Others see it when they check."); more.ticket(f"watch {n}"); look("three watchers", "once they are idle or done")
    more.shell("printf '\\033]7501;state=idle:app=codex\\007' >/dev/tty"); look("another agent in its terminal", "a different agent is there now"); ask("terminal.kill", terminal=more.address); p.check("a closed one watches no more", until(lambda: any(e["what"] == "watcher_closed" for e in json.load(urllib.request.urlopen(f"{server.origin}/api/tickets/{n}", timeout=10))["ticket"]["trail"]), 15)); look("one of them closed", "A comment wakes")
    core.ticket(f"assign {n} me"); look("the watcher has the ticket", "Gets the ticket once you approve"); core.shell("printf '\\033]7501;state=idle:app=codex\\007' >/dev/tty"); look("the only one is away", "back"); core.shell("printf '\\033]7501;state=idle:app=claude-code\\007' >/dev/tty"); look("it is back", "A comment wakes")


def afterwards(people, servers):
    """Projects that can't be read, a ticket that woke agents ten times, and then Herdr Core is gone."""
    for side in servers:
        servers[side].stop(); at = f"{FOLDER}/{side}/data/shepherdr/shared/tickets"
        for p in people:
            if p.side != side: continue
            with open(f"{at}/{p.asked}.json", "r+") as f:
                t = json.load(f); me = t["asked_by"]; line = {"at": t["trail"][0]["at"], "who": {"kind": "shepherdr"}, "whom": me}
                t["trail"] += [{**line, "what": "woke"}] * 10 + [{**line, "what": "not_woken", "text": "too_many"}]; f.seek(0); f.truncate(); json.dump(t, f)
        with open(f"{at}/projects.json", "w") as f: f.write("{")
        os.chmod(f"{at}/projects.json", 0o600); servers[side] = Program(servers[side].path, side, servers[side].port)
    time.sleep(2)
    for p in people:
        p.tab.open(f"{servers[p.side].origin}/#ticket={p.asked}"); p.look("waking stopped and no projects", "Shepherdr can't read its projects."); p.check("it says that waking stopped", "Waking stopped after 10 wakes." in p.tab.text(), p.tab.text())
        p.tab.js("location.hash = '#tickets'"); time.sleep(0.7); p.tap("Show: "); p.look("filter without projects", "Cancel"); time.sleep(0.6); p.tap("Edit projects"); p.look("projects that can't be read", "Shepherdr can't read its projects, so they can't be changed."); time.sleep(0.6); p.tap("Close")
    hc("server", "stop"); time.sleep(3)
    for p in people: p.tab.js(f"location.hash = '#ticket={p.asked}'"); p.look("Herdr Core is gone", "Herdr can't be reached now.")
    hc("server", "start")


hc("server", "start"); herdr = None; people = []; chromium = None
try:
    herdr = start_tui(sys.argv[7]); servers = {"today": Program(GO, "today", PORT), "ours": Program(BLOOD, "ours", PORT + 1)}
    chromium = Browser(sys.argv[6], f"{FOLDER}/chromium", PORT + 2)
    sides = [(side, kind) for side in servers for kind in ("computer", "phone")]
    agents = {(s, k): [Agent(s, servers[s].path, f"{k}-{h}", h == "tui") for h in ("core", "tui")] for s, k in sides}
    layout(*[space(f"{s}-{k}", f"{s} {k}-core", HERDR["HOME"], agents[s, k][0].address) for s, k in sides]); time.sleep(2)
    people = [Person(chromium.tab(phone=k == "phone"), s, k) for s, k in sides]
    # The two sizes share their lists, so they take turns.
    with ThreadPoolExecutor(2) as pool: list(pool.map(lambda side: [way(p, servers[side], *agents[side, p.kind]) for p in people if p.side == side], servers))
    if "waking" in PARTS: afterwards(people, servers)
    for p in people:
        for what, good, more in p.said: check(what, good, more)
    # The first leaves out the agent that has the ticket, which stands elsewhere among the four on each side.
    # The second lists the spaces of both sides, and each side counts the tickets of its own.
    for one, other in ((people[0], people[2]), (people[1], people[3])): compare(one, other, ["add a watcher", "filter"])
finally:
    if chromium: chromium.stop()
    for p in Program.every: p.stop()
    if herdr: herdr.terminate(); herdr.wait()
    hc("server", "stop")
print("failed: " + (", ".join(failed) or "nothing")); sys.exit(bool(failed))
