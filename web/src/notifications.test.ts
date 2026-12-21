import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test, { type TestContext } from "node:test";
import { runInNewContext } from "node:vm";

import { Window } from "happy-dom";

import { sheetJustClosed } from "./dom.ts";
import { HomeView } from "./home-view.ts";
import {
  defaultNotificationEvents,
  NotificationsController,
  type BrowserPushSubscription,
  type NotificationAPI,
  type NotificationConfig,
  type NotificationEvents,
  type NotificationPlatform,
  type PushSubscriptionData,
} from "./notifications.ts";
import { parseTerminalRoute, terminalRouteOutcome } from "./terminal-route.ts";

class FakeSubscription implements BrowserPushSubscription {
  unsubscribed = false;

  data(): PushSubscriptionData {
    return {
      endpoint: "https://push.example/browser-one",
      expirationTime: null,
      keys: { auth: "auth-key", p256dh: "p256dh-key" },
    };
  }

  async unsubscribe(): Promise<boolean> {
    this.unsubscribed = true;
    return true;
  }
}

class FakePlatform implements NotificationPlatform {
  dismissedValue = false;
  ios = false;
  permissionValue: NotificationPermission = "default";
  requestResult: NotificationPermission = "granted";
  requestCount = 0;
  workerRefreshCount = 0;
  subscription: FakeSubscription | undefined;
  supportedValue = true;

  dismissed(): boolean { return this.dismissedValue; }
  dismiss(): void { this.dismissedValue = true; }
  iosBrowserTab(): boolean { return this.ios; }
  permission(): NotificationPermission { return this.permissionValue; }
  supported(): boolean { return this.supportedValue; }
  async existingSubscription(): Promise<BrowserPushSubscription | undefined> { return this.subscription; }
  async requestPermission(): Promise<NotificationPermission> {
    this.requestCount++;
    this.permissionValue = this.requestResult;
    return this.requestResult;
  }
  async refreshWorker(): Promise<void> { this.workerRefreshCount++; }
  async subscribe(): Promise<BrowserPushSubscription> {
    this.subscription = new FakeSubscription();
    return this.subscription;
  }
}

class FakeAPI implements NotificationAPI {
  configValue: NotificationConfig = { setup: false };
  enabled = false;
  events = { ...defaultNotificationEvents };
  saved: Array<{ events: NotificationEvents; subscription: PushSubscriptionData }> = [];

  async config(): Promise<NotificationConfig> { return this.configValue; }
  async read(): Promise<{ enabled: boolean; events: NotificationEvents }> {
    return { enabled: this.enabled, events: { ...this.events } };
  }
  async remove(): Promise<void> { this.enabled = false; }
  async save(subscription: PushSubscriptionData, events: NotificationEvents): Promise<void> {
    this.enabled = true;
    this.events = { ...events };
    this.saved.push({ events: { ...events }, subscription });
  }
}

async function settle(): Promise<void> {
  for (let index = 0; index < 8; index++) await Promise.resolve();
}

function notificationView(touch = false) {
  const window = new Window({ url: "https://shepherdr.example/" });
  const root = window.document.createElement("div");
  window.document.body.append(root);
  const api = new FakeAPI();
  const platform = new FakePlatform();
  const storage = window.localStorage as unknown as Storage;
  const controller = new NotificationsController(root, api, platform, { touch: () => touch, storage: () => storage });
  return { api, controller, platform, root, storage, window };
}

function buttonWithText(root: ParentNode, text: string): HTMLButtonElement {
  const button = Array.from(root.querySelectorAll<HTMLButtonElement>("button"))
    .find((candidate) => candidate.textContent === text);
  if (!button) throw new Error(`missing button ${text}`);
  return button;
}

// presser taps a button, and lets the time pass in which Settings ignores taps.
// The clock moves only then, however slow the machine.
function presser(t: TestContext, root: ParentNode): (text: string) => void {
  const started = Date.now();
  let passed = 0;
  t.mock.method(Date, "now", () => started + passed);
  return (text) => {
    buttonWithText(root, text).click();
    passed += 600;
  };
}

function serviceWorkerHarness(homeClientPresent = true) {
  type Listener = (event: Record<string, unknown>) => void;
  const listeners = new Map<string, Listener>();
  let closed = 0;
  let focused = 0;
  let matched = 0;
  let navigated = "";
  let opened = "";
  let shownBody = "";
  let shownDestination = "";
  let shownTitle = "";
  let claimed = 0;
  let skipped = 0;
  const client = {
    url: "https://shepherdr.example/",
    async focus() { focused++; return client; },
    async navigate(destination: string) { navigated = destination; return client; },
  };
  const scope = {
    addEventListener(name: string, listener: Listener) { listeners.set(name, listener); },
    async skipWaiting() { skipped++; },
    clients: {
      async claim() { claimed++; },
      async matchAll() { matched++; return homeClientPresent ? [client] : []; },
      async openWindow(destination: string) { opened = destination; return client; },
    },
    location: { origin: "https://shepherdr.example" },
    registration: {
      async showNotification(title: string, options: { body: string; data: { destination: string } }) {
        shownTitle = title;
        shownBody = options.body;
        shownDestination = options.data.destination;
      },
    },
  };
  runInNewContext(readFileSync(new URL("./service-worker.js", import.meta.url), "utf8"), {
    self: scope,
    URL,
    URLSearchParams,
  });

  async function lifecycle(name: "activate" | "install"): Promise<void> {
    let work: Promise<unknown> | undefined;
    listeners.get(name)?.({ waitUntil(value: Promise<unknown>) { work = value; } });
    if (!work) throw new Error(`${name} handler did not register work`);
    await work;
  }

  async function push(payload: unknown): Promise<void> {
    let work: Promise<unknown> | undefined;
    const event: Record<string, unknown> = {
      data: { json: () => payload },
      waitUntil(value: Promise<unknown>) { work = value; },
    };
    listeners.get("push")?.(event);
    if (!work) throw new Error("push handler did not register work");
    await work;
  }

  async function click(destination: unknown): Promise<void> {
    let work: Promise<unknown> | undefined;
    listeners.get("notificationclick")?.({
      notification: {
        close() { closed++; },
        data: { destination },
      },
      waitUntil(value: Promise<unknown>) { work = value; },
    });
    if (!work) throw new Error("notification click handler did not register work");
    await work;
  }

  return {
    click,
    claimed: () => claimed,
    closed: () => closed,
    focused: () => focused,
    listenerNames: () => Array.from(listeners.keys()).sort().join(","),
    lifecycle,
    matched: () => matched,
    navigated: () => navigated,
    opened: () => opened,
    push,
    shownBody: () => shownBody,
    shownDestination: () => shownDestination,
    shownTitle: () => shownTitle,
    skipped: () => skipped,
  };
}

test("missing local setup hides the invitation and settings explain the CLI action without permission", async () => {
  const { controller, platform, root } = notificationView();
  await controller.init();
  assert.equal(platform.workerRefreshCount, 1);
  assert.equal(root.querySelectorAll(".notification-invitation").length, 0);

  controller.openSettings();
  await settle();
  assert.equal(root.querySelector("h2")?.textContent, "Settings");
  assert.equal(buttonWithText(root, "Notifications").getAttribute("aria-expanded"), "false");
  assert.equal(root.textContent?.includes("-vapid-contact"), false);
  buttonWithText(root, "Notifications").click();
  assert.equal(buttonWithText(root, "Notifications").getAttribute("aria-expanded"), "true");
  assert.match(root.textContent ?? "", /On the machine running Shepherdr, start it with -vapid-contact and a contact email or website\./);
  assert.equal(platform.requestCount, 0);
  assert.equal(root.querySelectorAll(".notification-primary").length, 0);
});

test("first eligible invitation remembers Not now locally", async () => {
  const { api, controller, platform, root } = notificationView();
  api.configValue = { contact: "mailto:operator@example.com", public_key: "public", setup: true };
  await controller.init();
  assert.equal(root.querySelectorAll(".notification-invitation").length, 1);
  assert.equal(buttonWithText(root, "Turn on notifications").textContent, "Turn on notifications");

  buttonWithText(root, "Not now").click();
  assert.equal(platform.dismissedValue, true);
  assert.equal(root.childElementCount, 0);
  assert.equal(platform.requestCount, 0);
});

test("explicit enable tap requests permission and saves blocked and done defaults", async () => {
  const { api, controller, platform, root } = notificationView();
  api.configValue = { contact: "mailto:operator@example.com", public_key: "public", setup: true };
  await controller.init();
  buttonWithText(root, "Turn on notifications").click();
  await settle();

  assert.equal(platform.requestCount, 1);
  assert.equal(api.saved.length, 1);
  assert.deepEqual(api.saved[0]?.events, defaultNotificationEvents);
  assert.equal(root.querySelector<HTMLInputElement>('input[name="blocked"]')?.checked, true);
  assert.equal(root.querySelector<HTMLInputElement>('input[name="done"]')?.checked, true);
  assert.equal(root.querySelector<HTMLInputElement>('input[name="trusted_sign_in_added"]')?.checked, true);
  assert.equal(root.querySelector<HTMLInputElement>('input[name="trusted_sign_in_removed"]')?.checked, true);
  assert.equal(root.querySelector<HTMLInputElement>('input[name="working"]')?.checked, false);
  assert.equal(root.querySelector<HTMLInputElement>('input[name="workspace_opened"]')?.checked, false);
  assert.match(root.textContent ?? "", /These settings apply only to this browser or installed app\./);
});

test("Devices is reached inside Settings only when sign-in is protected", async (t) => {
  const { api, controller, root, window } = notificationView();
  api.configValue = { contact: "mailto:operator@example.com", public_key: "public", setup: true };
  const press = presser(t, root);
  let opened = 0;
  let closed = 0;
  controller.setDeviceSettingsHandler((host) => {
    opened++;
    host.append(window.document.createTextNode("Trusted sign-in controls"));
  }, () => { closed++; });
  await controller.init();

  const settingsAction = window.document.createElement("button");
  window.document.body.append(settingsAction);
  settingsAction.focus();
  controller.setDeviceSettingsAvailable(false);
  controller.openSettings();
  await settle();
  assert.equal(root.querySelector(".settings-devices") === null, true);
  const dom = window.document as unknown as Document;
  assert.equal(sheetJustClosed(dom), false);
  buttonWithText(root, "Close").click();
  // So the terminal under it ignores the rest of a double tap, and one that
  // connects now doesn't take the focus.
  assert.equal(sheetJustClosed(dom), true);

  settingsAction.focus();
  controller.setDeviceSettingsAvailable(true);
  controller.openSettings();
  await settle();
  assert.equal(root.querySelector(".settings-devices h3")?.textContent, "Devices");
  assert.equal(buttonWithText(root, "Notifications").getAttribute("aria-expanded"), "false");
  assert.equal(buttonWithText(root, "Devices").getAttribute("aria-expanded"), "false");
  assert.equal(root.textContent?.includes("Trusted sign-in controls"), false);
  press("Notifications");
  const scrolledPanel = root.querySelector<HTMLElement>(".notification-panel");
  if (scrolledPanel) scrolledPanel.scrollTop = 240;
  press("Devices");
  assert.equal(opened, 1);
  assert.equal(buttonWithText(root, "Notifications").getAttribute("aria-expanded"), "true");
  assert.equal(buttonWithText(root, "Devices").getAttribute("aria-expanded"), "true");
  assert.equal(root.querySelector<HTMLElement>(".notification-panel")?.scrollTop, 240);
  assert.equal(window.document.activeElement?.getAttribute("data-settings-section"), "devices");
  assert.equal(window.document.activeElement?.getAttribute("aria-expanded"), "true");
  assert.equal(root.textContent?.includes("Trusted sign-in controls"), true);
  assert.equal(root.querySelector(".notification-panel") !== null, true);
  assert.equal(root.querySelector(".access-layer") === null, true);
  buttonWithText(root, "Close").click();
  assert.equal(closed, 1);
  assert.equal(window.document.activeElement === settingsAction, true);
  assert.equal(root.querySelector(".notification-panel") === null, true);
});

test("only touch devices offer screen reader support in the full terminal, off by default and kept in this browser", async (t) => {
  const desktop = notificationView(false);
  await desktop.controller.init();
  desktop.controller.openSettings();
  await settle();
  assert.equal(desktop.root.querySelector(".settings-terminal") === null, true);

  const phone = notificationView(true);
  const press = presser(t, phone.root);
  await phone.controller.init();
  phone.controller.openSettings();
  await settle();
  assert.equal(phone.root.querySelector(".settings-terminal input") === null, true);
  press("Terminal");
  assert.equal(phone.root.ownerDocument.activeElement?.getAttribute("data-settings-section"), "terminal");
  const label = phone.root.querySelector(".settings-terminal label")?.textContent;
  assert.equal(label, "Screen reader support in the full terminal");
  const input = () => phone.root.querySelector<HTMLInputElement>(".settings-terminal input[type=checkbox]")!;
  assert.equal(input().checked, false);
  assert.equal(input().getAttribute("aria-describedby"), "settings-terminal-hint");
  assert.equal(phone.root.querySelector("#settings-terminal-hint")?.textContent?.includes("Applies only to this browser."), true);

  input().click();
  assert.equal(phone.storage.getItem("shepherdr.terminal.screen-reader"), "on");
  buttonWithText(phone.root, "Close").click();
  phone.controller.openSettings();
  await settle();
  press("Terminal");
  assert.equal(input().checked, true);
  input().click();
  assert.equal(phone.storage.getItem("shepherdr.terminal.screen-reader"), null);
});

test("denied permission shows browser guidance without subscribing", async () => {
  const { api, controller, platform, root } = notificationView();
  api.configValue = { contact: "https://operator.example", public_key: "public", setup: true };
  platform.requestResult = "denied";
  await controller.init();
  buttonWithText(root, "Turn on notifications").click();
  await settle();

  assert.equal(platform.requestCount, 1);
  assert.equal(platform.subscription, undefined);
  assert.equal(api.saved.length, 0);
  assert.match(root.textContent ?? "", /Notifications are blocked in this browser\. Allow them in browser settings\./);
});

test("Home keeps its icon-only Settings action below the connection indicator", () => {
  const window = new Window({ url: "https://shepherdr.example/" });
  const app = window.document.createElement("main");
  window.document.body.append(app);
  let opened = 0;
  const view = new HomeView(app, {
    isHomeActive: () => true,
    onFocusPane: () => undefined,
    onNotifications: () => { opened++; },
    onOpen: () => undefined,
    onShowAll: () => undefined,
    onShowBlocked: () => undefined,
    prepareWorkspaceAction: async () => ({ outcome: "refused", reason: "not_applicable" }),
    runWorkspaceAction: async () => ({ outcome: "succeeded" }),
  });
  view.render({
    actionsAvailable: true,
    mode: "all",
    reachability: "current",
    state: {
      connection: "live",
      gap: 0,
      has_home: true,
      herdr_version: "0.8.0",
      home: { blocked_count: 0, working_count: 0, workspaces: [] },
      last_known: false,
    },
  });
  const settings = app.querySelector<HTMLButtonElement>("button.home-notifications");
  assert.equal(settings?.getAttribute("aria-label"), "Settings");
  assert.equal(settings?.classList.contains("settings-action"), true);
  assert.equal(settings?.textContent, "");
  assert.equal(settings?.querySelectorAll("svg").length, 1);
  // Settings sits beside Shared files, under the connection badge.
  assert.equal(settings?.parentElement?.className, "home-connection-buttons");
  assert.equal(settings?.parentElement?.parentElement?.className, "state-panel home-connection");
  assert.equal(settings?.parentElement?.parentElement?.children.item(0)?.className, "connection-indicator");
  assert.equal(settings?.parentElement?.children.item(0)?.getAttribute("aria-label"), "Shared files");
  assert.equal(settings?.parentElement?.children.item(1)?.getAttribute("aria-label"), "Settings");
  assert.equal(settings?.parentElement?.childElementCount, 2);
  settings?.click();
  assert.equal(opened, 1);
  window.close();
});

test("exact notification route prefers valid current state over stale selection", () => {
  const route = parseTerminalRoute("#terminal=w1%3Ap1&terminal_id=term-1");
  assert.equal(route?.paneID, "w1:p1");
  assert.equal(route?.terminalID, "term-1");
  assert.equal(terminalRouteOutcome({
    currentStateAvailable: true,
    currentTerminalID: "term-1",
    expectedTerminalID: route?.terminalID,
    selectedTerminalID: "older-terminal-for-same-pane",
  }), "current");
  assert.equal(terminalRouteOutcome({
    currentStateAvailable: true,
    currentTerminalID: "replacement",
    expectedTerminalID: route?.terminalID,
    selectedTerminalID: "term-1",
  }), "unavailable");
  assert.equal(terminalRouteOutcome({
    currentStateAvailable: false,
    currentTerminalID: "term-1",
    expectedTerminalID: route?.terminalID,
  }), "waiting");
});

test("push worker shows plain workspace names and safely handles payload fallback", async () => {
  const worker = serviceWorkerHarness();
  assert.equal(worker.listenerNames(), "activate,install,notificationclick,push");
  await worker.lifecycle("install");
  await worker.lifecycle("activate");
  assert.equal(worker.skipped(), 1);
  assert.equal(worker.claimed(), 1);

  await worker.push({
    destination: "/#terminal=w1%3Ap1&terminal_id=term-1",
    kind: "status",
    pane_id: "w1:p1",
    status: "blocked",
    terminal_id: "term-1",
    workspace_name: "Review <workspace>",
  });
  assert.equal(worker.shownTitle(), "Agent is blocked");
  assert.equal(worker.shownBody(), "Review <workspace>");
  assert.equal(worker.shownDestination(), "/#terminal=w1%3Ap1&terminal_id=term-1");

  await worker.push({
    destination: "/#terminal=w1%3Ap1&terminal_id=term-1",
    kind: "status",
    pane_id: "w1:p1",
    status: "done",
    terminal_id: "term-1",
    workspace_name: "   ",
  });
  assert.equal(worker.shownTitle(), "Shepherdr");
  assert.equal(worker.shownBody(), "A workspace finished.");
  assert.equal(worker.shownDestination(), "/#terminal=w1%3Ap1&terminal_id=term-1");

  await worker.push({ destination: "/", kind: "workspace_opened", workspace_name: "Temporary" });
  assert.equal(worker.shownTitle(), "Workspace opened");
  assert.equal(worker.shownBody(), "Temporary");
  assert.equal(worker.shownDestination(), "/");

  await worker.push({ destination: "/", kind: "workspace_closed", workspace_name: "Temporary" });
  assert.equal(worker.shownTitle(), "Workspace closed");
  assert.equal(worker.shownBody(), "Temporary");
  assert.equal(worker.shownDestination(), "/");

  await worker.push({ destination: "/", kind: "trusted_sign_in_added", trust_label: "Phone <script>" });
  assert.equal(worker.shownTitle(), "Trusted sign-in added");
  assert.equal(worker.shownBody(), "Label: Phone <script>");
  assert.equal(worker.shownDestination(), "/");

  await worker.push({ destination: "/", kind: "trusted_sign_in_removed", trust_label: "   " });
  assert.equal(worker.shownTitle(), "Trusted sign-in removed");
  assert.equal(worker.shownBody(), "A trusted sign-in was removed.");
  assert.equal(worker.shownDestination(), "/");

  await worker.push({ destination: "/", kind: "workspace_opened", workspace_name: "Pay\u202emoc\nexe\u2066 \u200bnow\ufeff" });
  assert.equal(worker.shownBody(), "Paymoc exe now");

  await worker.push({ destination: "/", kind: "trusted_sign_in_added", trust_label: "\u202bTablet\u0007\u2028two\u202c" });
  assert.equal(worker.shownBody(), "Label: Tablet two");

  await worker.push({ destination: "/", kind: "workspace_opened", workspace_name: "   " });
  assert.equal(worker.shownTitle(), "Shepherdr");
  assert.equal(worker.shownBody(), "A workspace opened.");
  assert.equal(worker.shownDestination(), "/");

  await worker.push({
    destination: "/#terminal=wrong&terminal_id=term-1",
    kind: "status",
    pane_id: "w1:p1",
    status: "done",
    terminal_id: "term-1",
  });
  assert.equal(worker.shownTitle(), "Shepherdr");
  assert.equal(worker.shownBody(), "A workspace changed.");
  assert.equal(worker.shownDestination(), "/");

  await worker.click("https://outside.example/terminal");
  assert.equal(worker.closed(), 1);
  assert.equal(worker.opened(), "https://shepherdr.example/");
  assert.equal(worker.matched(), 0);
  assert.equal(worker.navigated(), "");
  assert.equal(worker.focused(), 0);

  const styles = readFileSync(new URL("./style.css", import.meta.url), "utf8");
  assert.match(styles, /\.notification-invitation-actions button,[\s\S]*min-height:\s*44px;/);
});

test("named status pushes use exact Herdr status titles and workspace bodies", async () => {
  const worker = serviceWorkerHarness();
  const destination = "/#terminal=w1%3Ap1&terminal_id=term-1";
  for (const [status, title] of [
    ["working", "Agent is working"],
    ["blocked", "Agent is blocked"],
    ["idle", "Agent is idle"],
    ["done", "Agent is done"],
    ["unknown", "Agent status is unknown"],
  ] as const) {
    await worker.push({
      destination,
      kind: "status",
      pane_id: "w1:p1",
      status,
      terminal_id: "term-1",
      workspace_name: "Review workspace",
    });
    assert.equal(worker.shownTitle(), title);
    assert.equal(worker.shownBody(), "Review workspace");
    assert.equal(worker.shownDestination(), destination);
  }
});

test("status pushes lead with a name the person gave, for every status and both Herdrs", async () => {
  const worker = serviceWorkerHarness();
  const core = { destination: "/#terminal=t3&terminal_id=core%3At3&herdr=core", herdr: "core", pane_id: "t3", terminal_id: "core:t3" };
  const tui = { destination: "/#terminal=w1%3Ap1&terminal_id=term-1", pane_id: "w1:p1", terminal_id: "term-1" };
  for (const status of ["blocked", "error", "done", "idle", "working", "unknown"]) {
    await worker.push({ ...core, kind: "status", name: "Review PR17 CI", status, workspace_name: "Douro" });
    assert.equal(worker.shownTitle(), `Review PR17 CI is ${status}`);
    assert.equal(worker.shownBody(), "Douro");
    assert.equal(worker.shownDestination(), core.destination);
  }
  for (const status of ["blocked", "done", "idle", "working", "unknown"]) {
    await worker.push({ ...tui, kind: "status", name: "Scout P3 Queiroz cite", status, workspace_name: "Douro" });
    assert.equal(worker.shownTitle(), `Scout P3 Queiroz cite is ${status}`);
    assert.equal(worker.shownBody(), "Douro");
    assert.equal(worker.shownDestination(), tui.destination);
  }

  await worker.push({ ...core, kind: "status", status: "done", workspace_name: "Douro" });
  assert.equal(worker.shownTitle(), "Agent is done");
  assert.equal(worker.shownBody(), "Douro");

  // Without a usable space name, the generic wording stays and the name is not shown.
  await worker.push({ ...core, kind: "status", name: "Review PR17 CI", status: "done", workspace_name: "x".repeat(161) });
  assert.equal(worker.shownTitle(), "Shepherdr");
  assert.equal(worker.shownBody(), "A space finished.");

  // A name the server would not send is not shown.
  for (const name of ["x".repeat(61), "bad\u001b]0;title\u0007", "  ", 7, { text: "Review" }]) {
    await worker.push({ ...core, kind: "status", name, status: "blocked", workspace_name: "Douro" });
    assert.equal(worker.shownTitle(), "Agent is blocked");
    assert.equal(worker.shownBody(), "Douro");
  }

  // HTML-looking names stay plain text; a name never picks the link.
  await worker.push({ ...core, kind: "status", name: "<img src=x onerror=alert(1)>", status: "done", workspace_name: "Douro" });
  assert.equal(worker.shownTitle(), "<img src=x onerror=alert(1)> is done");
  assert.equal(worker.shownDestination(), core.destination);
  await worker.push({ ...core, destination: "/#terminal=t9&terminal_id=core%3At3&herdr=core", kind: "status", name: "Review PR17 CI", status: "done", workspace_name: "Douro" });
  assert.equal(worker.shownTitle(), "Shepherdr");
  assert.equal(worker.shownDestination(), "/");

  // Space notices never take a name.
  await worker.push({ destination: "/", herdr: "core", kind: "workspace_opened", name: "Review PR17 CI", workspace_name: "Douro" });
  assert.equal(worker.shownTitle(), "Space opened");
  assert.equal(worker.shownBody(), "Douro");
});

test("invalid lifecycle destinations keep generic copy and do not expose workspace names", async () => {
  const worker = serviceWorkerHarness();
  for (const [kind, destination] of [
    ["workspace_opened", "https://outside.example/terminal"],
    ["workspace_closed", "/not-home"],
  ] as const) {
    await worker.push({ destination, kind, workspace_name: "Private workspace" });
    assert.equal(worker.shownTitle(), "Shepherdr");
    assert.equal(worker.shownBody(), "A workspace changed.");
    assert.equal(worker.shownBody().includes("Private workspace"), false);
    assert.equal(worker.shownDestination(), "/");
  }

  await worker.push({ destination: "https://outside.example/", kind: "trusted_sign_in_added", trust_label: "Private phone" });
  assert.equal(worker.shownTitle(), "Shepherdr");
  assert.equal(worker.shownBody(), "A workspace changed.");
  assert.equal(worker.shownBody().includes("Private phone"), false);
  assert.equal(worker.shownDestination(), "/");
});

test("an unvalidated workspace name keeps generic status copy", async () => {
  const worker = serviceWorkerHarness();
  const destination = "/#terminal=w1%3Ap1&terminal_id=term-1";
  await worker.push({
    destination,
    kind: "status",
    pane_id: "w1:p1",
    status: "done",
    terminal_id: "term-1",
    workspace_name: "x".repeat(161),
  });

  assert.equal(worker.shownTitle(), "Shepherdr");
  assert.equal(worker.shownBody(), "A workspace finished.");
  assert.equal(worker.shownDestination(), destination);
});

test("status click opens the exact terminal URL instead of reusing same-origin Home", async () => {
  const worker = serviceWorkerHarness(true);
  await worker.click("/#terminal=w1%3Ap1&terminal_id=term-1");

  assert.equal(worker.closed(), 1);
  assert.equal(worker.opened(), "https://shepherdr.example/#terminal=w1%3Ap1&terminal_id=term-1");
  assert.equal(worker.matched(), 0);
  assert.equal(worker.navigated(), "");
  assert.equal(worker.focused(), 0);
});

test("status click without an existing client opens the exact terminal URL", async () => {
  const worker = serviceWorkerHarness(false);
  await worker.click("/#terminal=w1%3Ap1&terminal_id=term-1");

  assert.equal(worker.closed(), 1);
  assert.equal(worker.opened(), "https://shepherdr.example/#terminal=w1%3Ap1&terminal_id=term-1");
  assert.equal(worker.matched(), 0);
});

test("lifecycle click opens Home", async () => {
  const worker = serviceWorkerHarness(true);
  await worker.click("/");

  assert.equal(worker.closed(), 1);
  assert.equal(worker.opened(), "https://shepherdr.example/");
  assert.equal(worker.matched(), 0);
});

function statusFontLabels(root: ParentNode): string {
  return Array.from(root.querySelectorAll(".notification-choice .notification-status"), (node) => node.textContent).join(" ");
}

async function submitSettings(window: Window, root: ParentNode): Promise<void> {
  const nodeFormData = globalThis.FormData;
  globalThis.FormData = window.FormData as unknown as typeof FormData;
  try {
    root.querySelector<HTMLFormElement>("form")!.requestSubmit();
    await settle();
  } finally {
    globalThis.FormData = nodeFormData;
  }
}

test("with only Herdr Core, settings say space and offer error, which starts on", async () => {
  const { api, controller, root, window } = notificationView();
  api.configValue = { contact: "mailto:operator@example.com", public_key: "public", setup: true };
  controller.setPresent({ core: true, tui: false });
  await controller.init();
  assert.match(root.textContent ?? "", /Get an alert when a space needs attention or finishes\./);
  buttonWithText(root, "Turn on notifications").click();
  await settle();

  assert.equal(api.saved[0]?.events.error, true);
  assert.equal(root.querySelector<HTMLInputElement>('input[name="error"]')?.checked, true);
  const labels = Array.from(root.querySelectorAll(".notification-choice span"), (node) => node.textContent);
  assert.deepEqual(labels.slice(0, 7), ["working", "blocked", "error", "idle", "done", "unknown", "Space opened"]);
  assert.equal(labels[7], "Space closed");
  assert.equal(statusFontLabels(root), "working blocked error idle done unknown");

  root.querySelector<HTMLInputElement>('input[name="error"]')!.checked = false;
  await submitSettings(window, root);
  assert.equal(api.saved.at(-1)?.events.error, false);
});

test("with only the Herdr TUI, or neither, settings keep workspace words and keep the hidden error choice", async () => {
  const { api, controller, platform, root, window } = notificationView();
  api.configValue = { contact: "mailto:operator@example.com", public_key: "public", setup: true };
  api.events = { ...defaultNotificationEvents, error: false };
  api.enabled = true;
  platform.permissionValue = "granted";
  platform.subscription = new FakeSubscription();
  controller.setPresent({ core: false, tui: true });
  await controller.init();
  controller.openSettings();
  await settle();
  buttonWithText(root, "Notifications").click();
  await settle();

  assert.equal(root.querySelectorAll('input[name="error"]').length, 0);
  const labels = Array.from(root.querySelectorAll(".notification-choice span"), (node) => node.textContent);
  assert.equal(labels.includes("Workspace opened"), true);
  assert.equal(statusFontLabels(root), "working blocked idle done unknown");
  await submitSettings(window, root);
  assert.equal(api.saved.at(-1)?.events.error, false);

  controller.setPresent({ core: false, tui: false });
  await settle();
  assert.equal(root.querySelectorAll('input[name="error"]').length, 0);
  assert.equal(Array.from(root.querySelectorAll(".notification-choice span"), (node) => node.textContent).includes("Workspace closed"), true);
});

test("with both Herdrs present, one set of settings names workspaces and spaces", async () => {
  const { api, controller, root, window } = notificationView();
  api.configValue = { contact: "mailto:operator@example.com", public_key: "public", setup: true };
  controller.setPresent({ core: true, tui: true });
  await controller.init();
  assert.match(root.textContent ?? "", /Get an alert when a workspace or space needs attention or finishes\./);
  buttonWithText(root, "Turn on notifications").click();
  await settle();

  const labels = Array.from(root.querySelectorAll(".notification-choice span"), (node) => node.textContent);
  assert.deepEqual(labels.slice(0, 8), ["working", "blocked", "error", "idle", "done", "unknown", "Workspace or space opened", "Workspace or space closed"]);
  root.querySelector<HTMLInputElement>('input[name="error"]')!.checked = false;
  await submitSettings(window, root);
  assert.equal(api.saved.at(-1)?.events.error, false);
});

test("with the Herdr app, pushes say space and error uses the blocked wording", async () => {
  const worker = serviceWorkerHarness();
  const destination = "/#terminal=t3&terminal_id=core%3At3&herdr=core";
  await worker.push({ destination: "/", herdr: "core", kind: "workspace_opened", workspace_name: "alpha" });
  assert.equal(worker.shownTitle(), "Space opened");
  assert.equal(worker.shownBody(), "alpha");
  await worker.push({ destination: "/", herdr: "core", kind: "workspace_closed" });
  assert.equal(worker.shownBody(), "A space closed.");
  for (const [status, title] of [["blocked", "Agent is blocked"], ["error", "Agent status is error"]] as const) {
    await worker.push({ destination, herdr: "core", kind: "status", pane_id: "t3", status, terminal_id: "core:t3", workspace_name: "alpha" });
    assert.equal(worker.shownTitle(), title);
    assert.equal(worker.shownBody(), "alpha");
    await worker.push({ destination, herdr: "core", kind: "status", pane_id: "t3", status, terminal_id: "core:t3" });
    assert.equal(worker.shownBody(), "A space needs attention.");
  }

  await worker.push({ destination, kind: "status", pane_id: "t3", status: "error", terminal_id: "core:t3", workspace_name: "alpha" });
  assert.equal(worker.shownTitle(), "Shepherdr");
  assert.equal(worker.shownBody(), "A workspace changed.");
});

test("with the Herdr app, pushes for a terminal in no space say terminal", async () => {
  const worker = serviceWorkerHarness();
  const destination = "/#terminal=t4&terminal_id=core%3At4&herdr=core";
  const bodies = Object.entries({
    blocked: "A terminal needs attention.",
    error: "A terminal needs attention.",
    done: "A terminal finished.",
    idle: "A terminal is idle.",
    working: "A terminal is working.",
  });
  for (const [status, body] of bodies) {
    await worker.push({ destination, herdr: "core", kind: "status", other_terminals: true, pane_id: "t4", status, terminal_id: "core:t4" });
    assert.equal(worker.shownTitle(), "Shepherdr");
    assert.equal(worker.shownBody(), body);
  }

  const tui = "/#terminal=w1%3Ap1&terminal_id=term-1";
  await worker.push({ destination: tui, kind: "status", other_terminals: true, pane_id: "w1:p1", status: "blocked", terminal_id: "term-1" });
  assert.equal(worker.shownBody(), "A workspace needs attention.");
});

test("a status push opens only a link to the same Herdr", async () => {
  const worker = serviceWorkerHarness();
  const tui = { kind: "status", pane_id: "w1:p1", status: "blocked", terminal_id: "term-1", workspace_name: "api" };
  for (const [destination, herdr, opens] of [
    ["/#terminal=w1%3Ap1&terminal_id=term-1&herdr=tui", "tui", true],
    ["/#terminal=w1%3Ap1&terminal_id=term-1", "tui", true],
    ["/#terminal=w1%3Ap1&terminal_id=term-1&herdr=tui", undefined, true],
    ["/#terminal=w1%3Ap1&terminal_id=term-1", undefined, true],
    ["/#terminal=w1%3Ap1&terminal_id=term-1&herdr=core", "tui", false],
    ["/#terminal=w1%3Ap1&terminal_id=term-1", "core", false],
    ["/#terminal=w1%3Ap1&terminal_id=term-1&herdr=tui", "core", false],
    ["/#terminal=w1%3Ap1&terminal_id=term-1&herdr=app", "tui", false],
  ] as const) {
    await worker.push({ ...tui, destination, ...(herdr ? { herdr } : {}) });
    assert.equal(worker.shownTitle(), opens ? "Agent is blocked" : "Shepherdr", `${destination} ${herdr}`);
    await worker.click(worker.shownDestination());
    assert.equal(worker.opened(), opens ? `https://shepherdr.example${destination}` : "https://shepherdr.example/", `${destination} ${herdr}`);
  }
  await worker.push({ ...tui, destination: "/#terminal=w1%3Ap1&terminal_id=term-1&herdr=tui", herdr: "tui" });
  assert.equal(worker.shownBody(), "api");
});

test("a File shared notice names the place, never the files, and opens that terminal's shared files", async () => {
  const worker = serviceWorkerHarness();
  const source = "0123456789abcdef01234567";
  await worker.push({ kind: "file_shared", herdr: "core", workspace_name: "site", name: "review", destination: `/#shared&herdr=core&source=${source}` });
  assert.equal(worker.shownTitle(), "File shared from review");
  assert.equal(worker.shownBody(), "site");
  assert.equal(worker.shownDestination(), `/#shared&herdr=core&source=${source}`);
  await worker.push({ kind: "file_shared", destination: "/#shared" });
  assert.equal(worker.shownTitle(), "File shared");
  assert.equal(worker.shownBody(), "A file was shared.");
  // A destination that isn't Shared files falls back to Home.
  await worker.push({ kind: "file_shared", herdr: "core", workspace_name: "site", destination: "/#terminal=t3&herdr=core" });
  assert.equal(worker.shownTitle(), "Shepherdr");
  assert.equal(worker.shownDestination(), "/");
});

test("a ticket notice says what happened by number and opens that ticket", async () => {
  const worker = serviceWorkerHarness();
  const from = { kind: "ticket", ticket: 14, destination: "/#ticket=14", herdr: "core", workspace_name: "lantern", name: "art" };
  const titles: Array<[string, string]> = [
    ["for_you", "Ticket #14 for you from art"], ["assigned", "Ticket #14 assigned to you by art"],
    ["commented", "New comment on ticket #14 from art"], ["created", "Ticket #14 created by art"], ["started", "Ticket #14 is Started"], ["paused", "Ticket #14 is Paused"],
    ["stopped", "Ticket #14 stopped waking agents"],
  ];
  for (const [ticket_kind, title] of titles) {
    await worker.push({ ...from, ticket_kind });
    assert.equal(worker.shownTitle(), title);
    assert.equal(worker.shownBody(), "lantern");
    assert.equal(worker.shownDestination(), "/#ticket=14");
  }
  await worker.click(worker.shownDestination());
  assert.equal(worker.opened(), "https://shepherdr.example/#ticket=14");
  // A caller Outside Herdr has no name or space.
  await worker.push({ kind: "ticket", ticket: 3, ticket_kind: "for_you", destination: "/#ticket=3" });
  assert.equal(worker.shownTitle(), "Ticket #3 for you");
  assert.equal(worker.shownBody(), "Outside Herdr");
  // A link to anything but that ticket, or an unknown kind, falls back to Home.
  for (const bad of [{ destination: "/#ticket=15" }, { destination: "https://evil.example/#ticket=14" }, { ticket: "14" }, { ticket_kind: "toString" }]) {
    await worker.push({ ...from, ticket_kind: "for_you", ...bad });
    assert.equal(worker.shownTitle(), "Shepherdr");
    assert.equal(worker.shownDestination(), "/");
  }
});

test("ticket choices have their own group, and their defaults apply when missing", async () => {
  const { api, controller, platform, root } = notificationView();
  api.configValue = { public_key: "AQID", setup: true };
  api.enabled = true;
  platform.permissionValue = "granted";
  platform.subscription = new FakeSubscription();
  await controller.init();
  controller.openSettings();
  await settle();
  if (root.querySelector(".ticket-events") === null) buttonWithText(root, "Notifications").click();
  await settle();
  const choices = [...root.querySelectorAll<HTMLInputElement>(".ticket-events input")].map((input) => [input.name, input.checked]);
  assert.deepEqual(choices, [
    ["ticket_for_you", true], ["ticket_assigned", true], ["ticket_commented", false], ["ticket_created", false],
    ["ticket_open", false], ["ticket_started", false], ["ticket_paused", false], ["ticket_finished", false], ["ticket_dropped", false], ["ticket_stopped", true],
  ]);
});

test("Wake watching agents shows with tickets only, and changes once Shepherdr confirms it", async (t) => {
  const { controller, root } = notificationView();
  const press = presser(t, root);
  await controller.init();
  controller.openSettings();
  await settle();
  const box = () => root.querySelector<HTMLInputElement>(".settings-waking input");
  assert.equal(root.querySelector(".settings-tickets") === null, true);
  controller.setTicketSettings({ assigning: true, waking: false });
  assert.equal(box() === null, true);
  press("Tickets");
  assert.equal(box()?.checked, false);
  assert.equal(root.querySelector("#settings-waking-hint")?.textContent, "When a ticket changes, Shepherdr tells the agents watching it once they're idle or done, or right away for the agent assigned to it. It types without a tap, so it can also submit text left unfinished in their terminal. Applies to every device.");

  const asked: boolean[] = [];
  let reply: (result: { ok: boolean; text?: string }) => void = () => {};
  controller.setWakingHandler((on) => {
    asked.push(on);
    return new Promise((resolve) => { reply = resolve; });
  });
  const input = box()!;
  input.click();
  // A tap while it is saved changes nothing.
  input.click();
  assert.deepEqual([asked, input.checked, input.getAttribute("aria-disabled")], [[true], true, "true"]);
  reply({ ok: false, text: "Shepherdr couldn't save it." });
  await settle();
  assert.equal(input.checked, false);
  assert.equal(root.querySelector(".settings-waking [role=status]")?.textContent, "Shepherdr couldn't save it.");
  input.click();
  reply({ ok: true });
  await settle();
  assert.deepEqual([input.checked, input.hasAttribute("aria-disabled")], [true, false]);
  // Another device turns it off: only the box changes.
  controller.setTicketSettings({ assigning: true, waking: false });
  assert.equal(box() === input, true);
  assert.equal(input.checked, false);
  controller.setTicketSettings(undefined);
  assert.equal(root.querySelector(".settings-tickets") === null, true);
});

test("Let agents assign tickets to each other is in Tickets with its own box, text and change", async (t) => {
  const { controller, root } = notificationView();
  const press = presser(t, root);
  await controller.init();
  const asked: string[] = [];
  controller.setWakingHandler(async (on) => { asked.push(`waking ${on}`); return { ok: true }; });
  controller.setAssigningHandler(async (on) => { asked.push(`assigning ${on}`); return { ok: asked.length > 1, text: "Shepherdr couldn't save it." }; });
  controller.setTicketSettings({ assigning: true, waking: false });
  controller.openSettings();
  await settle();
  press("Tickets");
  const box = () => root.querySelector<HTMLInputElement>(".settings-assigning input")!;
  assert.equal(box().closest("label")?.textContent, "Let agents assign tickets to each other");
  assert.equal(root.querySelector(`#${box().getAttribute("aria-describedby")}`)?.textContent, "An agent can give a ticket to another agent. While Wake watching agents is on, Shepherdr then types its one-line notice in that agent's terminal, even if that agent never watched the ticket. Applies to every device.");
  assert.deepEqual([...root.querySelectorAll<HTMLInputElement>(".settings-tickets input")].map(({ checked }) => checked), [false, true]);
  box().click();
  await settle();
  assert.deepEqual([box().checked, root.querySelector(".settings-assigning [role=status]")?.textContent], [true, "Shepherdr couldn't save it."]);
  box().click();
  await settle();
  assert.deepEqual([box().checked, asked], [false, ["assigning false", "assigning false"]]);
  // Another device turns it on again.
  controller.setTicketSettings({ assigning: true, waking: false });
  assert.equal(box().checked, true);
});

test("every setting is in a folding section, closed at first and again after Settings closes", async (t) => {
  const { controller, root, window } = notificationView(true);
  const press = presser(t, root);
  controller.setDeviceSettingsHandler(() => {}, () => {});
  await controller.init();
  controller.setDeviceSettingsAvailable(true);
  controller.setTicketSettings({ assigning: true, waking: true });
  const sections = () => Array.from(root.querySelectorAll(".settings-section-toggle"), (toggle) => `${toggle.textContent} ${toggle.getAttribute("aria-expanded")}`);
  const closed = ["Notifications false", "Tickets false", "Terminal false", "Devices false", "For your agents false"];
  controller.openSettings();
  await settle();
  assert.deepEqual(sections(), closed);
  assert.equal(root.querySelectorAll("input").length, 0);
  for (const [index, name] of ["Notifications", "Tickets", "Terminal", "Devices", "For your agents"].entries()) {
    press(name);
    const toggle = buttonWithText(root, name);
    assert.equal(window.document.activeElement?.textContent, name);
    assert.equal(toggle.getAttribute("aria-expanded"), "true");
    assert.equal(root.querySelectorAll(".settings-section-content").length, index + 1);
    assert.equal(root.querySelector(`#${toggle.getAttribute("aria-controls")}`)?.closest("section") === toggle.closest("section"), true);
  }
  press("Tickets");
  assert.equal(root.querySelector(".settings-waking") === null, true);
  buttonWithText(root, "Close").click();
  controller.openSettings();
  await settle();
  assert.deepEqual(sections(), closed);
});

test("the box of Wake watching agents keeps the focus while it is saved, so Escape still closes Settings", async (t) => {
  for (const saved of [false, true]) {
    const { controller, root, window } = notificationView();
    const press = presser(t, root);
    await controller.init();
    controller.setTicketSettings({ assigning: true, waking: true });
    controller.setWakingHandler(() => saved ? Promise.resolve({ ok: true }) : new Promise(() => {}));
    controller.openSettings();
    await settle();
    press("Tickets");
    const input = root.querySelector<HTMLInputElement>(".settings-waking input")!;
    input.focus();
    input.click();
    await settle();
    assert.equal(input.disabled, false);
    assert.equal(window.document.activeElement === input as unknown, true);
    window.document.activeElement!.dispatchEvent(new window.KeyboardEvent("keydown", { bubbles: true, key: "Escape" }));
    assert.equal(root.querySelector(".notification-layer") === null, true);
  }
});

test("the rest of a double tap on a section of Settings presses nothing that moved under the finger", async (t) => {
  const { controller, root, storage, window } = notificationView(true);
  let now = 10_000;
  t.mock.method(Date, "now", () => now);
  const saved: boolean[] = [];
  controller.setWakingHandler(async (on) => {
    saved.push(on);
    return { ok: true };
  });
  await controller.init();
  controller.setTicketSettings({ assigning: true, waking: true });
  controller.openSettings();
  await settle();
  const open = () => Array.from(root.querySelectorAll(".settings-section-toggle[aria-expanded=true]"), ({ textContent }) => textContent).join(", ");
  const waking = () => root.querySelector<HTMLInputElement>(".settings-waking input")!;
  const reader = () => root.querySelector<HTMLInputElement>(".settings-terminal input")!;
  const label = (input: HTMLInputElement) => input.closest("label")!;
  // what can be under the finger after a section opens or closes
  const presses: Array<() => HTMLElement> = [
    () => label(waking()), () => label(reader()), () => buttonWithText(root, "For your agents"), () => buttonWithText(root, "Close"),
    () => root.querySelector<HTMLElement>(".notification-layer")!,
  ];
  for (const name of ["Tickets", "Terminal"]) {
    buttonWithText(root, name).click();
    now += 600;
  }
  for (const [name, after] of [["Notifications", "Notifications, Tickets, Terminal"], ["Notifications", "Tickets, Terminal"]] as const) {
    buttonWithText(root, name).click();
    for (const press of presses) {
      now += 599;
      const down = new window.MouseEvent("mousedown", { bubbles: true, cancelable: true });
      press().dispatchEvent(down as unknown as Event);
      press().click();
      await settle();
      assert.equal(down.defaultPrevented, true);
      assert.deepEqual([open(), saved, waking().checked, storage.getItem("shepherdr.terminal.screen-reader")], [after, [], true, null]);
    }
    now += 600;
  }
  // Then a tap works again.
  label(waking()).click();
  label(reader()).click();
  await settle();
  assert.deepEqual([saved, storage.getItem("shepherdr.terminal.screen-reader")], [[false], "on"]);
});
