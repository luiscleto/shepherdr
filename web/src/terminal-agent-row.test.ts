import assert from "node:assert/strict";
import test from "node:test";
import { Window } from "happy-dom";
import agentShortcuts from "./terminal/agent-shortcuts.json";
import { isCommand, keyPurpose, knownAgent, readAgentRow, restoreAgentRow, rowKeyLabel, saveAgentRow, validCommand } from "./terminal/agent-rows";
import { coreCanSend, readShortcuts, validateKey } from "./terminal/keys";
import { KeysSheet } from "./terminal/keys-sheet";

const storageKey = "shepherdr.terminal.agent-shortcuts";

function browserGlobals(t: test.TestContext): Window {
  const browser = new Window({ url: "http://localhost" });
  const originalWindow = globalThis.window, originalDocument = globalThis.document;
  globalThis.window = browser as unknown as Window & typeof globalThis;
  globalThis.document = browser.document as unknown as Document;
  t.after(() => { globalThis.window = originalWindow; globalThis.document = originalDocument; browser.close(); });
  return browser;
}

const shown = (agent: string) => readAgentRow(knownAgent(agent)!).map(item => isCommand(item) ? item.command : rowKeyLabel(item)).join(" | ");

// WCAG contrast of two #rrggbb colors.
function contrast(left: number[], right: number[]): number {
  const light = (color: number[]) => color.map(value => value / 255)
    .map(value => value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4)
    .reduce((sum, value, index) => sum + value * [0.2126, 0.7152, 0.0722][index], 0);
  const [high, low] = [light(left), light(right)].sort((a, b) => b - a);
  return (high + 0.05) / (low + 0.05);
}
const rgb = (color: string) => [1, 3, 5].map(index => parseInt(color.slice(index, index + 2), 16));

test("every shipped shortcut is valid, sourced, sendable on Herdr Core and readable on its tint", () => {
  const defaults: string[] = [];
  for (const [key, entry] of Object.entries(agentShortcuts) as Array<[string, { accent?: string; row?: Array<Record<string, unknown>>; sources?: string[]; version?: string }]>) {
    const agent = knownAgent(key)!;
    if (!entry.row) { assert.equal(agent.defaults.length, 0, key); continue; }
    defaults.push(key);
    assert.equal(Boolean(entry.version) && entry.sources!.length > 0 && entry.sources!.every(source => source.startsWith("https://")), true, key);
    for (const item of entry.row) {
      const { does, ...rest } = item;
      const good = typeof item.command === "string"
        ? validCommand(item.command) && does === undefined
        : typeof does === "string" && validateKey(rest) !== undefined && coreCanSend(validateKey(rest)!);
      assert.equal(good, true, `${key} ${JSON.stringify(item)}`);
    }
    // Shift+Enter can arrive as plain Enter, which would send the message.
    assert.equal(`${rowKeyLabel(entry.row[0] as never)}, ${entry.row[0].does}`, key === "omp" ? "Alt + Enter, new line" : "Ctrl + J, new line");
    const tint = rgb(entry.accent!).map((value, index) => value * 0.22 + rgb("#f7f3f1")[index] * 0.78);
    assert.equal(contrast(rgb("#57504b"), tint) >= 4.5, true, key);
  }
  assert.equal(defaults.join(" "), "claude codex gemini antigravity grok omp opencode");
});

test("labels write letters as keyboards do and never hide a Shift", () => {
  assert.equal([{ base: "o", ctrl: true }, { base: "O", ctrl: true }, { base: "p", alt: true }, { base: "a" }, { base: "]", ctrl: true }].map(rowKeyLabel).join(", "),
    "Ctrl + O, Ctrl + Shift + O, Alt + P, a, Ctrl + ]");
  assert.equal(`${keyPurpose("claude", { base: "tab", shift: true })} ${keyPurpose("codex", { shift: true, base: "tab" })} ${keyPurpose("claude", { base: "f1" })}`, "mode plan undefined");
  assert.equal(`${rowKeyLabel({ base: "enter", ctrl: true })} ${keyPurpose("claude", { ctrl: true, base: "return" })} ${keyPurpose("claude", { base: "enter" })}`, "Ctrl + Enter send now undefined");
});

test("only edited agents are stored, invalid stored items are dropped, and unedited rows follow the defaults", t => {
  const browser = browserGlobals(t);
  const claude = knownAgent("claude")!, codex = knownAgent("codex")!;
  const defaults = shown("claude");
  assert.equal(defaults, "Ctrl + J | Shift + Tab | Ctrl + Enter | ← | → | Tab | Ctrl + O | Ctrl + B | Alt + P | /compact | /context | /usage | /rewind | /resume | /clear");
  // A row the person edited before a default was added keeps their list exactly.
  browser.localStorage.setItem(storageKey, JSON.stringify({ claude: [{ base: "tab", shift: true }, { base: "left" }, { command: "/compact" }] }));
  assert.equal(shown("claude"), "Shift + Tab | ← | /compact");
  browser.localStorage.removeItem(storageKey);
  saveAgentRow(claude, [{ base: "tab" }, { command: "/plan now" }]);
  assert.equal(browser.localStorage.getItem(storageKey), '{"claude":[{"base":"tab"},{"command":"/plan now"}]}');
  saveAgentRow(codex, []);
  assert.equal(`${shown("claude")} / ${shown("codex")}`, "Tab | /plan now / ");
  restoreAgentRow(claude);
  assert.equal(`${browser.localStorage.getItem(storageKey)} ${shown("claude") === defaults}`, '{"codex":[]} true');

  const long = "/" + "a".repeat(199);
  browser.localStorage.setItem(storageKey, JSON.stringify({
    claude: [{ base: "f13" }, { command: "rm -rf" }, { command: "/a\nb" }, { command: "/a\u001b[0m" }, { command: "/\u202eevil" }, { command: `${long}a` }, { command: "/x", base: "tab" },
      null, 3, { base: "tab", does: "lies" }, { command: long }, { base: "esc" }],
    codex: "not a list", nobody: [{ command: "/x" }], constructor: [{ command: "/x" }],
  }));
  assert.equal(shown("claude") === `${long} | Esc`, true);
  assert.equal(shown("codex").startsWith("Ctrl + J | Shift + ←"), true);
  assert.equal(["nobody", "constructor", "__proto__", "Claude", undefined].every(key => knownAgent(key) === undefined), true);
  for (const broken of ["{", "[]", "null", "7"]) {
    browser.localStorage.setItem(storageKey, broken);
    restoreAgentRow(claude);
    assert.equal(shown("claude") === defaults, true, broken);
  }

  const write = t.mock.method(browser.localStorage, "setItem", () => { throw new Error("quota exceeded"); });
  saveAgentRow(claude, [{ command: "/compact" }]);
  assert.equal(shown("claude"), "/compact");
  write.mock.restore();
  restoreAgentRow(claude);
  assert.equal(shown("claude") === defaults, true);
});

test("Pin to and Edit shortcuts change only the chosen row, and nothing is sent", t => {
  const browser = browserGlobals(t);
  let sends = 0, changes = 0;
  const sheet = new KeysSheet(document.body, { send: () => { sends++; return true; }, changed() {}, agentChanged: () => { changes++; }, dismiss() {} });
  const dialog = document.querySelector("dialog")!;
  const button = (text: string) => Array.from(dialog.querySelectorAll("button")).find(candidate => candidate.textContent === text && !candidate.closest("[hidden]"));
  const click = (text: string) => button(text)!.click();
  const labeled = (label: string) => dialog.querySelector<HTMLButtonElement>(`[aria-label="${label}"]`)!.click();
  const pressed = () => Array.from(dialog.querySelectorAll('.keys-row-choice [aria-pressed="true"]')).filter(row => !row.closest("[hidden]")).map(row => row.textContent).join(",");
  const common = JSON.stringify(readShortcuts());

  sheet.open();
  assert.equal(`${pressed()}|${button("Common row") === undefined}`, "|true");
  dialog.close();
  sheet.setAgent(knownAgent("claude"));
  sheet.open();
  assert.equal(pressed(), "Common row");
  click("Claude Code row"); click("F keys"); click("F5"); click("Pin shortcut");
  assert.equal(shown("claude").endsWith("/clear | F5"), true);
  assert.equal(JSON.stringify(readShortcuts()), common);

  click("Edit shortcuts");
  assert.equal(pressed(), "Claude Code row");
  labeled("Remove Left arrow"); labeled("Move F5 earlier"); labeled("Move Shift + Tab later");
  assert.equal(shown("claude"), "Ctrl + J | Ctrl + Enter | Shift + Tab | → | Tab | Ctrl + O | Ctrl + B | Alt + P | /compact | /context | /usage | /rewind | /resume | F5 | /clear");
  labeled("Edit F5");
  assert.equal(pressed(), "");
  click("F6"); click("Save shortcut");
  assert.equal(dialog.querySelector('[aria-label="Edit Shift + Tab, mode"] small')!.textContent, "mode");
  click("Add command");
  const type = (value: string) => {
    const input = dialog.querySelector("input")!;
    input.value = value;
    input.dispatchEvent(new browser.Event("input") as unknown as Event);
    return dialog.querySelector<HTMLButtonElement>('[type="submit"]')!.disabled;
  };
  assert.equal(["", "compact", "/" + "a".repeat(200), "/plan "].map(type).join(), "true,true,true,false");
  dialog.querySelector("form")!.dispatchEvent(new browser.Event("submit", { cancelable: true }) as unknown as Event);
  labeled("Edit /compact");
  assert.equal(dialog.querySelector("input")!.value, "/compact");
  click("Cancel");
  assert.equal(shown("claude").endsWith("F6 | /clear | /plan"), true);

  // The agent exits with the sheet open: it keeps its row until it closes.
  sheet.setAgent(undefined);
  labeled("Remove /plan");
  assert.equal(shown("claude").endsWith("F6 | /clear"), true);
  click("Common row");
  assert.equal(button("Add command") === undefined, true);
  labeled("Remove Esc");
  assert.equal(readShortcuts().length, 4);
  click("Restore defaults");
  assert.equal(JSON.stringify(readShortcuts()), common);
  assert.equal(shown("claude").endsWith("F6 | /clear"), true);
  click("Claude Code row"); click("Restore defaults");
  assert.equal(shown("claude").startsWith("Ctrl + J | Shift + Tab | Ctrl + Enter | ←"), true);
  dialog.close(); sheet.open();
  assert.equal(pressed(), "");

  // An agent without shortcuts of its own can be pinned to; it has none to restore.
  dialog.close(); sheet.setAgent(knownAgent("pi")); sheet.open();
  click("Pi row"); click("Pin shortcut"); click("Edit shortcuts");
  assert.equal(`${shown("pi")} ${button("Restore defaults") === undefined}`, "F6 true");
  assert.equal(sends, 0);
  assert.equal(changes > 0, true);
  sheet.destroy();
});
