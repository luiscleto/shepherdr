"""Somebody at a browser tab, for the checks with tickets, and what two pages are compared by."""
import difflib, json, re, time

from tools import *

# A sheet over the page, or the page
TOP = "[...document.querySelectorAll('[role=dialog]')].filter(e => e.getClientRects().length).pop() || document"
SEEN = "a, button, label, summary, [role=button], [role=radio]"


class Person:
    """Somebody at one browser tab. `seen` keeps what the page said at each step."""
    def __init__(self, tab, side, kind): self.tab, self.side, self.kind, self.seen, self.said = tab, side, kind, {}, []

    def tap(self, words):
        find = f"[...(TOP).querySelectorAll('{SEEN}')].find(".replace("TOP", TOP) + f"e => e.offsetParent && !e.disabled && ((e.getAttribute('aria-label') || '') + ' ' + e.innerText).includes({json.dumps(words)}))"
        assert self.tab.until(f"!!({find})"), f"no {words!r} to press in:\n{self.tab.text()}"
        self.tab.js(f"{find}.scrollIntoView({{block: 'center', behavior: 'instant'}})"); time.sleep(0.1)
        x, y = self.tab.js(f"(r => [r.x + r.width / 2, r.y + r.height / 2])({find}.getBoundingClientRect())"); self.touch(x, y)

    def touch(self, x, y):
        if self.tab.phone:
            self.tab.call("Input.dispatchTouchEvent", type="touchStart", touchPoints=[{"x": x, "y": y}]); self.tab.call("Input.dispatchTouchEvent", type="touchEnd", touchPoints=[])
        else:
            for kind in ["mousePressed", "mouseReleased"]: self.tab.call("Input.dispatchMouseEvent", type=kind, x=x, y=y, button="left", clickCount=1)

    def write(self, box, text, kind="textarea", over=False):
        """Into the note (0) or the comment (1), or a sheet's boxes; `over` what is there"""
        find = f"[...({TOP}).querySelectorAll('{kind}')].filter(e => e.offsetParent)[{box}]"
        assert self.tab.until(f"!!({find})"), f"no box {box} in:\n{self.tab.text()}"
        self.tab.js(f"{find}.scrollIntoView({{block: 'center', behavior: 'instant'}})"); time.sleep(0.1)
        self.touch(*self.tab.js(f"(r => [r.x + r.width / 2, r.y + r.height / 2])({find}.getBoundingClientRect())")); time.sleep(0.1)
        if over: self.tab.js(f"{find}.select()")
        self.tab.type(text)
        self.check(f"{text!r} is in the box", self.tab.js(f"{find}.value") == text)

    def look(self, step, words=""):
        found = self.tab.until(f"(document.body?.innerText ?? '').includes({json.dumps(words)})"); time.sleep(0.4)
        self.seen[step] = self.tab.text(); self.tab.shot(f"{FOLDER}/{self.side}-{self.kind}-{step.replace(' ', '-')}.png")
        self.check(f"{step}: {words!r} shows", found); wide = self.tab.js("document.documentElement.scrollWidth - innerWidth")
        self.check(f"{step}: nothing sticks out sideways", wide <= 0, wide)

    def check(self, what, good, more=""): self.said.append((f"{self.side} {self.kind}: {what}", good, str(more)))


def calm(text):
    """Without what differs by itself: times, numbers and the names of the two sides."""
    return re.sub(r"\b\d+ (s|min)( ago)?\b|[Jj]ust now|\b\d\d:\d\d(:\d\d)?\b", "TIME", re.sub(r"#\d+|\bshow \d+|[Tt]icket \d+", "#N", re.sub(r"\b(today|ours) (?=computer|phone)|\d of 4 in Home|(?<=claude-code) \d\b", "", text)))


def compare(one, other, any_order=()):
    """What both people saw at each step. In some steps lines may come in any order."""
    for step in one.seen:
        a, b = (calm(p.seen.get(step, "")).split("\n") for p in (one, other))
        if step in any_order: a.sort(); b.sort()
        check(f"{one.kind}, {step}: both pages say the same", a == b, "\n    " + "\n    ".join(x[:160] for x in difflib.unified_diff(a, b, "today", "ours", "", "", 1, "")))
