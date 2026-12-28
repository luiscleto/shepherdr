import assert from "node:assert/strict";
import test from "node:test";

import { Window } from "happy-dom";

import { readTerminalScreenReader, saveTerminalScreenReader } from "./terminal/screen-reader";

test("the screen-reader choice is off at first and stored in this browser only", () => {
  const first = new Window().localStorage;
  const other = new Window().localStorage;
  assert.equal(readTerminalScreenReader(() => first), false);
  saveTerminalScreenReader(true, () => first);
  assert.equal(readTerminalScreenReader(() => first), true);
  assert.equal(readTerminalScreenReader(() => other), false);
  saveTerminalScreenReader(false, () => first);
  assert.equal(readTerminalScreenReader(() => first), false);
});

test("without storage the choice still applies for this visit, and a later stored choice replaces it", () => {
  const broken = (): Storage => { throw new Error("blocked"); };
  assert.equal(readTerminalScreenReader(broken), false);
  saveTerminalScreenReader(true, broken);
  assert.equal(readTerminalScreenReader(broken), true);
  const working = new Window().localStorage;
  saveTerminalScreenReader(false, () => working);
  assert.equal(readTerminalScreenReader(() => working), false);
});
