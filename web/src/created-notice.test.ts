import assert from "node:assert/strict";
import test from "node:test";

import { Window } from "happy-dom";

import { CreatedNotice } from "./created-notice.ts";
import type { SharedFrom } from "./shared-model.ts";
import type { TicketDelivery, TicketSummary } from "./tickets-model.ts";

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

test("the notice then says how telling the agent went, waits for that, and takes no tap meant for what it was", (t) => {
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
  const now = () => [element.className.replace("created-notice", "").trim(), element.querySelector("span")!.textContent];
  const to: SharedFrom = { agent: "claude-code", herdr: "core", place: "lantern", source: "s1", tab: "art" };
  const told = (delivery?: TicketDelivery, number = 7) => notice.update([{ number, ...(delivery ? { delivery } : {}) } as TicketSummary], new Map());
  notice.show(7);
  told({ result: "sending", to });
  // Sending can take longer than the notice stays, and another ticket's result isn't its own.
  tick(14_000);
  told({ result: "sent", to }, 6);
  told({ result: "sending", to });
  tick(10_000);
  assert.deepEqual(now(), ["", "Ticket #7 created"]);
  told({ result: "sent", to });
  assert.deepEqual([now(), element.querySelector("strong")?.textContent, window.document.activeElement === window.document.body], [["", "Ticket #7 created and sent to lantern / art"], "lantern / art", true]);
  tick(599);
  open.click();
  dismiss.click();
  assert.deepEqual([opened, now()[0]], [[], ""]);
  // The list comes again for other reasons, which is no change.
  told({ result: "sent", to });
  tick(1);
  open.click();
  assert.deepEqual(opened, [7]);
  for (const [delivery, text] of [
    [{ result: "not_sent", to, why: "blocked" }, "Ticket #7 created. Not sent: its agent was blocked"],
    [{ result: "not_sent", why: "closed" }, "Ticket #7 created. Not sent: its terminal had closed"],
    [{ result: "unconfirmed", to }, "Ticket #7 created. Couldn't confirm it was sent"],
    [{ result: "unconfirmed", to, why: "no_agent" }, "Ticket #7 created. Couldn't confirm it was sent"],
  ] as const) {
    notice.show(7);
    tick(5_000);
    told(delivery);
    // It stays as long after that as after it came.
    tick(9_999);
    assert.deepEqual(now(), ["", text]);
    tick(1);
    assert.equal(now()[0], "leaving");
  }
  // Create only sends nothing, and goes as before.
  notice.show(7);
  told();
  tick(9_999);
  assert.deepEqual(now(), ["", "Ticket #7 created"]);
  tick(1);
  assert.equal(now()[0], "leaving");
  // Once dismissed, it doesn't come back.
  notice.show(7);
  tick(600);
  dismiss.click();
  told({ result: "unconfirmed", to });
  tick(600);
  told({ result: "unconfirmed", to });
  assert.deepEqual(now(), ["gone", ""]);
});
