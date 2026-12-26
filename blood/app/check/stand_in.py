"""A stand-in for an agent, for the checks with tickets."""
import os, shlex, time

from tools import *


def until(check, seconds=8):
    end = time.monotonic() + seconds
    while time.monotonic() < end:
        if got := check(): return got
        time.sleep(0.05)
    return False


class Agent:
    """A terminal that says it has an agent, runs `shepherdr` when told, and keeps what is typed into it."""
    def __init__(self, side, program, name, in_tui, kind="claude-code", pane=None):
        """`side` is the name of the `Program` whose tickets it uses. In the Herdr TUI it gets a workspace, or `pane`."""
        self.program = program; self.at = f"{FOLDER}/{side}-{name}"; self.name = name; os.mkfifo(self.at + ".pipe"); open(self.at + ".typed", "w").close()
        script = f"""#!/bin/sh
PATH=$PATH:/usr/bin:/bin; stty raw -echo; printf '\\033]7501;state=idle:app={kind}\\007'
while :; do while read -r rest; do eval "export XDG_RUNTIME_DIR={FOLDER}/{side}/run; $rest" >{self.at}.out 2>&1; echo $? >{self.at}.code; done <{self.at}.pipe; done &
exec cat >>{self.at}.typed
"""
        with open(self.at + ".sh", "w") as f: f.write(script)
        os.chmod(self.at + ".sh", 0o755)
        if in_tui:
            pane = pane or tui("workspace.create", cwd=HERDR["HOME"], label=f"{side} {name}", focus=False)["root_pane"]["pane_id"]
            tui("pane.send_input", pane_id=pane, text=f"exec {self.at}.sh", keys=["enter"]); time.sleep(0.5)
            tui("pane.report_agent", pane_id=pane, source="check", agent="claude", state="idle"); self.address = pane
        else: self.address = ask("terminal.run", cwd=HERDR["HOME"], argv=[self.at + ".sh"], keep=True, no_notify=True, no_parent=True)["address"]

    def ticket(self, words):
        """What `shepherdr ticket` says, with words as for a shell"""
        return self.shell(f"{self.program} ticket {words}")[1]

    def run(self, *words): return self.shell(shlex.join([self.program, *words]))

    def shell(self, script, seconds=8):
        """The code and the output of a script that this terminal runs"""
        if os.path.exists(self.at + ".code"): os.remove(self.at + ".code")
        with open(self.at + ".todo", "w", errors="surrogateescape") as f: f.write(script + "\n")
        with open(self.at + ".pipe", "w") as f: f.write(f". {self.at}.todo\n")
        assert until(lambda: os.path.exists(self.at + ".code") and open(self.at + ".code").read().strip(), seconds), script
        return int(open(self.at + ".code").read()), open(self.at + ".out", errors="surrogateescape").read()

    def says(self, status, app="claude-code"):
        """Has its terminal report another status, another agent, or with an empty one none"""
        self.shell(f"printf '\\033]7501;state={status}{app and ':app=' + app}\\007' >/dev/tty")

    def typed(self): return open(self.at + ".typed").read()
