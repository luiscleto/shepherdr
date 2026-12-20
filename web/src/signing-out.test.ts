import assert from "node:assert/strict";
import test from "node:test";

import { build } from "esbuild";
import { Window } from "happy-dom";

// The whole page, bundled as the browser loads it, because signing out is the
// page's own work. Browsers have no Node Buffer.
const bundle = await build({
  bundle: true, define: { Buffer: "undefined" }, entryPoints: ["src/main.ts"], format: "esm", loader: { ".css": "empty" }, write: false,
});

const until = async (ready: () => boolean) => {
  for (const deadline = Date.now() + 10_000; !ready() && Date.now() < deadline;) await new Promise((resolve) => setTimeout(resolve, 1));
};

test("signing out forgets what was written on a ticket and not sent", async (t) => {
  const browser = new Window({ url: "http://localhost/#ticket=1" });
  const document = browser.document as unknown as Document;
  document.body.innerHTML = '<main id="app"></main><div id="access"></div><div id="notifications"></div>';
  const epoch = "0123456789abcdef0123456789abcdef";
  const who = { kind: "person" };
  const summary = {
    asked_at: 1, asked_by: who, changed_at: 1, changes: 1, files: [], kind: "decision", number: 1, options: ["A", "B"], projects: [], revision: 1,
    state: "for_you", title: "Which?", watchers: [],
  };
  let signedIn = true;
  const sockets: Socket[] = [];
  class Socket extends EventTarget {
    readyState = 1;
    constructor() {
      super();
      sockets.push(this);
      setTimeout(() => {
        this.dispatchEvent(new Event("open"));
        this.dispatchEvent(new MessageEvent("message", { data: JSON.stringify({ epoch, latest: [], projects: [], spaces: [], tickets: [summary], type: "tickets" }) }));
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
      if (path === "/api/auth/sign-in/finish") signedIn = true;
      if (path.startsWith("/api/auth/sign-in/")) return Response.json({ publicKey: {} });
      return Response.json({}, { status: path === "/api/devices" ? signedIn ? 200 : 401 : 404 });
    },
    history: browser.history,
    HTMLElement: browser.HTMLElement,
    navigator: browser.navigator,
    WebSocket: Socket,
    window: browser,
  };
  Object.defineProperty(browser.navigator, "credentials", { value: { get: async () => passkey } });
  Object.assign(browser, { fetch: globals.fetch, WebSocket: Socket });
  for (const [name, value] of Object.entries(globals)) {
    const before = Object.getOwnPropertyDescriptor(globalThis, name);
    Object.defineProperty(globalThis, name, { configurable: true, value, writable: true });
    t.after(() => before ? Object.defineProperty(globalThis, name, before) : Reflect.deleteProperty(globalThis, name));
  }
  // This also ends the timers the page has running.
  t.after(() => browser.happyDOM.close());
  await import(`data:text/javascript;base64,${Buffer.from(bundle.outputFiles[0]!.contents).toString("base64")}`);

  const comment = () => document.querySelector<HTMLTextAreaElement>(".cols:not([hidden]) .t-comment textarea");
  const go = async (hash: string, ready: () => boolean) => {
    browser.location.hash = hash;
    await until(ready);
  };
  const signIn = () => Array.from(document.querySelectorAll("button")).find(({ textContent }) => textContent === "Sign in with a passkey");
  await until(() => comment() !== null);
  comment()!.value = "Not sent";
  // Home keeps it, so only signing out can have forgotten it.
  await go("", () => comment() === null);
  await go("#ticket=1", () => comment() !== null);
  assert.equal(comment()?.value, "Not sent");

  signedIn = false;
  sockets.at(-1)!.close();
  await until(() => signIn() !== undefined);
  assert.equal(comment(), null);
  signIn()!.click();
  await until(() => signedIn && signIn() === undefined);
  await go("#ticket=1", () => comment() !== null);
  assert.equal(comment()?.value, "");
});
