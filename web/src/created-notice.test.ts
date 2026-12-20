import assert from "node:assert/strict";
import test from "node:test";

import { Window } from "happy-dom";

import { CreatedNotice } from "./created-notice.ts";

test("the notice of a new ticket goes by itself, but not from under the keyboard or a late tap", (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const window = new Window();
  let passed = 0;
  const started = Date.now();
  t.mock.method(Date, "now", () => started + passed);
  const tick = (delay: number) => {
    passed += delay;
    t.mock.timers.tick(delay);
  };
  Object.assign(window, { clearTimeout, setTimeout: (run: () => void, delay: number) => setTimeout(run, delay) });
  t.after(() => window.close());
  const opened: number[] = [];
  const notice = new CreatedNotice(window.document.body as unknown as HTMLElement, (number) => opened.push(number));
  const element = window.document.querySelector(".created-notice")!;
  const [open, dismiss] = Array.from(element.querySelectorAll("button")) as unknown as [HTMLButtonElement, HTMLButtonElement];
  const now = () => element.className.replace("created-notice", "").trim();
  assert.equal(now(), "gone");
  notice.show(7);
  assert.deepEqual([open.getAttribute("aria-label"), dismiss.getAttribute("aria-label")], ["Open ticket #7", "Dismiss"]);
  // A tap meant for what it now covers presses nothing on it.
  tick(599);
  open.click();
  dismiss.click();
  assert.deepEqual([opened, now()], [[], ""]);
  // Pressing a button would also give it the focus.
  const press = () => !open.dispatchEvent(new window.MouseEvent("mousedown", { bubbles: true, cancelable: true }) as unknown as Event);
  assert.equal(press(), true);
  tick(1);
  assert.equal(press(), false);
  dismiss.click();
  assert.equal(now(), "leaving");
  // Nor does the rest of a double tap on Dismiss press what is under it.
  tick(599);
  assert.equal(now(), "leaving");
  tick(1);
  assert.equal(now(), "gone");
  notice.show(7);
  tick(9_999);
  assert.deepEqual([now(), element.textContent], ["", "Ticket #7 createdOpen"]);
  // A newer one starts again.
  notice.show(8);
  tick(9_999);
  assert.equal(now(), "");
  open.focus();
  tick(1);
  assert.equal(now(), "");
  open.blur();
  tick(10_000);
  assert.equal(now(), "leaving");
  open.click();
  assert.deepEqual([opened, now()], [[8], "gone"]);
  notice.show(9);
  tick(10_000);
  tick(600);
  assert.deepEqual([now(), element.querySelector("span")!.textContent], ["gone", ""]);
});
