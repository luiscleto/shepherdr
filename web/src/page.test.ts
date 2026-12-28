import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test, { type TestContext } from "node:test";

import { build } from "esbuild";
import { Window } from "happy-dom";

// The whole page, bundled as the browser loads it, because signing out and going
// from page to page are its own work. Browsers have no Node Buffer.
const bundle = await build({
  bundle: true, define: { Buffer: "undefined" }, entryPoints: ["src/main.ts"], format: "esm", loader: { ".css": "empty" }, write: false,
});

// It keeps to real time, also while a test stops the page's clock.
const realNow = Date.now.bind(Date);
const until = async (ready: () => boolean) => {
  for (const deadline = realNow() + 10_000; !ready() && realNow() < deadline;) await new Promise((resolve) => setTimeout(resolve, 1));
};

// openPage loads the page at a ticket, with one project. saves are the projects
// and tickets on their way, for a test to answer.
let pages = 0;
async function openPage(t: TestContext, stored: Record<string, string> = {}) {
  const browser = new Window({ url: "http://localhost/#ticket=1" });
  for (const [key, value] of Object.entries(stored)) browser.localStorage.setItem(key, value);
  const document = browser.document as unknown as Document;
  document.body.innerHTML = '<main id="app"></main><div id="access"></div><div id="notifications"></div>';
  const epoch = "0123456789abcdef0123456789abcdef";
  const who = { kind: "person" };
  const summary = {
    asked_at: 1, asked_by: who, changed_at: 1, changes: 1, files: [], kind: "decision", number: 1, options: ["A", "B"], projects: [], revision: 1,
    state: "for_you", title: "Which?", watchers: [], written_by: who,
  };
  const project = { by: who, id: "a".repeat(16), name: "Game", revision: 1, spaces: [] };
  const saves: Array<(reply: Response) => void> = [];
  let signedIn = true;
  const sockets: Socket[] = [];
  const list = (spaces: unknown[], more: object = {}) => new MessageEvent("message", { data: JSON.stringify({ epoch, gone: [], latest: [], projects: [project], spaces, tickets: [{ ...summary, ...more }], type: "tickets" }) });
  class Socket extends EventTarget {
    readyState = 1;
    constructor() {
      super();
      sockets.push(this);
      setTimeout(() => {
        this.dispatchEvent(new Event("open"));
        this.dispatchEvent(list([]));
      });
    }
    close(): void {
      if (this.readyState === 3) return;
      this.readyState = 3;
      this.dispatchEvent(new Event("close"));
    }
    send(): void {}
  }
  Object.assign(Socket, { CLOSED: 3, CLOSING: 2, CONNECTING: 0, OPEN: 1 });
  class Assertion {
    authenticatorData = new ArrayBuffer(1);
    clientDataJSON = new ArrayBuffer(1);
    signature = new ArrayBuffer(1);
  }
  const passkey = { getClientExtensionResults: () => ({}), id: "key", rawId: new ArrayBuffer(1), response: new Assertion(), type: "public-key" };
  const globals: Record<string, unknown> = {
    AuthenticatorAssertionResponse: Assertion,
    document,
    fetch: async (path: string) => {
      if (path === "/api/tickets/1") return Response.json({ ticket: { ...summary, trail: [{ at: 1, what: "asked", who }] } });
      if (path === "/api/tickets/projects/save" || path === "/api/tickets/new") return new Promise<Response>((resolve) => saves.push(resolve));
      if (path === "/api/auth/sign-in/finish") signedIn = true;
      if (path.startsWith("/api/auth/sign-in/")) return Response.json({ publicKey: {} });
      return Response.json({}, { status: path === "/api/devices" ? signedIn ? 200 : 401 : 404 });
    },
    history: browser.history,
    HTMLElement: browser.HTMLElement,
    navigator: browser.navigator,
    ResizeObserver: browser.ResizeObserver,
    WebSocket: Socket,
    window: browser,
  };
  Object.defineProperty(browser.navigator, "credentials", { value: { get: async () => passkey } });
  Object.assign(browser, { fetch: globals.fetch, WebSocket: Socket });
  // This also ends the timers the page has running, which need the globals.
  t.after(() => browser.happyDOM.close());
  for (const [name, value] of Object.entries(globals)) {
    const before = Object.getOwnPropertyDescriptor(globalThis, name);
    Object.defineProperty(globalThis, name, { configurable: true, value, writable: true });
    t.after(() => before ? Object.defineProperty(globalThis, name, before) : Reflect.deleteProperty(globalThis, name));
  }
  await import(`data:text/javascript;base64,${Buffer.from(bundle.outputFiles[0]!.contents).toString("base64")}#${pages++}`);

  const button = (text: string) => Array.from(document.querySelectorAll("button")).find(({ textContent }) => textContent === text);
  const go = async (hash: string, ready: () => boolean) => {
    browser.location.hash = hash;
    await until(ready);
  };
  const signOut = () => {
    signedIn = false;
    sockets.at(-1)!.close();
  };
  // save presses Save in the open sheet. The ticket behind it has its own.
  const save = () => document.querySelector<HTMLButtonElement>(".home-action-form .home-action-primary")!.click();
  // escape is one press of the key, where the focus is.
  const escape = () => (document.activeElement ?? document.body).dispatchEvent(new browser.KeyboardEvent("keydown", { bubbles: true, key: "Escape" }) as never);
  // home sends one complete Home with one terminal, called Builder.
  const home = () => {
    const none = { blocked_count: 0, error_count: 0, working_count: 0, workspaces: [] };
    const terminal = { actions: [], manual_name: "Builder", pane_id: "p1", terminal_id: "t1", title: "Builder" };
    const workspace = {
      actions: [], agent_counts: {}, checkout_path: "/work", group_agent_counts: {}, id: "w1", label: "Work", number: 1,
      tabs: [{ current: true, id: "b1", label: "Main", number: 1, terminals: [terminal] }], worktrees: [],
    };
    const side = (here: boolean) => ({
      can_open_terminals: here, connection: here ? "live" : "not_running", gap: 0, has_home: here, herdr_version: here ? "0.1.23" : "",
      home: here ? { ...none, workspaces: [workspace] } : none, last_known: false,
    });
    sockets.at(-1)!.dispatchEvent(new MessageEvent("message", { data: JSON.stringify({ core: side(true), epoch, tui: side(false) }) }));
  };
  // inSpace puts that terminal in a space, so its page has a Tickets button.
  const inSpace = () => sockets.at(-1)!.dispatchEvent(list([{ herdr: "core", id: "w1", key: "b".repeat(16), name: "Work" }]));
  // told sends the list with how telling the ticket's agent went.
  const told = (delivery: object) => sockets.at(-1)!.dispatchEvent(list([], { delivery }));
  return { button, document, escape, go, home, inSpace, save, saves, signedIn: () => signedIn, signOut, told, window: browser };
}

test("signing out forgets what was written on a ticket and not sent", async (t) => {
  const { button, document, go, signedIn, signOut } = await openPage(t);
  const comment = () => document.querySelector<HTMLTextAreaElement>(".cols:not([hidden]) .t-comment textarea");
  const signIn = () => button("Sign in with a passkey");
  await until(() => comment() !== null);
  comment()!.value = "Not sent";
  // Home keeps it, so only signing out can have forgotten it.
  await go("", () => comment() === null);
  await go("#ticket=1", () => comment() !== null);
  assert.equal(comment()?.value, "Not sent");

  signOut();
  await until(() => signIn() !== undefined);
  assert.equal(comment(), null);
  signIn()!.click();
  await until(() => signedIn() && signIn() === undefined);
  await go("#ticket=1", () => comment() !== null);
  assert.equal(comment()?.value, "");
});

for (const sheet of ["Edit project", "New ticket"]) {
  test(`${sheet} stays over the next page while it is saved, keeps the focus, and says when it failed`, async (t) => {
    const { button, document, go, save, saves } = await openPage(t);
    const main = document.querySelector("#app")!;
    const shown = () => document.querySelector(".home-action-title")?.textContent;
    const focused = () => document.querySelector(".shared-sheet > .home-action-panel")?.contains(document.activeElement) === true;
    const name = () => document.querySelector<HTMLInputElement>(".home-action-form input")!;
    const opens = sheet === "New ticket" ? ["New ticket"] : ["Edit projects", "GameNo spaces"];
    await until(() => button("New ticket")?.hidden === false);
    if (sheet === "Edit project") document.querySelector<HTMLButtonElement>(".t-filter")!.click();
    for (const text of opens) button(text)!.click();
    assert.deepEqual([shown(), main.hasAttribute("inert")], [sheet, true]);
    name().value = "Not saved yet";
    save();
    await until(() => saves.length === 1);
    // Safari doesn't focus a button that is clicked.
    (document.activeElement as HTMLElement).blur();
    await go("", () => document.querySelector(".t-comment") === null);
    assert.deepEqual([shown(), name()?.value, main.hasAttribute("inert"), focused()], [sheet, "Not saved yet", true, true]);
    saves[0]!(Response.json({ reason: "invalid", text: "that name is too long" }, { status: 400 }));
    const said = () => document.querySelector(".home-action-form > [role=status].home-action-help:not([hidden])")?.textContent;
    await until(() => said() !== undefined);
    assert.deepEqual([said(), name().value, focused()], ["That name is too long.", "Not saved yet", true]);
    button("Cancel")!.click();
    assert.deepEqual([shown(), main.hasAttribute("inert")], [undefined, false]);
  });
}

test("a project that couldn't be saved says so after a New ticket is created meanwhile", async (t) => {
  const { button, document, go, save, saves } = await openPage(t);
  const shown = () => document.querySelector(".home-action-title")?.textContent;
  const name = () => document.querySelector<HTMLInputElement>(".home-action-form input")!;
  await until(() => button("New ticket")?.hidden === false);
  document.querySelector<HTMLButtonElement>(".t-filter")!.click();
  button("Edit projects")!.click();
  button("GameNo spaces")!.click();
  name().value = "Not saved yet";
  save();
  await until(() => saves.length === 1);
  await go("#tickets", () => document.querySelector(".t-comment") === null);
  button("Cancel")!.click();
  button("New ticket")!.click();
  name().value = "Fix the lamp";
  saves[0]!(Response.json({ reason: "invalid", text: "that name is too long" }, { status: 400 }));
  button("Create ticket")!.click();
  await until(() => saves.length === 2);
  assert.equal(shown(), "New ticket");
  saves[1]!(await fetch("/api/tickets/1"));
  await until(() => shown() === "Edit project");
  assert.deepEqual([shown(), name()?.value, window.location.hash], ["Edit project", "Not saved yet", "#tickets"]);
  assert.equal(document.querySelector(".home-action-form > [role=status].home-action-help:not([hidden])")?.textContent, "That name is too long.");
});

test("creating a ticket stays on the page, says so without taking the focus, and Open goes to it", async (t) => {
  const { button, document, go, home, saves, told } = await openPage(t);
  const notice = document.querySelector<HTMLElement>(".created-notice")!;
  const said = () => notice.classList.contains("gone") ? undefined : notice.querySelector("span")!.textContent;
  const create = async () => {
    const opener = button("New ticket")!;
    opener.focus();
    opener.click();
    document.querySelector<HTMLInputElement>(".home-action-form input")!.value = "Fix the lamp";
    const count = saves.length;
    button("Create ticket")!.click();
    await until(() => saves.length > count);
    saves.at(-1)!(await fetch("/api/tickets/1"));
    await until(() => said() !== undefined);
    return opener;
  };
  await until(() => button("New ticket")?.hidden === false);
  await go("#tickets", () => document.querySelector(".t-comment") === null);
  const opener = await create();
  assert.deepEqual([said(), window.location.hash, document.activeElement === opener], ["Ticket #1 created", "#tickets", true]);
  // The live list then says how telling its agent went.
  told({ result: "not_sent", why: "blocked" });
  assert.deepEqual([said(), document.activeElement === opener], ["Ticket #1 created. Not sent: its agent was blocked", true]);
  // It doesn't follow to another page.
  home();
  await go("", () => document.querySelector(".tickets-page") === null);
  assert.equal(said(), undefined);
  await go("#tickets", () => document.querySelector(".tickets-page") !== null);
  await new Promise((resolve) => setTimeout(resolve, 600));
  told({ result: "sending" });
  await create();
  // The rest of a double tap on Create ticket, or a tap meant for what was there,
  // doesn't press Open.
  button("Open")!.click();
  assert.equal(window.location.hash, "#tickets");
  await new Promise((resolve) => setTimeout(resolve, 600));
  button("Open")!.click();
  await until(() => document.querySelector(".t-comment") !== null);
  assert.deepEqual([window.location.hash, said()], ["#ticket=1", undefined]);
});

test("on Terminal the notice of a new ticket is with the terminal's other notices, under the header and its menus", async (t) => {
  const { button, document, go, home, inSpace, saves, told } = await openPage(t);
  Object.defineProperty(document, "fonts", { value: { load: () => new Promise(() => undefined) } });
  await until(() => button("New ticket")?.hidden === false);
  inSpace();
  home();
  await go("#terminal=p1&herdr=core", () => document.querySelector(".terminal-tickets [role=menuitem]") !== null);
  const address = window.location.hash;
  button("New ticket")!.click();
  document.querySelector<HTMLInputElement>(".home-action-form input")!.value = "Fix the lamp";
  button("Create ticket")!.click();
  await until(() => saves.length === 1);
  saves[0]!(await fetch("/api/tickets/1"));
  const shown = () => Array.from(document.querySelectorAll(".created-notice:not(.gone)"));
  await until(() => shown().length > 0);
  assert.deepEqual(shown().map((node) => [node.parentElement?.className, node.querySelector("span")?.textContent]), [["terminal-notices", "Ticket #1 created"]]);
  assert.deepEqual([shown()[0]!.contains(document.activeElement), window.location.hash], [false, address]);
  told({ result: "unconfirmed" });
  assert.equal(shown()[0]!.querySelector("span")?.textContent, "Ticket #1 created. Couldn't confirm it was sent");
  await new Promise((resolve) => setTimeout(resolve, 600));
  document.querySelector<HTMLButtonElement>('.terminal-notices [aria-label="Open ticket #1"]')!.click();
  await until(() => document.querySelector(".t-comment") !== null);
  assert.deepEqual([window.location.hash, shown().length], ["#ticket=1", 0]);
});

test("Terminal's Assigned to this terminal is All tickets in the address, whatever this browser chose", async (t) => {
  const { button, document, go, home, inSpace } = await openPage(t);
  Object.defineProperty(document, "fonts", { value: { load: () => new Promise(() => undefined) } });
  const all = () => document.querySelector(".t-switch [aria-pressed=true]")?.textContent;
  const item = () => Array.from(document.querySelectorAll<HTMLButtonElement>(".terminal-tickets [role=menuitem]")).find(({ textContent }) => textContent === "Assigned to this terminal");
  await until(() => button("New ticket")?.hidden === false);
  inSpace();
  home();
  await go("#tickets", () => document.querySelector(".t-comment") === null);
  assert.equal(all(), "For you · 1");
  await go("#terminal=p1&herdr=core", () => item() !== undefined);
  item()!.click();
  await until(() => all() !== undefined);
  const address = "#tickets&assigned=core&pane=p1&terminal_id=t1&list=all";
  assert.deepEqual([window.location.hash, all()], [address, "All tickets"]);
  // Elsewhere it is still For you, and here it isn't.
  await go("#tickets", () => all() !== "All tickets");
  assert.equal(all(), "For you · 1");
  await go(address, () => all() === "All tickets");
  assert.equal(all(), "All tickets");
  // Places opened from there keep the list, and so does a list chosen there.
  button("Show all")!.click();
  assert.equal(window.location.hash, "#tickets&list=all");
  await until(() => document.querySelector(".t-row") !== null);
  document.querySelector<HTMLButtonElement>(".t-row")!.click();
  await until(() => window.location.hash !== "#tickets&list=all");
  assert.equal(window.location.hash, "#ticket=1&list=all");
  button("For you · 1")!.click();
  assert.deepEqual([window.location.hash, all()], ["#ticket=1&list=for_you", "For you · 1"]);
});

test("a phone's Settings has nothing about the terminal, and an old choice there is forgotten", async (t) => {
  const { button, document, go, window } = await openPage(t, { "shepherdr.terminal.screen-reader": "on", "shepherdr.terminal.view": "terminal" });
  Object.assign(window, { matchMedia: () => ({ matches: true }) });
  const settings = () => document.querySelector<HTMLButtonElement>('#app button[aria-label="Settings"]');
  await go("", () => settings() !== null);
  settings()!.click();
  await until(() => button("For your agents") !== undefined);
  assert.equal(button("Terminal") === undefined, true);
  assert.equal(document.querySelector("#notifications")!.textContent!.includes("creen reader"), false);
  assert.equal(window.localStorage.getItem("shepherdr.terminal.screen-reader"), null);
  assert.equal(window.localStorage.getItem("shepherdr.terminal.view"), "terminal");
});

test("one Escape closes Settings, and then shows the ticket that couldn't be created behind it", async (t) => {
  const { button, document, escape, go, saves } = await openPage(t);
  const shown = () => document.querySelector(".home-action-title, #settings-title")?.textContent;
  const name = () => document.querySelector<HTMLInputElement>(".home-action-form input")!;
  const settings = () => document.querySelector<HTMLButtonElement>('#app button[aria-label="Settings"]');
  await until(() => button("New ticket")?.hidden === false);
  button("New ticket")!.click();
  name().value = "Fix the lamp";
  button("Create ticket")!.click();
  await until(() => saves.length === 1);
  button("Cancel")!.click();
  await go("", () => settings() !== null);
  settings()!.click();
  saves[0]!(Response.json({ reason: "invalid", text: "that title is too long" }, { status: 400 }));
  await new Promise((resolve) => setTimeout(resolve, 20));
  assert.equal(shown(), "Settings");
  escape();
  await until(() => shown() !== undefined);
  assert.deepEqual([shown(), name()?.value], ["New ticket", "Fix the lamp"]);
  assert.equal(document.querySelector(".home-action-form > [role=status].home-action-help:not([hidden])")?.textContent, "That title is too long.");
});

test("one Escape closes a project sheet that came back, and not the ticket's sheet under it", async (t) => {
  const { button, document, escape, save, saves } = await openPage(t);
  const shown = () => Array.from(document.querySelectorAll(".home-action-title"), ({ textContent }) => textContent);
  await until(() => button("New ticket")?.hidden === false && document.querySelector(".t-comment") !== null);
  document.querySelector<HTMLButtonElement>(".t-filter")!.click();
  button("Edit projects")!.click();
  button("GameNo spaces")!.click();
  save();
  await until(() => saves.length === 1);
  button("Cancel")!.click();
  button("Close")!.click();
  document.querySelector<HTMLButtonElement>('[aria-label="More for this ticket"]')!.click();
  button("Delete")!.click();
  assert.deepEqual(shown(), ["Delete #1?"]);
  saves[0]!(Response.json({ reason: "invalid", text: "that name is too long" }, { status: 400 }));
  await until(() => shown().length === 2);
  const now = Date.now();
  t.mock.method(Date, "now", () => now + 600);
  escape();
  assert.deepEqual(shown(), ["Delete #1?"]);
  escape();
  assert.deepEqual(shown(), []);
});

test("Settings keeps the focus from the page under it, and signing out gives the page back", async (t) => {
  const { button, document, go, signOut } = await openPage(t);
  const main = document.querySelector("#app")!;
  const settings = () => document.querySelector<HTMLButtonElement>('#app button[aria-label="Settings"]');
  await until(() => document.querySelector(".t-comment") !== null);
  await go("", () => settings() !== null);
  settings()!.click();
  assert.equal(main.hasAttribute("inert"), true);
  button("Close")!.click();
  assert.equal(main.hasAttribute("inert"), false);
  settings()!.click();
  signOut();
  await until(() => button("Sign in with a passkey") !== undefined);
  assert.deepEqual([document.querySelector(".notification-layer") === null, main.hasAttribute("inert")], [true, false]);
});

test("the second half of a double tap on a terminal on Home presses nothing on its page", async (t) => {
  const { document, go, home } = await openPage(t);
  // The terminal itself waits for its fonts, so only the page around it shows.
  Object.defineProperty(document, "fonts", { value: { load: () => new Promise(() => undefined) } });
  const row = () => document.querySelector<HTMLButtonElement>("button[data-pane-id=p1]");
  const sendKeys = () => document.querySelector<HTMLButtonElement>(".terminal-send-keys");
  const opened = () => document.querySelector<HTMLDialogElement>(".keys-sheet")?.open;
  await go("", () => document.querySelector('#app button[aria-label="Settings"]') !== null);
  home();
  await until(() => row() !== null);
  // The clock moves only when the test says, however slow the machine.
  const started = Date.now();
  let passed = 0;
  t.mock.method(Date, "now", () => started + passed);
  passed = 10_000;
  row()!.click();
  await until(() => sendKeys() !== null);
  sendKeys()!.click();
  assert.equal(opened(), false);
  passed += 600;
  sendKeys()!.click();
  assert.equal(opened(), true);
});

test("Back on a ticket or a list returns to the page the person came from, whatever they did there", async (t) => {
  const { button, document, go, home, inSpace } = await openPage(t);
  Object.defineProperty(document, "fonts", { value: { load: () => new Promise(() => undefined) } });
  // The clock moves only when the test says, however slow the machine.
  const started = Date.now();
  let passed = 0;
  t.mock.method(Date, "now", () => started + passed);
  const at = async (hash: string) => {
    await until(() => window.location.hash === hash);
    // The page itself follows a moment later.
    await new Promise((resolve) => setTimeout(resolve, 20));
    passed += 600;
    return window.location.hash;
  };
  const back = () => Array.from(document.querySelectorAll<HTMLButtonElement>(".terminal-home"))
    .find((node) => node.closest(window.location.hash.startsWith("#ticket=") ? ".tickets-open" : ".tickets-side"))!;
  const item = () => Array.from(document.querySelectorAll<HTMLButtonElement>(".terminal-tickets [role=menuitem]")).find(({ textContent }) => textContent === "Assigned to this terminal");
  await until(() => button("New ticket")?.hidden === false);
  inSpace();
  home();

  // Opened directly, a ticket goes to the list and a list goes Home.
  back().click();
  assert.equal(await at("#tickets"), "#tickets");
  assert.equal(back().textContent, "Home");
  back().click();
  assert.equal(await at(""), "");

  const terminal = "#terminal=p1&herdr=core";
  await go(terminal, () => item() !== undefined);
  item()!.click();
  const list = "#tickets&assigned=core&pane=p1&terminal_id=t1&list=all";
  await at(list);
  assert.equal(back().textContent, "Back");
  button("Show all")!.click();
  await at("#tickets&list=all");
  document.querySelector<HTMLButtonElement>(".t-row")!.click();
  await at("#ticket=1&list=all");
  // A double tap goes back once.
  const twice = back();
  twice.click();
  twice.click();
  assert.equal(await at("#tickets&list=all"), "#tickets&list=all");
  back().click();
  assert.equal(await at(list), list);
  back().click();
  assert.equal(await at(terminal), terminal);
  assert.equal(item() !== undefined, true);
});

// If the focus left what is typed in before the click, a phone's keyboard would
// close, the page move, and the click miss the button.
test("a finger on a button takes the focus from what is typed in only with the click", async (t) => {
  const { button, document, window } = await openPage(t);
  await until(() => button("New ticket")?.hidden === false);
  button("New ticket")!.click();
  const title = document.querySelector<HTMLInputElement>(".home-action-form input")!;
  const cancel = button("Cancel")!;
  // send says whether the browser would still do what the event does by itself.
  const send = (type: string, target: Element, pointerType?: string) => target.dispatchEvent(Object.assign(new window.MouseEvent(type, { bubbles: true, cancelable: true }), { pointerType }) as never);
  const focused = () => document.activeElement === title ? "title" : document.activeElement === cancel ? "Cancel" : "other";
  let atClick = "";
  cancel.addEventListener("click", (event) => { atClick = focused(); event.stopImmediatePropagation(); }, true);

  for (const pointer of ["mouse", "pen"]) {
    title.focus();
    send("pointerdown", cancel, pointer);
    assert.equal(send("mousedown", cancel), true, pointer);
  }
  // Nothing typed is at stake, so the browser does as ever.
  title.blur();
  send("pointerdown", cancel, "touch");
  assert.equal(send("mousedown", cancel), true);
  // On what is typed in itself, too.
  title.focus();
  send("pointerdown", title, "touch");
  assert.equal(send("mousedown", title), true);

  send("pointerdown", cancel, "touch");
  assert.deepEqual([send("mousedown", cancel), focused()], [false, "title"]);
  send("click", cancel);
  assert.equal(atClick, "Cancel");
  // A click without a finger, such as a key's, moves no focus.
  title.focus();
  send("click", cancel);
  assert.equal(atClick, "title");
});

// Firefox sends "Origin: null" for a POST in these modes, since Shepherdr's pages
// send no referrer, and Shepherdr refuses it. Without a mode every browser sends
// the page's address.
test("no request of the page sets a mode that hides its address in Firefox", () => {
  const page = bundle.outputFiles[0].text + readFileSync(new URL("./service-worker.js", import.meta.url), "utf8");
  assert.deepEqual(page.match(/\bmode["']?\s*:\s*["'`](?:same-origin|no-cors)["'`]/g), null);
});
