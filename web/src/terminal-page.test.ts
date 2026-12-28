import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import { build } from "esbuild";
import { Window } from "happy-dom";
import type { SharedFile } from "./shared-model";
import type { TerminalAdapterEvents } from "./terminal/adapter";

// Bundle the real page and terminal as the browser does.
const bundle = await build({
  stdin: { contents: 'export { closeTerminalWhileCached, TerminalPage } from "./terminal-page"; export { FailedSheets, openSheet } from "./dom"; export { BloodtermAdapter } from "./terminal/bloodterm-adapter";', resolveDir: `${process.cwd()}/src` },
  bundle: true, format: "esm", write: false,
});
const { BloodtermAdapter, closeTerminalWhileCached, FailedSheets, openSheet, TerminalPage } = await import(`data:text/javascript;base64,${Buffer.from(bundle.outputFiles[0].contents).toString("base64")}`);

const tick = () => new Promise(resolve => setTimeout(resolve, 0));
// Node's own async work, such as reading a file or a reply's body, can take
// many turns on a slow machine, so wait for the real condition, within a bound.
// It keeps to real time, also while a test moves the page's clock.
const realNow = Date.now.bind(Date);
const until = async (ready: () => boolean, ms = 10_000) => {
  for (const deadline = realNow() + ms; !ready() && realNow() < deadline;) await tick();
};

// passing stops the page's clock, so it moves only when the test passes time
// on it. A slow machine then can't use up a short wait between two taps.
const passing = (t: test.TestContext) => {
  const started = realNow();
  let passed = 0;
  t.mock.method(Date, "now", () => started + passed);
  return (ms: number) => { passed += ms; };
};

test("logical keys leave the Reader draft alone and require deliberate recovery without reconnecting", async t => {
  const pass = passing(t);
  const { host, browser, sockets } = pageBrowser(t, true);
  await tick(); sockets[0].frame();
  const byText = (text: string) => Array.from(host.querySelectorAll<HTMLButtonElement>("button")).find(button => button.textContent === text)!;
  assert.equal(Array.from(host.querySelectorAll(".terminal-command-bar button:not([hidden])"), button => button.getAttribute("aria-label") ?? button.textContent).join("|"), "Msg, write a message|Keys|Release|Esc|Enter|Tab|↑|↓|Backspace|Ctrl + c");
  assert.equal(host.querySelector('.terminal-command-bar [aria-label="Backspace"]')!.textContent, "⌫");
  byText("Msg").click();
  const editor = host.querySelector<HTMLTextAreaElement>("textarea")!;
  editor.value = "unsent message"; editor.setSelectionRange(2, 5);
  editor.dispatchEvent(new browser.Event("input", { bubbles: true }));
  const picker = host.querySelector<HTMLInputElement>(".reader-file-input")!;
  Object.defineProperty(picker, "files", { value: [new browser.File(["pending bytes"], "unsent.txt")] });
  picker.dispatchEvent(new browser.Event("change"));
  await tick();
  byText("Keys").click();
  assert.equal(byText("Keys").querySelectorAll("svg").length, 0);
  assert.equal(byText("Keys").nextElementSibling?.textContent, "Release");
  const sheet = host.querySelector<HTMLDialogElement>(".keys-sheet")!;
  const pick = (text: string) => Array.from(sheet.querySelectorAll<HTMLButtonElement>("button")).find(button => button.textContent === text)!;
  pick("Ctrl").click(); pick("Backspace").click(); pick("Pin shortcut").click();
  assert.equal(host.querySelector('.terminal-command-bar [aria-label="Ctrl + Backspace"]')!.textContent, "Ctrl + ⌫");
  assert.equal(sockets[0].commands.length, 0);
  assert.equal(sheet.open, true);
  pick("Send Ctrl + Backspace").click();
  assert.equal(JSON.stringify(sockets[0].commands), JSON.stringify([{ type: "terminal.send-key", key: { base: "backspace", ctrl: true }, request_id: 1 }]));
  assert.equal(editor.value, "unsent message");
  sockets[0].message({ type: "terminal.input-forwarded", request_id: 1 });
  assert.equal(pick("Send Ctrl + Backspace").disabled, true);
  assert.equal(sheet.open, true);
  sockets[0].message({ type: "terminal.key-result", request_id: 1, result: "accepted" });
  assert.equal(sheet.open, false);
  assert.equal(sheet.querySelector(".keys-feedback")!.textContent, "");
  assert.equal(pick("Send Ctrl + Backspace").disabled, false);
  assert.equal(editor.value, "unsent message");
  assert.equal(editor.selectionStart, 2);
  assert.equal(host.querySelectorAll('[aria-label="Remove unsent.txt"]').length, 1);
  assert.equal(host.querySelector<HTMLElement>(".reader-composer")!.hidden, false);
  assert.equal(browser.document.activeElement === editor, false);
  assert.equal(sockets.length, 1);
  pass(600);
  byText("Keys").click();
  pick("Send Ctrl + Backspace").click();
  sockets[0].message({ type: "terminal.key-result", request_id: 2, result: "not_sent" });
  assert.equal(sheet.open, true);
  assert.equal(sheet.querySelector(".keys-feedback")!.textContent, "Key not sent. Check control and try again.");
  assert.equal(sockets.length, 1);
  pick("Send Ctrl + Backspace").click();
  sockets[0].message({ type: "terminal.key-result", request_id: 3, result: "unknown" });
  assert.equal(sheet.open, true);
  assert.equal(sheet.querySelector(".keys-feedback")!.textContent, "Could not confirm the key. Check the terminal before sending again.");
  assert.equal(pick("Dismiss").hidden, false);
  assert.equal(pick("Send Ctrl + Backspace").disabled, true);
  pick("Dismiss").click();
  assert.equal(sheet.querySelector(".keys-feedback")!.textContent, "");
  assert.equal(pick("Send Ctrl + Backspace").disabled, false);
  assert.equal(sockets[0].commands.length, 3);
  assert.equal(editor.value, "unsent message");
  sheet.close();
  pass(600);
  host.querySelector<HTMLButtonElement>('[aria-label="Enter"]')!.click();
  assert.equal(JSON.stringify(sockets[0].commands[3].key), JSON.stringify({ base: "enter" }));
  sockets[0].message({ type: "terminal.key-result", request_id: 4, result: "accepted" });
  assert.equal(sheet.open, false);
  assert.equal(sheet.querySelector(".keys-feedback")!.textContent, "");
  host.querySelector<HTMLButtonElement>(".terminal-saved-shortcuts button")!.click();
  assert.equal(sheet.open, false);
  sockets[0].message({ type: "terminal.key-result", request_id: 5, result: "accepted" });
  assert.equal(sheet.open, false);
  host.querySelector<HTMLButtonElement>(".terminal-control-action")!.click();
  await tick(); sockets[1].frame();
  assert.equal(host.querySelector<HTMLButtonElement>('[aria-label="Enter"]')!.disabled, true);
  byText("Keys").click(); pick("Tab").click(); pick("Pin shortcut").click();
  assert.equal(sockets[1].commands.length, 0);
});

test("fixed Enter keeps saved shortcut order and survives an empty list and Restore defaults", async t => {
  const saved = '[{"base":"tab"},{"base":"esc"}]';
  const pass = passing(t);
  const { host, browser, sockets } = pageBrowser(t, true, saved);
  await tick(); sockets[0].frame();
  const labels = () => Array.from(host.querySelectorAll(".terminal-command-bar button:not([hidden])"), button => button.getAttribute("aria-label") ?? button.textContent).join("|");
  const click = (text: string) => Array.from(host.querySelectorAll<HTMLButtonElement>("button")).find(button => button.textContent === text)!.click();
  assert.equal(labels(), "Msg, write a message|Keys|Release|Tab|Enter|Esc");
  assert.equal(browser.localStorage.getItem("shepherdr.terminal.shortcuts"), saved);
  click("Keys"); click("Edit shortcuts");
  host.querySelector<HTMLButtonElement>('[aria-label="Remove Tab"]')!.click();
  host.querySelector<HTMLButtonElement>('[aria-label="Remove Esc"]')!.click();
  assert.equal(labels(), "Msg, write a message|Keys|Release|Enter");
  assert.equal(browser.localStorage.getItem("shepherdr.terminal.shortcuts"), "[]");
  click("Restore defaults");
  assert.equal(labels(), "Msg, write a message|Keys|Release|Esc|Enter|Tab|↑|↓|Backspace|Ctrl + c");
  assert.equal(host.querySelectorAll('.terminal-command-bar [aria-label="Enter"]').length, 1);
  assert.equal(sockets[0].commands.length, 0);
  pass(600);
  host.querySelector<HTMLButtonElement>('.terminal-command-bar [aria-label="Backspace"]')!.click();
  assert.equal(JSON.stringify(sockets[0].commands[0]), JSON.stringify({ type: "terminal.send-key", key: { base: "backspace" }, request_id: 1 }));
});

test("a row kept from before Tab was a default key stays as it is, and the sheet names the buttons as the row does", async t => {
  const saved = '[{"base":"esc"},{"base":"up"},{"base":"down"},{"base":"backspace"},{"base":"c","ctrl":true}]';
  const { host, browser, sockets } = pageBrowser(t, true, saved);
  await tick(); sockets[0].frame();
  const row = () => Array.from(host.querySelectorAll(".terminal-command-bar button:not([hidden])"), button => button.textContent).join("|");
  const click = (text: string) => Array.from(host.querySelectorAll<HTMLButtonElement>("button")).find(button => button.textContent === text)!.click();
  assert.equal(row(), "Msg|Keys|Release|Esc|Enter|↑|↓|⌫|Ctrl + c");
  click("Keys");
  assert.equal(host.querySelector(".keys-sheet h2")!.textContent, "Keys");
  click("Edit shortcuts");
  const help = Array.from(host.querySelectorAll(".keys-sheet .keys-help"), line => line.textContent);
  assert.equal(help.includes("Msg, files, Enter, Keys and control stay available."), true);
  assert.equal(browser.localStorage.getItem("shepherdr.terminal.shortcuts"), saved);
  click("Restore defaults");
  assert.equal(row(), "Msg|Keys|Release|Esc|Enter|Tab|↑|↓|⌫|Ctrl + c");
});

test("the terminal waits for both font outcomes and departure prevents delayed resources", async t => {
  const browser = new Window({ url: "http://localhost/" });
  const originalDocument = globalThis.document;
  const requests: string[] = [];
  let finishBold!: (faces: FontFace[]) => void;
  Object.defineProperty(browser.document, "fonts", { value: {
    load(font: string) {
      requests.push(font);
      return requests.length === 1
        ? Promise.reject(new Error("regular unavailable"))
        : new Promise<FontFace[]>(resolve => { finishBold = resolve; });
    },
  } });
  globalThis.document = browser.document as unknown as Document;
  const adapter = new BloodtermAdapter();
  t.after(() => {
    adapter.destroy();
    globalThis.document = originalDocument;
    browser.close();
  });
  const host = browser.document.createElement("div");
  let completed = false;
  let resizeCalls = 0;
  const mounted = adapter.mount(host, { onData() {}, onResize() { resizeCalls++; } })
    .then(() => { completed = true; });
  await tick();
  assert.equal(requests.join(";"), 'normal 400 14px "IBM Plex Mono";normal 700 14px "IBM Plex Mono"');
  assert.equal(completed, false);
  assert.equal(host.childElementCount, 0);
  adapter.destroy();
  finishBold([]);
  await mounted;
  assert.equal(host.childElementCount, 0);
  assert.equal(resizeCalls, 0);
});

// The real adapter and the real bloodterm; only geometry is stubbed: letters of
// 8×16 pixels, and a place for 80×24 of them with 8 pixels around the text.
async function realAdapter(t: test.TestContext, { herdrScrolls = false, module = true, touch = false, touchIsMouse = false } = {}) {
  const browser = new Window({ url: "http://localhost/" });
  const globals = globalThis as Record<string, unknown>;
  const area = { width: 80 * 8 + 16, height: 24 * 16, top: 0 };
  const isPane = (node: unknown) => (node as Element).classList.contains("bt-pane");
  const inPane = (name: string, get: (pane: HTMLElement) => number, set?: (value: number) => void) =>
    Object.defineProperty(browser.HTMLElement.prototype, name, { configurable: true, get(this: HTMLElement) { return isPane(this) ? get(this) : 0; }, set });
  const content = (pane: HTMLElement) => Math.max(area.height, parseFloat(pane.querySelector<HTMLElement>(".bt-content")?.style.height || "0"));
  for (const name of ["clientWidth", "offsetWidth", "scrollWidth"]) inPane(name, () => area.width);
  for (const name of ["clientHeight", "offsetHeight"]) inPane(name, () => area.height);
  inPane("scrollHeight", content);
  inPane("scrollTop", pane => Math.min(area.top, content(pane) - area.height), value => { area.top = Math.max(0, value); });
  Object.defineProperty(browser.HTMLElement.prototype, "getBoundingClientRect", { configurable: true, value: () => ({ left: 0, top: 0, right: area.width, bottom: area.height, width: area.width, height: area.height, x: 0, y: 0 }) });
  Object.defineProperty(browser.document, "fonts", { value: Object.assign(new EventTarget(), { load: async () => [] }) });
  // happy-dom's WheelEvent drops the pointer's position and Ctrl, which a browser keeps.
  class PointedWheelEvent extends browser.WheelEvent {
    constructor(type: string, init: WheelEventInit = {}) {
      super(type, init);
      Object.defineProperties(this, { clientX: { value: init.clientX ?? 0 }, clientY: { value: init.clientY ?? 0 }, ctrlKey: { value: init.ctrlKey ?? false } });
    }
  }
  const stubs: Record<string, unknown> = {
    document: browser.document, window: browser, devicePixelRatio: 1, MutationObserver: browser.MutationObserver, TouchEvent: browser.TouchEvent,
    matchMedia: () => Object.assign(new EventTarget(), { matches: true }),
    requestAnimationFrame: (run: () => void) => setTimeout(run, 0),
    ResizeObserver: class { observe() {} disconnect() {} },
    OffscreenCanvas: class {
      getContext() { return { measureText: (text: string) => ({ width: text.length * 8, fontBoundingBoxAscent: 12, fontBoundingBoxDescent: 4 }) }; }
    },
    fetch: async (address: string) => module
      ? new Response(await readFile(`node_modules/bloodterm/web/${address.split("/").pop()}`), { headers: { "Content-Type": "application/wasm" } })
      : new Response("", { status: 404 }),
  };
  const originals = Object.fromEntries(Object.keys(stubs).map(name => [name, Object.getOwnPropertyDescriptor(globals, name)]));
  for (const [name, value] of Object.entries(stubs)) Object.defineProperty(globals, name, { configurable: true, writable: true, value });
  // The page keeps a module that an earlier test loaded.
  (globals[Symbol.for("bloodterm") as unknown as string] as Map<string, unknown>).clear();
  const adapter = new BloodtermAdapter(1_000, herdrScrolls, touch);
  if (touchIsMouse) adapter.touchAsMouse(true);
  t.after(async () => {
    adapter.destroy();
    // What bloodterm put off until the next picture ends first.
    await new Promise(resolve => setTimeout(resolve, 20));
    for (const [name, original] of Object.entries(originals)) {
      if (original) Object.defineProperty(globals, name, original); else delete globals[name];
    }
    browser.close();
  });
  const host = browser.document.createElement("div") as unknown as HTMLElement;
  browser.document.body.append(host as unknown as Node as never);
  const sent: string[] = [], sizes: string[] = [], scrolls: string[] = [], links: string[] = [], searches: boolean[] = [];
  await adapter.mount(host, {
    onData: (data: string) => sent.push(data),
    onResize: ({ cols, rows }: { cols: number; rows: number }) => sizes.push(`${cols}x${rows}`),
    onScroll: ({ direction, lines, column, row }: { direction: string; lines: number; column: number; row: number }) => { scrolls.push(`${direction} ${lines} at ${column},${row}`); return true; },
    onLink: (uri: string) => links.push(uri),
    onSearch: (open: boolean) => searches.push(open),
  });
  const pane = host.querySelector<HTMLElement>(".bt-pane")!;
  const later = () => new Promise(resolve => setTimeout(resolve, 20));
  return {
    adapter, area, browser, host, later, links, pane, scrolls, searches, sent, sizes,
    box: host.querySelector<HTMLTextAreaElement>(".bt-typing")!,
    output: async (text: string) => { adapter.write(new TextEncoder().encode(text)); await later(); },
    // Returns whether the page or bloodterm cancelled it. Otherwise the browser scrolls.
    wheel: (deltaY: number, ctrlKey = false, deltaMode = 1) => !pane.dispatchEvent(new PointedWheelEvent("wheel", {
      bubbles: true, cancelable: true, deltaMode, deltaY, clientX: 28, clientY: 40, ctrlKey,
    }) as unknown as Event),
    // The finger rests before it leaves, so nothing glides on.
    swipe: async (from: number, to: number) => {
      const touch = (type: string, clientY: number) => pane.dispatchEvent(new browser.TouchEvent(type, {
        bubbles: true, cancelable: true, touches: type === "touchend" ? [] : [{ clientX: 28, clientY } as never],
      }) as unknown as Event);
      touch("touchstart", from);
      const cancelled = !touch("touchmove", to);
      await new Promise(resolve => setTimeout(resolve, 150));
      touch("touchend", to);
      await later();
      return cancelled;
    },
  };
}

test("a core terminal's wheel and swipes reach only a controlled full-screen program that asked for wheel reports", async t => {
  const { adapter, area, pane, sent, output, wheel, swipe } = await realAdapter(t);
  const scroll = async () => {
    sent.length = 0;
    wheel(-3); wheel(3);
    // A finger moving up six rows asks for later output, as a wheel down.
    await swipe(200, 104);
    return JSON.stringify(sent);
  };
  await output(Array.from({ length: 60 }, (_, line) => `history ${line}`).join("\r\n"));
  assert.equal(await scroll(), "[]");
  await output("\x1b[?1000h\x1b[?1006h");
  assert.equal(await scroll(), "[]", "the normal screen keeps local scrolling with mouse reporting on");
  assert.equal(wheel(-3), false, "the browser scrolls it");
  const before = pane.scrollTop;
  await swipe(104, 200);
  assert.equal(before - pane.scrollTop, 96, "and a finger does");
  area.top = 1e6;
  await output("\x1b[?1000l\x1b[?1006l\x1b[?1049h");
  assert.equal(await scroll(), "[]", "never arrow keys on the alternate screen without mouse reporting");
  await output("\x1b[?1002h\x1b[?1006h");
  assert.equal(await scroll(), JSON.stringify(["\x1b[<64;3;3M", "\x1b[<65;3;3M", "\x1b[<65;3;13M".repeat(6)]));
  sent.length = 0;
  wheel(-3, true);
  assert.equal(JSON.stringify(sent), "[]", "Ctrl and the wheel is never a wheel report");
  await output("\x1b[?1006l");
  assert.equal(await scroll(), JSON.stringify(["\x1b[M`##", "\x1b[Ma##", "\x1b[Ma#-".repeat(6)]));
  adapter.setInputEnabled(false);
  assert.equal(await scroll(), "[]", "an observing page sends nothing");
});

test("an oversized core terminal's area moves to its edge before a full-screen program gets wheel reports", async t => {
  const { adapter, area, pane, sent, output, wheel } = await realAdapter(t);
  // Another viewer made the terminal 40 rows, where 24 fit.
  adapter.receiveDimensions({ cols: 80, rows: 40 }, true);
  await output("\x1b[?1049h\x1b[?1002h\x1b[?1006h");
  assert.equal(pane.scrollHeight, 640);
  const turn = (by: number, top: number) => {
    area.top = top;
    sent.length = 0;
    const cancelled = wheel(by);
    return `${cancelled ? "program" : "browser"} ${sent.length}`;
  };
  assert.equal(turn(3, 0), "browser 0");
  assert.equal(turn(3, 256), "program 1");
  assert.equal(turn(-3, 256), "browser 0");
  assert.equal(turn(-3, 0), "program 1");
});

test("where another screen made the terminal taller, the part with the cursor shows", async t => {
  const { adapter, later, pane } = await realAdapter(t);
  adapter.receiveDimensions({ cols: 80, rows: 100 }, false);
  const shows = async (lines: number) => {
    adapter.replace(new TextEncoder().encode(Array.from({ length: lines }, (_, line) => `row ${line}`).join("\r\n")));
    await later();
    return pane.scrollTop / 16;
  };
  assert.equal(await shows(3), 0);
  assert.equal(await shows(30), 6);
  assert.equal(await shows(100), 76);
  assert.equal(await shows(130), 106);
});

test("over a Herdr TUI terminal the wheel and swipes ask Herdr, and only while this page controls", async t => {
  const { adapter, pane, sent, scrolls, wheel, swipe } = await realAdapter(t, { herdrScrolls: true });
  assert.equal(wheel(-3), true);
  assert.equal(await swipe(200, 104), true);
  assert.equal(scrolls.splice(0).join("; "), "up 3 at 2,2; down 6 at 2,6");
  adapter.setInputEnabled(false);
  assert.equal(await swipe(200, 104), false);
  assert.equal(scrolls.length + sent.length + pane.scrollTop, 0);
});

test("Shift+Tab reaches a desktop terminal's program once and keeps the focus, as Tab does", async t => {
  const { adapter, box, sent, output, browser } = await realAdapter(t);
  // Says what the program got, and whether the browser still moves the focus.
  const press = (shiftKey: boolean) => {
    sent.length = 0;
    const key = { key: "Tab", code: "Tab", keyCode: 9, shiftKey, bubbles: true, cancelable: true };
    const leaves = box.dispatchEvent(new browser.KeyboardEvent("keydown", key) as unknown as Event);
    box.dispatchEvent(new browser.KeyboardEvent("keyup", key) as unknown as Event);
    return `${JSON.stringify(sent)} ${leaves ? "leaves" : "stays"}`;
  };
  assert.equal(press(false), '["\\t"] stays');
  assert.equal(press(true), '["\\u001b[Z"] stays');
  await output("\x1b[?1h\x1b=");
  assert.equal(press(true), '["\\u001b[Z"] stays', "a program with other keyboard modes");
  adapter.setInputEnabled(false);
  assert.equal(press(true), "[] leaves", "a page that can't type keeps no key for the program");
});

test("a word that a phone's keyboard is still composing, or just finished, goes before a tapped key, once", async t => {
  const { adapter, box, sent, later, browser } = await realAdapter(t);
  const say = (type: string, data = "") => box.dispatchEvent(new (browser as unknown as { CompositionEvent: typeof CompositionEvent }).CompositionEvent(type, { bubbles: true, data }));
  const compose = (word: string) => {
    say("compositionstart");
    say("compositionupdate", word);
    box.value += word;
  };
  const got = async () => { await later(); return sent.splice(0).join(""); };
  const tap = () => { adapter.finishInput(); sent.push("<key>"); };
  tap();
  assert.equal(await got(), "<key>");
  compose("ls");
  tap();
  assert.equal(await got(), "ls<key>");
  // The browser has no composition any more, so the next word is a new one.
  compose("a");
  say("compositionend", "a");
  assert.equal(await got(), "a");
  compose("no");
  say("compositionend", "no");
  tap();
  assert.equal(await got(), "no<key>");
  compose("on");
  say("compositionend", "on");
  compose("e");
  tap();
  tap();
  assert.equal(await got(), "one<key><key>");
});

test("a paste is always marked, whichever way it comes, and none goes in while the page can't type", async t => {
  const { adapter, box, sent, browser } = await realAdapter(t);
  const paste = (type: string, more: object) => {
    const event = Object.assign(new browser.Event(type, { bubbles: true, cancelable: true }), more);
    box.dispatchEvent(event as unknown as Event);
    return event.defaultPrevented;
  };
  const data = { getData: () => "one\ntwo\x1b[201~" };
  assert.equal(paste("paste", { clipboardData: data }), true);
  assert.equal(paste("beforeinput", { inputType: "insertFromPaste", data: "three" }), true);
  assert.equal(JSON.stringify(sent.splice(0)), JSON.stringify(["\x1b[200~one\rtwo[201~\x1b[201~", "\x1b[200~three\x1b[201~"]));
  adapter.setInputEnabled(false);
  assert.equal(paste("paste", { clipboardData: data }), true);
  assert.equal(sent.length, 0);
});

test("of what the terminal answers by itself, only the focus, the cursor's place and a picture's result go on", async t => {
  const { sent, output, box, browser } = await realAdapter(t);
  // Attributes, status, colours, a title, a mode, the size, and the clipboard.
  await output("\x1b[c\x1b[>c\x1b[5n\x1b]10;?\x07\x1b]11;?\x07\x1b]2;rm -rf\r\x07\x1b[21t\x1b[?2004$p\x1b[18t\x1b[?2048h\x1b]52;c;?\x07\x1bP+q544e\x1b\\\x1b[?u");
  assert.equal(JSON.stringify(sent.splice(0)), "[]");
  await output("\x1b[3;5H\x1b[?6n");
  assert.equal(JSON.stringify(sent.splice(0)), JSON.stringify(["\x1b[?3;5R"]));
  await output("\x1b_Gi=31,s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\");
  assert.equal(JSON.stringify(sent.splice(0)), JSON.stringify(["\x1b_Gi=31;OK\x1b\\"]));
  await output("\x1b[?1004h");
  box.dispatchEvent(new browser.Event("focus") as unknown as Event);
  box.dispatchEvent(new browser.Event("blur") as unknown as Event);
  assert.equal(JSON.stringify(sent), JSON.stringify(["\x1b[I", "\x1b[O"]));
});

test("a turned phone gets one size, although a font may load between its new width and its new height", async t => {
  const { adapter, area, browser, later, sizes } = await realAdapter(t, { touch: true });
  const turn = async (cols: number, rows: number) => {
    sizes.length = 0;
    area.width = cols * 8 + 4;
    (browser.document as unknown as Document).fonts.dispatchEvent(new Event("loadingdone"));
    await later();
    area.height = rows * 16;
    adapter.fit();
    await later();
    return sizes.join();
  };
  adapter.fit();
  assert.equal(sizes.join(), "81x24", "nothing before the page asks");
  assert.equal(await turn(93, 14), "93x14");
  assert.equal(await turn(47, 38), "47x38");
});

test("the browser keeps its own shortcuts on a computer, and nothing is typed", async t => {
  const { box, browser, sent } = await realAdapter(t);
  const wrong: string[] = [];
  for (const [key, code, keyCode, held] of [
    ["Insert", "Insert", 45, "shift"], ["Insert", "Insert", 45, "ctrl"],
    ["-", "Minus", 189, "ctrl"], ["=", "Equal", 187, "ctrl"], ["+", "Equal", 187, "ctrl shift"], ["0", "Digit0", 48, "ctrl"],
    ["R", "KeyR", 82, "ctrl shift"], ["I", "KeyI", 73, "ctrl shift"],
    ["1", "Digit1", 49, "ctrl"], [",", "Comma", 188, "ctrl"], [".", "Period", 190, "ctrl"], [";", "Semicolon", 186, "ctrl"],
  ] as const) {
    const left = box.dispatchEvent(new browser.KeyboardEvent("keydown", {
      key, code, keyCode, ctrlKey: held.includes("ctrl"), shiftKey: held.includes("shift"), bubbles: true, cancelable: true,
    }) as unknown as Event);
    if (!left || sent.length) wrong.push(`${held} ${key} types ${JSON.stringify(sent.splice(0).join(""))}`);
  }
  assert.equal(wrong.join("; "), "");
});

test("a swipe gives a full-screen program one wheel report for each row", async t => {
  const { sent, output, swipe } = await realAdapter(t);
  await output("\x1b[?1049h\x1b[?1002h\x1b[?1006h");
  await swipe(200, 152);
  assert.equal(sent.join(""), "\x1b[<65;3;13M".repeat(3));
});

test("a key, text or a paste ends what a swipe left gliding, until the next finger or wheel, and clicks still arrive", async t => {
  const { adapter, box, browser, output, pane, sent, swipe, wheel } = await realAdapter(t);
  const wait = (ms: number) => new Promise(resolve => setTimeout(resolve, ms));
  const reports = () => sent.splice(0).filter(data => data.startsWith("\x1b[<65;")).length > 0;
  const touch = (type: string, ...touches: Array<{ clientX: number; clientY: number }>) =>
    pane.dispatchEvent(new browser.TouchEvent(type, { bubbles: true, cancelable: true, touches: touches as never[] }) as unknown as Event);
  const fling = async () => {
    touch("touchstart", { clientX: 28, clientY: 350 });
    for (let y = 320; y >= 50; y -= 30) { touch("touchmove", { clientX: 28, clientY: y }); await wait(5); }
    touch("touchend");
    sent.length = 0;
  };
  const inputs: Record<string, () => void> = {
    "a tapped key": () => adapter.finishInput(),
    "typed text": () => { box.value += "q"; box.dispatchEvent(new browser.Event("input", { bubbles: true }) as unknown as Event); },
    "a paste": () => { box.dispatchEvent(Object.assign(new browser.Event("paste", { bubbles: true, cancelable: true }), { clipboardData: { getData: () => "one" } }) as unknown as Event); },
  };
  await output("\x1b[?1049h\x1b[?1002h\x1b[?1006h");
  for (const [what, go] of Object.entries(inputs)) {
    await fling();
    await wait(60);
    assert.equal(reports(), true, `it glides before ${what}`);
    go();
    if (what === "typed text") assert.equal(sent.join(), "q");
    sent.length = 0;
    await wait(100);
    assert.equal(reports(), false, `nothing after ${what}`);
  }
  // A click is no scrolling, and its release always follows.
  const { MouseEvent, PointerEvent } = browser;
  const mouse = { bubbles: true, cancelable: true, button: 0, clientX: 28, clientY: 40, detail: 1, pointerType: "mouse" };
  for (const [type, buttons] of [["down", 1], ["up", 0]] as const) {
    pane.dispatchEvent(new PointerEvent(`pointer${type}`, { ...mouse, buttons }) as unknown as Event);
    pane.dispatchEvent(new MouseEvent(`mouse${type}`, { ...mouse, buttons }) as unknown as Event);
  }
  assert.equal(sent.splice(0).join(""), "\x1b[<0;3;3M\x1b[<0;3;3m");
  wheel(3);
  assert.equal(reports(), true, "a wheel scrolls again");
  adapter.finishInput();
  await swipe(200, 152);
  assert.equal(reports(), true, "a finger scrolls again");
});

test("a wheel gives a full-screen program one report for each turn, and a trackpad few", async t => {
  const { sent, output, wheel } = await realAdapter(t);
  await output("\x1b[?1049h\x1b[?1002h\x1b[?1006h");
  for (const pixels of [128, 128, 128]) wheel(pixels, false, 0);
  assert.equal(sent.splice(0).join(""), "\x1b[<65;3;3M".repeat(3));
  for (let step = 0; step < 10; step += 1) wheel(8, false, 0);
  assert.equal(sent.splice(0).join(""), "\x1b[<65;3;3M");
});

test("a finger on Open counts only if it came down once the link's address could be read", async t => {
  const { browser, host, later, output, pane } = await realAdapter(t, { touch: true });
  let now = 10_000;
  const opened: string[] = [];
  t.mock.method(performance, "now", () => now);
  (browser as unknown as { open: (uri: string) => null }).open = (uri) => { opened.push(uri); return null; };
  await output("https://plain.example/abc");
  const event = (target: Element, type: string, touches: object[] = []) => target.dispatchEvent(
    type.startsWith("touch") ? new browser.TouchEvent(type, { bubbles: true, cancelable: true, touches: touches as never }) as unknown as Event
      : new browser.Event(type, { bubbles: true, cancelable: true }) as unknown as Event);
  const press = async (after: number, rests: number) => {
    event(pane, "touchstart", [{ clientX: 60, clientY: 8 }]);
    event(pane, "touchend");
    await later();
    assert.equal(host.querySelector<HTMLElement>(".bt-card")!.hidden, false);
    const open = Array.from(host.querySelectorAll(".bt-card button")).find(button => button.textContent === "Open")!;
    now += after;
    event(open, "pointerdown");
    now += rests;
    event(open, "click");
    await later();
    now += 1_000;
    const went = opened.splice(0).join();
    if (!went) { event(pane, "touchstart", [{ clientX: 60, clientY: 200 }]); event(pane, "touchend"); now += 1_000; }
    return went;
  };
  assert.equal(await press(150, 900), "");
  assert.equal(await press(700, 30), "https://plain.example/abc");
});

test("a page whose terminal can't be loaded says so, and still has a size for Reader's connection", async t => {
  const { adapter, host, sizes } = await realAdapter(t, { module: false });
  assert.equal(host.textContent, "The full terminal could not be loaded. Reload the page to try again.");
  assert.equal(sizes.join(), "77x20");
  adapter.write(new Uint8Array([65]));
  adapter.finishInput();
  adapter.fit();
  assert.equal(sizes.length, 1);
});

function pageBrowser(t: test.TestContext, mobile: boolean, savedShortcuts?: string, herdr: "tui" | "core" = "tui", options: Record<string, unknown> = {}) {
  const browser = new Window({ url: "http://localhost/" });
  if (savedShortcuts !== undefined) browser.localStorage.setItem("shepherdr.terminal.shortcuts", savedShortcuts);
  const originals = new Map<string, unknown>();
  const sockets: Socket[] = [];
  class Socket extends EventTarget {
    static OPEN = 1;
    readyState = 1;
    commands: Array<Record<string, unknown>> = [];
    constructor(readonly url: string) { super(); sockets.push(this); }
    send(text: string) { this.commands.push(JSON.parse(text)); }
    close() { this.readyState = 3; this.dispatchEvent(new Event("close")); }
    message(value: unknown) { this.dispatchEvent(new MessageEvent("message", { data: JSON.stringify(value) })); }
    frame(cols = 40, rows = 20) {
      this.message({ type: "terminal.frame", encoding: "ansi", full: true, seq: 1, width: cols, height: rows, bytes: btoa("output") });
    }
  }
  // happy-dom draws nothing. This puts the buttons of a row side by side, and the
  // agent row under the one with the keys; drawn says that the browser drew it.
  const resized: Array<() => void> = [];
  class Observer {
    constructor(callback: () => void) { resized.push(callback); }
    observe() {} unobserve() {} disconnect() {}
  }
  const shown = (node: Element) => !node.closest("[hidden]");
  const size = 45;
  const layout: Record<string, (node: Element) => number> = {
    offsetWidth: node => shown(node) ? size : 0,
    offsetHeight: node => shown(node) ? node.matches(".terminal-production-surface") ? 600 - rowsHeight() : size : 0,
    // Search takes its place from the title, so it moves no other button.
    offsetLeft: node => size * Array.from(node.closest("nav, header")?.querySelectorAll("button:not(.terminal-search)") ?? []).filter(shown).indexOf(node),
    offsetTop: node => node.closest("nav") ? 600 - (node.closest(".terminal-agent-bar") ? size : rowsHeight()) : 0,
  };
  const rowsHeight = () => size * Array.from(host.querySelectorAll("nav")).filter(row => shown(row as unknown as Element)).length;
  for (const [name, get] of Object.entries(layout)) {
    Object.defineProperty(browser.HTMLElement.prototype, name, { configurable: true, get() { return get(this as Element); } });
  }
  const drawn = () => { for (const callback of resized) callback(); };
  let historyIntersection!: () => void;
  class HistoryObserver {
    observe() {} disconnect() {}
    constructor(callback: IntersectionObserverCallback) {
      historyIntersection = () => callback([{ isIntersecting: true } as IntersectionObserverEntry], this as unknown as IntersectionObserver);
    }
  }
  browser.matchMedia = () => ({ matches: mobile }) as ReturnType<Window["matchMedia"]>;
  const globals = {
    window: browser, document: browser.document, location: browser.location,
    HTMLElement: browser.HTMLElement, HTMLSpanElement: browser.HTMLSpanElement,
    ResizeObserver: Observer, IntersectionObserver: HistoryObserver, WebSocket: Socket,
    fetch: async () => new Response(JSON.stringify({ ansi: "retained", cols: 40, rows: 20, generation: 1, terminal_id: "term-trial" })),
  };
  for (const [key, value] of Object.entries(globals)) {
    originals.set(key, (globalThis as Record<string, unknown>)[key]);
    (globalThis as Record<string, unknown>)[key] = value;
  }
  let events: TerminalAdapterEvents;
  for (const method of ["mount", "fit", "destroy", "replace", "write", "focus", "receiveDimensions", "search", "setInputEnabled", "touchAsMouse"]) {
    t.mock.method(BloodtermAdapter.prototype, method, method === "mount" ? async (_host: HTMLElement, callbacks: TerminalAdapterEvents) => {
      events = callbacks;
      callbacks.onResize({ cols: 40, rows: 20 });
    } : () => {});
  }
  const host = browser.document.createElement("div");
  browser.document.body.append(host);
  const page = new TerminalPage(host, { herdr, paneID: "trial:p1", terminalID: "term-trial", workspaceID: "trial", title: "Trial", agentStatus: "idle" }, { onHome() {}, ...options });
  t.after(() => {
    page.destroy();
    for (const [key, value] of originals) (globalThis as Record<string, unknown>)[key] = value;
    browser.close();
  });
  return { host, browser, sockets, events: () => events, page, drawn, historyIntersection: () => historyIntersection() };
}

test("a Herdr Core terminal opens controlling, releases to observing without Take over, and hides keys core can't send", async t => {
  const { host, sockets, events } = pageBrowser(t, false, '[{"base":"esc"},{"base":"+","ctrl":true},{"base":"A"}]', "core");
  await tick();
  const url = new URL(sockets[0].url);
  assert.equal(`${url.pathname} ${url.searchParams.get("herdr")} ${url.searchParams.get("mode")}`, "/api/terminal core control");
  sockets[0].frame();
  const control = host.querySelector<HTMLButtonElement>(".terminal-control-action")!;
  assert.equal(`${control.hidden} ${control.textContent}`, "false Release");
  const shortcuts = Array.from(host.querySelectorAll(".terminal-saved-shortcuts button")).map(button => button.textContent).join(",");
  assert.equal(shortcuts, "Esc,Enter,A");
  assert.equal(host.textContent?.includes("Take over"), false);
  // Herdr Core has no scroll command: the page scrolls its own scrollback,
  // or a full-screen program gets wheel reports as input (tested above).
  assert.equal(events().onScroll, undefined);
  control.click();
  await tick();
  assert.equal(new URL(sockets[1].url).searchParams.get("mode"), "observe");
  sockets[1].frame();
  assert.equal(control.textContent, "Control");
  assert.equal(host.textContent?.includes("Take over"), false);
});

for (const closed of [true, false]) {
  test(`a terminal that connects ${closed ? "after a sheet closed over it leaves the focus alone until the person asks for control" : "takes the focus"}`, async t => {
    const pass = passing(t);
    const { host, browser, sockets } = pageBrowser(t, false, undefined, "core", { since: Date.now() });
    const focused = () => (BloodtermAdapter.prototype.focus as unknown as test.Mock<() => void>).mock.callCount();
    if (closed) openSheet(browser.document.body, "Edit project", [], () => undefined, null)();
    await tick(); sockets[0].frame();
    assert.equal(focused(), closed ? 0 : 1);
    pass(600);
    const control = host.querySelector<HTMLButtonElement>(".terminal-control-action")!;
    control.click();
    await tick(); sockets[1].frame();
    control.click();
    await tick(); sockets[2].frame();
    assert.equal(focused(), closed ? 1 : 2);
  });
}

// Each closes something over the page as a tap on it does. The rest of a double
// tap lands on what was under it.
const closes: Array<[string, (page: ReturnType<typeof pageBrowser>) => void | (() => void)]> = [
  ["a sheet", ({ browser }) => openSheet(browser.document.body, "New ticket", [], () => undefined, null)],
  ["Keys", ({ host }) => {
    named(host, "Keys").click();
    return () => named(host, "Close Keys").click();
  }],
  ["Edit shortcuts", ({ host }) => {
    named(host, "Keys").click();
    named(host, "Edit shortcuts").click();
    return () => host.querySelector<HTMLElement>(".keys-sheet")!.click();
  }],
  ["Escape in Keys", ({ host }) => {
    named(host, "Keys").click();
    return () => host.querySelector<HTMLDialogElement>(".keys-sheet")!.close();
  }],
  ["Open link?", ({ events, host }) => {
    events().onLink!("https://example.com/");
    return () => Array.from(host.querySelectorAll<HTMLButtonElement>(".link-sheet button")).find(button => button.textContent === "Cancel")!.click();
  }],
  ["the header strip", ({ host }) => {
    named(host, "More").click();
    return () => named(host, "Settings").click();
  }],
  ["the Tickets menu", ({ host }) => {
    named(host, "Tickets").click();
    return () => named(host, "New ticket").click();
  }],
];
// What the page asked of the adapter since the last look.
const askedOf = (method: "focus" | "search" | "touchAsMouse") => {
  const { mock } = BloodtermAdapter.prototype[method] as { mock: { calls: Array<{ arguments: unknown[] }>; resetCalls(): void } };
  const calls = mock.calls.map(call => String(call.arguments[0]));
  mock.resetCalls();
  return calls.join();
};

const named = (host: HTMLElement, name: string) => Array.from(host.querySelectorAll<HTMLButtonElement>("button"))
  .find(button => (button.getAttribute("aria-label") ?? button.textContent) === name)!;

for (const reader of [true, false]) {
  test(`a double tap that closes something over the ${reader ? "Reader" : "full terminal"} presses nothing under it`, async t => {
    const pass = passing(t);
    const opened = pageBrowser(t, true, undefined, "core", { onFilteredTickets() {}, onNewTicket() {}, onNotifications() {} });
    const { host, browser, page, sockets } = opened;
    await tick(); sockets[0].frame();
    page.updateTarget("Trial", "idle", "claude");
    page.setTickets([{ filter: { space: "1" }, own: "Tickets for this space" }]);
    if (!reader) named(host, "Full terminal").click();
    pass(600);
    const composer = host.querySelector<HTMLElement>(".reader-composer")!;
    const editor = host.querySelector<HTMLTextAreaElement>("textarea")!;
    const sent = () => sockets[0].commands.filter(command => command.type === "terminal.send-key" || command.type === "terminal.input").length;
    const rows = ["Enter", "Esc", "Ctrl + O, transcript", "/compact", "Keys", "Release", reader ? "Msg, write a message" : "Attach files"];
    const did = () => `${sent()} ${composer.hidden} ${host.querySelector<HTMLDialogElement>(".keys-sheet")!.open} ${sockets.length}`;
    for (const [what, open] of closes) {
      const close = open(opened);
      pass(600);
      close!();
      for (const ms of [0, 80, 220]) {
        pass(ms);
        for (const row of rows) named(host, row).click();
      }
      assert.equal(did(), "0 true false 1", what);
      pass(600);
    }
    if (reader) {
      // The button that sends a message is under a sheet too.
      named(host, "Msg, write a message").click();
      editor.value = "draft"; editor.dispatchEvent(new browser.Event("input"));
      openSheet(browser.document.body, "New ticket", [], () => undefined, null)();
      named(host, "Send text").click();
      assert.equal(sent(), 0);
      pass(600);
    }
    // With nothing just closed, one tap works at once.
    named(host, "Enter").click();
    assert.equal(sent(), 1);
  });
}

for (const mobile of [true, false]) {
  test(`a click on the ${mobile ? "phone's full" : "desktop"} terminal just after a sheet closed doesn't reach its program`, async t => {
    const pass = passing(t);
    const { host, browser, sockets } = pageBrowser(t, mobile, undefined, "core");
    await tick(); sockets[0].frame();
    const mount = host.querySelector<HTMLElement>(".terminal-full-mount")!;
    const screen = browser.document.createElement("div") as unknown as HTMLElement;
    mount.append(screen);
    const got: string[] = [];
    for (const type of ["mousemove", "mousedown"]) screen.addEventListener(type, () => got.push(type));
    const focused = () => (BloodtermAdapter.prototype.focus as unknown as test.Mock<() => void>).mock.callCount();
    const before = focused();
    const click = () => { for (const type of ["mousemove", "mousedown"]) screen.dispatchEvent(new browser.MouseEvent(type, { bubbles: true, cancelable: true }) as never); };
    openSheet(browser.document.body, "New ticket", [], () => undefined, null)();
    click();
    // On a desktop the click still gives the terminal the focus.
    assert.equal(`${got.join()} ${focused() - before}`, mobile ? " 0" : " 1");
    pass(600);
    named(host, "More").click(); named(host, "More").click();
    click();
    assert.equal(got.join(), mobile ? "" : "mousemove,mousedown");
    got.length = 0;
    pass(600);
    click();
    assert.equal(got.join(), "mousemove,mousedown");
  });
}

for (const view of ["Reader", "phone's full terminal", "desktop terminal"]) {
  test(`the second half of a double tap that opened the ${view} presses nothing on it`, async t => {
    const pass = passing(t);
    const { host, browser, sockets } = pageBrowser(t, view !== "desktop terminal", undefined, "core", { since: Date.now() });
    await tick(); sockets[0].frame();
    if (view === "phone's full terminal") named(host, "Full terminal").click();
    const screen = browser.document.createElement("div") as unknown as HTMLElement;
    host.querySelector(".terminal-full-mount")!.append(screen);
    const got: string[] = [];
    for (const type of ["mousemove", "mousedown"]) screen.addEventListener(type, () => got.push(type));
    const tap = () => {
      for (const row of ["Enter", "Esc", "Keys", "Release"]) named(host, row).click();
      for (const type of ["mousemove", "mousedown"]) screen.dispatchEvent(new browser.MouseEvent(type, { bubbles: true, cancelable: true }) as never);
    };
    const keys = () => sockets[0].commands.filter(command => command.type === "terminal.send-key").length;
    for (const ms of [0, 80, 220]) {
      pass(ms);
      tap();
    }
    assert.equal(`${keys()} ${host.querySelector<HTMLDialogElement>(".keys-sheet")!.open} ${sockets.length} ${got.join()}`, "0 false 1 ");
    pass(300);
    named(host, "Enter").click();
    screen.dispatchEvent(new browser.MouseEvent("mousedown", { bubbles: true, cancelable: true }) as never);
    assert.equal(`${keys()} ${got.join()}`, "1 mousedown");
  });
}

test("a key held since before the terminal had the focus types nothing until it is pressed again", async t => {
  const { host, browser, sockets } = pageBrowser(t, false, undefined, "core");
  await tick(); sockets[0].frame();
  const input = browser.document.createElement("textarea") as unknown as HTMLElement;
  host.querySelector(".terminal-full-mount")!.append(input);
  const got: string[] = [];
  input.addEventListener("keydown", event => got.push(event.code));
  // press says whether the key would still type its character.
  const press = (code: string, repeat = false) => input.dispatchEvent(new browser.KeyboardEvent("keydown", { bubbles: true, cancelable: true, code, repeat }) as never);
  const release = (code: string) => input.dispatchEvent(new browser.KeyboardEvent("keyup", { bubbles: true, code }) as never);
  assert.equal([press("Enter", true), press("Enter", true)].join(), "false,false");
  assert.equal(got.join(), "");
  // Another key types at once, and repeats while it is held.
  assert.equal([press("KeyA"), press("KeyA", true)].join(), "true,true");
  release("Enter");
  assert.equal([press("Enter"), press("Enter", true)].join(), "true,true");
  assert.equal(got.join(), "KeyA,KeyA,Enter,Enter");
  // It closed a sheet that it opened from here, so it starts again.
  input.dispatchEvent(new browser.FocusEvent("focusout", { bubbles: true }) as never);
  assert.equal(press("Enter", true), false);
});

test("a sheet whose change failed waits until Keys closes", async t => {
  const { host, browser } = pageBrowser(t, true);
  host.id = "app";
  await tick();
  const failed = new FailedSheets(browser.document);
  t.after(() => failed.destroy());
  let shown = 0;
  named(host, "Keys").click();
  failed.add(() => { shown += 1; });
  await tick();
  assert.equal(shown, 0);
  named(host, "Close Keys").click();
  await tick();
  assert.equal(shown, 1);
});

test("typing in the terminal asks for this screen's size again, and typing in its search doesn't", async t => {
  const { host, browser, sockets } = pageBrowser(t, false, undefined, "core");
  await tick(); sockets[0].frame();
  const mount = host.querySelector(".terminal-full-mount")!;
  const search = browser.document.createElement("input");
  search.className = "bt-find";
  mount.append(search as unknown as Node);
  const asks = (target: { dispatchEvent(event: never): boolean }) => {
    const before = sockets[0].commands.length;
    for (const type of ["keydown", "beforeinput", "keyup"]) target.dispatchEvent(new browser.Event(type, { bubbles: true }) as never);
    return sockets[0].commands.slice(before).map(command => command.type).join();
  };
  assert.equal(asks(search), "");
  assert.equal(asks(mount), "terminal.resize");
});

test("the terminal's search opens and closes from the page, says so, and what it found comes out below its bar", async t => {
  const { adapter, browser, host, later, output, searches, sent } = await realAdapter(t);
  await output("text");
  adapter.search(true);
  await later();
  const bar = host.querySelector<HTMLElement>(".bt-find")!, stage = host.querySelector<HTMLElement>(".bt-stage")!;
  assert.equal(`${searches.join()} ${bar.hidden}`, "true false");
  // The bar covers the first 60 pixels, and a match stands at 0. happy-dom can't draw
  // the marks of a real one.
  const place = (node: Element, top: () => number, height: number) => Object.defineProperty(node, "getBoundingClientRect", {
    value: () => ({ left: 0, right: 100, top: top(), bottom: top() + height }),
  });
  place(bar, () => 0, 60);
  const match = browser.document.createElement("div") as unknown as HTMLElement;
  match.className = "bt-match now";
  place(match, () => parseFloat(stage.style.translate.split(" ")[1]) || 0, 16);
  host.querySelector(".bt-over")!.prepend(match);
  const input = bar.querySelector("input")!;
  input.value = "needle";
  input.dispatchEvent(new browser.Event("input", { bubbles: true }) as unknown as Event);
  await later(); await later();
  assert.equal(stage.style.translate, "0 64px");
  adapter.search(false);
  await later();
  assert.equal(`${searches.join()} ${bar.hidden} "${stage.style.translate}"`, 'true,false true ""');
  assert.equal(sent.join(""), "");
});

test("a touch opens the keyboard, or only does what a mouse would", async t => {
  const { adapter, box, browser } = await realAdapter(t, { touch: true });
  const focused = () => browser.document.activeElement === box as unknown;
  adapter.setInputEnabled(true);
  adapter.focus();
  assert.equal(`${focused()} ${box.inputMode}`, "true ");
  let left = 0;
  box.addEventListener("blur", () => left++);
  adapter.touchAsMouse(true);
  assert.equal(`${focused()} ${box.inputMode} ${left}`, "true none 1");
  adapter.touchAsMouse(false);
  assert.equal(`${focused()} ${box.inputMode} ${left}`, "true  2");
});

test("a touch can be a mouse from before the terminal is there", async t => {
  const { box } = await realAdapter(t, { touch: true, touchIsMouse: true });
  assert.equal(box.inputMode, "none");
});

test("a phone whose terminal can't be loaded has no Search", async t => {
  t.mock.getter(BloodtermAdapter.prototype, "failed", () => true);
  const { drawn, host } = pageBrowser(t, true, undefined, "core");
  const pass = passing(t);
  await tick();
  drawn(); pass(600);
  named(host, "Full terminal").click();
  assert.equal(`${named(host, "Reader") !== undefined} ${named(host, "Search").hidden}`, "true true");
});

test("a tap just after the search closed presses nothing under it", async t => {
  const pass = passing(t);
  const { drawn, events, host } = pageBrowser(t, true, undefined, "core");
  await tick();
  named(host, "Full terminal").click();
  drawn(); pass(600);
  const mouse = named(host, "Use touch as a mouse");
  const tap = () => { mouse.click(); return mouse.getAttribute("aria-pressed"); };
  events().onSearch!(true);
  events().onSearch!(false);
  assert.equal(tap(), "false");
  pass(600);
  assert.equal(tap(), "true");
});

test("Search stands before More, follows the terminal's search, and Reader has none", async t => {
  const pass = passing(t);
  const { drawn, events, host, sockets, browser } = pageBrowser(t, true, undefined, "core");
  const asked = () => askedOf("search");
  const tap = (button: HTMLElement) => { drawn(); pass(600); button.click(); };
  const search = named(host, "Search");
  const says = () => `${search.hidden} ${search.disabled} ${search.getAttribute("aria-expanded")}`;
  assert.equal(says(), "true true false");
  await tick(); sockets[0].frame();
  assert.equal(search.nextElementSibling === named(host, "More"), true);
  tap(named(host, "Full terminal"));
  assert.equal(says(), "false false false");
  const before = sockets[0].commands.length;
  tap(search);
  assert.equal(`${asked()} ${says()}`, "true false false false");
  events().onSearch!(true);
  assert.equal(says(), "false false true");
  tap(search);
  assert.equal(asked(), "false");
  assert.equal(sockets[0].commands.length, before, "nothing of it goes to the program");
  // Escape closes it from the header. In the terminal the key is the program's.
  const escape = (from: Element) => from.dispatchEvent(new browser.KeyboardEvent("keydown", { bubbles: true, cancelable: true, key: "Escape" }) as unknown as Event);
  assert.equal(`${escape(host.querySelector(".terminal-full-mount")!)} ${asked()}`, "true ");
  assert.equal(`${escape(search)} ${asked()}`, "false false");
  // One press closes one thing.
  tap(named(host, "More"));
  assert.equal(`${escape(named(host, "More"))} ${asked()} ${named(host, "More").getAttribute("aria-expanded")}`, "false  false");
  tap(named(host, "Reader"));
  assert.equal(`${says()} ${asked().startsWith("false")}`, "true false true true");
  events().onSearch!(false);
  assert.equal(says(), "true false false");
});

test("touch can be a mouse in the phone's full terminal, until its page is left", async t => {
  const pass = passing(t);
  const tap = (button: HTMLElement, drawn: () => void) => { drawn(); pass(600); button.click(); };
  const { drawn, host, page, sockets } = pageBrowser(t, true, undefined, "core");
  await tick(); sockets[0].frame();
  tap(named(host, "Full terminal"), drawn);
  const mouse = named(host, "Use touch as a mouse");
  const says = () => `${mouse.hidden} ${mouse.getAttribute("aria-pressed")} ${askedOf("touchAsMouse")}`;
  const row = () => Array.from(host.querySelectorAll<HTMLButtonElement>(".terminal-command-bar button:not([hidden])"), button => button.getAttribute("aria-label") ?? button.textContent).slice(0, 4).join("|");
  assert.equal(row(), "Attach files|Use touch as a mouse|Keys|Release");
  assert.equal(says(), "false false ");
  const drawing = mouse.querySelector("path")!.getAttribute("d");
  tap(mouse, drawn);
  assert.equal(says(), "false true true");
  assert.equal(mouse.querySelector("path")!.getAttribute("d") === drawing, false);
  tap(named(host, "Reader"), drawn);
  assert.equal(says(), "true true ");
  assert.equal(row(), "Msg, write a message|Keys|Release|Esc");
  tap(named(host, "Full terminal"), drawn);
  assert.equal(says(), "false true ");
  tap(mouse, drawn);
  assert.equal(says(), "false false false");
  tap(mouse, drawn);
  assert.equal(says(), "false true true");
  page.destroy();
  const next = new TerminalPage(host, { herdr: "core", paneID: "trial:p1", terminalID: "term-trial", workspaceID: "trial", title: "Trial" }, { onHome() {} });
  await tick();
  assert.equal(`${named(host, "Reader") !== undefined} ${named(host, "Use touch as a mouse").getAttribute("aria-pressed")} ${askedOf("touchAsMouse")}`, "true false ");
  next.destroy();
});

test("a computer has Search and no switch for touch, and connecting again leaves the search its focus", async t => {
  const pass = passing(t);
  const { drawn, events, host, sockets, browser } = pageBrowser(t, false, undefined, "core");
  await tick(); sockets[0].frame();
  assert.equal(host.querySelectorAll('[aria-label="Search"]').length, 1);
  assert.equal(host.querySelectorAll('[aria-label="Use touch as a mouse"]').length, 0);
  const box = browser.document.createElement("input");
  host.querySelector(".terminal-full-mount")!.append(box as unknown as Node);
  box.focus();
  events().onSearch!(true);
  const again = async () => {
    drawn();
    pass(600);
    host.querySelector<HTMLButtonElement>(".terminal-control-action")!.click();
    await tick();
    askedOf("focus");
    sockets.at(-1)!.frame();
    return askedOf("focus") !== "";
  };
  await again(); // Release
  assert.equal(await again(), false);
  box.blur();
  await again();
  assert.equal(await again(), true);
});

test("a Herdr Core page keeps its size while in view, lets it go out of view, and Release says so", async t => {
  const { host, browser, sockets } = pageBrowser(t, false, undefined, "core");
  await tick(); sockets[0].frame();
  const control = host.querySelector<HTMLButtonElement>(".terminal-control-action")!;
  assert.equal(control.title, "While you control here, the Herdr app window shows this screen's size. Release gives it back.");
  let visibility = "visible";
  Object.defineProperty(browser.document, "visibilityState", { configurable: true, get: () => visibility });
  visibility = "hidden";
  browser.document.dispatchEvent(new browser.Event("visibilitychange"));
  visibility = "visible";
  browser.document.dispatchEvent(new browser.Event("visibilitychange"));
  const resizes = sockets[0].commands.filter(command => command.type === "terminal.resize");
  assert.equal(resizes.map(command => `${command.cols}x${command.rows}:${String(command.keep)}`).join(","), "40x20:true,40x20:false,40x20:true");
  control.click();
  await tick(); sockets[1].frame();
  assert.equal(`${control.textContent} ${control.title}`, "Control ");
});

test("a key combination Herdr Core refuses says the program can't receive it, and other not-sent keys still say Check control", async t => {
  const { host, sockets } = pageBrowser(t, true, undefined, "core");
  await tick(); sockets[0].frame();
  Array.from(host.querySelectorAll<HTMLButtonElement>("button")).find(button => button.textContent === "Keys")!.click();
  const sheet = host.querySelector<HTMLDialogElement>(".keys-sheet")!;
  const pick = (text: string) => Array.from(sheet.querySelectorAll<HTMLButtonElement>("button")).find(button => button.textContent === text)!;
  pick("Ctrl").click(); pick("Backspace").click();
  pick("Send Ctrl + Backspace").click();
  sockets[0].message({ type: "terminal.key-result", request_id: 1, result: "refused" });
  assert.equal(sheet.open, true);
  assert.equal(sheet.querySelector(".keys-feedback")!.textContent, "This program can't receive that key combination right now.");
  assert.equal(pick("Send Ctrl + Backspace").disabled, false);
  pick("Send Ctrl + Backspace").click();
  sockets[0].message({ type: "terminal.key-result", request_id: 2, result: "not_sent" });
  assert.equal(sheet.querySelector(".keys-feedback")!.textContent, "Key not sent. Check control and try again.");
  assert.equal(sockets.length, 1);
});

test("a page kept for Back releases control and closes its terminal, and reopens it on return", async t => {
  const { host, browser, sockets, page } = pageBrowser(t, true);
  await tick(); sockets[0].frame();
  let reopened = 0;
  closeTerminalWhileCached(browser, () => page.destroy(), () => reopened++);
  const transition = (type: string, persisted: boolean) => {
    const event = new browser.Event(type);
    Object.defineProperty(event, "persisted", { value: persisted });
    browser.dispatchEvent(event);
  };
  transition("pagehide", false);
  transition("pageshow", false);
  assert.equal(`${sockets[0].readyState} ${sockets[0].commands.length} ${reopened}`, "1 0 0");
  transition("pagehide", true);
  assert.equal(`${sockets[0].readyState} ${JSON.stringify(sockets[0].commands)}`, '3 [{"type":"terminal.release"}]');
  assert.equal(host.childElementCount, 0);
  transition("pageshow", true);
  assert.equal(`${reopened} ${sockets.length}`, "1 1");
});

test("Reader history banner opens the same Terminal view and remembers it without stream commands", async t => {
  const { host, browser, sockets, historyIntersection } = pageBrowser(t, true);
  await tick();
  sockets[0].frame();
  historyIntersection();
  await tick();
  const hint = host.querySelector<HTMLElement>(".reader-history-banner")!;
  assert.equal(hint.hidden, true);
  host.querySelector(".reader-scroll")!.dispatchEvent(new browser.WheelEvent("wheel", { deltaY: -10 }));
  assert.equal(hint.hidden, false);
  const output = host.querySelector(".reader-output");
  const editor = host.querySelector<HTMLTextAreaElement>("textarea")!;
  editor.value = "keep draft";
  hint.querySelector<HTMLButtonElement>("button")!.click();
  assert.equal(host.querySelector(".terminal-view-toggle")!.getAttribute("aria-label"), "Reader");
  assert.equal(host.querySelector<HTMLElement>(".terminal-full-mount")!.style.visibility, "visible");
  assert.equal(browser.localStorage.getItem("shepherdr.terminal.view"), "terminal");
  assert.equal(hint.hidden, true, "the banner is suppressed in full Terminal");
  host.querySelector<HTMLButtonElement>(".terminal-view-toggle")!.click();
  assert.equal(hint.hidden, true, "returning to Reader alone cannot reveal the banner");
  assert.equal(sockets.length, 1);
  assert.equal(sockets[0].commands.length, 0);
  assert.equal(host.querySelector(".reader-output") === output, true);
  assert.equal(editor.value, "keep draft");
});

for (const mobile of [true, false]) {
  test(`${mobile ? "mobile" : "desktop"} acquisition sends the latest measured size once after an older first frame`, async t => {
    const { sockets, events } = pageBrowser(t, mobile);
    await tick();
    assert.equal(sockets.length, 1);
    assert.equal(new URL(sockets[0].url).searchParams.get("cols"), "40");
    events().onResize({ cols: 52, rows: 16 });
    assert.equal(sockets[0].commands.length, 0);
    sockets[0].frame();
    assert.equal(JSON.stringify(sockets[0].commands), JSON.stringify([{ type: "terminal.resize", cols: 52, rows: 16 }]));
    events().onResize({ cols: 52, rows: 16 });
    assert.equal(sockets[0].commands.length, 1);
  });
}

test("Release preserves local drafting and ten toggles keep the page's stream and nodes", async t => {
  const pass = passing(t);
  const { drawn, host, sockets } = pageBrowser(t, true);
  await tick();
  sockets[0].frame();
  const message = host.querySelector<HTMLButtonElement>(".reader-message-action") ?? host.querySelector<HTMLButtonElement>('[aria-label="Msg, write a message"]')!;
  message.click();
  const editor = host.querySelector<HTMLTextAreaElement>("textarea")!;
  editor.value = "keep draft";
  const output = host.querySelector(".reader-output");
  for (let i = 0; i < 10; i++) host.querySelector<HTMLButtonElement>(".terminal-view-toggle")!.click();
  assert.equal(sockets.length, 1);
  assert.equal(sockets[0].commands.length, 0);
  assert.equal(host.querySelector(".reader-output") === output, true);
  assert.equal(host.querySelector("textarea") === editor, true);
  drawn(); pass(600);
  host.querySelector<HTMLButtonElement>(".terminal-control-action")!.click();
  await tick();
  assert.equal(sockets[0].readyState, 3);
  assert.equal(new URL(sockets[1].url).searchParams.get("mode"), "observe");
  sockets[1].frame();
  assert.equal(message.disabled, false);
  assert.equal(editor.disabled, false);
  assert.equal(editor.value, "keep draft");
  host.querySelector<HTMLButtonElement>('.reader-composer-close')!.click();
  assert.equal(host.querySelector<HTMLElement>('.reader-composer')!.hidden, true);
  message.click();
  assert.equal(host.querySelector<HTMLElement>('.reader-composer')!.hidden, false);
  assert.equal(editor.disabled, false);
  assert.equal(host.querySelector<HTMLButtonElement>('[aria-label="Enter"]')!.disabled, true);
});

test("only Reader says New output, and coming back to it says so until the newest output shows", async t => {
  const { host, sockets } = pageBrowser(t, true);
  await tick();
  sockets[0].frame();
  const status = () => host.querySelector(".terminal-connection")!.textContent;
  const toggle = host.querySelector<HTMLButtonElement>(".terminal-view-toggle")!;
  await until(() => status() === "idle · Controlling");
  toggle.click();
  sockets[0].message({ type: "terminal.frame", encoding: "ansi", full: false, seq: 2, width: 40, height: 20, bytes: btoa("more") });
  assert.equal(status(), "idle · Controlling", "the terminal shows its output itself");
  toggle.click();
  assert.equal(status(), "idle · Controlling · New output", "Reader still shows the output from before");
  await until(() => status() === "idle · Controlling");
  assert.equal(status(), "idle · Controlling");
});

test("mobile view toggle has icon-only named terminal and phone actions beside Settings", async t => {
  const { host, sockets } = pageBrowser(t, true);
  await tick();
  sockets[0].frame();
  const toggle = host.querySelector<HTMLButtonElement>(".terminal-view-toggle")!;
  assert.equal(toggle.textContent, "");
  assert.equal(toggle.getAttribute("aria-label"), "Full terminal");
  assert.equal(toggle.nextElementSibling?.classList.contains("terminal-notifications"), true);
  assert.equal(toggle.querySelector("svg")?.getAttribute("aria-hidden"), "true");
  const terminalPath = toggle.querySelector("path")?.getAttribute("d");
  toggle.click();
  assert.equal(toggle.textContent, "");
  assert.equal(toggle.getAttribute("aria-label"), "Reader");
  assert.equal(toggle.querySelector("path")?.getAttribute("d") !== terminalPath, true);
  toggle.click();
  assert.equal(toggle.getAttribute("aria-label"), "Full terminal");
  assert.equal(sockets.length, 1);
  assert.equal(sockets[0].commands.length, 0);
});

test("removing the last file cannot hide uncertain keyboard input recovery", async t => {
  const { host, browser, sockets, events } = pageBrowser(t, true);
  await tick();
  sockets[0].frame();
  host.querySelector<HTMLButtonElement>('[aria-label="Msg, write a message"]')!.click();
  const picker = host.querySelector<HTMLInputElement>(".reader-file-input")!;
  Object.defineProperty(picker, "files", { value: [new browser.File(["tiny"], "trial.txt")] });
  picker.dispatchEvent(new browser.Event("change"));
  await tick();
  host.querySelector<HTMLButtonElement>(".terminal-view-toggle")!.click();
  events().onData("x");
  assert.equal(sockets[0].commands.length, 1);
  sockets[0].message({ type: "terminal.status", message: "taken over" });
  sockets[0].close();
  await tick();
  sockets[1].frame();
  host.querySelector<HTMLButtonElement>(".terminal-view-toggle")!.click();
  host.querySelector<HTMLButtonElement>('[aria-label="Remove trial.txt"]')!.click();
  assert.equal(host.querySelector<HTMLElement>(".reader-send-feedback")!.hidden, false);
  const dismiss = [...host.querySelectorAll<HTMLButtonElement>("button")].find(button => button.textContent === "Dismiss")!;
  assert.equal(dismiss.disabled, false);
  dismiss.click();
  assert.equal(host.querySelector<HTMLElement>(".reader-send-feedback")!.hidden, true);
  assert.equal(sockets.reduce((count, socket) => count + socket.commands.filter(command => command.type === "terminal.input").length, 0), 1);
});

test("text forwarding locks the editor until ack; an unknown result retains the draft without replay", async t => {
  const { host, browser, sockets } = pageBrowser(t, true);
  await tick();
  sockets[0].frame();
  host.querySelector<HTMLButtonElement>('[aria-label="Msg, write a message"]')!.click();
  const editor = host.querySelector<HTMLTextAreaElement>("textarea")!;
  editor.value = "draft A";
  editor.dispatchEvent(new browser.Event("input"));
  const finished = t.mock.method(BloodtermAdapter.prototype, "finishInput", () => {}).mock;
  host.querySelector<HTMLButtonElement>('.reader-send')!.click();
  assert.equal(finished.callCount(), 1);
  assert.equal(editor.disabled, true);
  assert.equal(JSON.stringify(sockets[0].commands[0].chunks), JSON.stringify(["\x1b[200~draft A\x1b[201~", "\r"]));
  sockets[0].message({ type: "terminal.input-forwarded", request_id: 1 });
  assert.equal(editor.value, "");
  host.querySelector<HTMLButtonElement>('[aria-label="Msg, write a message"]')!.click();
  editor.value = "draft B";
  editor.dispatchEvent(new browser.Event("input"));
  host.querySelector<HTMLButtonElement>('.reader-send')!.click();
  assert.equal(editor.disabled, true);
  sockets[0].close();
  assert.equal(editor.value, "draft B");
  assert.equal(editor.disabled, false);
  editor.value = "retained local draft";
  sockets[0].message({ type: "terminal.input-forwarded", request_id: 2 });
  assert.equal(editor.value, "retained local draft", "late acknowledgement cannot clear the uncertain draft");
  const dismiss = [...host.querySelectorAll<HTMLButtonElement>("button")].find(button => button.textContent === "Dismiss")!;
  dismiss.click();
  assert.equal(editor.disabled, false);
  assert.equal(sockets[0].commands.length, 2, "dismissal never replays input");
});

test("typed text and Reader messages on a Herdr Core terminal still become uncertain after 2.5 s", async t => {
  const { host, browser, sockets, events } = pageBrowser(t, true, undefined, "core");
  await tick();
  sockets[0].frame();
  const timers = new Map<number, { run: () => void; at: number }>();
  let now = 0, next = 0;
  t.mock.method(browser, "setTimeout", (run: () => void, ms = 0) => { timers.set(++next, { run, at: now + ms }); return next; });
  t.mock.method(browser, "clearTimeout", (id: number) => { timers.delete(id); });
  const advance = (ms: number) => {
    now += ms;
    for (const [id, timer] of [...timers]) if (timer.at <= now && timers.delete(id)) timer.run();
  };
  const feedback = host.querySelector<HTMLElement>(".reader-send-feedback")!;
  const uncertain = () => !feedback.hidden && feedback.textContent!.includes("delivery could not be confirmed");
  const atTheLimit = () => {
    advance(2_499);
    const early = uncertain();
    advance(1);
    return `${early} ${uncertain()}`;
  };

  host.querySelector<HTMLButtonElement>('[aria-label="Msg, write a message"]')!.click();
  const editor = host.querySelector<HTMLTextAreaElement>("textarea")!;
  editor.value = "a message";
  editor.dispatchEvent(new browser.Event("input"));
  host.querySelector<HTMLButtonElement>(".reader-send")!.click();
  assert.equal(sockets[0].commands.filter(command => command.type === "terminal.input-batch").length, 1);
  assert.equal(atTheLimit(), "false true", "Reader message");
  [...feedback.querySelectorAll("button")].find(button => button.textContent === "Dismiss")!.click();
  assert.equal(uncertain(), false);

  host.querySelector<HTMLButtonElement>(".terminal-view-toggle")!.click();
  events().onData("x");
  assert.equal(sockets[0].commands.filter(command => command.type === "terminal.input").length, 1);
  assert.equal(atTheLimit(), "false true", "typed text");
});

test("occupied text recovery keeps the editor locked through confirmed takeover and acknowledgement", async t => {
  const { host, browser, sockets } = pageBrowser(t, true);
  await tick();
  sockets[0].message({ type: "terminal.status", message: "already has an attached client" });
  sockets[0].close();
  await tick();
  sockets[1].frame();
  host.querySelector<HTMLButtonElement>('[aria-label="Msg, write a message"]')!.click();
  const editor = host.querySelector<HTMLTextAreaElement>("textarea")!;
  editor.value = "draft A";
  editor.dispatchEvent(new browser.Event("input"));
  host.querySelector<HTMLButtonElement>('.reader-send')!.click();
  assert.equal(editor.disabled, true);
  assert.equal(sockets[1].commands.length, 0);
  const takeover = [...host.querySelectorAll<HTMLButtonElement>("button")].find(button => button.textContent === "Take over and send")!;
  browser.confirm = () => true;
  takeover.click();
  assert.equal(editor.disabled, true, "requesting control retains the submitted text");
  await tick();
  assert.equal(new URL(sockets[2].url).searchParams.get("mode"), "takeover");
  sockets[2].frame();
  await tick();
  assert.equal(editor.disabled, true, "forwarding retains the submitted text");
  assert.equal(JSON.stringify(sockets[2].commands[0].chunks), JSON.stringify(["\x1b[200~draft A\x1b[201~", "\r"]));
  sockets[2].message({ type: "terminal.input-forwarded", request_id: 1 });
  assert.equal(editor.value, "");
  assert.equal(sockets[2].commands.length, 1);
});

test("disconnect without a text submission leaves an open local draft editable", async t => {
  const { host, sockets } = pageBrowser(t, true);
  await tick();
  sockets[0].frame();
  host.querySelector<HTMLButtonElement>('[aria-label="Msg, write a message"]')!.click();
  const editor = host.querySelector<HTMLTextAreaElement>("textarea")!;
  editor.value = "local draft";
  sockets[0].close();
  assert.equal(editor.disabled, false);
  assert.equal(editor.value, "local draft");
  assert.equal(sockets[0].commands.length, 0);
});

test("desktop controller failure falls back to observation and explicit Control", async t => {
  const { host, sockets } = pageBrowser(t, false);
  await tick();
  sockets[0].frame();
  sockets[0].message({ type: "terminal.status", message: "Could not control terminal" });
  sockets[0].close();
  await tick();
  assert.equal(sockets.length, 2);
  assert.equal(new URL(sockets[1].url).searchParams.get("mode"), "observe");
  sockets[1].frame();
  const control = host.querySelector<HTMLButtonElement>(".terminal-control-action")!;
  assert.equal(control.textContent, "Control");
  control.click();
  await tick();
  assert.equal(new URL(sockets[2].url).searchParams.get("mode"), "control");
  assert.equal(sockets[2].commands.length, 0);
});

test("the Shared from here notice counts files from the first list as already here", async t => {
  const shared = (id: string) => ({
    id: id.repeat(32), kind: "image", name: `${id}.png`, seen: false, shared_at: 1_000, size: 10, tag: "PNG",
    from: { herdr: "tui", place: "trial", source: "a".repeat(24), current: { pane_id: "trial:p1", terminal_id: "term-trial", workspace_id: "trial" } },
  });
  // A fresh load opens the page before the list arrives.
  const { host, page } = pageBrowser(t, false, undefined, "tui", { onShared() {} });
  await tick();
  const notice = host.querySelector<HTMLElement>(".shared-here-banner")!;
  page.setShared([shared("a"), shared("b")]);
  assert.equal(notice.hidden, true);
  assert.equal(host.querySelector(".terminal-shared")?.getAttribute("aria-label"), "Shared files from this terminal, 2 new");
  page.setShared([shared("a"), shared("b"), shared("c")]);
  assert.equal(notice.hidden, false);
  assert.equal(notice.querySelector("span")?.textContent, "Shared from here: c.png");
});

test("a terminal's earlier draft comes back as it was, without opening a closed composer", async t => {
  const { host, page } = pageBrowser(t, true, undefined, "tui", { draft: { files: [], open: false, text: "half a thought" } });
  await tick();
  assert.equal(host.querySelector<HTMLTextAreaElement>("textarea")!.value, "half a thought");
  assert.equal(host.querySelector<HTMLElement>(".reader-composer")!.hidden, true);
  assert.deepEqual(page.draft(), { files: [], open: false, text: "half a thought" });
});

test("a ready message goes after the terminal's earlier draft", async t => {
  const { host, page } = pageBrowser(t, true, undefined, "tui", {
    draft: { files: [], open: true, text: "Make the pricing chart." },
    message: "Please share it.",
  });
  await tick();
  assert.equal(host.querySelector<HTMLTextAreaElement>("textarea")!.value, "Make the pricing chart. Please share it.");
  assert.equal(host.querySelector<HTMLElement>(".reader-composer")!.hidden, false);
  assert.deepEqual(page.draft(), { files: [], open: true, text: "Make the pricing chart. Please share it." });
  host.querySelector<HTMLTextAreaElement>("textarea")!.value = "";
  assert.equal(page.draft(), undefined);
});

test("a terminal's earlier draft brings back its picked files", async t => {
  const chart = new File(["chart bytes"], "chart.txt");
  const { host, page } = pageBrowser(t, true, undefined, "tui", { draft: { files: [chart], open: true, text: "Compare these." } });
  await tick();
  assert.equal(host.querySelectorAll('[aria-label="Remove chart.txt"]').length, 1);
  assert.equal(host.querySelector(".reader-composer [aria-label^=Send]")?.getAttribute("aria-label"), "Send text and files");
  assert.equal(page.draft()?.files[0] === chart, true);
  host.querySelector<HTMLTextAreaElement>("textarea")!.value = "";
  assert.equal(page.draft()?.files.length, 1);
  host.querySelector<HTMLButtonElement>('[aria-label="Remove chart.txt"]')!.click();
  assert.equal(page.draft(), undefined);
});

test("Shared files and Show files wait while files are sending, as the view switch does, and the page keeps no draft", async t => {
  const shared = (id: string) => ({
    id: id.repeat(32), kind: "image", name: `${id}.png`, seen: false, shared_at: 1_000, size: 10, tag: "PNG",
    from: { herdr: "tui", place: "trial", source: "a".repeat(24), current: { pane_id: "trial:p1", terminal_id: "term-trial", workspace_id: "trial" } },
  });
  const { host, browser, sockets, page } = pageBrowser(t, true, undefined, "tui", { onShared() {} });
  await tick();
  sockets[0].frame();
  sockets[0].message({ type: "terminal.controller", handle: "c".repeat(64) });
  page.setShared([]);
  page.setShared([shared("a")]);
  host.querySelector<HTMLButtonElement>('[aria-label="Msg, write a message"]')!.click();
  const picker = host.querySelector<HTMLInputElement>(".reader-file-input")!;
  Object.defineProperty(picker, "files", { value: [new File(["tiny"], "trial.txt")] });
  picker.dispatchEvent(new browser.Event("change"));
  await tick();
  let reply!: (response: Response) => void;
  (globalThis as Record<string, unknown>).fetch = () => new Promise<Response>(resolve => { reply = resolve; });
  const sharedButton = host.querySelector<HTMLButtonElement>(".terminal-shared")!;
  const show = [...host.querySelectorAll<HTMLButtonElement>(".shared-here-banner button")].find(button => button.textContent === "Show files")!;
  const toggle = host.querySelector<HTMLButtonElement>(".terminal-view-toggle")!;
  assert.deepEqual([sharedButton.disabled, show.disabled, toggle.disabled], [false, false, false]);
  assert.equal(page.draft()?.files.length, 1);
  host.querySelector<HTMLButtonElement>(".reader-send")!.click();
  await until(() => Boolean(reply));
  assert.deepEqual([sharedButton.disabled, show.disabled, toggle.disabled], [true, true, true]);
  // Browser Back can still leave for Shared files; the send's result is not known yet.
  assert.equal(page.draft(), undefined);
  reply(new Response(JSON.stringify({ message: "Terminal input was sent.", result: "forwarded" })));
  await until(() => !sharedButton.disabled && !show.disabled && !toggle.disabled);
  assert.deepEqual([sharedButton.disabled, show.disabled, toggle.disabled], [false, false, false]);
});

test("files wait until the program knows that the terminal lost the focus, and stay when the connection ends first", async t => {
  const { host, browser, events, sockets } = pageBrowser(t, true, undefined, "core");
  await tick();
  sockets[0].frame();
  sockets[0].message({ type: "terminal.controller", handle: "c".repeat(64) });
  named(host, "Full terminal").click();
  const sent: string[] = [];
  (globalThis as Record<string, unknown>).fetch = async (path: string) => {
    if (path.startsWith("/api/terminal/files")) sent.push(path);
    return new Response(JSON.stringify({ message: "Busy.", result: "not_sent" }));
  };
  named(host, "Attach files").click();
  const picker = host.querySelector<HTMLInputElement>(".reader-file-input")!;
  Object.defineProperty(picker, "files", { value: [new File(["tiny"], "trial.txt")] });
  picker.dispatchEvent(new browser.Event("change"));
  await tick();
  // The tap takes the focus, and its click comes before the word has arrived.
  events().onData("\x1b[O");
  const finished = t.mock.method(BloodtermAdapter.prototype, "finishInput", () => {}).mock;
  named(host, "Insert files").click();
  assert.equal(finished.callCount(), 1);
  await new Promise(resolve => setTimeout(resolve, 30));
  assert.equal(sent.length, 0);
  sockets[0].message({ type: "terminal.input-forwarded", request_id: 1 });
  await until(() => sent.length === 1 && named(host, "Try again") !== undefined);
  assert.equal(sent.length, 1);
  // So do files tapped while letters are on their way.
  events().onData("a");
  named(host, "Try again").click();
  await new Promise(resolve => setTimeout(resolve, 30));
  assert.equal(sent.length, 1);
  sockets[0].message({ type: "terminal.input-forwarded", request_id: 2 });
  await until(() => sent.length === 2 && named(host, "Try again") !== undefined);
  events().onData("\x1b[O");
  named(host, "Try again").click();
  sockets[0].close();
  await until(() => host.textContent!.includes("input stream was not available"));
  assert.equal(`${sent.length} ${host.textContent!.includes("input stream was not available")} ${host.querySelectorAll('[aria-label="Remove trial.txt"]').length}`, "2 true 1");
});

const agentRow = (host: HTMLElement) => {
  const bar = host.querySelector<HTMLElement>(".terminal-agent-bar")!;
  return bar.hidden ? "hidden" : `${bar.getAttribute("aria-label")}: ${Array.from(bar.querySelectorAll("button"), button => button.getAttribute("aria-label") ?? button.textContent).join(" | ")}`;
};

test("the agent row follows the known agent, and a row that just changed ignores taps", async t => {
  const pass = passing(t);
  const { drawn, host, page, sockets } = pageBrowser(t, true);
  await tick(); sockets[0].frame();
  drawn();
  const keys = () => sockets[0].commands.filter(command => command.type === "terminal.send-key").map(command => JSON.stringify(command.key)).join();
  const tap = (selector: string) => {
    host.querySelector<HTMLButtonElement>(selector)!.click();
    for (const command of sockets[0].commands) sockets[0].message({ type: "terminal.key-result", request_id: command.request_id, result: "accepted" });
  };
  assert.equal(agentRow(host), "hidden");
  page.updateTarget("Trial", "idle", "claude");
  drawn();
  assert.equal(agentRow(host), "Claude Code shortcuts: Ctrl + J, new line | Shift + Tab, mode | Ctrl + Enter, send now | Left arrow, tab | Right arrow, tab | Tab, accept | Ctrl + O, transcript | Ctrl + B, background | Alt + P, model | /compact | /context | /usage | /rewind | /resume | /clear");
  const first = host.querySelector<HTMLButtonElement>(".terminal-agent-bar button")!;
  assert.equal(first.querySelector("small")!.textContent, "new line");
  pass(580);
  // The row above moved up as this one appeared, so it waits too.
  tap(".terminal-agent-bar button"); tap(".terminal-agent-bar .agent-command"); tap('.terminal-command-bar [aria-label="Enter"]');
  assert.equal(`${keys()} ${host.querySelector("textarea")!.value}`, " ");
  // An update that changes nothing keeps the buttons and does not wait again.
  page.updateTarget("Trial", "working", "claude");
  assert.equal(host.querySelector(".terminal-agent-bar button") === first, true);
  pass(20);
  tap(".terminal-agent-bar button");
  assert.equal(keys(), '{"base":"j","ctrl":true}');
  page.updateTarget("Trial", "working", "codex");
  drawn();
  assert.equal(agentRow(host).startsWith("Codex shortcuts: Ctrl + J, new line | Shift + Left arrow, question | "), true);
  tap(".terminal-agent-bar button");
  assert.equal(keys(), '{"base":"j","ctrl":true}');
  tap('.terminal-command-bar [aria-label="Enter"]');
  assert.equal(keys(), '{"base":"j","ctrl":true},{"base":"enter"}');
  for (const [key, row] of [["pi", "hidden"], ["newagent", "hidden"], [undefined, "hidden"]] as const) {
    page.updateTarget("Trial", "idle", key);
    assert.equal(agentRow(host), row);
  }
  tap('.terminal-command-bar [aria-label="Enter"]');
  assert.equal(keys(), '{"base":"j","ctrl":true},{"base":"enter"}');
});

const sharedHere: SharedFile = { id: "a".repeat(32), kind: "image", name: "a.png", seen: false, shared_at: 1_000, size: 10, tag: "PNG",
  from: { herdr: "core", place: "trial", source: "a".repeat(24), current: { pane_id: "trial:p1", terminal_id: "term-trial", workspace_id: "trial" } } };

for (const view of ["Reader", "phone's full terminal", "desktop terminal"]) {
  test(`a tap just after the agent row or a notice over the ${view} came or went presses nothing there`, async t => {
    const pass = passing(t);
    const { drawn, host, browser, page, sockets } = pageBrowser(t, view !== "desktop terminal", undefined, "core", { onShared() {} });
    await tick(); sockets[0].frame();
    if (view === "phone's full terminal") named(host, "Full terminal").click();
    const screen = browser.document.createElement("div") as unknown as HTMLElement;
    host.querySelector(".terminal-full-mount")!.append(screen);
    const got: string[] = [];
    for (const type of ["mousemove", "mousedown"]) screen.addEventListener(type, () => got.push(type));
    const reader = view === "Reader";
    if (reader) {
      named(host, "Msg, write a message").click();
      const editor = host.querySelector<HTMLTextAreaElement>("textarea")!;
      editor.value = "draft"; editor.dispatchEvent(new browser.Event("input") as never);
    }
    const rows = ["Esc", "Enter", "Keys", "Release", ...reader ? ["Send text"] : view === "desktop terminal" ? [] : ["Attach files"]];
    const did = () => {
      for (const row of rows) named(host, row).click();
      if (!reader) for (const type of ["mousemove", "mousedown"]) screen.dispatchEvent(new browser.MouseEvent(type, { bubbles: true, cancelable: true }) as never);
      return `${sockets[0].commands.filter(command => command.type === "terminal.send-key" || String(command.type).includes("input")).length} ${host.querySelector<HTMLDialogElement>(".keys-sheet")!.open} ${sockets.length} ${got.join()}`;
    };
    page.setShared([]);
    page.setShared([sharedHere]);
    const changes: Array<[string, () => void]> = [
      ["the row came", () => page.updateTarget("Trial", "idle", "claude")],
      ["the row went", () => page.updateTarget("Trial", "idle", undefined)],
      ["the notice went", () => named(host, "Dismiss").click()],
    ];
    for (const [what, change] of changes) {
      drawn();
      pass(600);
      change();
      for (const ms of [0, 80, 220, 250]) {
        pass(ms);
        assert.equal(did(), "0 false 1 ", `${what}, ${ms} ms later`);
      }
    }
    // After that, a single tap works at once, also while the agent's state changes.
    pass(50);
    page.updateTarget("Trial", "working", undefined);
    named(host, "Enter").click();
    if (!reader) screen.dispatchEvent(new browser.MouseEvent("mousedown", { bubbles: true, cancelable: true }) as never);
    assert.equal(`${sockets[0].commands.filter(command => command.type === "terminal.send-key").length} ${got.join()}`, reader ? "1 " : "1 mousedown");
  });
}

for (const late of [false, true]) {
  test(`in a phone's full terminal, a tap just after 📎 moved the keys${late ? ", later than the agent row came," : ""} presses nothing`, async t => {
    const pass = passing(t);
    const { drawn, host, page, sockets } = pageBrowser(t, true, undefined, "core");
    await tick(); sockets[0].frame();
    named(host, "Full terminal").click();
    const did = () => {
      for (const row of ["Attach files", "Keys", "Release", "Esc", "Enter", "↑"]) named(host, row).click();
      return `${sockets[0].commands.filter(command => command.type === "terminal.send-key").length} ${host.querySelector<HTMLDialogElement>(".keys-sheet")!.open} ${host.querySelector<HTMLElement>(".reader-composer")!.hidden} ${sockets.length}`;
    };
    const agent = late ? "codex" : "pi";
    page.updateTarget("Trial", undefined, late ? agent : undefined);
    drawn();
    for (const status of ["idle", undefined]) {
      pass(600);
      page.updateTarget("Trial", status, status || late ? agent : undefined);
      // The tap can come before the browser draws the change.
      for (const ms of [0, 80, 220, 250]) {
        pass(ms);
        assert.equal(did(), "0 false true 1", `${status ? "agent" : "no agent"}, ${ms} ms later`);
      }
    }
    pass(50);
    page.updateTarget("Trial", undefined, late ? agent : undefined);
    named(host, "Enter").click();
    assert.equal(sockets[0].commands.filter(command => command.type === "terminal.send-key").length, 1);
  });
}

for (const view of ["Reader", "phone's full terminal", "desktop terminal"]) {
  test(`a tap that began on a button of the ${view} before it moved presses it, and no other tap does`, async t => {
    const pass = passing(t);
    const { browser, drawn, host, page, sockets } = pageBrowser(t, view !== "desktop terminal", undefined, "core");
    await tick(); sockets[0].frame();
    if (view === "phone's full terminal") named(host, "Full terminal").click();
    if (view === "Reader") {
      named(host, "Msg, write a message").click();
      const editor = host.querySelector<HTMLTextAreaElement>("textarea")!;
      editor.value = "draft"; editor.dispatchEvent(new browser.Event("input") as never);
    }
    const down = (name: string) => named(host, name).dispatchEvent(new browser.Event("pointerdown", { bubbles: true }) as never);
    // Each move is the agent row coming or going.
    let row = false;
    const move = () => { row = !row; page.updateTarget("Trial", "idle", row ? "claude" : undefined); drawn(); };
    const did = () => {
      const keys = sockets[0].commands.filter(command => command.type === "terminal.send-key");
      for (const command of keys) sockets[0].message({ type: "terminal.key-result", request_id: command.request_id, result: "accepted" });
      return keys.map(command => (command.key as { base: string }).base).join();
    };
    drawn();
    pass(600);
    down("Enter"); move(); named(host, "Enter").click();
    assert.equal(did(), "enter");
    // That was the one click of that tap.
    named(host, "Enter").click();
    assert.equal(did(), "enter");
    // The second tap of a double tap begins on what has just moved there.
    down("Enter"); named(host, "Enter").click();
    assert.equal(did(), "enter");
    pass(600);
    down("Esc"); move(); named(host, "Enter").click();
    assert.equal(did(), "enter");
    // A tap that ends without a click is forgotten when the next begins.
    pass(600);
    down("Enter"); browser.document.body.dispatchEvent(new browser.Event("pointerdown", { bubbles: true })); move(); named(host, "Enter").click();
    assert.equal(did(), "enter");
    // A button that became another one is not the one the tap was for.
    pass(600);
    const release = named(host, "Release");
    down("Release"); move(); release.setAttribute("aria-label", "Take over"); release.click();
    assert.equal(sockets.length, 1);
    release.removeAttribute("aria-label");
    if (view !== "Reader") return;
    pass(600);
    down("Send text"); move(); named(host, "Send text").click();
    assert.equal(sockets[0].commands.filter(command => command.type === "terminal.input-batch").length, 1);
  });
}

test("on a phone, the terminal's own word that it lost the focus leaves the buttons on", async t => {
  const { events, host, sockets } = pageBrowser(t, true, undefined, "core");
  await tick(); sockets[0].frame();
  named(host, "Full terminal").click();
  const off = () => ["Enter", "Esc", "Attach files"].map(name => named(host, name).disabled).join();
  for (const report of ["\x1b[I", "\x1b[O"]) {
    events().onData(report);
    assert.equal(off(), "false,false,false");
  }
  assert.equal(sockets[0].commands.filter(command => command.type === "terminal.input").length, 2);
});

// typist is a full terminal, a phone's unless mobile is false, whose timers move
// only with advance.
async function typist(t: test.TestContext, mobile = true, herdr: "tui" | "core" = "core") {
  const page = pageBrowser(t, mobile, undefined, herdr);
  const { browser, events, host, sockets } = page;
  await tick(); sockets[0].frame();
  sockets[0].message({ type: "terminal.controller", handle: "c".repeat(64) });
  const timers = new Map<number, { run: () => void; at: number }>();
  let now = 0, next = 0;
  t.mock.method(browser, "setTimeout", (run: () => void, ms = 0) => { timers.set(++next, { run, at: now + ms }); return next; });
  t.mock.method(browser, "clearTimeout", (id: number) => { timers.delete(id); });
  const advance = (ms: number) => {
    now += ms;
    for (const [id, timer] of [...timers]) if (timer.at <= now && timers.delete(id)) timer.run();
  };
  if (mobile) named(host, "Full terminal").click();
  page.drawn();
  // What went to the program, in order.
  const sent = () => sockets[0].commands.flatMap(command => command.type === "terminal.input" ? [command.text as string]
    : command.type === "terminal.input-batch" ? [(command.chunks as string[]).join("")]
    : command.type === "terminal.send-key" ? [`<${(command.key as { base: string }).base}>`] : []).join("").replaceAll("\x1b", "^");
  const number = () => Math.max(...sockets[0].commands.map(command => Number(command.request_id ?? 0)));
  const type = (text: string) => {
    for (const letter of text) {
      host.querySelector(".terminal-full-mount")!.dispatchEvent(new browser.Event("beforeinput") as unknown as Event);
      events().onData(letter);
    }
  };
  const arrived = (...numbers: number[]) => { for (const request_id of numbers) sockets[0].message({ type: "terminal.input-forwarded", request_id }); };
  const answer = (result: string) => sockets[0].message({ type: "terminal.key-result", request_id: number(), result });
  const feedback = host.querySelector<HTMLElement>(".reader-send-feedback")!;
  const uncertain = () => !feedback.hidden && feedback.textContent!.includes("delivery could not be confirmed");
  return { ...page, advance, answer, arrived, number, sent, type, uncertain, feedback };
}

test("typing on a phone changes nothing around the terminal, and what is tapped meanwhile goes after the letters, once", async t => {
  const { arrived, answer, browser, host, page, sent, type } = await typist(t);
  page.updateTarget("Trial", "idle", "claude");
  const pass = passing(t);
  pass(600);
  named(host, "Keys").click();
  const before = host.outerHTML;
  type("ab");
  const typing = host.outerHTML === before;
  arrived(1);
  assert.equal(`${typing} ${host.outerHTML === before}`, "true true");
  host.querySelector<HTMLDialogElement>(".keys-sheet")!.close();
  pass(600);
  // A command is typing itself.
  host.querySelector<HTMLButtonElement>(".agent-command")!.click();
  const command = sent();
  assert.equal(/^ab\^\[200~\/\w+\^\[201~$/.test(command), true);
  named(host, "Enter").click();
  named(host, "Enter").click();
  assert.equal(`${sent() === command} ${named(host, "Enter").disabled}`, "true true");
  arrived(2);
  assert.equal(sent() === command, true);
  arrived(3);
  assert.equal(sent(), `${command}<enter>`);
  answer("accepted");
  assert.equal(named(host, "Enter").disabled, false);
  // Reader's message, sent while the last letters are on their way.
  type("c");
  named(host, "Reader").click();
  pass(600);
  named(host, "Msg, write a message").click();
  const editor = host.querySelector<HTMLTextAreaElement>("textarea")!;
  editor.value = "note";
  editor.dispatchEvent(new browser.Event("input", { bubbles: true }));
  host.querySelector<HTMLButtonElement>(".reader-send")!.click();
  assert.equal(`${sent() === `${command}<enter>c`} ${editor.value}`, "true note");
  arrived(5);
  assert.equal(sent(), `${command}<enter>c^[200~note^[201~\r`);
  arrived(6);
  assert.equal(editor.value, "");
});

for (const ending of ["silence", "closed"]) {
  test(`nothing goes out after typed letters that stay unconfirmed (${ending}), and a message and files stay`, async t => {
    const { advance, browser, feedback, host, number, sent, sockets, type, uncertain } = await typist(t);
    const end = () => { if (ending === "silence") advance(2_500); else sockets[0].close(); };
    const pass = passing(t);
    pass(600);
    let uploads = 0;
    (globalThis as Record<string, unknown>).fetch = async (path: string) => {
      if (path.startsWith("/api/terminal/files")) uploads++;
      return new Response(JSON.stringify({ message: "Sent.", result: "forwarded" }));
    };
    const dismiss = () => [...feedback.querySelectorAll("button")].find(button => button.textContent === "Dismiss")!.click();
    if (ending === "silence") {
      type("a");
      named(host, "Enter").click();
      end();
      assert.equal(`${uncertain()} ${sent()} ${named(host, "Enter").disabled}`, "true a true");
      sockets[0].message({ type: "terminal.input-forwarded", request_id: number() });
      assert.equal(sent(), "a");
      dismiss();
    }
    const before = sent();
    type("b");
    named(host, "Attach files").click();
    const picker = host.querySelector<HTMLInputElement>(".reader-file-input")!;
    Object.defineProperty(picker, "files", { configurable: true, value: [new File(["tiny"], "trial.txt")] });
    picker.dispatchEvent(new browser.Event("change"));
    await tick();
    pass(600);
    named(host, "Insert files").click();
    await tick();
    end();
    await tick();
    assert.equal(`${uncertain()} ${sent() === `${before}b`} ${uploads} ${host.querySelectorAll('[aria-label="Remove trial.txt"]').length}`, "true true 0 1");
  });
}

test("typing without a pause on a slow connection stays confirmed, and only silence for 2.5 s doesn't", async t => {
  const { advance, arrived, sent, type, uncertain } = await typist(t);
  // A letter every 100 ms, each confirmed 300 ms later, for 6 s.
  let early = false;
  for (let letter = 1; letter <= 60; letter++) {
    type("a");
    advance(100);
    if (letter > 3) arrived(letter - 3);
    early ||= uncertain();
  }
  assert.equal(`${early} ${sent().length}`, "false 60");
  // Nothing more is confirmed. Typing on doesn't put it off.
  for (let ms = 0; ms < 2_400; ms += 100) { type("b"); advance(100); }
  advance(99);
  early = uncertain();
  advance(1);
  assert.equal(`${early} ${uncertain()}`, "false true");
});

test("files and their message that wait for typed letters stay a draft when the person leaves, and never go out", async t => {
  const { arrived, browser, host, page, type } = await typist(t);
  const pass = passing(t);
  pass(600);
  let uploads = 0;
  (globalThis as Record<string, unknown>).fetch = async (path: string) => {
    if (path.startsWith("/api/terminal/files")) uploads++;
    return new Response(JSON.stringify({ message: "Sent.", result: "forwarded" }));
  };
  type("a");
  named(host, "Reader").click();
  pass(600);
  named(host, "Msg, write a message").click();
  const editor = host.querySelector<HTMLTextAreaElement>("textarea")!;
  editor.value = "note";
  editor.dispatchEvent(new browser.Event("input", { bubbles: true }));
  const picker = host.querySelector<HTMLInputElement>(".reader-file-input")!;
  Object.defineProperty(picker, "files", { configurable: true, value: [new File(["tiny"], "trial.txt")] });
  picker.dispatchEvent(new browser.Event("change"));
  await tick();
  host.querySelector<HTMLButtonElement>(".reader-send")!.click();
  await tick();
  const sending = host.textContent!.includes("Sending files");
  const draft = page.draft();
  assert.equal(`${sending} ${draft?.text} ${draft?.files.map((file: File) => file.name).join()}`, "true note trial.txt");
  arrived(1);
  page.destroy();
  await tick();
  assert.equal(uploads, 0);
});

test("a tapped key or command waits for the word that is being composed", async t => {
  const { answer, arrived, drawn, events, host, number, page, sent } = await typist(t);
  const pass = passing(t);
  page.updateTarget("Trial", "idle", "claude");
  drawn();
  pass(600);
  t.mock.method(BloodtermAdapter.prototype, "finishInput", () => events().onData("no"));
  named(host, "Enter").click();
  assert.equal(sent(), "no");
  arrived(1);
  assert.equal(sent(), "no<enter>");
  answer("accepted");
  host.querySelector<HTMLButtonElement>(".agent-command")!.click();
  assert.equal(`${sent()} ${number()}`, "no<enter>no^[200~/compact^[201~ 4");
});

test("while a key waits, no wheel report stays for after it, and a click does", async t => {
  const { answer, events, host, sent, type } = await typist(t);
  passing(t)(600);
  named(host, "Enter").click();
  const click = "\x1b[<0;3;3M\x1b[<0;3;3m";
  for (const data of ["\x1b[<65;3;3M", "\x1b[<80;3;3M", "\x1b[M`##", click]) events().onData(data);
  type("b");
  answer("accepted");
  assert.equal(sent(), `<enter>${click}b`.replaceAll("\x1b", "^"));
});

for (const [mobile, herdr] of [[true, "core"], [true, "tui"], [false, "core"], [false, "tui"]] as const) {
  test(`what is typed after a tapped key goes out behind it, once it arrived (${mobile ? "phone" : "desktop"}, ${herdr})`, async t => {
    const { answer, drawn, events, host, number, page, sent, sockets, type } = await typist(t, mobile, herdr);
    const pass = passing(t);
    page.updateTarget("Trial", "idle", "claude");
    drawn();
    pass(600);
    named(host, "Enter").click();
    const key = number();
    type("ab");
    host.querySelector<HTMLButtonElement>(".agent-command")!.click();
    events().onData("\x1b[I");
    type("c");
    // Other keys wait for the answer, as ever.
    named(host, "Esc").click();
    assert.equal(`${sent()} ${named(host, "Esc").disabled} ${host.querySelector<HTMLButtonElement>(".agent-command")!.disabled}`, "<enter> true false");
    answer("accepted");
    assert.equal(sent(), "<enter>ab^[200~/compact^[201~^[Ic");
    assert.equal(`${number() - key} ${named(host, "Esc").disabled}`, "5 false");
    type("d");
    assert.equal(sent().endsWith("cd"), true);
    // Someone who went to Reader meanwhile still typed it.
    if (!mobile) return;
    sockets[0].commands.length = 0;
    for (let id = key + 1; id <= key + 6; id++) sockets[0].message({ type: "terminal.input-forwarded", request_id: id });
    named(host, "Enter").click();
    type("e");
    named(host, "Reader").click();
    answer("accepted");
    assert.equal(sent(), "<enter>e");
  });
}

for (const failure of ["not_sent", "refused", "unknown", "silence", "closed"]) {
  test(`what is typed after a key that fails (${failure}) never goes out, and the sheet says so`, async t => {
    const { advance, answer, events, host, sent, sockets, type } = await typist(t);
    const pass = passing(t);
    pass(600);
    const said = () => host.querySelector(".keys-feedback")!.textContent!;
    const lost = " What you typed after it was not sent.";
    const fail = () => { if (failure === "silence") advance(6_000); else if (failure === "closed") sockets[0].close(); else answer(failure); };
    if (failure !== "closed") {
      // Nobody typed the terminal's own word.
      named(host, "Enter").click();
      events().onData("\x1b[O");
      fail();
      assert.equal(`${sent()} ${said().length > 0} ${said().includes(lost)}`, "<enter> true false");
      Array.from(host.querySelectorAll<HTMLButtonElement>(".keys-sheet button")).find(button => button.textContent === "Dismiss" && !button.hidden)?.click();
      host.querySelector<HTMLDialogElement>(".keys-sheet")!.close();
      pass(600);
      sockets[0].commands.length = 0;
    }
    named(host, "Enter").click();
    type("ab");
    fail();
    assert.equal(`${sent()} ${said().endsWith(lost)}`, "<enter> true");
    if (failure !== "closed") answer("accepted");
    assert.equal(sent(), "<enter>");
  });
}

test("a key that waits for letters keeps what is typed after it, and drops it when they stay unconfirmed", async t => {
  const { advance, answer, arrived, feedback, host, sent, type } = await typist(t);
  passing(t)(600);
  type("a");
  named(host, "Enter").click();
  type("b");
  assert.equal(sent(), "a");
  arrived(1);
  assert.equal(sent(), "a<enter>");
  answer("accepted");
  assert.equal(sent(), "a<enter>b");
  named(host, "Enter").click();
  type("c");
  advance(2_500);
  assert.equal(`${sent()} ${feedback.textContent!.includes("before sending it again. What you typed after it was not sent.")}`, "a<enter>b true");
});

test("while a key waits, the terminal still takes typing, and a finger on a key leaves the focus in it", async t => {
  const { browser, drawn, host, page, sent, type } = await typist(t);
  const pass = passing(t);
  page.updateTarget("Trial", "idle", "claude");
  drawn();
  pass(600);
  const calls = (BloodtermAdapter.prototype.setInputEnabled as unknown as { mock: { calls: Array<{ arguments: [boolean] }> } }).mock.calls;
  named(host, "Enter").click();
  type("a");
  assert.equal(`${sent()} ${calls.at(-1)!.arguments[0]}`, "<enter> true");
  const input = browser.document.createElement("textarea");
  host.querySelector(".terminal-full-mount")!.append(input as unknown as Node);
  // Whether the button would take the focus from the input.
  const takes = (button: Element, pointerType: string) => {
    input.focus();
    button.dispatchEvent(new browser.PointerEvent("pointerdown", { bubbles: true, pointerType }) as unknown as Event);
    return button.dispatchEvent(new browser.MouseEvent("mousedown", { bubbles: true, cancelable: true }) as unknown as Event);
  };
  const buttons = [named(host, "Esc"), host.querySelector(".agent-command")!, named(host, "Keys")];
  assert.equal(buttons.map(button => `${takes(button, "touch")} ${takes(button, "mouse")}`).join(), "false true,false true,true true");
  // Esc is off while Enter waits, and a browser gives it no mousedown.
  assert.equal([named(host, "Esc"), named(host, "Keys")].map(button =>
    `${button.disabled} ${button.dispatchEvent(new browser.Event("touchend", { bubbles: true, cancelable: true }) as unknown as Event)}`).join(), "true false,false true");
});

for (const reader of [true, false]) {
  for (const [choice, kind] of [["Choose photos", "photo"], ["Choose files", "file"]]) {
    test(`the first tap on ${choice} in the ${reader ? "Reader" : "phone's full terminal"} opens the chooser, and the rest of a double tap presses nothing`, async t => {
      const pass = passing(t);
      const { drawn, host, sockets } = pageBrowser(t, true, undefined, "core");
      await tick(); sockets[0].frame();
      if (!reader) named(host, "Full terminal").click();
      drawn();
      pass(600);
      // A browser opens the chooser for a click on the input that nothing cancels.
      const opened: string[] = [];
      for (const one of ["photo", "file"]) {
        host.querySelector(`.reader-${one}-input`)!.addEventListener("click", event => opened.push(`${one} ${event.defaultPrevented}`));
      }
      named(host, reader ? "Msg, write a message" : "Attach files").click();
      if (reader) named(host, "Add files").click();
      drawn();
      pass(600);
      named(host, choice).click();
      assert.equal(opened.join(), `${kind} false`);
      assert.equal(host.querySelector<HTMLElement>(".reader-file-menu")!.hidden, true);
      for (const ms of [80, 220, 250]) {
        pass(ms);
        for (const under of ["Enter", "Esc", "Keys", "Release", "Add files", choice]) named(host, under).click();
        assert.equal(`${opened.length} ${sockets[0].commands.filter(command => command.type === "terminal.send-key").length} ${host.querySelector<HTMLDialogElement>(".keys-sheet")!.open} ${host.querySelector<HTMLElement>(".reader-file-menu")!.hidden} ${sockets.length}`, "1 0 false true 1", `${ms} ms later`);
      }
      pass(50);
      named(host, "Add files").click();
      pass(600);
      named(host, choice).click();
      assert.equal(opened.join(), `${kind} false,${kind} false`);
    });
  }
}

test("a tap just after a header button came presses nothing on those it moved, and elsewhere works at once", async t => {
  const pass = passing(t);
  const went: string[] = [];
  const { drawn, host, page, sockets } = pageBrowser(t, false, undefined, "core",
    { onFilteredTickets() {}, onHome: () => went.push("home"), onNotifications: () => went.push("settings"), onShared: () => went.push("shared") });
  await tick(); sockets[0].frame();
  drawn();
  pass(600);
  page.setTickets([{ filter: { space: "1" }, own: "Tickets for this space" }]);
  const tap = () => { for (const name of ["Home", "Shared files from this terminal", "Settings"]) named(host, name).click(); };
  tap();
  assert.equal(went.join(), "home");
  named(host, "Enter").click();
  assert.equal(sockets[0].commands.filter(command => command.type === "terminal.send-key").length, 1);
  pass(600);
  tap();
  assert.equal(went.join(), "home,home,shared,settings");
  // The notices stay where they are as the agent row comes.
  page.setShared([]);
  page.setShared([sharedHere]);
  page.updateTarget("Trial", "idle", "claude");
  named(host, "Show files").click();
  assert.equal(went.join(), "home,home,shared,settings,shared");
});

test("a drag in the desktop terminal goes on while the agent row comes, and one begun just after does not", async t => {
  const pass = passing(t);
  const { browser, drawn, host, page, sockets } = pageBrowser(t, false, undefined, "core");
  await tick(); sockets[0].frame();
  drawn();
  pass(600);
  const screen = browser.document.createElement("div") as unknown as HTMLElement;
  host.querySelector(".terminal-full-mount")!.append(screen);
  const got: string[] = [];
  for (const type of ["mousemove", "mousedown"]) screen.addEventListener(type, () => got.push(type));
  const mouse = (type: string, buttons: number) => screen.dispatchEvent(new browser.MouseEvent(type, { bubbles: true, buttons, cancelable: true }) as never);
  mouse("mousedown", 1);
  page.updateTarget("Trial", "idle", "claude");
  mouse("mousemove", 1);
  assert.equal(got.join(), "mousedown,mousemove");
  mouse("mousemove", 0);
  mouse("mousedown", 1);
  mouse("mousemove", 1);
  assert.equal(got.join(), "mousedown,mousemove");
});

test("an agent command fills an empty Message, leaves a draft alone, and is never sent", async t => {
  const pass = passing(t);
  const { host, browser, page, sockets } = pageBrowser(t, true);
  await tick(); sockets[0].frame();
  page.updateTarget("Trial", "idle", "codex");
  pass(600);
  const editor = host.querySelector<HTMLTextAreaElement>("textarea")!;
  const composer = host.querySelector<HTMLElement>(".reader-composer")!;
  const notice = () => host.querySelector(".reader-draft-notice")!.textContent;
  const command = (index: number) => host.querySelectorAll<HTMLButtonElement>(".agent-command")[index];
  command(0).click();
  assert.equal(`${composer.hidden} ${editor.value} ${editor.selectionStart} [${notice()}]`, "false /compact 8 []");
  command(1).click();
  assert.equal(`${editor.value} [${notice()}]`, "/compact [Send or clear your message first.]");
  editor.value = ""; editor.dispatchEvent(new browser.Event("input"));
  assert.equal(notice(), "");
  const picker = host.querySelector<HTMLInputElement>(".reader-file-input")!;
  Object.defineProperty(picker, "files", { value: [new browser.File(["bytes"], "unsent.txt")] });
  picker.dispatchEvent(new browser.Event("change"));
  command(1).click();
  assert.equal(`[${editor.value}] [${notice()}] ${host.querySelectorAll('[aria-label="Remove unsent.txt"]').length}`, "[] [Send or clear your message first.] 1");
  host.querySelector<HTMLButtonElement>('[aria-label="Remove unsent.txt"]')!.click();
  assert.equal(notice(), "");
  // Observing keeps Message, so a command still fills it; keys need control.
  host.querySelector<HTMLButtonElement>(".terminal-control-action")!.click();
  await tick(); sockets[1].frame();
  const key = host.querySelector<HTMLButtonElement>(".terminal-agent-bar button")!;
  assert.equal(`${key.disabled} ${command(1).disabled}`, "true false");
  command(1).click();
  assert.equal(editor.value, "/model");
  // In the full terminal a command is typed, which needs control.
  host.querySelector<HTMLButtonElement>(".terminal-view-toggle")!.click();
  assert.equal(command(1).disabled, true);
  assert.equal(sockets.flatMap(socket => socket.commands).filter(sent => String(sent.type).includes("input") || sent.type === "terminal.send-key").length, 0);
});

for (const mobile of [true, false]) {
  test(`an agent command is typed without Enter in the ${mobile ? "phone's full" : "desktop"} terminal`, async t => {
    const pass = passing(t);
    const { host, page, sockets } = pageBrowser(t, mobile);
    await tick(); sockets[0].frame();
    page.updateTarget("Trial", "idle", "claude");
    pass(600);
    if (mobile) {
      host.querySelector<HTMLTextAreaElement>("textarea")!.value = "draft";
      host.querySelector<HTMLButtonElement>(".terminal-view-toggle")!.click();
    }
    host.querySelector<HTMLButtonElement>(".agent-command")!.click();
    assert.equal(JSON.stringify(sockets[0].commands.filter(command => command.type !== "terminal.resize")),
      JSON.stringify([{ type: "terminal.input", text: "\x1b[200~/compact\x1b[201~", request_id: 1 }]));
    if (mobile) assert.equal(host.querySelector<HTMLTextAreaElement>("textarea")!.value, "draft");
  });
}

test("Tickets opens the tickets of the terminal's space, and shows only when it has one", async t => {
  const opened: unknown[] = [];
  const { host, page } = pageBrowser(t, true, undefined, "tui", {
    onFilteredTickets: (filter: unknown) => opened.push(filter), onNewTicket: () => opened.push("new ticket"), onShared() {},
  });
  await tick();
  const menu = host.querySelector<HTMLElement>(".terminal-tickets")!;
  assert.equal(menu.hidden, true);
  const items = [{ filter: { space: "1" }, own: "Tickets for this workspace" }, { filter: { project: "a" }, own: "Tickets in", project: "<b>Game</b>" }];
  page.setTickets(items);
  assert.equal(menu.hidden, false);
  const popover = menu.querySelector<HTMLElement>(".workspace-menu-popover")!;
  const trigger = menu.querySelector<HTMLButtonElement>("button")!;
  assert.equal(popover.hidden, true);
  trigger.click();
  assert.equal(popover.hidden, false);
  assert.deepEqual([...popover.querySelectorAll("button")].map((item) => item.textContent), ["New ticket", "Tickets for this workspace", "Tickets in <b>Game</b>"]);
  popover.querySelectorAll("button")[2]!.click();
  assert.equal(popover.hidden, true);
  trigger.click();
  popover.querySelectorAll("button")[0]!.click();
  assert.equal(popover.hidden, true);
  assert.deepEqual(opened, [{ project: "a" }, "new ticket"]);
  page.setTickets(undefined);
  assert.equal(menu.hidden, true);
});

test("More opens the header's other buttons in a strip, and an outside tap, Escape or a choice closes it", async t => {
  const pass = passing(t);
  const did: string[] = [];
  const { host, browser, page } = pageBrowser(t, true, undefined, "tui", {
    onFilteredTickets: () => did.push("tickets"), onNotifications: () => did.push("settings"), onShared: () => did.push("shared"),
  });
  await tick();
  page.setTickets([{ filter: { space: "1" }, own: "Tickets for this workspace" }]);
  const more = host.querySelector<HTMLButtonElement>(".terminal-more")!;
  const strip = host.querySelector<HTMLElement>(`#${more.getAttribute("aria-controls")}`)!;
  const named = (name: string) => strip.querySelector<HTMLButtonElement>(`button[aria-label="${name}"]`)!;
  // choose opens the strip and at once takes the button that name is on.
  const choose = (name: string) => { pass(600); more.click(); named(name).click(); };
  const open = () => more.getAttribute("aria-expanded") === "true";
  const focused = () => browser.document.activeElement?.className;
  const press = (target: unknown) => (target as { dispatchEvent(event: unknown): void }).dispatchEvent(new browser.Event("pointerdown", { bubbles: true }));
  const escape = () => browser.document.body.dispatchEvent(new browser.KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
  assert.equal(Array.from(host.querySelector(".terminal-header")!.children, (child) => child.className).join("|"), "terminal-home|terminal-title|terminal-search|terminal-more|terminal-header-strip");
  assert.equal(Array.from(strip.querySelectorAll(":scope > button, .terminal-tickets-button"), (node) => node.getAttribute("aria-label")).join("|"),
    "Tickets|Shared files from this terminal|Full terminal|Settings");

  assert.equal(open(), false);
  more.click();
  assert.equal(open(), true);
  press(strip);
  assert.equal(open(), true);
  press(host.querySelector(".terminal-production-surface"));
  assert.equal(open(), false);
  more.click(); more.click();
  assert.equal(open(), false);
  more.click(); escape();
  assert.equal(`${open()} ${focused()}`, "false terminal-more");

  choose("Settings");
  assert.equal(`${open()} ${focused()}`, "false terminal-more");
  choose("Shared files from this terminal");
  choose("Full terminal");
  assert.equal(`${open()} ${named("Reader") !== null}`, "false true");
  assert.equal(did.join("|"), "settings|shared");

  // Tickets leaves its own menu in the strip's place.
  const popover = strip.querySelector<HTMLElement>(".workspace-menu-popover")!;
  choose("Tickets");
  assert.equal(`${open()} ${popover.hidden}`, "false false");
  escape();
  assert.equal(`${popover.hidden} ${focused()}`, "true terminal-more");
  choose("Tickets"); press(host);
  assert.equal(popover.hidden, true);
  choose("Tickets"); pass(600); popover.querySelectorAll("button")[1]!.click();
  assert.equal(`${popover.hidden} ${did.at(-1)}`, "true tickets");
});

test("the rest of a double tap in the header strip presses nothing in the Tickets menu that just came there", async t => {
  const pass = passing(t);
  const did: string[] = [];
  const { host, page } = pageBrowser(t, true, undefined, "core", {
    onFilteredTickets: () => did.push("tickets"), onNewTicket: () => did.push("new ticket"), onNotifications: () => did.push("settings"),
  });
  await tick();
  const items = (...own: string[]) => own.map((name) => ({ filter: { space: "1" }, own: name }));
  page.setTickets(items("Tickets for this space"));
  const popover = host.querySelector<HTMLElement>(".terminal-tickets .workspace-menu-popover")!;
  const open = () => `${named(host, "More").getAttribute("aria-expanded")} ${!popover.hidden} ${did.join()}`;
  // early taps name within the guard's time, and then just after it.
  const early = (name: string, stays: string) => {
    for (const ms of [0, 80, 220]) {
      pass(ms);
      named(host, name).click();
      assert.equal(open(), stays, `${name}, ${ms} ms more`);
    }
    pass(300);
    named(host, name).click();
  };
  // The strip works at once, and a double tap on More only closes it again.
  named(host, "More").click();
  named(host, "More").click();
  assert.equal(open(), "false false ");
  pass(600);
  named(host, "More").click();
  named(host, "Settings").click();
  assert.equal(open(), "false false settings");
  pass(600);
  named(host, "More").click();
  named(host, "Tickets").click();
  early("New ticket", "false true settings");
  assert.equal(open(), "false false settings,new ticket");
  // Other items came while the menu was open.
  named(host, "More").click();
  pass(600);
  named(host, "Tickets").click();
  pass(600);
  page.setTickets(items("Assigned to this agent", "Tickets for this space"));
  early("Assigned to this agent", "false true settings,new ticket");
  assert.equal(open(), "false false settings,new ticket,tickets");
});

test("the rest of a double tap on a choice in the header strip doesn't close the sheet it opens", async t => {
  const pass = passing(t);
  let closed = 0;
  const { browser, host, page } = pageBrowser(t, true, undefined, "core", { onFilteredTickets() {}, onNewTicket: () => sheet(), onNotifications: () => sheet() });
  const sheet = () => openSheet(browser.document.body, "A sheet", [], () => { closed += 1; }, null);
  await tick();
  page.setTickets([{ filter: { space: "1" }, own: "Tickets for this space" }]);
  // A tap beside the sheet closes it.
  const beside = () => (browser.document.querySelector(".shared-sheet") as unknown as HTMLElement).click();
  for (const path of [["Settings"], ["Tickets", "New ticket"]]) {
    closed = 0;
    pass(600);
    named(host, "More").click();
    for (const name of path) {
      pass(600);
      named(host, name).click();
    }
    for (const ms of [80, 220]) {
      pass(ms);
      beside();
    }
    assert.equal(closed, 0, path.join());
    pass(300);
    beside();
    assert.equal(closed, 1, path.join());
  }
});

test("the Tickets menu on a desktop, which opens below its button, works at once", async t => {
  const did: string[] = [];
  const { host, page } = pageBrowser(t, false, undefined, "core", { onFilteredTickets() {}, onNewTicket: () => did.push("new ticket") });
  await tick();
  page.setTickets([{ filter: { space: "1" }, own: "Tickets for this space" }]);
  named(host, "Tickets").click();
  named(host, "New ticket").click();
  assert.equal(did.join(), "new ticket");
});

test("More says when Shared files behind it has new ones", async t => {
  const { host, page } = pageBrowser(t, true, undefined, "tui", { onShared() {} });
  await tick();
  const more = host.querySelector<HTMLButtonElement>(".terminal-more")!;
  const said = () => `${more.getAttribute("aria-label")} ${more.querySelector<HTMLElement>(".terminal-more-dot")!.hidden}`;
  const file = (id: string, seen: boolean, paneID = "trial:p1") => ({
    id, kind: "text", name: `${id}.txt`, seen, shared_at: 1, size: 1, tag: "TXT",
    from: { herdr: "tui", place: "trial", source: "s", current: { pane_id: paneID, terminal_id: "term-trial" } },
  });
  assert.equal(said(), "More true");
  page.setShared([file("a", false), file("b", true), file("c", false, "trial:p2")]);
  assert.equal(said(), "More, 1 new shared file false");
  page.setShared([file("a", false), file("b", false)]);
  assert.equal(said(), "More, 2 new shared files false");
  page.setShared([file("a", true)]);
  assert.equal(said(), "More true");
});
