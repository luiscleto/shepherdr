#!/usr/bin/env python3
"""What agents and people do to each other's tickets, on the page, in a real browser with a real Herdr Core:
assign, watch, wait, projects, the reasons an answer can't be sent, questions that change or are answered
elsewhere. On today's Shepherdr and on this one, at computer and phone size, each with tickets of its own.

    ticket_page_rows.py GO_PROGRAM BLOOD_PROGRAM HERDR_CORE NEW_FOLDER PORT CHROMIUM

Uses five ports. NEW_FOLDER's path must be short. BLOOD_PROGRAM has the page in it. About two and a half minutes.
"""
import os, re, subprocess, sys, threading, time, traceback, urllib.request, wave
from concurrent.futures import ThreadPoolExecutor

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tools import *
from browser import Browser
from person import Person, compare
from relay import Relay
from stand_in import Agent, until

# All four wait for each other here, so that what one does to its agents isn't in another's lists.
together = threading.Barrier(4, timeout=150)
STAYS = "[...document.querySelectorAll('main.tickets-page *')].filter(e => e.getClientRects().length && getComputedStyle(e).contentVisibility === 'auto').length"


def made(text): return int(re.search(r"\d+", text)[0])


class Way:
    def __init__(self, p, server, one, two):
        self.p, self.server, self.one, self.two = p, server, one, two
        self.name = lambda a: f"{p.side} {a.name}"

    def ticket(self, n): return json.load(urllib.request.urlopen(f"{self.server.origin}/api/tickets/{n}", timeout=10))["ticket"]
    def open(self, where): self.p.tab.js(f"location.hash = {json.dumps(where)}"); time.sleep(0.9)
    def tap(self, words): self.p.tap(words); time.sleep(0.6)
    def gets(self, a, what, line, had=""): self.p.check(what, until(lambda: line in a.typed()[len(had):], 16), repr(a.typed()[len(had):]))

    def again(self, **how):
        """Starts its Shepherdr again. The page finds it by itself."""
        self.server.stop(); self.server = Program(self.server.path, self.server.name, self.server.port, **how)

    def mine(self, step):
        """Leaves the other three's agents out of a list, where they stand in another place for each."""
        self.p.seen[step] = re.sub(rf"\n(?!{self.p.side} {self.p.kind})(today|ours) (computer|phone)-[ab] · .*\n\w+(?=\n)", "", self.p.seen[step])

    def people(self):
        """Assign, watch, wait and the way to a terminal"""
        p, a, b = self.p, self.one, self.two
        rope = made(a.ticket("ask --title 'Which rope?' --option Hemp --option Nylon")); task = made(a.ticket("new --title 'Paint the mast' --body 'Two coats'"))
        p.tab.open(self.server.origin + f"/#ticket={task}"); p.look("a task", "Two coats"); time.sleep(0.6)
        self.tap("Assign"); p.look("whom", self.name(b)); self.mine("whom"); self.tap(self.name(b)); p.look("assigned", self.name(b))
        self.gets(b, "the agent hears it has the ticket", f"ticket {task}"); p.check("it is the agent's", "Assigned to this terminal" in b.ticket(f"show {task}"), b.ticket(f"show {task}"))
        self.tap("Add a ticket this waits on"); p.look("on what", "Which rope?"); self.tap("Which rope?"); p.look("waits", "Which rope?")
        p.check("the agent reads what it waits on", f"#{rope}" in b.ticket(f"show {task}"), b.ticket(f"show {task}"))
        self.open(f"#ticket={rope}"); self.tap("Watchers") if p.kind == "phone" else None
        self.tap("Add a watcher"); p.look("who watches", self.name(b)); self.mine("who watches"); self.tap(self.name(b)); p.look("watched", self.name(b))
        p.check("the agent watches it", f"{rope}" in b.ticket("list --watching"), b.ticket("list --watching"))
        self.tap("Open terminal"); where = p.tab.js("decodeURIComponent(location.hash)"); p.check("the terminal that asked opens", a.address in where, (a.address, where))
        self.rope, self.task = rope, task

    def projects(self):
        """A project of the person's, one of the agent's, and a ticket in them"""
        p, a = self.p, self.one
        self.open("#tickets"); self.tap("Show: "); self.tap("Edit projects"); p.look("no projects", "New project")
        self.tap("New project"); p.write(0, "Masts", "input[type=text]"); self.tap(self.name(a)); p.look("a project", "Save"); self.tap("Save"); p.look("one project", "Masts")
        p.check("the agent sees the project", "Masts" in a.ticket("projects"), a.ticket("projects"))
        a.ticket("new-project Sails"); p.look("an agent's project", "Created by")
        self.tap("Close"); self.open(f"#ticket={self.task}"); p.look("in both projects", "Sails")
        self.tap("Change the project"); p.look("which project", "Sails"); self.tap("Sails"); p.look("in one project", "Sails")
        p.check("the agent reads the project", "Sails" in a.ticket(f"show {self.task}"), a.ticket(f"show {self.task}"))
        self.tap("More for this ticket"); p.look("the ticket's menu", "Tickets in"); self.tap("Tickets in"); p.look("the project's tickets", "Which rope?")
        self.open("#tickets"); self.tap("Show: "); self.tap("Edit projects"); self.tap("Masts"); self.tap("Delete project"); p.look("really", "Masts"); self.tap("Delete project"); p.look("deleted", "Sails")
        p.check("the agent sees it is gone", "Masts" not in a.ticket("projects"), a.ticket("projects")); self.tap("Close")

    def reasons(self):
        """Reasons an answer can't be sent, and a tap just after the buttons changed"""
        p, a, n = self.p, self.one, self.rope
        self.open(f"#ticket={n}"); self.tap("Hemp"); p.look("can be sent", "Send to")
        a.says("blocked"); assert p.tab.until("document.body.innerText.includes('is blocked, and typing there')"), p.tab.text()
        p.tap("Save"); time.sleep(0.3); p.check("a tap just after the buttons changed does nothing", self.ticket(n)["state"] == "for_you", self.ticket(n)); p.look("blocked", "could answer its own question")
        for state, app, words in (("error", "claude-code", "is in error"), ("working", "claude-code", "Send to"), ("idle", "codex", "A different agent is in"), ("idle", "", "has no agent now"), ("idle", "claude-code", "Send to")): a.says(state, app); p.look(f"{app or 'nobody'} {state}", words)
        a.ticket(f"ask {n} --title 'Which line?' --body 'For the sheets.' --option Hemp --option Wire"); p.look("changed", "This question has changed. Look at it again before you answer.")
        self.tap("Wire"); p.look("chosen again", "Send to"); a.says("working"); a.says("done"); p.look("done", "Read it with"); time.sleep(0.7); had = a.typed()
        self.tap("Send to"); p.look("answered", f"Your answer to #{n} is saved"); until(lambda: self.ticket(n).get("delivery", {}).get("result") not in (None, "sending"))
        self.gets(a, "a done agent gets one line", f"Shepherdr: ticket {n} was answered. Read it with: shepherdr ticket show {n}", had); p.check("and nothing else", "[Shepherdr]" not in a.typed()[len(had):], a.typed()[len(had):]); a.says("idle"); time.sleep(0.5)

    def elsewhere(self):
        """Answered in another window, and asked from outside Herdr"""
        p, a = self.p, self.one
        n = made(a.ticket("ask --title 'Look at the hull' --review")); other = Person(p.tab.other, p.side, p.kind)
        for q in (p, other): q.tab.open(self.server.origin + f"/#ticket={n}"); q.look("the hull", "Approve")
        time.sleep(0.6); p.write(0, "Not yet"); other.tap("Approve"); time.sleep(0.7); other.tap("Send to"); p.look("answered elsewhere", "This was already answered, in another window")
        p.check("nothing thrown in the other window", not other.tab.thrown(), other.tab.thrown())
        env = {"XDG_RUNTIME_DIR": f"{FOLDER}/{self.server.name}/run", "HOME": f"{FOLDER}/{self.server.name}/home", "PATH": "/nonexistent"}
        n = made(subprocess.run([self.server.path, "ticket", "ask", "--title", "From a script", "--review"], env=env, cwd=env["HOME"], capture_output=True, text=True, timeout=20).stdout)
        self.open(f"#ticket={n}"); self.tap("Approve"); p.look("from outside", "Outside Herdr"); self.tap("Save"); p.look("outside answered", f"Your answer to #{n} is saved")

    def sound(self):
        """A sound goes on while a file is added beside it; long texts off the screen aren't laid out"""
        p, a = self.p, self.one
        n = made(a.ticket("ask --title 'Hear this' --review --body '" + "Many words. " * 300 + "'")); at = f"{FOLDER}/{self.server.name}/sound"
        with wave.open(at + ".wav", "wb") as w: w.setnchannels(1); w.setsampwidth(1); w.setframerate(8000); w.writeframes(b"\x80" * 160000)
        with open(at + ".txt", "w") as f: f.write("one\ntwo\n")
        share = lambda name: a.run("share", "--ticket", str(n), name)
        with open(at + "-broken.wav", "w") as f: f.write("not a sound")
        share(at + "-broken.wav"); share(at + ".wav"); self.open(f"#ticket={n}"); assert p.tab.until("!!document.querySelector('audio')"), p.tab.text()
        p.look("a sound that can't play", "This browser couldn't play this file.")
        p.tab.call("Runtime.evaluate", expression="window.a = document.querySelector('audio'); a.play()", userGesture=True, awaitPromise=True); share(at + ".txt"); p.look("a file beside a sound", "two")
        p.check("the sound goes on", p.tab.js("a.isConnected && !a.paused && a.currentTime > 0"), p.tab.js("[a.isConnected, a.paused, a.currentTime]"))
        p.seen["not laid out"] = str(p.tab.js(STAYS)); p.check("something isn't laid out", p.seen["not laid out"] != "0")

    def ends(self):
        """The time goes on by itself; then the terminal closes, and then Herdr"""
        p, a = self.p, self.one
        n = made(a.ticket("ask --title 'The last one' --option Yes --option No")); self.open(f"#ticket={n}"); self.tap("Yes"); p.look("a new one", "Just now"); began = time.monotonic()
        p.check("the time goes on by itself", p.tab.until("document.querySelector('main.tickets-page').innerText.includes('1 min ago')", 95), p.tab.text()[:600]); p.waited = time.monotonic() - began
        relay = Relay(f"{FOLDER}/{self.server.name}.sock", SOCKET, lambda line: line.replace(b'"version":"0.1.23"', b'"version":"0.1.19"'))
        self.again(custom=False, options=("-no-sign-in", "-herdr-socket", TUI, "-herdr-core-socket", relay.path)); p.look("an older Herdr", "Shepherdr needs Herdr Core 0.1.20 or newer to type into a terminal, and this one is older.")
        self.again(); relay.close(); p.look("the newer one again", "Send to")
        together.wait(); ask("terminal.kill", terminal=a.address); together.wait(); p.look("closed", "The terminal that asked isn't there now.")
        if together.wait() == 0: hc("server", "stop")
        together.wait(); p.look("no Herdr", "Herdr can't be reached now.")
        p.check("the page threw nothing", not p.tab.thrown(), p.tab.thrown())

    def go(self):
        for part in (self.people, self.projects, self.reasons, self.elsewhere, self.sound, self.ends):
            try: together.wait(); part()
            except threading.BrokenBarrierError: return
            except Exception: self.p.check(f"{part.__name__} goes to its end", False, traceback.format_exc()[-1500:])


hc("server", "start"); chromium = None; people = []
try:
    sides = [(side, kind) for side in ("today", "ours") for kind in ("computer", "phone")]
    servers = {(s, k): Program(GO if s == "today" else BLOOD, f"{s}-{k}", PORT + i) for i, (s, k) in enumerate(sides)}
    chromium = Browser(sys.argv[6], f"{FOLDER}/chromium", PORT + 4, "--autoplay-policy=no-user-gesture-required", "--mute-audio")
    agents = {(s, k): [Agent(f"{s}-{k}", servers[s, k].path, f"{k}-{x}", False) for x in "ab"] for s, k in sides}
    layout(*[space(f"{s}-{k}-{x}", f"{s} {k}-{x}", HERDR["HOME"], agents[s, k][i].address) for s, k in sides for i, x in enumerate("ab")]); time.sleep(2)
    people = [Person(chromium.tab(phone=k == "phone"), s, k) for s, k in sides]
    for p in people: p.tab.other = chromium.tab(phone=p.kind == "phone")
    with ThreadPoolExecutor(5) as pool:
        ways = [pool.submit(Way(p, servers[p.side, p.kind], *agents[p.side, p.kind]).go) for p in people]
        for w in ways: w.result()
    for p in people:
        for what, good, more in p.said: check(what, good, more)
    compare(people[0], people[2]); compare(people[1], people[3])
finally:
    if chromium: chromium.stop()
    for p in Program.every: p.stop()
    try: hc("server", "stop")
    except subprocess.CalledProcessError: pass    # its last step stopped it
print("failed: " + (", ".join(failed) or "nothing")); sys.exit(bool(failed))
