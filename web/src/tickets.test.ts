import assert from "node:assert/strict";
import test from "node:test";

import { Window } from "happy-dom";

import { emptyHomeState, type HomeSides, type HomeState } from "./home-model.ts";
import type { SharedFile, SharedFrom } from "./shared-model.ts";
import {
  liveTerminals,
  nextForYou,
  numberList,
  parseTicketDetail,
  parseTicketRoute,
  parseTicketsMessage,
  plainLine,
  readTicketList,
  ticketHash,
  ticketsByState,
  ticketsForYou,
  ticketsLinking,
  type TicketDetail,
  type TicketResult,
  type TicketSummary,
} from "./tickets-model.ts";
import { TicketsPage, type TicketsPageModel } from "./tickets-view.ts";

const epoch = "0123456789abcdef0123456789abcdef";
const art: SharedFrom = {
  agent: "claude-code", current: { pane_id: "t1", terminal_id: "core:t1", workspace_id: "lantern" },
  herdr: "core", place: "lantern", source: "a".repeat(24), tab: "art",
};
const hostile = "<img src=x onerror=alert(1)> **bold** [x](javascript:alert(1))";

function ticket(number: number, overrides: Partial<TicketDetail> = {}): TicketDetail {
  return {
    asked_at: number * 1000, asked_by: { from: art, kind: "terminal" }, body: "", changed_at: number * 1000, changes: 1, files: [], full: false,
    kind: "decision", number, options: ["A. Day", "B. Night"], project: "", revision: 1, state: "for_you", title: `Question ${number}`,
    trail: [{ at: number * 1000, text: "", what: "asked", who: { from: art, kind: "terminal" } }],
    watchers: [{ from: art, since: number * 1000, why: "asked" }], ...overrides,
  };
}

function wire(value: TicketDetail): Record<string, unknown> {
  const { body: _body, full: _full, trail: _trail, ...summary } = value;
  return summary;
}

// home has one space whose tabs each hold the named terminals.
function home(tabs: Array<{ label: string; terminals: string[] }>, space = "lantern"): HomeSides {
  const state = {
    ...emptyHomeState(), connection: "live", has_home: true, last_known: false,
    home: {
      blocked_count: 0, error_count: 0, working_count: 0,
      workspaces: [{
        agent_counts: {}, id: "lantern", label: space, number: 1,
        tabs: tabs.map((tab, index) => ({
          current: index === 0, id: `tab${index}`, label: tab.label, number: index + 1, show_label: true,
          terminals: tab.terminals.map((id) => ({
            actions: [], agent: { kind: "claude-code", name: "claude-code", status: "idle" }, pane_id: id, terminal_id: `core:${id}`, title: "",
          })),
        })),
      }],
    },
  } as unknown as HomeState;
  return { core: state, tui: emptyHomeState() };
}

const opened: Array<() => void> = [];
test.afterEach(() => {
  for (const close of opened.splice(0)) close();
});

async function settle(): Promise<void> {
  for (let index = 0; index < 12; index++) await Promise.resolve();
}

function page(tickets: TicketDetail[], model: Partial<TicketsPageModel> = {}) {
  const window = new Window({ url: "http://localhost/" });
  const host = window.document.createElement("main") as unknown as HTMLElement;
  window.document.body.append(host as never);
  const server = new Map(tickets.map((value) => [value.number, value]));
  const sent: Array<[string, Record<string, unknown>]> = [];
  const moves: string[] = [];
  const replies: TicketResult[] = [];
  let current: TicketsPageModel = { files: [], list: "for_you", route: {}, terminals: liveTerminals(home([{ label: "art", terminals: ["t1"] }])), tickets, ...model };
  const view = new TicketsPage(host, {
    change: async (change, body) => {
      sent.push([change, body]);
      return replies.shift() ?? { ok: true, ticket: server.get(body.number as number)! };
    },
    home: () => moves.push("home"),
    load: async (number) => {
      const found = server.get(number);
      return found ? { ok: true, ticket: found } : { ok: false, reason: "not_found" };
    },
    navigate: (route, replace) => {
      moves.push(`${replace ? "replace " : ""}${ticketHash(route)}`);
      update({ route });
    },
    showList: (list) => update({ list }),
  });
  function update(next: Partial<TicketsPageModel>): void {
    current = { ...current, ...next };
    view.update(current);
  }
  view.update(current);
  opened.push(() => { view.destroy(); window.close(); });
  return { host, moves, replies, sent, server, update, view };
}

function texts(root: ParentNode, selector: string): string[] {
  return [...root.querySelectorAll(selector)].map((node) => node.textContent ?? "");
}

function press(root: ParentNode, text: string): void {
  const found = [...root.querySelectorAll<HTMLButtonElement>("button")].find((node) => node.textContent === text);
  if (!found) throw new Error(`missing button ${text}`);
  found.click();
}

test("the ticket list and a ticket parse strictly, with names cleaned for display", () => {
  const value = ticket(14, { files: [{ id: "b".repeat(32), kind: "audio", name: "a\u202eb\u0007.wav", size: 3, tag: "WAV" }] });
  const list = parseTicketsMessage({ type: "tickets", epoch, tickets: [wire(value)] });
  assert.equal(list?.[0]?.files[0]?.name, "ab .wav");
  assert.equal(parseTicketsMessage({ type: "tickets", epoch, tickets: [{ ...wire(value), state: "ready" }] }), undefined);
  assert.equal(parseTicketsMessage({ type: "tickets", epoch, tickets: [{ ...wire(value), files: [{ id: "../x" }] }] }), undefined);
  assert.equal(parseTicketsMessage({ type: "tickets", epoch, tickets: [{ ...wire(value), extra: 1 }] }), undefined);
  assert.equal(parseTicketDetail({ ...wire(value), trail: value.trail })?.trail.length, 1);
  assert.equal(parseTicketDetail(wire(value)), undefined);
  assert.equal(plainLine("a\u2028b\u200d\u2066c\u0000"), "a b\u200dc");
});

test("For you holds waiting questions and the person's own tickets, the longest waiting first", () => {
  const you = { at: 1500, by: { kind: "person" as const }, who: { kind: "person" as const } };
  const list: TicketSummary[] = [
    ticket(3), ticket(1), ticket(2, { assignee: you, state: "started" }), ticket(4, { state: "open" }), ticket(5, { assignee: you, state: "finished" }),
  ];
  assert.deepEqual(ticketsForYou(list).map(({ number }) => number), [1, 2, 3]);
  assert.equal(nextForYou(list, 2), 3);
  assert.equal(nextForYou(list, 3), 1);
  assert.equal(nextForYou([ticket(3)], 3), undefined);
  const file = { id: "c".repeat(32), kind: "image" as const, name: "a.png", size: 1, tag: "PNG" };
  assert.deepEqual(ticketsLinking([ticket(1, { files: [file] }), ticket(2)], [file.id]), [1]);
  assert.equal(numberList([1]), "#1");
  assert.equal(numberList([1, 2, 3, 4, 5, 6, 7]), "#1, #2, #3, #4, #5 and 2 more");
});

test("All tickets groups by state, the newest change first except in For you", () => {
  const you = { at: 1, by: { kind: "person" as const }, who: { kind: "person" as const } };
  const groups = ticketsByState([
    ticket(1, { changed_at: 9000 }), ticket(2), ticket(3, { state: "finished" }), ticket(4, { changed_at: 8000, state: "finished" }),
    ticket(5, { state: "dropped" }), ticket(6, { assignee: you, state: "started" }), ticket(7, { state: "open" }), ticket(8, { changed_at: 7000, state: "open" }),
  ]);
  assert.deepEqual(groups.map(({ state, tickets }) => [state, ...tickets.map(({ number }) => number)]),
    [["for_you", 1, 2], ["open", 8, 7], ["started", 6], ["finished", 4, 3], ["dropped", 5]]);
  assert.deepEqual(ticketsByState([]), []);
  assert.equal(readTicketList(() => ({ getItem: () => "all" }) as unknown as Storage), "all");
  assert.equal(readTicketList(() => { throw new Error("no storage"); }), "for_you");
});

test("ticket links open one ticket, one of its files, or the list", () => {
  const file = "d".repeat(32);
  assert.deepEqual(parseTicketRoute("#ticket=14"), { number: 14 });
  assert.deepEqual(parseTicketRoute(ticketHash({ file, number: 14 })), { file, number: 14 });
  assert.deepEqual(parseTicketRoute("#ticket=x"), {});
  assert.deepEqual(parseTicketRoute("#tickets"), {});
  assert.equal(parseTicketRoute("#terminal=t1"), undefined);
});

test("terminals that show the same name each say where they are", () => {
  const live = [...liveTerminals(home([
    { label: "work", terminals: ["t1", "t2"] }, { label: "work", terminals: ["t3"] }, { label: "art", terminals: ["t4"] },
  ])).values()];
  const hints = live.map(({ hint }) => hint);
  assert.deepEqual(hints, ["Tab 1, terminal 1", "Tab 1, terminal 2", "Tab 2", undefined]);
});

test("the switch shows every ticket in its state, live, and beside an open ticket", async () => {
  const done = ticket(2, { state: "finished" });
  const { host, moves, update } = page([ticket(1), done, ticket(3, { state: "open" })]);
  const pressed = () => texts(host, ".t-switch [aria-pressed=true]");
  const inList = () => host.querySelector(".tickets-page")?.classList.contains("in-list");
  assert.deepEqual(pressed(), ["For you · 1"]);
  assert.equal(host.querySelector(".tickets-side .terminal-connection")?.textContent, "1 for you · 2 not finished");
  assert.deepEqual(texts(host, ".t-name"), ["Question 1"]);
  assert.equal(host.querySelectorAll(".t-group, .t-list .tag").length, 0);
  press(host, "All tickets");
  assert.deepEqual(pressed(), ["All tickets"]);
  assert.deepEqual(texts(host, ".t-group"), ["For you 1", "Open 1", "Finished 1"]);
  assert.deepEqual(texts(host, ".t-list .tag"), ["For you", "Open", "Finished"]);
  update({ tickets: [ticket(1, { state: "started" }), done, ticket(3, { state: "dropped" })] });
  assert.deepEqual(texts(host, ".t-group"), ["Started 1", "Finished 1", "Dropped 1"]);
  assert.deepEqual(texts(host, ".t-switch button"), ["For you · 0", "All tickets"]);
  host.querySelectorAll<HTMLButtonElement>(".t-row")[1]!.click();
  await settle();
  assert.equal(inList(), true);
  assert.equal(host.querySelector(".t-row.here .t-name")?.textContent, "Question 2");
  // Only All tickets has this ticket, so For you closes it.
  press(host, "For you · 0");
  assert.deepEqual(moves, ["#ticket=2", "#tickets"]);
  assert.equal(host.querySelector(".shared-empty h2")?.textContent, "Nothing for you right now");
  press(host, "All tickets");
  update({ tickets: [] });
  assert.equal(host.querySelector(".shared-empty h2")?.textContent, "No tickets yet");
});

test("agents' words are only text", async () => {
  const value = ticket(14, {
    body: hostile, options: [hostile, "B"], project: hostile, title: hostile,
    trail: [{ at: 1, text: hostile, what: "commented", who: { from: { ...art, tab: hostile }, kind: "terminal" } }],
  });
  const { host, update } = page([value]);
  assert.equal(host.querySelector(".t-name")?.textContent, hostile);
  update({ route: { number: 14 } });
  await settle();
  assert.equal(host.querySelector(".t-page h2")?.textContent, hostile);
  assert.equal(host.querySelector(".t-body")?.textContent, hostile);
  assert.equal(host.querySelector(".t-opts label span")?.textContent, hostile);
  assert.equal(host.querySelector(".t-trail q")?.textContent, hostile);
  assert.equal(host.querySelectorAll("img, a, [onerror]").length, 0);
});

test("saving an answer sends the revision on the page and opens the next ticket", async () => {
  const { host, moves, sent, update } = page([ticket(1), ticket(2)], { route: { number: 1 } });
  await settle();
  assert.equal(host.querySelector(".tickets-open .terminal-connection")?.textContent, "1 of 2 for you");
  press(host, "Save answer");
  assert.equal(host.querySelector(".t-answer .t-feedback")?.textContent, "Choose one first.");
  assert.equal(sent.length, 0);
  const option = host.querySelectorAll<HTMLInputElement>(".t-opts input")[1]!;
  option.click();
  const note = host.querySelector<HTMLTextAreaElement>(".t-answer textarea")!;
  note.value = "Keep the moon.";
  // A live update doesn't touch what the person is writing.
  update({ tickets: [ticket(1), ticket(2), ticket(3)] });
  assert.equal(note.isConnected && note.value === "Keep the moon.", true);
  press(host, "Save answer");
  await settle();
  assert.deepEqual(sent, [["answer", { answer: "choice", number: 1, option: "B. Night", revision: 1, text: "Keep the moon." }]]);
  assert.deepEqual(moves, ["replace #ticket=2"]);
  assert.match(host.querySelector(".tickets-open .t-saved")?.textContent ?? "", /^Your answer to #1 is saved\./);
});

test("a changed question asks the person to look again and keeps their note", async () => {
  const { host, replies, sent } = page([ticket(1)], { route: { number: 1 } });
  await settle();
  host.querySelector<HTMLInputElement>(".t-opts input")!.click();
  const note = host.querySelector<HTMLTextAreaElement>(".t-answer textarea")!;
  note.value = "My note";
  replies.push({ ok: false, reason: "stale", text: "The question changed.", ticket: ticket(1, { changes: 2, options: ["C. Dawn", "D. Dusk"], revision: 2 }) });
  press(host, "Save answer");
  await settle();
  assert.equal(host.querySelector(".t-notice")?.textContent, "This question has changed. Look at it again before you answer.");
  assert.deepEqual(texts(host, ".t-opts label"), ["C. Dawn", "D. Dusk"]);
  assert.equal(host.querySelectorAll(".t-opts input:checked").length, 0);
  assert.equal(note.value, "My note");
  host.querySelector<HTMLInputElement>(".t-opts input")!.click();
  press(host, "Save answer");
  await settle();
  assert.equal(sent[1]?.[1].revision, 2);
});

const lookAgain = "This question has changed. Look at it again before you answer.";
const changedQuestion = { changes: 3, revision: 2, title: "Delete the PRODUCTION database?" };

// Each is a way the page can first hear that the question it shows changed.
const arrivals: Array<[string, (shown: ReturnType<typeof page>) => void]> = [
  ["a comment", ({ host }) => {
    host.querySelector<HTMLTextAreaElement>(".t-comment textarea")!.value = "Which one?";
    press(host, "Add comment");
  }],
  ["an assignment", ({ host }) => {
    press(host, "Assign");
    press(host, "You");
  }],
  ["an added watcher", ({ host }) => {
    press(host, "Add a watcher");
    host.querySelector<HTMLButtonElement>(".t-pick button")!.click();
  }],
  ["a removed watcher", ({ host }) => press(host, "Remove")],
  ["a refused change", ({ host, replies, server }) => {
    replies.push({ ok: false, reason: "invalid", text: "No.", ticket: server.get(1)! });
    press(host, "Remove");
  }],
  ["the live list", ({ server, update }) => update({ tickets: [server.get(1)!] })],
  ["opening it again", ({ update }) => {
    update({ route: {} });
    update({ route: { number: 1 } });
  }],
];

for (const [name, arrive] of arrivals) {
  test(`a question that changed clears the choice, keeps the note and says so, when ${name} brings it`, async () => {
    const terminals = liveTerminals(home([{ label: "art", terminals: ["t1"] }, { label: "engine", terminals: ["t2"] }]));
    const shown = page([ticket(1, { options: ["Yes", "No"], title: "Delete the staging database?" })], { route: { number: 1 }, terminals });
    const { host, sent, server } = shown;
    await settle();
    host.querySelector<HTMLInputElement>(".t-opts input")!.click();
    host.querySelector<HTMLTextAreaElement>(".t-answer textarea")!.value = "My note";
    server.set(1, ticket(1, { options: ["Yes", "No"], ...changedQuestion }));
    arrive(shown);
    await settle();
    assert.equal(host.querySelector(".t-page h2")?.textContent, "Delete the PRODUCTION database?");
    assert.equal(host.querySelector<HTMLElement>(".t-notice")?.hidden, false);
    assert.equal(host.querySelector(".t-notice")?.textContent, lookAgain);
    assert.equal(host.querySelectorAll(".t-opts input:checked").length, 0);
    assert.equal(host.querySelector<HTMLTextAreaElement>(".t-answer textarea")?.value, "My note");
    const before = sent.length;
    press(host, "Save answer");
    await settle();
    assert.equal(sent.length, before);
    assert.equal(host.querySelector(".t-answer .t-feedback")?.textContent, "Choose one first.");
    host.querySelector<HTMLInputElement>(".t-opts input")!.click();
    press(host, "Save answer");
    await settle();
    assert.deepEqual(sent.slice(before), [["answer", { answer: "choice", number: 1, option: "Yes", revision: 2, text: "My note" }]]);
  });
}

test("the person's own change that leaves the question alone keeps their choice", async () => {
  const { host, server } = page([ticket(1)], { route: { number: 1 } });
  await settle();
  host.querySelector<HTMLInputElement>(".t-opts input")!.click();
  server.set(1, ticket(1, { changes: 2 }));
  host.querySelector<HTMLTextAreaElement>(".t-comment textarea")!.value = "Hm.";
  press(host, "Add comment");
  await settle();
  assert.equal(host.querySelectorAll(".t-opts input:checked").length, 1);
  assert.equal(host.querySelector<HTMLElement>(".t-notice")?.hidden, true);
});

test("a changed review clears Approve when the person's own comment brings it", async () => {
  const review = { kind: "review" as const, options: [] };
  const { host, sent, server } = page([ticket(1, review)], { route: { number: 1 } });
  await settle();
  press(host, "Approve");
  server.set(1, ticket(1, { ...review, ...changedQuestion }));
  host.querySelector<HTMLTextAreaElement>(".t-comment textarea")!.value = "Hm.";
  press(host, "Add comment");
  await settle();
  assert.equal(host.querySelector(".t-notice")?.textContent, lookAgain);
  assert.equal(host.querySelectorAll(".t-two [aria-pressed=true]").length, 0);
  press(host, "Save answer");
  assert.deepEqual(sent.map(([change]) => change), ["comment"]);
});

test("the person's own comment also shows that the question was settled meanwhile", async () => {
  const { host, server } = page([ticket(1)], { route: { number: 1 } });
  await settle();
  server.set(1, ticket(1, { answer: { at: 5, kind: "choice", note: "", option: "A. Day" }, changes: 3, state: "finished" }));
  host.querySelector<HTMLTextAreaElement>(".t-comment textarea")!.value = "Hm.";
  press(host, "Add comment");
  await settle();
  assert.match(host.querySelector(".t-notice")?.textContent ?? "", /^This was already answered/);
  // Dropping it themselves isn't news.
  const own = page([ticket(2)], { route: { number: 2 } });
  await settle();
  own.server.set(2, ticket(2, { changes: 2, state: "dropped" }));
  own.host.querySelector<HTMLButtonElement>(".shared-page-menu .workspace-menu-trigger")!.click();
  press(own.host, "Drop");
  press(own.host, "Drop ticket");
  await settle();
  assert.equal(own.host.querySelector<HTMLElement>(".t-notice")?.hidden, true);
});

// An agent can name its space, tab and folder like Shepherdr's own words. A
// folder is the place of a terminal outside the Herdr app.
for (const word of ["You", "you", "Shepherdr", "Outside Herdr"]) {
  for (const agent of ["claude-code", undefined]) {
    test(`a terminal in a space called ${word}, ${agent ? "with" : "without"} an agent, never reads as ${word} alone`, async () => {
      const full = `${word} · ${agent ?? "terminal"}`;
      const from: SharedFrom = { herdr: "core", place: word, source: "b".repeat(24), ...(agent ? { agent } : {}) };
      const it = { from, kind: "terminal" as const };
      const person = { kind: "person" as const };
      const file = { id: "f".repeat(32), kind: "pdf" as const, name: "a.pdf", size: 1, tag: "PDF" };
      const trail = [
        { at: 1, text: "", what: "asked" as const, who: it }, { at: 2, text: "Fine.", what: "commented" as const, who: it },
        { at: 3, text: "", what: "watched" as const, who: person, whom: it }, { at: 4, text: "", what: "assigned" as const, who: person, whom: it },
        { at: 5, text: "", what: "watcher_closed" as const, who: { kind: "shepherdr" as const }, whom: it },
      ];
      const value = ticket(1, {
        asked_by: it, assignee: { at: 4, by: { from: { ...from, source: "c".repeat(24) }, kind: "terminal" }, who: it }, files: [file], trail,
        watchers: [{ from, since: 1, why: "itself" }],
      });
      const shared: SharedFile = { ...file, from, seen: true, shared_at: 1 };
      const { host, update } = page([value], { files: [shared], route: { file: file.id, number: 1 } });
      await settle();
      assert.deepEqual(texts(host, ".t-trail strong"), [full, full, full, full, full]);
      assert.deepEqual(texts(host, ".t-trail .t-own"), ["You", "You"]);
      assert.deepEqual(texts(host, ".t-page .t-by strong"), [full]);
      assert.deepEqual(texts(host, ".t-people .who"), [full, full]);
      assert.deepEqual(texts(host, ".t-people .why strong"), [full]);
      assert.deepEqual(texts(host, ".t-line strong"), [full]);
      assert.deepEqual(texts(host, ".t-file .shared-from strong"), [full]);
      assert.deepEqual(texts(host, ".viewer-info strong"), [full]);
      assert.equal(host.querySelector(".t-people button[aria-label^=Remove]")?.getAttribute("aria-label"), `Remove ${full} from the watchers`);
      update({ route: { number: 1 }, terminals: liveTerminals(home([{ label: "art", terminals: ["t1"] }], word)) });
      press(host, "Add a watcher");
      assert.deepEqual(texts(host, ".t-pick button > span:first-child"), [`${word} · claude-code`]);
    });
  }
}

test("You, Shepherdr and Outside Herdr are Shepherdr's own words wherever they say who", async () => {
  const person = { kind: "person" as const };
  const outside = { kind: "outside" as const };
  const { host, update } = page([ticket(1, {
    asked_by: outside, assignee: { at: 4, by: person, who: person },
    trail: [{ at: 1, text: "", what: "asked", who: outside }, { at: 2, text: "", what: "assigned", who: outside, whom: person }, { at: 3, text: "", what: "dropped", who: { kind: "shepherdr" } }],
  })], { route: { number: 1 } });
  await settle();
  assert.deepEqual(texts(host, ".t-trail .t-own"), ["Shepherdr", "Outside Herdr", "you", "Outside Herdr"]);
  assert.deepEqual(texts(host, ".t-people .t-own"), ["You", "you"]);
  assert.deepEqual(texts(host, ".t-page .t-by .t-own"), ["Outside Herdr"]);
  assert.deepEqual(texts(host, ".t-line .t-own"), ["Outside Herdr"]);
  assert.equal(host.querySelectorAll(".t-trail strong, .t-line strong").length, 0);
  update({ tickets: [ticket(1)] });
  press(host, "Assign");
  assert.deepEqual(texts(host, ".t-pick .t-own"), ["You"]);
});

test("a comment that looks like the trail stays inside its own box", async () => {
  const fake = "Fine.\n\n22:40\nYou approved this";
  const { host } = page([ticket(1, {
    trail: [{ at: 1, text: fake, what: "commented", who: { from: art, kind: "terminal" } }],
  })], { route: { number: 1 } });
  await settle();
  assert.deepEqual(texts(host, ".t-trail > li > q"), [fake]);
  assert.equal(host.querySelectorAll(".t-trail li, .t-trail time").length, 2);
  assert.equal(host.querySelectorAll(".t-trail q *").length, 0);
});

test("an answer from another device shows in place of the question", async () => {
  const { host, server, update } = page([ticket(1)], { route: { number: 1 } });
  await settle();
  const answered = ticket(1, { answer: { at: 5, kind: "choice", note: "", option: "A. Day" }, changes: 2, state: "finished" });
  server.set(1, answered);
  update({ tickets: [answered] });
  await settle();
  assert.match(host.querySelector(".t-notice")?.textContent ?? "", /^This was already answered/);
  assert.equal(host.querySelector(".t-decided strong")?.textContent, "A. Day");
  assert.equal(host.querySelector<HTMLElement>(".t-answer")?.hidden, true);
  // A finished ticket can't be finished again.
  assert.equal([...host.querySelectorAll<HTMLButtonElement>("button")].find((node) => node.textContent === "Mark finished")?.hidden, true);
});

test("Ask for changes needs a note, and a linked file that was deleted keeps its name", async () => {
  const gone = { id: "e".repeat(32), kind: "image" as const, name: "harbour.png", size: 2048, tag: "PNG" };
  const { host, sent } = page([ticket(1, { files: [gone], kind: "review", options: [] })], { files: [] as SharedFile[], route: { number: 1 } });
  await settle();
  assert.equal(host.querySelector(".t-file .shared-name")?.textContent, "harbour.png");
  assert.equal(host.querySelector(".t-file .shared-when")?.textContent, "Deleted from Shared files");
  assert.equal(host.querySelectorAll(".t-file button").length, 0);
  press(host, "Ask for changes");
  press(host, "Save answer");
  assert.equal(host.querySelector(".t-answer .t-feedback")?.textContent, "Say what should change.");
  assert.equal(sent.length, 0);
});

test("assigning and adding a watcher send the exact terminal picked", async () => {
  const terminals = liveTerminals(home([{ label: "art", terminals: ["t1"] }, { label: "engine", terminals: ["t2"] }]));
  const { host, sent } = page([ticket(1)], { route: { number: 1 }, terminals });
  await settle();
  press(host, "Add a watcher");
  // The one who asked is watching already.
  assert.deepEqual(texts(host, ".t-pick button > span:first-child"), ["lantern / engine · claude-code"]);
  host.querySelector<HTMLButtonElement>(".t-pick button")!.click();
  await settle();
  press(host, "Assign");
  assert.equal(host.querySelector(".t-pick button")?.textContent, "You");
  host.querySelectorAll<HTMLButtonElement>(".t-pick button")[2]!.click();
  await settle();
  const terminal = { herdr: "core", pane_id: "t2", terminal_id: "core:t2" };
  assert.deepEqual(sent, [["watchers/add", { number: 1, terminal }], ["assign", { number: 1, terminal, to: "terminal" }]]);
});

test("Drop and Delete ask first", async () => {
  const { host, moves, sent } = page([ticket(1)], { route: { number: 1 } });
  await settle();
  host.querySelector<HTMLButtonElement>(".shared-page-menu .workspace-menu-trigger")!.click();
  assert.deepEqual(texts(host, ".shared-page-menu .workspace-menu-popover button"), ["Drop", "Delete"]);
  press(host.querySelector(".shared-page-menu .workspace-menu-popover")!, "Delete");
  assert.equal(sent.length, 0);
  press(host, "Delete ticket");
  await settle();
  assert.deepEqual(sent, [["delete", { number: 1 }]]);
  assert.deepEqual(moves, ["replace #tickets"]);
});

// Each takes up room, or none, and draws nothing.
for (const [name, blank] of [
  ["U+2800", "\u2800"], ["U+3164", "\u3164"], ["U+FFA0", "\uffa0"], ["U+115F", "\u115f"], ["U+1160", "\u1160"], ["U+1D159", "\u{1d159}"],
  ["U+034F", "\u034f"], ["U+200B", "\u200b"], ["U+3000", "\u3000"], ["U+E0100", "\u{e0100}"],
] as const) {
  test(`${name} can't hide the end of a name on a ticket`, async () => {
    const from: SharedFrom = { herdr: "core", place: `You${blank.repeat(60)}`, source: "b".repeat(24) };
    const file = { id: "f".repeat(32), kind: "pdf" as const, name: `a${blank.repeat(60)}.pdf`, size: 1, tag: "PDF" };
    const asked = { from, kind: "terminal" as const };
    const value = ticket(1, {
      asked_by: asked, assignee: { at: 2, by: { kind: "person" }, who: asked }, files: [file], project: `You${blank.repeat(60)}`,
      trail: [{ at: 1, text: "", what: "asked", who: asked }, { at: 2, text: file.name, what: "file_linked", who: asked }],
      watchers: [{ from, since: 1, why: "asked" }],
    });
    const parsed = parseTicketDetail({ ...wire(value), trail: value.trail })!;
    const { host } = page([parsed], { files: [{ ...file, from, seen: true, shared_at: 1 }], route: { file: file.id, number: 1 } });
    await settle();
    const name = blank === "\u034f" || blank === "\u200b" || blank === "\u{e0100}" ? "a.pdf" : "a .pdf";
    for (const where of [".t-file .shared-from", ".t-trail strong", ".t-people .who", ".t-line strong", ".t-page .t-by strong", ".viewer-info strong"]) {
      assert.equal(host.querySelector(where)?.textContent, "You · terminal", where);
    }
    assert.equal(host.querySelector(".t-sub")?.textContent, "#1 · Decision · You");
    assert.equal(host.querySelector(".t-file .shared-name")?.textContent, name);
    assert.equal(host.querySelector(".viewer-name")?.textContent, name);
    assert.equal(texts(host, ".t-trail bdi").includes(name), true);
  });
}

test("names keep the joiners that emoji and spellings need, beside something visible", () => {
  assert.equal(plainLine("\u{1f469}\u200d\u{1f4bb} \u2764\ufe0f"), "\u{1f469}\u200d\u{1f4bb} \u2764\ufe0f");
  assert.equal(plainLine("\u200d\ufe0f \u3164"), "");
});
