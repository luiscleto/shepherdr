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
import { SharedFilesAction, SharedPage, type SharedPageModel } from "./shared-view.ts";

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

function page(model: Partial<SharedPageModel> = {}) {
  const window = new Window({ url: "http://localhost/" });
  const host = window.document.createElement("main");
  window.document.body.append(host);
  const calls: string[] = [];
  const view = new SharedPage(host as unknown as HTMLElement, {
    askForFile: () => calls.push("ask"),
    back: () => calls.push("back"),
    navigate: (route) => calls.push(`navigate ${sharedHash(route)}`),
    openTerminal: (herdr, target) => calls.push(`terminal ${herdr} ${target.pane_id}`),
    remove: async (ids) => { calls.push(`remove ${ids.length}`); return true; },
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
  assert.equal(calls.at(-1), "remove 1");
  assert.equal(host.querySelectorAll(".shared-sheet").length, 0);
  view.destroy();
  window.close();
});

test("deleting a file that tickets link to says which tickets", () => {
  const { host, view, full } = page({ ticketsLinking: (ids) => ids.length === 1 ? [14] : [3, 14] });
  const copy = () => host.querySelector(".shared-sheet .home-action-copy")?.textContent ?? "";
  const openMenu = () => {
    host.querySelector<HTMLButtonElement>(".shared-item .workspace-menu-trigger")?.click();
    [...host.querySelectorAll<HTMLButtonElement>(".shared-item .workspace-menu-popover button")].find((node) => node.textContent === "Delete")?.click();
  };
  openMenu();
  assert.match(copy(), / Ticket #14 links to it and will show only its name\.$/);
  view.update({ ...full, ticketsLinking: () => [3, 9, 14] });
  openMenu();
  assert.match(copy(), / Tickets #3, #9 and #14 link to it and will show only its name\.$/);
  view.update({ ...full, ticketsLinking: () => [3, 14] });
  host.querySelector<HTMLButtonElement>(".shared-page-menu .workspace-menu-trigger")?.click();
  host.querySelector<HTMLButtonElement>(".shared-page-menu .workspace-menu-popover button")?.click();
  assert.match(copy(), / Tickets #3 and #14 link to some of them and will show only their names\.$/);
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
