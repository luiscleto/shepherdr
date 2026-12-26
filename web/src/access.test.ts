import assert from "node:assert/strict";
import test, { type TestContext } from "node:test";

import { Window } from "happy-dom";

import { AccessController, hasInvitationFragment, invitationToken, suggestedDeviceLabel } from "./access.ts";
import { HomeView } from "./home-view.ts";

const validInvitation = "A".repeat(43);

function accessActions() {
  return {
    onSessionRotated: () => undefined,
    onSessionRotating: () => undefined,
    onSignedIn: () => undefined,
    onSignedOut: () => undefined,
  };
}

function jsonResponse(value: unknown, status = 200): Response {
  return new Response(JSON.stringify(value), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

test("invitation fragments accept only one exact bearer shape", () => {
  assert.equal(invitationToken(`#trust=${validInvitation}`), validInvitation);
  for (const hash of ["", `#view=home&trust=${validInvitation}`, "#trust=", "#trust=short", `#trust=${"A".repeat(44)}`, "#trust=%3Cscript%3E"]) {
    assert.equal(invitationToken(hash), undefined);
  }
  assert.equal(hasInvitationFragment("#trust=short"), true);
  assert.equal(hasInvitationFragment("#terminal=pane-one"), false);
});

test("sign-in, trust labeling, and unusable invitations use the approved small screens", () => {
  const window = new Window();
  const root = window.document.createElement("div");
  const host = window.document.createElement("main");
  window.document.body.append(root, host);
  const controller = new AccessController(root, accessActions());

  controller.renderSignIn(host);
  assert.equal(host.querySelector("h1")?.textContent, "Sign in");
  assert.equal(host.querySelector("button")?.textContent, "Sign in with a passkey");
  assert.equal(host.textContent?.includes("email"), false);
  assert.equal(host.textContent?.includes("account"), false);

  controller.renderTrust(host, validInvitation);
  assert.equal(host.querySelector("h1")?.textContent, "Trust this device");
  assert.equal(host.querySelector("input")?.getAttribute("maxlength"), "160");
  assert.equal(host.querySelector("input")?.hasAttribute("required"), true);
  assert.equal(host.querySelector<HTMLInputElement>("input")?.value, suggestedDeviceLabel(window.navigator));
  assert.equal(host.querySelector(".access-field > span")?.textContent, "Give this device a name");
  assert.equal(host.querySelector(".access-field-help") === null, true);
  assert.equal(suggestedDeviceLabel({ platform: "Win32" }), "Windows device");
  assert.equal(suggestedDeviceLabel({ userAgentData: { platform: "Android" } }), "Android device");

  controller.renderTrust(host, "");
  assert.equal(
    host.textContent,
    "This invitation can't be used. Create a new invitation on the machine running Shepherdr or from a trusted device.",
  );
  assert.equal(
    host.querySelector(".access-feedback")?.textContent,
    "This invitation can't be used. Create a new invitation on the machine running Shepherdr or from a trusted device.",
  );
  assert.equal(host.querySelectorAll("input").length, 0);
  assert.equal(host.querySelectorAll("button").length, 0);
  assert.equal(host.textContent?.includes("Create a passkey to trust this browser."), false);
});

test("Trust keeps local passkey cancellation retryable but removes a server-rejected invitation", async (t) => {
  await t.test("local cancellation", async () => {
    const window = new Window();
    const host = window.document.createElement("main");
    window.document.body.append(host);
    const controller = new AccessController(host, accessActions());
    const originalFetch = globalThis.fetch;
    const originalNavigator = Object.getOwnPropertyDescriptor(globalThis, "navigator");
    let requests = 0;
    globalThis.fetch = async () => {
      requests++;
      return jsonResponse({ publicKey: { challenge: "", user: { id: "" } } });
    };
    Object.defineProperty(globalThis, "navigator", {
      configurable: true,
      value: {
        credentials: {
          create: async () => { throw new window.DOMException("timed out", "NotAllowedError"); },
        },
      },
    });
    try {
      controller.renderTrust(host, validInvitation);
      const label = host.querySelector<HTMLInputElement>('input[name="device-label"]');
      if (label) label.value = "Personal phone";
      const trust = Array.from(host.querySelectorAll("button")).find((button) => button.textContent === "Trust this device");
      trust?.click();
      await new Promise((resolve) => setTimeout(resolve, 0));
    } finally {
      globalThis.fetch = originalFetch;
      if (originalNavigator) {
        Object.defineProperty(globalThis, "navigator", originalNavigator);
      } else {
        Reflect.deleteProperty(globalThis, "navigator");
      }
    }
    assert.equal(requests, 1);
    assert.equal(host.querySelector(".access-feedback")?.textContent, "Passkey not created. Try again.");
    assert.equal(host.textContent?.includes("timed out"), false);
    assert.equal(host.querySelectorAll("input").length, 1);
    assert.equal(Array.from(host.querySelectorAll("button")).some((button) => button.textContent === "Trust this device"), true);
  });

  await t.test("existing credential", async () => {
    const window = new Window();
    const host = window.document.createElement("main");
    window.document.body.append(host);
    const controller = new AccessController(host, accessActions());
    const originalFetch = globalThis.fetch;
    const originalNavigator = Object.getOwnPropertyDescriptor(globalThis, "navigator");
    globalThis.fetch = async () => jsonResponse({ publicKey: { challenge: "", user: { id: "" } } });
    Object.defineProperty(globalThis, "navigator", {
      configurable: true,
      value: {
        credentials: {
          create: async () => { throw new window.DOMException("credential exists", "InvalidStateError"); },
        },
      },
    });
    try {
      controller.renderTrust(host, validInvitation);
      buttonWithText(host, "Trust this device").click();
      await new Promise((resolve) => setTimeout(resolve, 0));
    } finally {
      globalThis.fetch = originalFetch;
      if (originalNavigator) {
        Object.defineProperty(globalThis, "navigator", originalNavigator);
      } else {
        Reflect.deleteProperty(globalThis, "navigator");
      }
    }
    assert.equal(
      host.querySelector(".access-feedback")?.textContent,
      "Remove this device’s old Shepherdr passkey, then try again.",
    );
    assert.equal(host.textContent?.includes("credential exists"), false);
  });

  await t.test("server invitation rejection", async () => {
    const window = new Window();
    const host = window.document.createElement("main");
    window.document.body.append(host);
    const controller = new AccessController(host, accessActions());
    const originalFetch = globalThis.fetch;
    globalThis.fetch = async () => jsonResponse({
      error: "This invitation can't be used. Create a new invitation on the machine running Shepherdr or from a trusted device.",
    }, 400);
    try {
      controller.renderTrust(host, validInvitation);
      const label = host.querySelector<HTMLInputElement>('input[name="device-label"]');
      if (label) label.value = "Personal phone";
      const trust = Array.from(host.querySelectorAll("button")).find((button) => button.textContent === "Trust this device");
      trust?.click();
      await new Promise((resolve) => setTimeout(resolve, 0));
    } finally {
      globalThis.fetch = originalFetch;
    }
    assert.equal(
      host.querySelector(".access-feedback")?.textContent,
      "This invitation can't be used. Create a new invitation on the machine running Shepherdr or from a trusted device.",
    );
    assert.equal(host.querySelectorAll("input").length, 0);
    assert.equal(host.querySelectorAll("button").length, 0);
  });
});

test("Trust requires a human label before beginning the passkey ceremony", async () => {
  const window = new Window();
  const host = window.document.createElement("main");
  window.document.body.append(host);
  const controller = new AccessController(host, accessActions());
  const originalFetch = globalThis.fetch;
  let requests = 0;
  globalThis.fetch = async () => {
    requests++;
    return jsonResponse({});
  };
  try {
    controller.renderTrust(host, validInvitation);
    const label = host.querySelector<HTMLInputElement>('input[name="device-label"]');
    if (label) label.value = "";
    buttonWithText(host, "Trust this device").click();
    await new Promise((resolve) => setTimeout(resolve, 0));
  } finally {
    globalThis.fetch = originalFetch;
  }
  assert.equal(requests, 0);
  assert.equal(host.querySelector(".access-feedback")?.textContent, "Enter a short label for this trusted sign-in.");
});

test("Devices confines hostile labels and omits Revoke for the final trusted sign-in", async () => {
  const window = new Window();
  const root = window.document.createElement("div");
  window.document.body.append(root);
  const controller = new AccessController(root, accessActions());
  const originalFetch = globalThis.fetch;
  globalThis.fetch = async () => jsonResponse({
    can_revoke: false,
    current_trust_id: "one",
    devices: [{
      backup_eligible: true,
      backup_observed_at: "2026-08-22T10:00:00Z",
      backup_state: true,
      created_at: "2026-08-22T09:00:00Z",
      label: "Phone <img src=x onerror=alert(1)>",
      last_used_at: "2026-08-22T10:00:00Z",
      trust_id: "one",
    }],
  });
  try {
    await controller.openDevices(root, () => root.replaceChildren());
  } finally {
    globalThis.fetch = originalFetch;
  }

  assert.equal(root.querySelector(".device-row strong")?.textContent, "Phone <img src=x onerror=alert(1)>");
  assert.equal(root.querySelectorAll("img").length, 0);
  assert.equal(Array.from(root.querySelectorAll("button")).some((button) => button.textContent === "Revoke"), false);
  assert.equal(root.textContent?.includes("A passkey may sync."), true);
  assert.equal(
    root.textContent?.includes("This is the last trusted sign-in. To clear all access, stop Shepherdr and reset it on the machine."),
    true,
  );
  const backupObservation = Array.from(root.querySelectorAll(".device-row span"))
    .map((node) => node.textContent ?? "")
    .find((text) => text.startsWith("Last reported by this passkey at "));
  assert.equal(backupObservation?.endsWith(": backup"), true);
  assert.equal(backupObservation?.includes("Backup reported"), false);
});

test("Devices offers Revoke only when another trusted sign-in remains", async () => {
  const window = new Window();
  const root = window.document.createElement("div");
  window.document.body.append(root);
  const controller = new AccessController(root, accessActions());
  const originalFetch = globalThis.fetch;
  globalThis.fetch = async () => jsonResponse({
    can_revoke: true,
    current_trust_id: "one",
    devices: ["one", "two"].map((trustID) => ({
      backup_eligible: false,
      backup_observed_at: "2026-08-22T10:00:00Z",
      backup_state: false,
      created_at: "2026-08-22T09:00:00Z",
      label: `Trusted ${trustID}`,
      last_used_at: "2026-08-22T10:00:00Z",
      trust_id: trustID,
    })),
  });
  try {
    await controller.openDevices(root, () => root.replaceChildren());
  } finally {
    globalThis.fetch = originalFetch;
  }
  const revokeCount = Array.from(root.querySelectorAll("button")).filter((button) => button.textContent === "Revoke").length;
  assert.equal(revokeCount, 2);
  assert.equal(Array.from(root.querySelectorAll("button")).some((button) => button.textContent === "Sign out"), true);
  assert.equal(Array.from(root.querySelectorAll("button")).some((button) => button.textContent === "Trust another device"), true);
  const backupObservations = Array.from(root.querySelectorAll(".device-row span"))
    .map((node) => node.textContent ?? "")
    .filter((text) => text.startsWith("Last reported by this passkey at "));
  assert.equal(backupObservations.length, 2);
  assert.equal(backupObservations.every((text) => text.endsWith(": no backup")), true);
  assert.equal(root.textContent?.includes("This is the last trusted sign-in."), false);
});

test("browser invitations render a square image QR", async () => {
  const window = new Window();
  const root = window.document.createElement("div");
  window.document.body.append(root);
  const controller = new AccessController(root, accessActions());
  const originalFetch = globalThis.fetch;
  globalThis.fetch = async (_input, init) => init?.method === "POST"
    ? jsonResponse({
      expires_at: "2026-08-22T10:10:00Z",
      link: `https://shepherdr.example/#trust=${validInvitation}`,
      qr: "data:image/png;base64,iVBORw0KGgo=",
    })
    : jsonResponse({
      can_revoke: false,
      current_trust_id: "one",
      devices: [{
        backup_eligible: false,
        backup_observed_at: "2026-08-22T10:00:00Z",
        backup_state: false,
        created_at: "2026-08-22T09:00:00Z",
        label: "Personal phone",
        last_used_at: "2026-08-22T10:00:00Z",
        trust_id: "one",
      }],
    });
  try {
    await controller.openDevices(root, () => root.replaceChildren());
    buttonWithText(root, "Trust another device").click();
    await new Promise((resolve) => setTimeout(resolve, 0));
  } finally {
    globalThis.fetch = originalFetch;
  }
  const qr = root.querySelector<HTMLImageElement>("img.access-qr");
  assert.equal(qr?.alt, "Invitation QR code");
  assert.equal(qr?.width, 320);
  assert.equal(qr?.height, 320);
  assert.equal(qr?.src.startsWith("data:image/png;base64,"), true);
});

test("Sign out stays truthful on failure and closes only after confirmation", async (t) => {
  for (const failure of ["transport", "server"] as const) {
    await t.test(failure, async () => {
      const window = new Window();
      const root = window.document.createElement("div");
      window.document.body.append(root);
      let signedOut = 0;
      let postAttempted = false;
      const controller = new AccessController(root, {
        ...accessActions(),
        onSignedOut: () => signedOut++,
      });
      const originalFetch = globalThis.fetch;
      globalThis.fetch = async (_input, init) => {
        if (init?.method === "POST") {
          postAttempted = true;
          if (failure === "transport") throw new Error("offline");
          return jsonResponse({ error: "unavailable" }, 503);
        }
        return jsonResponse({
          can_revoke: false,
          current_trust_id: "one",
          devices: [{
            backup_eligible: false,
            backup_observed_at: "2026-08-22T10:00:00Z",
            backup_state: false,
            created_at: "2026-08-22T09:00:00Z",
            label: "Phone",
            last_used_at: "2026-08-22T10:00:00Z",
            trust_id: "one",
          }],
        });
      };
      try {
        await controller.openDevices(root, () => root.replaceChildren());
        const signOut = Array.from(root.querySelectorAll("button")).find((button) => button.textContent === "Sign out");
        signOut?.click();
        await new Promise((resolve) => setTimeout(resolve, 0));
      } finally {
        globalThis.fetch = originalFetch;
      }
      assert.equal(postAttempted, true);
      assert.equal(signedOut, 0);
      assert.equal(root.querySelector(".access-feedback")?.textContent, "Could not sign out. Try again.");
      assert.equal(Array.from(root.querySelectorAll("button")).some((button) => button.textContent === "Sign out"), true);
    });
  }

  await t.test("confirmed", async () => {
    const window = new Window();
    const root = window.document.createElement("div");
    window.document.body.append(root);
    let signedOut = 0;
    const controller = new AccessController(root, {
      ...accessActions(),
      onSignedOut: () => signedOut++,
    });
    const originalFetch = globalThis.fetch;
    globalThis.fetch = async (_input, init) => init?.method === "POST"
      ? jsonResponse({ signed_out: true })
      : jsonResponse({
        can_revoke: false,
        current_trust_id: "one",
        devices: [{
          backup_eligible: false,
          backup_observed_at: "2026-08-22T10:00:00Z",
          backup_state: false,
          created_at: "2026-08-22T09:00:00Z",
          label: "Phone",
          last_used_at: "2026-08-22T10:00:00Z",
          trust_id: "one",
        }],
      });
    try {
      await controller.openDevices(root, () => root.replaceChildren());
      const signOut = Array.from(root.querySelectorAll("button")).find((button) => button.textContent === "Sign out");
      signOut?.click();
      await new Promise((resolve) => setTimeout(resolve, 0));
    } finally {
      globalThis.fetch = originalFetch;
    }
    assert.equal(signedOut, 1);
    assert.equal(root.childElementCount, 0);
  });
});

// tabs is one browser with two tabs on a stand-in server. The first tab checks
// the passkey: that ends the shared sign-in at once, and the answer with the new
// one comes when the test lets it.
async function tabs(t: TestContext) {
  const window = new Window();
  let [sent, valid] = ["old", "old"];
  let fresh = false;
  let answer: () => void = () => undefined;
  const asked: string[] = [];
  const fetchStub = async (input: string): Promise<Response> => {
    const cookie = sent;
    asked.push(input);
    if (cookie !== valid) return jsonResponse({ error: "Sign in again." }, 401);
    if (input === "/api/auth/reauthenticate/begin") return jsonResponse({ publicKey: {} });
    if (input === "/api/auth/reauthenticate/finish") {
      valid = "new";
      await new Promise<void>((resolve) => answer = resolve);
      [sent, fresh] = ["new", true];
      return jsonResponse({ verified: true });
    }
    if (input === "/api/devices/invitations") {
      return fresh ? jsonResponse({ expires_at: "2026-08-22T10:00:00Z", link: "https://shepherdr.test/", qr: "data:image/png;base64,AA" }) : jsonResponse({}, 428);
    }
    return jsonResponse({ can_revoke: false, current_trust_id: "one", devices: [] });
  };
  class Assertion {
    authenticatorData = new ArrayBuffer(1);
    clientDataJSON = new ArrayBuffer(1);
    signature = new ArrayBuffer(1);
  }
  const passkey = { getClientExtensionResults: () => ({}), id: "key", rawId: new ArrayBuffer(1), response: new Assertion(), type: "public-key" };
  for (const [target, name, value] of [
    [globalThis, "fetch", fetchStub], [globalThis, "AuthenticatorAssertionResponse", Assertion], [navigator, "credentials", { get: async () => passkey }],
  ] as const) {
    const before = Object.getOwnPropertyDescriptor(target, name);
    Object.defineProperty(target, name, { configurable: true, value, writable: true });
    t.after(() => before ? Object.defineProperty(target, name, before) : Reflect.deleteProperty(target, name));
  }
  const tab = async (open: boolean) => {
    const root = window.document.createElement("div");
    window.document.body.append(root);
    const signedOut: string[] = [];
    const controller = new AccessController(root, { ...accessActions(), onSignedOut: () => signedOut.push("signed out") });
    if (open) await controller.openDevices(root, () => root.replaceChildren());
    return { controller, root, signedOut };
  };
  const until = async (ready: () => boolean) => {
    for (let tries = 0; !ready(); tries++) {
      assert.ok(tries < 400, "nothing came");
      await new Promise((resolve) => setTimeout(resolve, 5));
    }
  };
  const checking = await tab(true);
  const other = await tab(true);
  const loading = await tab(false);
  return {
    asked, checking, loading, other, until,
    answer: () => answer(),
    check: async () => {
      buttonWithText(checking.root, "Trust another device").click();
      await until(() => valid === "new");
      asked.length = 0;
    },
    signOut: () => { valid = "nobody"; },
  };
}

test("a tab that asks while another one's passkey check is answered stays signed in", async (t) => {
  const { answer, asked, check, checking, loading, other, until } = await tabs(t);
  await check();
  const probe = other.controller.probe();
  const list = loading.controller.openDevices(loading.root, () => loading.root.replaceChildren());
  buttonWithText(other.root, "Trust another device").click();
  await until(() => asked.length === 3);
  await new Promise((resolve) => setTimeout(resolve, 20));
  assert.equal(asked.length, 3);
  answer();
  assert.equal(await probe, "protected");
  await list;
  buttonWithText(loading.root, "Trust another device");
  for (const tab of [checking, other]) await until(() => tab.root.querySelector("img.access-qr") !== null);
  assert.deepEqual([...checking.signedOut, ...other.signedOut, ...loading.signedOut], []);
});

test("a sign-in that has really ended is told so after one more look", async (t) => {
  const { asked, loading, other, signOut } = await tabs(t);
  signOut();
  asked.length = 0;
  assert.equal(await other.controller.probe(), "signed-out");
  assert.deepEqual(asked, ["/api/devices", "/api/devices"]);
  await loading.controller.openDevices(loading.root, () => loading.root.replaceChildren());
  assert.deepEqual(loading.signedOut, ["signed out"]);

  // A browser without locks can't wait for another tab, so it asks once.
  asked.length = 0;
  Object.defineProperty(navigator, "locks", { configurable: true, value: undefined });
  t.after(() => Reflect.deleteProperty(navigator, "locks"));
  assert.equal(await other.controller.probe(), "signed-out");
  assert.deepEqual(asked, ["/api/devices"]);
});

test("a passkey check that hangs holds up the other tabs only for a while", async (t) => {
  const { answer, check, other, signOut } = await tabs(t);
  const waits: number[] = [];
  t.mock.method(AbortSignal, "timeout", (wait: number) => {
    waits.push(wait);
    const limit = new AbortController();
    setTimeout(() => limit.abort(), 20);
    return limit.signal;
  });
  await check();
  signOut();
  assert.equal(await other.controller.probe(), "signed-out");
  // Signing in again doesn't wait for it either.
  const host = other.root.ownerDocument.createElement("main");
  other.controller.renderSignIn(host);
  const before = globalThis.fetch;
  const finished: string[] = [];
  globalThis.fetch = async (input) => {
    finished.push(String(input));
    return jsonResponse({ publicKey: {} });
  };
  buttonWithText(host, "Sign in with a passkey").click();
  for (let tries = 0; finished.length < 2 && tries < 100; tries++) await new Promise((resolve) => setTimeout(resolve, 5));
  globalThis.fetch = before;
  answer();
  assert.deepEqual(finished, ["/api/auth/sign-in/begin", "/api/auth/sign-in/finish"]);
  assert.deepEqual([...new Set(waits)], [5_000]);
});

test("access probe distinguishes protected, signed-out, and sign-in-off modes", async () => {
  const window = new Window();
  const root = window.document.createElement("div");
  const controller = new AccessController(root, accessActions());
  // The second 401 answers the one more look.
  const statuses = [200, 401, 401, 404, 503];
  const originalFetch = globalThis.fetch;
  globalThis.fetch = async () => jsonResponse({}, statuses.shift() ?? 503);
  try {
    assert.equal(await controller.probe(), "protected");
    assert.equal(await controller.probe(), "signed-out");
    assert.equal(await controller.probe(), "sign-in-off");
    assert.equal(await controller.probe(), "unavailable");
  } finally {
    globalThis.fetch = originalFetch;
  }
});

test("Home keeps one Settings action and no separate Devices header action", () => {
  const window = new Window();
  const app = window.document.createElement("main");
  window.document.body.append(app);
  const view = new HomeView(app, {
    isHomeActive: () => true,
    onFocusPane: () => undefined,
    onOpen: () => undefined,
    onShowAll: () => undefined,
    onShowBlocked: () => undefined,
    prepareWorkspaceAction: async () => ({ outcome: "refused", reason: "not_applicable" }),
    runWorkspaceAction: async () => ({ outcome: "succeeded" }),
  });
  const model = {
    actionsAvailable: true,
    herdr: "tui" as const,
    mode: "all" as const,
    reachability: "current" as const,
    state: {
      connection: "live" as const,
      gap: 0,
      has_home: true,
      herdr_version: "0.8.0",
      home: { blocked_count: 0, working_count: 0, workspaces: [] },
      last_known: false,
    },
  };

  view.render({ ...model, signInOff: true });
  assert.equal(app.querySelector(".quiet")?.textContent, "Sign-in is off.");
  assert.equal((app.querySelector(".quiet") as HTMLElement | null)?.hidden, false);
  assert.equal(app.querySelector(".home-devices") === null, true);
  assert.equal(app.querySelectorAll(".settings-action").length, 1);

  view.render({ ...model, signInOff: false });
  assert.equal((app.querySelector(".quiet") as HTMLElement | null)?.hidden, true);
  assert.equal(app.querySelector(".home-devices") === null, true);
  assert.equal(app.querySelectorAll(".settings-action").length, 1);
});

function buttonWithText(root: ParentNode, text: string): HTMLButtonElement {
  const button = Array.from(root.querySelectorAll<HTMLButtonElement>("button"))
    .find((candidate) => candidate.textContent === text);
  if (!button) throw new Error(`missing button ${text}`);
  return button;
}
