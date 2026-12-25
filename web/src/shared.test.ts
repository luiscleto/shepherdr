import assert from "node:assert/strict";
import test from "node:test";

import { Window } from "happy-dom";

import {
  clearBrowserCopies,
  filesFor,
  formatShared,
  formatSize,
  fromText,
  groupByAgent,
  parseSharedMessage,
  parseSharedRoute,
  sharedHash,
  sortFiles,
  terminalFrom,
  unseenCount,
  withLiveNames,
  type SharedFile,
  type SharedRoute,
} from "./shared-model.ts";
import type { TerminalEntry } from "./home-model.ts";
import { SharedFilesAction, SharedPage, type RemoveResult, type SharedPageModel } from "./shared-view.ts";
import type { LinkingTicket } from "./tickets-model.ts";

const epoch = "0123456789abcdef0123456789abcdef";
const site = "aaaaaaaaaaaaaaaaaaaaaaaa";
const review = "bbbbbbbbbbbbbbbbbbbbbbbb";

function file(id: string, overrides: Partial<SharedFile> = {}): SharedFile {
  return { id: id.repeat(32).slice(0, 32), kind: "image", name: `${id}.png`, seen: false, shared_at: 1_000, size: 10, tag: "PNG", ...overrides };
}

const siteCurrent = { pane_id: "t3", terminal_id: "core:t3", workspace_id: "spc-site" };

function files(): SharedFile[] {
  return [
    file("a", { from: { herdr: "core", place: "site", source: site, agent: "claude-code", current: siteCurrent }, shared_at: 5_000, size: 300 }),
    file("b", { from: { herdr: "core", place: "site", source: site, agent: "claude-code", current: siteCurrent }, shared_at: 4_000, size: 100, seen: true }),
    file("c", { from: { herdr: "core", place: "billing-api", tab: "review", source: review, agent: "codex" }, kind: "text", name: "notes.md", tag: "MD", shared_at: 3_000, size: 200 }),
    file("d", { kind: "other", name: "site.zip", tag: "ZIP", shared_at: 2_000, size: 50 }),
  ];
}

test("the shared list parses strictly and rejects a bad entry whole", () => {
  const list = files();
  assert.equal(parseSharedMessage({ type: "shared", epoch, files: list })?.length, 4);
  assert.equal(parseSharedMessage({ type: "shared", epoch, files: [{ ...list[0], id: "../home" }] }), undefined);
  assert.equal(parseSharedMessage({ type: "shared", epoch, files: [{ ...list[0], extra: 1 }] }), undefined);
  assert.equal(parseSharedMessage({ type: "shared", epoch, files: [{ ...list[0], kind: "html" }] }), undefined);
  assert.equal(parseSharedMessage({ type: "home.heartbeat", epoch }), undefined);
});

test("unseen counts, terminal filters and sorting", () => {
  const list = files();
  const terminal = { herdr: "core" as const, paneID: "t3", terminalID: "core:t3" };
  assert.equal(unseenCount(list), 3);
  assert.equal(unseenCount(list, { herdr: "core", terminal }), 1);
  assert.deepEqual(filesFor(list, { herdr: "core", terminal }).map((entry) => entry.name), ["a.png", "b.png"]);
  // A later terminal with the same IDs is not current for these files.
  assert.deepEqual(filesFor(list, { herdr: "core", terminal: { ...terminal, terminalID: "core:t9" } }), []);
  assert.deepEqual(filesFor(list, { herdr: "core", source: review }).map((entry) => entry.name), ["notes.md"]);
  assert.deepEqual(sortFiles(list, "newest").map((entry) => entry.name), ["a.png", "b.png", "notes.md", "site.zip"]);
  assert.deepEqual(sortFiles(list, "oldest").map((entry) => entry.name), ["site.zip", "notes.md", "b.png", "a.png"]);
  assert.deepEqual(sortFiles(list, "largest").map((entry) => entry.size), [300, 200, 100, 50]);
  assert.deepEqual(sortFiles(list, "smallest").map((entry) => entry.size), [50, 100, 200, 300]);
  assert.deepEqual(groupByAgent(list).map((group) => `${group.key}:${group.files.length}`), [`${site}:2`, `${review}:1`, "outside:1"]);
});

test("labels, sizes and times read as the page shows them", () => {
  const list = files();
  assert.equal(fromText(list[0].from, false), "site · claude-code");
  assert.equal(fromText(list[2].from, true), "billing-api / review · codex · Herdr Core");
  assert.equal(fromText(undefined, true), "Outside Herdr");
  assert.equal(formatSize(96_000), "96 KB");
  assert.equal(formatSize(8_400_000), "8.4 MB");
  const now = new Date(2026, 10, 4, 12, 0);
  assert.equal(formatShared(now.getTime() - 20_000, now), "Just now");
  assert.equal(formatShared(now.getTime() - 2 * 60_000, now), "2 min ago");
  assert.equal(formatShared(now.getTime() - 70 * 60_000, now), "1 h ago");
  assert.equal(formatShared(new Date(2026, 10, 3, 18, 40).getTime(), now), "Yesterday 18:40");
  assert.equal(formatShared(new Date(2026, 9, 28, 9, 5).getTime(), now), "Oct 28 09:05");
});

test("shared routes round-trip and ignore anything malformed", () => {
  const terminal = { herdr: "core" as const, paneID: "t3", terminalID: "core:t3" };
  const routes: SharedRoute[] = [
    {},
    { file: "a".repeat(32) },
    { back: terminal, filter: { herdr: "core", terminal } },
    // Show all from a terminal's list keeps Back to it.
    { back: terminal },
    { back: terminal, file: "a".repeat(32) },
    { filter: { herdr: "tui", source: site } },
  ];
  for (const route of routes) assert.deepEqual(parseSharedRoute(sharedHash(route)), route);
  assert.equal(sharedHash({}), "#shared");
  assert.deepEqual(parseSharedRoute("#shared=../../etc&herdr=x&source=<b>"), {});
  assert.equal(parseSharedRoute("#terminal=t3&herdr=core"), undefined);
});

// Every page and window closes after its test, even a failing one, so no
// timer keeps the run alive.
const opened: Array<() => void> = [];
test.afterEach(() => {
  for (const close of opened.splice(0)) close();
});

function page(model: Partial<SharedPageModel> = {}, results: RemoveResult[] = []) {
  const window = new Window({ url: "http://localhost/" });
  const host = window.document.createElement("main");
  window.document.body.append(host);
  const calls: string[] = [];
  const view = new SharedPage(host as unknown as HTMLElement, {
    askForFile: () => calls.push("ask"),
    back: () => calls.push("back"),
    navigate: (route) => calls.push(`navigate ${sharedHash(route)}`),
    openTerminal: (herdr, target) => calls.push(`terminal ${herdr} ${target.pane_id}`),
    remove: async (ids, linked) => {
      calls.push(`remove ${ids.map((id) => id[0]).join("")}${linked ? " linked" : ""}`);
      return results.shift() ?? "deleted";
    },
    sort: (sort) => calls.push(`sort ${sort}`),
  });
  const full: SharedPageModel = { canAsk: false, files: files(), markHerdr: () => false, route: {}, sort: "newest", ticketsLinking: () => [], ...model };
  view.update(full);
  opened.push(() => { view.destroy(); window.close(); });
  return { calls, host, view, window, full };
}

function texts(root: ParentNode, selector: string): string[] {
  return [...root.querySelectorAll(selector)].map((node) => node.textContent ?? "");
}

test("the page lists every file with its From line and offers only real actions", () => {
  const { calls, host, view, window } = page();
  assert.deepEqual(texts(host, ".shared-name"), ["a.png", "b.png", "notes.md", "site.zip"]);
  assert.deepEqual(texts(host, ".shared-from"), ["site · claude-code", "site · claude-code", "billing-api / review · codex", "Outside Herdr"]);
  assert.equal(host.querySelector(".terminal-connection")?.textContent, "4 files · 650 B");
  assert.equal(host.querySelector(".terminal-home")?.textContent, "Home");
  // Open terminal only for a file whose terminal is current.
  const triggers = [...host.querySelectorAll<HTMLButtonElement>(".shared-item .workspace-menu-trigger")];
  triggers[0].click();
  assert.deepEqual(texts(host, ".shared-item .workspace-menu-popover button"), ["Open", "Download", "Open terminal", "Delete"]);
  triggers[2].click();
  assert.deepEqual(texts(host, ".shared-item .workspace-menu-popover button"), ["Open", "Download", "Delete"]);
  // The page menu offers Delete all shown, and no Ask for a file without a terminal.
  host.querySelector<HTMLButtonElement>(".shared-page-menu .workspace-menu-trigger")?.click();
  assert.deepEqual(texts(host, ".shared-page-menu .workspace-menu-popover button"), ["Delete all shown (4)"]);
  host.querySelector<HTMLButtonElement>(".shared-open")?.click();
  assert.equal(calls.at(-1), `navigate #shared=${"a".repeat(32)}`);
  view.destroy();
  window.close();
});

test("a terminal's filtered list, its empty state and Ask for a file", () => {
  const terminal = { herdr: "core" as const, paneID: "t3", terminalID: "core:t3" };
  const route = { back: terminal, filter: { herdr: "core" as const, terminal } };
  const { calls, host, view, window, full } = page({ canAsk: true, route });
  assert.deepEqual(texts(host, ".shared-name"), ["a.png", "b.png"]);
  assert.equal(host.querySelector(".shared-filter p")?.textContent, "From site · claude-code");
  // While the terminal is on Home, the bar uses its name there, even when its
  // files were shared under an older one, and its live agent when it has one.
  view.update({ ...full, terminalLabel: { herdr: "core", place: "notes", source: "", agent: "codex" } });
  assert.equal(host.querySelector(".shared-filter p")?.textContent, "From notes · codex");
  // With no agent now, as after the agent exits to the shell, the saved one stays.
  view.update({ ...full, terminalLabel: { herdr: "core", place: "notes", source: "" } });
  assert.equal(host.querySelector(".shared-filter p")?.textContent, "From notes · claude-code");
  assert.deepEqual(texts(host, ".shared-from"), ["site · claude-code", "site · claude-code"]);
  assert.equal(host.querySelector(".terminal-connection")?.textContent, "2 of 4 files · 400 B");
  assert.equal(host.querySelector(".terminal-home")?.textContent, "Back");
  host.querySelector<HTMLButtonElement>(".shared-page-menu .workspace-menu-trigger")?.click();
  assert.deepEqual(texts(host, ".shared-page-menu .workspace-menu-popover button"), ["Ask for a file", "Delete all shown (2)"]);
  host.querySelector<HTMLButtonElement>(".shared-page-menu .workspace-menu-popover button")?.click();
  assert.equal(calls.at(-1), "ask");
  // The terminal's files are deleted elsewhere: the list empties in place.
  view.update({ ...full, files: full.files.slice(2), terminalLabel: { herdr: "core", place: "site", source: "" } });
  assert.equal(host.querySelectorAll(".shared-item").length, 0);
  assert.equal(host.querySelector(".shared-empty h2")?.textContent, "Nothing shared from site");
  assert.equal(host.querySelector(".shared-filter button")?.textContent, "Show all 2");
  // The empty state asks for a file too, exactly as the menu does.
  assert.deepEqual(texts(host, ".shared-empty button"), ["Ask for a file"]);
  calls.length = 0;
  host.querySelector<HTMLButtonElement>(".shared-empty button")?.click();
  assert.deepEqual(calls, ["ask"]);
  // Without a current terminal there is no one to ask.
  view.update({ ...full, canAsk: false, files: full.files.slice(2) });
  assert.deepEqual(texts(host, ".shared-empty button"), []);
  host.querySelector<HTMLButtonElement>(".shared-filter button")?.click();
  assert.deepEqual(parseSharedRoute(calls.at(-1)!.slice("navigate ".length)), { back: terminal });
  view.destroy();
  window.close();
});

test("delete asks first and Delete all shown removes exactly what is shown", async () => {
  const { calls, host, view, window } = page({ route: { filter: { herdr: "core", source: review } } });
  host.querySelector<HTMLButtonElement>(".shared-page-menu .workspace-menu-trigger")?.click();
  host.querySelector<HTMLButtonElement>(".shared-page-menu .workspace-menu-popover button")?.click();
  assert.equal(host.querySelector(".shared-sheet .home-action-title")?.textContent, "Delete all 1 shown?");
  host.querySelector<HTMLButtonElement>(".shared-sheet .home-action-primary")?.click();
  await Promise.resolve();
  await Promise.resolve();
  assert.equal(calls.at(-1), "remove c");
  assert.equal(host.querySelectorAll(".shared-sheet").length, 0);
  view.destroy();
  window.close();
});

// linking is what the page knows: which tickets link to which files.
function linking(tickets: Array<[number, string, boolean, string]>): SharedPageModel["ticketsLinking"] {
  return (ids) => tickets.flatMap(([number, files, open, title]) => {
    const linked = ids.filter((id) => files.includes(id[0]));
    return linked.length === 0 ? [] : [{ files: linked, number, open, title } satisfies LinkingTicket];
  });
}

function openDelete(host: HTMLElement, which: "row" | "shown"): void {
  if (which === "shown") {
    host.querySelector<HTMLButtonElement>(".shared-page-menu .workspace-menu-trigger")?.click();
    host.querySelector<HTMLButtonElement>(".shared-page-menu .workspace-menu-popover button:last-child")?.click();
    return;
  }
  host.querySelector<HTMLButtonElement>(".shared-item .workspace-menu-trigger")?.click();
  [...host.querySelectorAll<HTMLButtonElement>(".shared-item .workspace-menu-popover button")].find((node) => node.textContent === "Delete")?.click();
}

function sheetButtons(host: ParentNode): string[] {
  return texts(host, ".shared-sheet .home-action-buttons button");
}

function press(host: ParentNode, label: string): void {
  [...host.querySelectorAll<HTMLButtonElement>(".shared-sheet .home-action-buttons button")].find((node) => node.textContent === label)?.click();
}

async function settle(): Promise<void> {
  for (let i = 0; i < 4; i += 1) await Promise.resolve();
}

test("deleting a file that only finished or dropped tickets link to says which tickets and asks nothing more", async (t) => {
  // A sheet that changes or closes ignores taps for a moment, as a person would
  // tap; the clock moves on before each.
  t.mock.timers.enable({ apis: ["Date"], now: 1_000_000 });
  const { calls, host, view, full } = page({ ticketsLinking: linking([[14, "a", false, "Done"]]) });
  const copy = () => host.querySelector(".shared-sheet .home-action-copy")?.textContent ?? "";
  openDelete(host as unknown as HTMLElement, "row");
  assert.match(copy(), / Ticket #14 links to it and will show only its name\.$/);
  assert.deepEqual(sheetButtons(host), ["Delete", "Cancel"]);
  assert.equal(host.querySelectorAll(".shared-linked-tickets").length, 0);
  view.update({ ...full, ticketsLinking: linking([[3, "a", false, "x"], [9, "a", false, "y"], [14, "a", false, "z"]]) });
  openDelete(host as unknown as HTMLElement, "row");
  assert.match(copy(), / Tickets #3, #9 and #14 link to it and will show only its name\.$/);
  view.update({ ...full, ticketsLinking: linking([[3, "a", false, "x"], [14, "c", false, "z"]]) });
  openDelete(host as unknown as HTMLElement, "shown");
  assert.match(copy(), / Tickets #3 and #14 link to some of them and will show only their names\.$/);
  assert.deepEqual(sheetButtons(host), ["Delete 4 files", "Cancel"]);
  t.mock.timers.tick(1_000);
  press(host, "Delete 4 files");
  await settle();
  assert.equal(calls.at(-1), "remove abcd");
  assert.equal(host.querySelectorAll(".shared-sheet").length, 0);
});

test("files linked to tickets that aren't finished or dropped: Cancel, Skip and Delete all", async (t) => {
  t.mock.timers.enable({ apis: ["Date"], now: 1_000_000 });
  const tickets = linking([[3, "a", true, "Fix the login page"], [7, "ac", true, "Draft the poster"], [9, "d", false, "Old"]]);
  const { calls, host } = page({ ticketsLinking: tickets });
  const doc = host.ownerDocument;
  openDelete(host as unknown as HTMLElement, "shown");
  assert.equal(host.querySelector(".shared-sheet .home-action-title")?.textContent, "Delete all 4 shown?");
  assert.deepEqual(texts(host, ".shared-sheet .shared-linked .home-action-copy"), ["2 of them are linked to tickets that aren't finished or dropped:"]);
  assert.deepEqual(texts(host, ".shared-linked-tickets li"), ["#3 Fix the login page", "#7 Draft the poster"]);
  assert.deepEqual(texts(host, ".shared-sheet .shared-linked .home-action-help"), ["Linked tickets show only the names of deleted files."]);
  assert.deepEqual(sheetButtons(host), ["Skip 2 linked files", "Delete all 4", "Cancel"]);
  assert.equal(doc.activeElement?.textContent, "Cancel");
  // Cancel deletes nothing.
  press(host, "Cancel");
  await settle();
  assert.equal(calls.filter((call) => call.startsWith("remove")).length, 0);
  assert.equal(host.querySelectorAll(".shared-sheet").length, 0);
  // Escape is Cancel too.
  openDelete(host as unknown as HTMLElement, "shown");
  doc.dispatchEvent(new (doc.defaultView as unknown as typeof globalThis).KeyboardEvent("keydown", { key: "Escape" }));
  assert.equal(host.querySelectorAll(".shared-sheet").length, 0);
  assert.equal(calls.filter((call) => call.startsWith("remove")).length, 0);
  // Skip deletes only the others, and doesn't let the server delete a linked one.
  t.mock.timers.tick(1_000);
  openDelete(host as unknown as HTMLElement, "shown");
  press(host, "Skip 2 linked files");
  await settle();
  assert.equal(calls.at(-1), "remove bd");
  assert.equal(host.querySelectorAll(".shared-sheet").length, 0);
  // Delete all deletes every one, linked ones too.
  t.mock.timers.tick(1_000);
  openDelete(host as unknown as HTMLElement, "shown");
  press(host, "Delete all 4");
  await settle();
  assert.equal(calls.at(-1), "remove abcd linked");
});

test("when every file is linked, there is nothing to skip", async () => {
  const one = page({ ticketsLinking: linking([[3, "a", true, "Fix the login page"], [5, "a", true, "Ship it"]]) });
  openDelete(one.host as unknown as HTMLElement, "row");
  assert.deepEqual(texts(one.host, ".shared-sheet .shared-linked .home-action-copy"), ["It's linked to tickets that aren't finished or dropped:"]);
  assert.deepEqual(texts(one.host, ".shared-sheet .shared-linked .home-action-help"), ["Linked tickets show only its name once it's deleted."]);
  assert.deepEqual(sheetButtons(one.host), ["Delete", "Cancel"]);
  press(one.host, "Delete");
  await settle();
  assert.equal(one.calls.at(-1), "remove a linked");
  const route = { filter: { herdr: "core" as const, source: site } };
  const both = page({ route, ticketsLinking: linking([[3, "ab", true, "Fix the login page"]]) });
  openDelete(both.host as unknown as HTMLElement, "shown");
  assert.deepEqual(texts(both.host, ".shared-sheet .shared-linked .home-action-copy"), ["Both are linked to a ticket that isn't finished or dropped:"]);
  assert.deepEqual(sheetButtons(both.host), ["Delete both", "Cancel"]);
  const all = page({ ticketsLinking: linking([[1, "abcd", true, "Everything"], ...[2, 3, 4, 5, 6, 7].map((n): [number, string, boolean, string] => [n, "a", true, `T${n}`])]) });
  openDelete(all.host as unknown as HTMLElement, "shown");
  assert.deepEqual(texts(all.host, ".shared-sheet .shared-linked .home-action-copy"), ["All 4 are linked to tickets that aren't finished or dropped:"]);
  assert.deepEqual(texts(all.host, ".shared-linked-tickets li"), ["#1 Everything", "#2 T2", "#3 T3", "#4 T4", "#5 T5", "and 2 more"]);
  assert.deepEqual(sheetButtons(all.host), ["Delete all 4", "Cancel"]);
});

test("a ticket's title is only text", () => {
  const title = '<img src=x onerror="alert(1)"> **bold**';
  const { host } = page({ ticketsLinking: linking([[3, "a", true, title]]) });
  openDelete(host as unknown as HTMLElement, "shown");
  assert.equal(host.querySelector(".shared-linked-title")?.textContent, title);
  assert.equal(host.querySelectorAll(".shared-sheet img, .shared-sheet strong").length, 0);
});

test("a ticket that changes while the sheet is open changes the choices, and a tap meant for the old ones does nothing", async (t) => {
  t.mock.timers.enable({ apis: ["Date"], now: 1_000_000 });
  const open = linking([[3, "a", true, "Fix the login page"]]);
  const finished = linking([[3, "a", false, "Fix the login page"]]);
  const { calls, host, view, full } = page({ ticketsLinking: open }, ["linked"]);
  const doc = host.ownerDocument;
  openDelete(host as unknown as HTMLElement, "shown");
  t.mock.timers.tick(1_000);
  assert.deepEqual(sheetButtons(host), ["Skip 1 linked file", "Delete all 4", "Cancel"]);
  host.querySelector<HTMLButtonElement>(".shared-sheet .home-action-primary")?.focus();
  // #3 is finished: the file goes like any other, with no choice to skip it.
  view.update({ ...full, ticketsLinking: finished });
  assert.deepEqual(sheetButtons(host), ["Delete 4 files", "Cancel"]);
  assert.equal(host.querySelectorAll(".shared-linked-tickets").length, 0);
  assert.match(host.querySelector(".shared-sheet .home-action-copy")?.textContent ?? "", /Ticket #3 links to some of them/);
  assert.equal(doc.activeElement?.textContent, "Cancel");
  // The second half of a double tap lands on what is there now: nothing happens.
  press(host, "Delete 4 files");
  await settle();
  assert.equal(calls.filter((call) => call.startsWith("remove")).length, 0);
  t.mock.timers.tick(1_000);
  // #3 is opened again between the page's last list and the tap: the server, which
  // reads the tickets as it deletes, deletes nothing and the sheet stays.
  press(host, "Delete 4 files");
  await settle();
  assert.equal(calls.at(-1), "remove abcd");
  assert.equal(host.querySelectorAll(".shared-sheet").length, 1);
  assert.equal(host.querySelector(".shared-sheet [role=status]")?.textContent, "A ticket changed, so nothing was deleted. Check the tickets above and choose again.");
  view.update({ ...full, ticketsLinking: open });
  assert.deepEqual(sheetButtons(host), ["Skip 1 linked file", "Delete all 4", "Cancel"]);
  t.mock.timers.tick(1_000);
  // Skipping after #3 finished in between still keeps the skipped file: the page
  // never sends it.
  press(host, "Skip 1 linked file");
  view.update({ ...full, ticketsLinking: finished });
  await settle();
  assert.equal(calls.at(-1), "remove bcd");
  assert.equal(host.querySelectorAll(".shared-sheet").length, 0);
});

test("Delete all shown never names a terminal like Shepherdr's own words", () => {
  for (const place of ["You", "you", "Shepherdr", "Outside Herdr"]) {
    for (const agent of ["claude-code", undefined]) {
      const from = { herdr: "core" as const, place, source: review, ...(agent ? { agent } : {}) };
      const { host } = page({ files: [file("a", { from })], route: { filter: { herdr: "core", source: review } } });
      host.querySelector<HTMLButtonElement>(".shared-page-menu .workspace-menu-trigger")?.click();
      host.querySelector<HTMLButtonElement>(".shared-page-menu .workspace-menu-popover button")?.click();
      assert.deepEqual(texts(host, ".shared-sheet .home-action-copy strong"), [`${place} · ${agent ?? "terminal"}`]);
    }
  }
});

test("a gone terminal saved under two places goes by its newest in the bar and Delete all", () => {
  const gone = { herdr: "core" as const, place: "reports", source: review, agent: "claude" };
  const shared = [
    file("a", { from: { ...gone, tab: "drafts" }, shared_at: 1_000 }),
    file("b", { from: { ...gone, tab: "notes" }, shared_at: 2_000 }),
  ];
  const { host } = page({ files: shared, route: { filter: { herdr: "core", source: review } } });
  assert.equal(host.querySelector(".shared-filter p")?.textContent, "From reports / notes · claude");
  host.querySelector<HTMLButtonElement>(".shared-page-menu .workspace-menu-trigger")?.click();
  host.querySelector<HTMLButtonElement>(".shared-page-menu .workspace-menu-popover button")?.click();
  assert.equal(host.querySelector(".shared-sheet .home-action-copy")?.textContent,
    "This removes the 2 files shared from reports / notes · claude, for every device. The agent's own files stay where they were.");
});

test("the empty page says how to share, and the tray button shows only a nonzero count", () => {
  const { host, view, window } = page({ files: [] });
  assert.equal(host.querySelector(".shared-empty h2")?.textContent, "Nothing shared yet");
  assert.equal(host.querySelector(".shared-empty code")?.textContent, "shepherdr share <file>");
  assert.equal(host.querySelectorAll(".shared-empty button").length, 0);
  assert.equal(host.querySelector<HTMLElement>(".shared-page-menu")?.hidden, true);
  const action = new SharedFilesAction(window.document as unknown as Document, () => undefined, "home-shared");
  assert.equal(action.element.getAttribute("aria-label"), "Shared files");
  assert.equal(action.element.querySelector<HTMLElement>(".shared-count-badge")?.hidden, true);
  action.setCount(3);
  assert.equal(action.element.getAttribute("aria-label"), "Shared files, 3 new");
  assert.equal(action.element.querySelector(".shared-count-badge")?.textContent, "3");
  view.destroy();
  window.close();
});

test("the viewer shows a file's actions and closes when it is deleted", () => {
  const id = "a".repeat(32);
  const { calls, host, view, window, full } = page({ route: { file: id } });
  assert.equal(host.querySelector(".viewer .viewer-name")?.textContent, "a.png");
  assert.equal(host.querySelector<HTMLImageElement>(".viewer-stage img")?.getAttribute("src"), `/api/shared/${id}`);
  assert.deepEqual(texts(host, ".viewer-foot button"), ["Open terminal", "Download", "Delete"]);
  view.update({ ...full, files: full.files.slice(1) });
  assert.equal(host.querySelectorAll(".viewer").length, 0);
  assert.equal(calls.at(-1), "navigate #shared");
  view.destroy();
  window.close();
});

test("the text viewer shows a file's start and lets the browser keep it", async (context) => {
  const id = "c".repeat(32);
  const requests: string[] = [];
  context.mock.method(globalThis, "fetch", async (url: string, init: RequestInit) => {
    requests.push(`${url} ${init.cache ?? "default"} ${new Headers(init.headers).get("Range")}`);
    return new Response("notes", { status: 206, headers: { "Content-Range": "bytes 0-4/5" } });
  });
  const { host, view, window } = page({ route: { file: id } });
  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.deepEqual(requests, [`/api/shared/${id} default bytes=0-1048575`]);
  assert.equal(host.querySelector(".viewer-text")?.textContent, "notes");
  view.destroy();
  window.close();
});

// hostile is Markdown that tries to load, run or open what it shouldn't.
const hostile = [
  "---", "title: Hostile", "---", "", "# Notes", "",
  "<script>window.ran = 1</script> <img src=\"https://evil.example/a.png\"> <iframe src=\"https://evil.example\"></iframe>",
  "![pixel](https://evil.example/b.png) ![](data:image/png;base64,AAAA)",
  "[run](javascript:alert(1)) [page](data:text/html,<b>x</b>) [file](file:///etc/passwd) [near](../README.md) <javascript:alert(2)>",
  "A [real link](https://example.com/docs) and http://example.org/page.",
].join("\n");

test("a Markdown file opens Rendered, keeps HTML, images and other links as text, and shows Raw from the same read", async (context) => {
  const requests: string[] = [];
  context.mock.method(globalThis, "fetch", async (url: string) => {
    requests.push(url);
    return new Response(hostile, { status: 206, headers: { "Content-Range": `bytes 0-9/${2 << 20}` } });
  });
  const id = "c".repeat(32);
  const { host, window } = page({ route: { file: id } });
  window.HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) { this.setAttribute("open", ""); };
  await new Promise((resolve) => setTimeout(resolve, 0));
  const views = () => texts(host, ".viewer-md .t-switch button").map((name, at) => `${name} ${host.querySelectorAll(".viewer-md .t-switch button")[at]!.getAttribute("aria-pressed")}`);
  const rendered = host.querySelector<HTMLElement>(".viewer-rendered")!;
  const raw = host.querySelector<HTMLElement>(".viewer-md .viewer-text")!;
  assert.deepEqual([views(), rendered.hidden, raw.hidden], [["Rendered true", "Raw false"], false, true]);
  assert.deepEqual([...host.querySelectorAll(".viewer :is(img, script, iframe, a, object, embed, style, link, [src], [href], [style])")].map((node) => node.tagName), []);
  // Only web addresses can be tapped, also one written in HTML, which stays text.
  assert.deepEqual(texts(rendered, "[role=link]"), ["https://evil.example/a.png", "https://evil.example", "real link", "http://example.org/page"]);
  assert.match(rendered.textContent ?? "", /<script>window.ran = 1<\/script>.*pixel \(https:\/\/evil.example\/b.png\).*\[run\]\(javascript:alert\(1\)\).*\[near\]\(..\/README.md\)/s);
  assert.deepEqual([rendered.querySelector("pre")?.textContent, rendered.querySelector("h3")?.textContent], ["---\ntitle: Hostile\n---", "Notes"]);
  // Both say that only the first 1 MB shows.
  assert.equal(rendered.lastElementChild?.textContent, "Showing the first 1 MB. Download the file to see the rest.");
  // A tap right after the preview opened was meant for what was there before.
  rendered.querySelectorAll<HTMLElement>("[role=link]")[2]!.click();
  assert.equal(host.querySelector("dialog.link-sheet[open]"), null);
  // Later, a link asks first, over the preview.
  let now = Date.now() + 1000;
  context.mock.method(Date, "now", () => now);
  rendered.querySelectorAll<HTMLElement>("[role=link]")[2]!.click();
  assert.deepEqual([host.querySelector("dialog.link-sheet[open] .link-sheet-address")?.textContent, host.querySelector(".shared-layer dialog") !== null], ["https://example.com/docs", true]);
  // The rest of the tap that closed it doesn't open it again.
  now += 1000;
  [...host.querySelectorAll<HTMLButtonElement>("dialog.link-sheet button")].find((node) => node.textContent === "Cancel")!.click();
  now += 100;
  rendered.querySelectorAll<HTMLElement>("[role=link]")[2]!.click();
  assert.equal(host.querySelector("dialog.link-sheet[open]"), null);
  host.querySelector<HTMLButtonElement>(".viewer-md .t-switch button:last-child")!.click();
  assert.deepEqual([views(), rendered.hidden, raw.hidden, raw.textContent], [["Rendered false", "Raw true"], true, false, `${hostile}\n\nShowing the first 1 MB. Download the file to see the rest.`]);
  assert.deepEqual(requests, [`/api/shared/${id}`]);
});

test("a Markdown file too big to render quickly opens Raw, and Rendered shows its start", async (context) => {
  // Each task is several elements, more than a page lays out quickly in all.
  const tasks = Array.from({ length: 8000 }, (_, at) => `- [ ] task ${at}`).join("\n");
  context.mock.method(globalThis, "fetch", async () => new Response(tasks, { status: 200 }));
  const { host } = page({ route: { file: "c".repeat(32) } });
  await new Promise((resolve) => setTimeout(resolve, 0));
  const rendered = host.querySelector<HTMLElement>(".viewer-rendered")!;
  assert.deepEqual([host.querySelector(".viewer-md [aria-pressed=true]")?.textContent, rendered.hidden], ["Raw", true]);
  host.querySelector<HTMLButtonElement>(".viewer-md .t-switch button")!.click();
  const shown = rendered.querySelectorAll("li");
  assert.deepEqual([rendered.hidden, rendered.getElementsByTagName("*").length <= 30_000, shown[0]?.textContent, shown.length < 8000],
    [false, true, "not done task 0", true]);
  assert.match(rendered.lastElementChild?.textContent ?? "", /^Showing the first \d+ KB\. Download the file to see the rest\.$/);
});

test("other text has no Rendered, and a Markdown file closed or replaced while it loads shows nothing of it", async (context) => {
  const waiting = new Map<string, (text: string) => void>();
  context.mock.method(globalThis, "fetch", (url: string) => new Promise((resolve) => waiting.set(url.slice(-32), (text: string) => resolve(new Response(text, { status: 200 })))));
  const markdown = (letter: string) => file(letter, { kind: "text", name: `${letter}.markdown`, tag: "FILE" });
  const list = [...files(), markdown("e"), markdown("f"), file("g", { kind: "text", name: "g.txt", tag: "TXT" })];
  const { host, view, full } = page({ files: list, route: { file: "g".repeat(32) } });
  waiting.get("g".repeat(32))!("# plain");
  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.deepEqual([host.querySelectorAll(".viewer .t-switch").length, host.querySelector(".viewer-text")?.textContent], [0, "# plain"]);
  view.update({ ...full, files: list, route: { file: "e".repeat(32) } });
  view.update({ ...full, files: list, route: { file: "f".repeat(32) } });
  waiting.get("f".repeat(32))!("# F");
  waiting.get("e".repeat(32))!("# E");
  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.deepEqual([texts(host, ".viewer-name"), texts(host, ".viewer-rendered h3"), texts(host, ".viewer-md .viewer-text")], [["f.markdown"], ["F"], ["# F"]]);
  view.update({ ...full, files: list, route: { file: "e".repeat(32) } });
  view.update({ ...full, files: list, route: {} });
  waiting.get("e".repeat(32))!("# E");
  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.equal(host.querySelectorAll(".viewer").length, 0);
});

test("a PDF shows a card whose Download downloads the file", () => {
  const pdf = "e".repeat(32);
  const { host, window } = page({
    files: [...files(), file("e", { kind: "pdf", name: "report.pdf", tag: "PDF" })],
    route: { file: pdf },
  });
  assert.equal(host.querySelector(".viewer-doc p")?.textContent, "Download the PDF to open it in your phone's or computer's PDF viewer.");
  assert.deepEqual(texts(host, ".viewer-doc button"), ["Download"]);
  const clicked: string[] = [];
  window.HTMLAnchorElement.prototype.click = function (this: HTMLAnchorElement) {
    clicked.push(`${this.getAttribute("href")} ${this.hasAttribute("download")}`);
  };
  host.querySelector<HTMLButtonElement>(".viewer-doc button")?.click();
  assert.deepEqual(clicked, [`/api/shared/${pdf}?download=1 true`]);
});

test("audio shows its type in the list and plays in the browser's own player", () => {
  const id = "e".repeat(32);
  const audio = file("e", { kind: "audio", name: "briefing.mp3", tag: "MP3" });
  assert.equal(parseSharedMessage({ type: "shared", epoch, files: [audio] })?.[0].kind, "audio");
  const { host, view, window, full } = page({ files: [...files(), audio] });
  assert.equal(host.querySelectorAll(".shared-lists audio").length, 0);
  assert.equal(texts(host, ".shared-thumb .file-kind").includes("MP3"), true);
  view.update({ ...full, route: { file: id } });
  const player = host.querySelector<HTMLAudioElement>(".viewer-stage audio");
  assert.equal(player?.getAttribute("src"), `/api/shared/${id}`);
  assert.equal(player?.controls, true);
  assert.equal(player?.autoplay, false);
  assert.equal(host.querySelector(".viewer-doc h2")?.textContent, "briefing.mp3");
  assert.deepEqual(texts(host, ".viewer-foot button"), ["Download", "Delete"]);
  assert.equal(host.querySelectorAll(".viewer-doc button").length, 0);
  // A format the browser can't play.
  player?.dispatchEvent(new window.Event("error") as unknown as Event);
  assert.equal(host.querySelectorAll(".viewer-stage audio").length, 0);
  assert.equal(host.querySelector(".viewer-doc p")?.textContent, "This browser couldn't play this file. Download it to open it.");
  assert.deepEqual(texts(host, ".viewer-doc button"), ["Download"]);
  view.destroy();
  window.close();
});

test("an address with a file waits for the list, then opens that file", () => {
  const id = "a".repeat(32);
  const { calls, host, view, window, full } = page({ files: undefined, route: { file: id } });
  // Before the list arrives the page claims nothing and keeps the file.
  assert.equal(host.querySelector<HTMLElement>(".shared-empty")?.hidden, true);
  assert.equal(host.querySelector(".terminal-connection")?.textContent, "");
  assert.equal(host.querySelectorAll(".viewer").length, 0);
  assert.deepEqual(calls, []);
  view.update({ ...full, files: files() });
  assert.equal(host.querySelector(".viewer .viewer-name")?.textContent, "a.png");
  assert.deepEqual(calls, []);
  // An id the list really doesn't have falls back to the list.
  view.update({ ...full, files: files(), route: { file: "f".repeat(32) } });
  assert.equal(host.querySelectorAll(".viewer").length, 0);
  assert.equal(calls.at(-1), "navigate #shared");
  view.destroy();
  window.close();
});

test("a terminal outside every space is named by its own title, a placed one by its space", () => {
  const entry = (workspace: string, label: string, title: string, tabs = 1) => {
    const terminal = { actions: [], pane_id: "t4", terminal_id: "c:t4", title };
    const tab = { current: false, id: "tb1", label: "drafts", number: 1, terminals: [terminal] };
    return { tab, terminal, workspace: { actions: [], id: workspace, label, number: 1, tabs: Array(tabs).fill(tab) } } as unknown as TerminalEntry;
  };
  assert.deepEqual(terminalFrom("core", entry("other", "Other terminals", "site")), { herdr: "core", place: "site", source: "" });
  assert.deepEqual(terminalFrom("core", entry("sp1", "reports", "reports")), { herdr: "core", place: "reports", source: "" });
  assert.deepEqual(terminalFrom("core", entry("sp1", "reports", "writer", 2)), { herdr: "core", place: "reports", source: "", tab: "drafts" });
  assert.deepEqual(terminalFrom("tui", entry("other", "other", "site")), { herdr: "tui", place: "other", source: "" });
});

test("a file from a current terminal takes its live name; a gone terminal's file keeps the recorded one", () => {
  const helper = { pane_id: "t11", terminal_id: "core:t11", workspace_id: "other" };
  const shared = [
    file("a", { from: { herdr: "core", place: "claude-code 2", source: site, agent: "claude-code", current: helper } }),
    file("b", { from: { herdr: "core", place: "reports", tab: "drafts", source: review, agent: "codex", current: { ...helper, pane_id: "t9" } } }),
    file("c", { from: { herdr: "core", place: "Other terminals", source: review, agent: "claude-code" } }),
    file("d"),
  ];
  const live = (herdr: string, target: { pane_id: string }) => target.pane_id === "t11"
    ? { herdr: "core" as const, place: "claude-code", source: "", agent: "claude-code" }
    : target.pane_id === "t9" ? { herdr: "core" as const, place: "reports", source: "" } : undefined;
  const named = withLiveNames(shared, live);
  // The current terminal's live name, shown once when it is the agent's too.
  assert.equal(fromText(named[0].from, false), "claude-code");
  assert.equal(named[0].from?.source, site);
  assert.deepEqual(named[0].from?.current, helper);
  // A live place drops a recorded tab it no longer has, and keeps the saved
  // agent while the terminal reports none.
  assert.equal(fromText(named[1].from, false), "reports · codex");
  // A gone terminal keeps its recorded place; outside Herdr stays so.
  assert.equal(fromText(named[2].from, false), "Other terminals · claude-code");
  assert.equal(fromText(named[3].from, false), "Outside Herdr");
  assert.equal(named[3], shared[3]);
});

test("an agent that exits to the shell keeps its name on its files; a new agent shows its own", () => {
  const delta = { pane_id: "t7", terminal_id: "core:t7", workspace_id: "spc-delta" };
  const helper = { pane_id: "t11", terminal_id: "core:t11", workspace_id: "other" };
  const shared = [
    file("a", { from: { herdr: "core", place: "delta", source: site, agent: "claude", current: delta }, shared_at: 2_000 }),
    file("b", { from: { herdr: "core", place: "Other terminals", source: review, agent: "claude", current: helper }, shared_at: 1_000 }),
  ];
  const plain = (herdr: string, target: { pane_id: string }) => target.pane_id === "t7"
    ? { herdr: "core" as const, place: "delta", source: "" }
    : { herdr: "core" as const, place: "bash", source: "" };
  const exited = withLiveNames(shared, plain);
  assert.deepEqual(exited.map((item) => fromText(item.from, false)), ["delta · claude", "bash · claude"]);
  const { host, view, full } = page({ files: exited, sort: "agent" });
  assert.deepEqual(texts(host, ".shared-group-heading"), ["delta · claude · 1", "bash · claude · 1"]);
  // Another agent now runs there: its live name wins.
  const codex = withLiveNames(shared, (herdr, target) => ({ ...plain(herdr, target), agent: "codex" }));
  view.update({ ...full, files: codex });
  assert.deepEqual(texts(host, ".shared-group-heading"), ["delta · codex · 1", "bash · codex · 1"]);
});

test("a gone terminal outside every space goes by Other terminals in its rows, bar and group", () => {
  const gone = { herdr: "core" as const, place: "Other terminals", source: review, agent: "claude-code" };
  const shared = [file("a", { from: gone }), file("b", { from: { ...gone, source: site, place: "reports" } })];
  const { host, view, full } = page({ files: shared, route: { filter: { herdr: "core", source: review } } });
  assert.equal(host.querySelector(".shared-filter p")?.textContent, "From Other terminals · claude-code");
  assert.deepEqual(texts(host, ".shared-from"), ["Other terminals · claude-code"]);
  view.update({ ...full, route: {}, sort: "agent" });
  assert.deepEqual(texts(host, ".shared-group-heading"), ["Other terminals · claude-code · 1", "reports · claude-code · 1"]);
  // Its files are gone too: the filter names no one.
  view.update({ ...full, files: [shared[1]] });
  assert.equal(host.querySelector(".shared-empty h2")?.textContent, "Nothing shared from this terminal");
});

test("the list shows small previews, and the original where there is none", () => {
  const { host, view, full } = page({
    files: [
      file("a"),
      file("b", { name: "b.svg", tag: "SVG" }),
      file("c", { name: "c.avif", tag: "AVIF" }),
      file("d", { name: "d.jpeg", tag: "JPG" }),
    ],
  });
  const original = (id: string) => `/api/shared/${id.repeat(32)}`;
  const images = () => [...host.querySelectorAll<HTMLImageElement>(".shared-thumb img")].map((image) => image.getAttribute("src"));
  assert.deepEqual(images(), [`${original("a")}/thumb`, original("b"), original("c"), `${original("d")}/thumb`]);
  assert.equal(host.querySelector(".shared-thumb img")?.getAttribute("loading"), "lazy");
  // No thumbnail: the row shows the original, once.
  host.querySelector(".shared-thumb img")?.dispatchEvent(new (host.ownerDocument.defaultView!.Event)("error") as unknown as Event);
  assert.equal(images()[0], original("a"));
  view.update({ ...full, route: { file: "d".repeat(32) } });
  assert.equal(host.querySelector(".viewer-stage img")?.getAttribute("src"), original("d"));
});

test("deleted files are asked for again past the cache, and a failure is ignored", async () => {
  const original = globalThis.fetch;
  const requests: string[] = [];
  globalThis.fetch = async (url, options) => {
    requests.push(`${options?.method ?? "GET"} ${url} ${options?.cache}`);
    if (requests.length === 1) throw new TypeError("offline");
    return new Response("404 page not found", { status: 404 });
  };
  try {
    const ids = Array.from({ length: 12 }, (_, index) => index.toString(16).repeat(32));
    await clearBrowserCopies(ids);
    assert.equal(requests.length, 36);
    for (const id of ids) {
      for (const end of ["", "?download=1", "/thumb"]) assert.equal(requests.includes(`GET /api/shared/${id}${end} reload`), true);
    }
  } finally {
    globalThis.fetch = original;
  }
});
