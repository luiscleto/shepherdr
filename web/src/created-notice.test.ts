import assert from "node:assert/strict";
import test from "node:test";

import { Window } from "happy-dom";

import { CreatedNotice } from "./created-notice.ts";

test("the notice of a new ticket goes by itself, but not from under the keyboard or a late tap", (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const window = new Window();
  Object.assign(window, { clearTimeout, setTimeout: (run: () => void, delay: number) => setTimeout(run, delay) });
  t.after(() => window.close());
  const opened: number[] = [];
  const notice = new CreatedNotice(window.document.body as unknown as HTMLElement, (number) => opened.push(number));
  const element = window.document.querySelector(".created-notice")!;
  const open = element.querySelector("button")!;
  const now = () => element.className.replace("created-notice", "").trim();
  assert.equal(now(), "gone");
  notice.show(7);
  t.mock.timers.tick(9_999);
  assert.deepEqual([now(), element.textContent], ["", "Ticket #7 createdOpen"]);
  // A newer one starts again.
  notice.show(8);
  t.mock.timers.tick(9_999);
  assert.equal(now(), "");
  open.focus();
  t.mock.timers.tick(1);
  assert.equal(now(), "");
  open.blur();
  t.mock.timers.tick(10_000);
  assert.equal(now(), "leaving");
  open.click();
  assert.deepEqual([opened, now()], [[8], "gone"]);
  notice.show(9);
  t.mock.timers.tick(10_000);
  t.mock.timers.tick(600);
  assert.deepEqual([now(), element.querySelector("span")!.textContent], ["gone", ""]);
});
