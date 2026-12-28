// Starts the page's module, passes it what happens in the browser and carries out its commands.
// What to do, and every word shown, comes from the module. The names below are in the same order
// as in page/dom/out.blood and page/dom/news.blood.
const TAGS = ["div", "span", "textarea", "header", "main", "section", "aside", "nav", "h1", "h2", "h3", "p", "strong", "small",
  "ul", "li", "label", "input", "button", "dialog", "svg", "path", "circle", "form", "code", "pre", "h4", "img", "#text", "output", "i",
  "h5", "h6", "hr", "ol", "blockquote", "em", "s", "table", "thead", "tbody", "tr", "th", "td", "bdi", "q", "audio", "time", "fieldset", "legend",
  "video", "a", "br"];
const DRAWN = new Set(["svg", "path", "circle"]);
const ATTRS = ["role", "aria-hidden", "aria-label", "autocorrect", "autocapitalize", "spellcheck", "tabindex", "readonly", "dir", "id", "hidden", "inert", "disabled", "type", "title",
  "placeholder", "aria-labelledby", "aria-modal", "aria-expanded", "aria-controls", "aria-haspopup", "aria-pressed",
  "viewBox", "focusable", "d", "data-pane-id", "data-pane-key", "data-workspace-key",
  "name", "maxlength", "required", "autocomplete", "rows",
  "src", "alt", "width", "height", "aria-describedby", "data-settings-section", "cx", "cy", "r",
  "start", "aria-current", "datetime", "data-keep", "loading", "decoding", "controls", "preload", "aria-disabled", "accept", "multiple",
  "aria-checked", "playsinline", "data-code", "data-stay"];
const STYLES = ["top", "height", "background-color", "color", "text-decoration", "font-weight", "font-style", "opacity", "visibility",
  "pointer-events", "max-height", "--agent", "contain-intrinsic-size"];
// Events of the browser that the page listens to.
const HEARD = ["click", "keydown", "keyup", "focusin", "focusout", "pointerdown", "mousedown", "mousemove", "beforeinput", "paste",
  "input", "close", "hashchange", "popstate", "online", "offline", "pageshow", "pagehide", "visibilitychange", "submit", "compositionstart", "compositionend", "error"];
const NEWS = 111, WAITED = 112, ASKED = 113, SOCKET = 114, FETCHED = 115, STORED = 116, MATCHES = 117, ANSWER = 118,
  LOWERED = 119, LINK = 120, VIEWPORT = 121, SAID = 122, START = 123, REPLIED = 124, PASSKEY = 125, TIMES = 126, LINKS = 127,
  ZONES = 128, BROKEN = 129, SCROLLED = 130, PUSH = 131, ANSWERED = 132, MARKS = 133, THEMED = 134, PICKED = 140;
// What the module hears instead of a terminal: see page/shell/screen.blood.
const FAILED = 8;
// The status of files that the browser could no longer read, so nothing was sent.
const UNREADABLE = 1;
// Longer ago than anything that matters, in milliseconds. The module takes only finite numbers.
const LONG = 1e11;
const IPHONE = CSS.supports("-webkit-touch-callout", "none");
const encoder = new TextEncoder(), decoder = new TextDecoder("utf-8", { ignoreBOM: true });

// Builds one report for the module.
class Report {
  #bytes = new Uint8Array(256);
  #view = new DataView(this.#bytes.buffer);
  #at = 0;
  constructor(kind) { this.u8(kind); }
  #room(n) {
    if (this.#at + n > this.#bytes.length) {
      const more = new Uint8Array((this.#at + n) * 2);
      more.set(this.#bytes);
      this.#bytes = more;
      this.#view = new DataView(more.buffer);
    }
    return (this.#at += n) - n;
  }
  u8(x) { const at = this.#room(1); this.#view.setUint8(at, x); return this; }
  u32(x) { const at = this.#room(4); this.#view.setUint32(at, x, true); return this; }
  f64(x) { const at = this.#room(8); this.#view.setFloat64(at, x, true); return this; }
  bytes(x) { const at = this.#room(x.length); this.#bytes.set(x, at); return this; }
  str(x) { const b = encoder.encode(x ?? ""); return this.u32(b.length).bytes(b); }
  part(x) { const b = new Uint8Array(x ?? 0); return this.u8(x ? 1 : 0).u32(b.length).bytes(b); }
  done() { return this.#bytes.subarray(0, this.#at); }
}

// Signing in, trusting and a passkey check give the browser a new sign-in. The old one ends a moment
// before the browser has the new one, and a tab that asks in between hears 401. So their last step
// holds a lock that all tabs share, and what hears 401 waits for it and asks once more. A 401 has done
// nothing on the server. Without locks it counts at once.
const LOCK = "shepherdr-passkey-check", MOST_WAIT = 5000;
const RENEWS = /^\/api\/auth\/.*\/finish$/, NEEDS = /^\/api\/(devices|auth\/(reauthenticate\/begin|sign-out)$)/;
async function request(path, options) {
  const send = () => fetch(path, options), { locks } = navigator;
  // A step that hangs in one tab must not keep the others from signing in, or from showing that they are signed out.
  const withLock = async (mode, step) => {
    let began = false;
    try {
      return await locks.request(LOCK, { mode, signal: AbortSignal.timeout(MOST_WAIT) }, () => { began = true; return step(); });
    } catch (error) {
      if (began) throw error;
      return step();
    }
  };
  if (locks && RENEWS.test(path)) return withLock("exclusive", send);
  const r = await send();
  if (!locks || r.status !== 401 || !NEEDS.test(path)) return r;
  await withLock("shared", () => {});
  return send();
}

// `source` is the module's response.
export async function startPage(source, root) {
  const { instance } = await WebAssembly.instantiateStreaming(source, {});
  const wasm = instance.exports;
  wasm.__wasm_call_ctors?.();
  // Two chance numbers, so that nothing from outside can be made to slow down the module's maps.
  const page = wasm.page_open(...crypto.getRandomValues(new BigUint64Array(2)));
  const waiting = [];
  // The elements by their numbers, and back.
  const nodes = new Map([[1, root], [2, document], [3, document.body], [4, window]]), ids = new WeakMap([[root, 1], [document, 2]]);
  const sockets = new Map(), waits = new Map(), kept = new Map(), places = new Map();
  // Ends everything that the page's own part listens to.
  const life = new AbortController(), { signal } = life;
  const gets = new Map(), watched = new Map(), files = new Map(), terminals = new Map();
  let lastFile = 0, picking = false;
  let current, running = false, stopped = false, kept_range;

  const idOf = (node) => {
    for (let n = node; n; n = n.parentNode) if (ids.has(n)) return ids.get(n);
    return 0;
  };
  const memory = (at, n) => new Uint8Array(wasm.memory.buffer, at, n);
  const lent = (n, use) => {
    const at = wasm.blood_alloc(n, 16) >>> 0;
    if (!at) throw new Error("out of memory");
    const result = use(at);
    wasm.blood_free(at, n);
    return result;
  };
  // The module answers a report at once. Its commands wait until those before them are done.
  const deliver = (r) => {
    if (stopped) return;
    try {
      const body = r.done();
      const n = lent(body.length, (at) => {
        memory(at, body.length).set(body);
        return wasm.page_event(page, at, body.length) >>> 0;
      });
      if (n) waiting.push([lent(n, (at) => { wasm.page_take(page, at, n); return memory(at, n).slice(); }), current]);
      if (running) return;
      running = true;
      while (waiting.length && !stopped) {
        const [commands, event] = waiting.shift(), before = current;
        current = event;
        run(commands);
        current = before;
      }
      running = false;
    } catch (error) {
      if (stopped) return;
      stop();
      fail(root, error);
    }
  };
  // The module has stopped for good, so nothing may stay open or come back for it.
  const stop = () => {
    stopped = true;
    life.abort();
    for (const s of sockets.values()) s.close();
    for (const timer of waits.values()) clearTimeout(timer);
    placed.disconnect();
    for (const t of terminals.values()) t.then((x) => x?.close());
    terminals.clear();
    for (const one of [...gets.values(), ...watched.values()]) one.abort();
    for (const known of [sockets, waits, places, kept, gets, watched, files]) known.clear();
    waiting.length = 0;
  };
  // News for the page itself says where the focus is and what time it is.
  const news = (kind) => new Report(kind).u32(idOf(document.activeElement)).f64(performance.now()).f64(Date.now())
    .u8(document.visibilityState === "visible" ? 1 : 0);
  const during = (e, r) => {
    const before = current;
    current = e;
    deliver(r);
    current = before;
  };
  const held = (e) => (e.shiftKey ? 1 : 0) | (e.altKey ? 2 : 0) | (e.ctrlKey ? 4 : 0) | (e.metaKey ? 8 : 0) | (e.getModifierState?.("AltGraph") ? 16 : 0);
  const heard = (code, id) => (e) => {
    if (picking) return;
    const r = news(NEWS).u8(code).u32(id).u32(idOf(e.target)).u8(held(e) | (e.repeat ? 32 : 0) | (e.persisted ? 64 : 0) | (e.relatedTarget ? 128 : 0));
    r.u8(e.buttons ?? 0).f64(sinceMoved(e)).str(e.key).str(e.code).str(code !== 10 && code !== 21 ? "" : e.target.type === "checkbox" ? e.target.checked && "on" : e.target.value);
    r.str(location.hash).str(e.oldURL && new URL(e.oldURL).hash);
    during(e, r);
  };

  const run = (b) => {
    const v = new DataView(b.buffer, b.byteOffset, b.length);
    let at = 0;
    const u8 = () => v.getUint8(at++), u16 = () => v.getUint16((at += 2) - 2, true), u32 = () => v.getUint32((at += 4) - 4, true);
    const f64 = () => v.getFloat64((at += 8) - 8, true);
    const raw = (n) => b.subarray(at, (at += n)), str = (n = u32()) => (n ? decoder.decode(raw(n)) : "");
    const forget = (id) => {
      ids.delete(nodes.get(id));
      nodes.delete(id);
      watched.get(id)?.abort();
      watched.delete(id);
    };
    const styled = (el, end) => { while (at < end) el.style.setProperty(STYLES[u8()], str(u8())); };
    const spans = (left) => {
      const list = [];
      for (; left; left--) {
        const el = document.createElement("span"), name = str(u16());
        if (name) el.className = name;
        styled(el, u16() + at);
        el.textContent = str();
        list.push(el);
      }
      return list;
    };
    while (at < b.length && !stopped) {
      const op = u8(), id = u32(), n = nodes.get(id);
      switch (op) {
        case 1: {
          const tag = TAGS[u8()], el = DRAWN.has(tag) ? document.createElementNS("http://www.w3.org/2000/svg", tag)
            : tag === "#text" ? document.createTextNode("") : document.createElement(tag);
          nodes.set(id, el);
          ids.set(el, id);
          break;
        }
        case 2: { const parent = nodes.get(u32()); parent.insertBefore(n, nodes.get(u32()) ?? null); break; }
        case 4: n.textContent = str(); break;
        case 5: { const name = ATTRS[u8()]; n.setAttribute(name, str()); break; }
        case 6: n.removeAttribute(ATTRS[u8()]); break;
        case 7: { const name = str(); if (n instanceof SVGElement) n.setAttribute("class", name); else n.className = name; break; }
        case 8: { const name = STYLES[u8()]; n.style.setProperty(name, str()); break; }
        case 10: n.focus({ preventScroll: true }); break;
        case 11: n.value = str(); break;
        case 16: current?.preventDefault(); break;
        case 17: current?.stopImmediatePropagation(); break;
        case 30: n.remove(); break;
        case 31: for (let left = u32(); left; left--) forget(u32()); break;
        case 32: { const code = u8(); n.addEventListener(HEARD[code], heard(code, id), { capture: u8() === 1, passive: false, signal }); break; }
        case 33: {
          const key = u32(), ms = f64();
          clearTimeout(waits.get(key));
          waits.set(key, setTimeout(() => { waits.delete(key); deliver(news(WAITED).u32(key)); }, ms));
          break;
        }
        case 34: { const key = u32(); clearTimeout(waits.get(key)); waits.delete(key); break; }
        case 35: {
          const r = news(ASKED).u32(u32()).f64(scrollY).f64(n?.getBoundingClientRect?.().top ?? 0).str(location.hash);
          const { from, scroll } = history.state ?? {};
          deliver(r.u8(from === undefined ? 0 : 1).str(from).u8(scroll === undefined ? 0 : 1).f64(scroll ?? 0));
          break;
        }
        case 36: kept.set(u32(), n === document ? scrollY : n.scrollTop); break;
        case 37: { const y = kept.get(u32()) ?? 0; if (n === document) scrollTo(0, y); else n.scrollTop = y; break; }
        case 38: { const y = f64(); if (n === document) scrollTo(0, y); else n.scrollTop = y; break; }
        case 39: scrollTo(0, scrollY + n.getBoundingClientRect().top - f64()); break;
        case 43: connect(u32(), str()); break;
        case 44: { const s = sockets.get(u32()), text = str(); if (s?.readyState === WebSocket.OPEN) s.send(text); break; }
        case 45: { const s = sockets.get(u32()), code = u32(), why = str(); stored(() => code ? s?.close(code, why) : s?.close()); break; }
        case 46: {
          const key = u32(), done = (status) => deliver(news(FETCHED).u32(key).u32(status));
          request(str(), { cache: "no-store", credentials: "same-origin", signal, headers: { Accept: "application/json" } }).then((r) => done(r.status), () => done(0));
          break;
        }
        case 47: { const key = u32(), name = str(), value = stored(() => localStorage.getItem(name)); deliver(news(STORED).u32(key).u8(value == null ? 0 : 1).str(value)); break; }
        case 48: { const name = str(), value = str(); stored(() => localStorage.setItem(name, value)); break; }
        case 49: {
          const key = u32(), media = matchMedia(str()), say = () => deliver(news(MATCHES).u32(key).u8(media.matches ? 1 : 0));
          media.addEventListener("change", say, { signal });
          say();
          break;
        }
        case 50: { const key = u32(); deliver(news(ANSWER).u32(key).u8(confirm(str()) ? 1 : 0)); break; }
        case 51: {
          const r = news(LOWERED), count = u32();
          r.u32(count);
          for (let left = count; left; left--) r.str(str().toLocaleLowerCase());
          deliver(r);
          break;
        }
        case 52: { const url = stored(() => new URL(str())); deliver(news(LINK).str(url?.protocol).str(url?.host).str(url?.href)); break; }
        case 53: { const url = str(); if (/^https?:/i.test(url)) open(url, "_blank", "noopener,noreferrer"); break; }
        case 54: if (!n.open) n.showModal(); break;
        case 55: n.close(); break;
        case 56: viewport(u8() === 1); break;
        case 57: { const from = u8() ? str() : (str(), undefined), scroll = u8() ? f64() : (f64(), undefined);
          history.replaceState(from === undefined && scroll === undefined ? null : { ...(from !== undefined && { from }), ...(scroll !== undefined && { scroll }) }, "");
          break;
        }
        case 58: history.replaceState(null, "", location.pathname + location.search); break;
        case 59: location.hash = str(); break;
        case 60: history.back(); break;
        case 61: places.set(n, { moved: -Infinity }); placed.observe(n); break;
        case 62: post(u32(), str(), str()); break;
        case 63: {
          const key = u32(), make = u8() === 1, options = JSON.parse(str()), part = () => raw(u32()).slice();
          options.challenge = part();
          if (make) options.user.id = part();
          for (const known of options.excludeCredentials ?? options.allowCredentials ?? []) known.id = part();
          passkey(key, make, options);
          break;
        }
        case 65: {
          const r = news(TIMES), count = u32();
          r.u32(count);
          for (let left = count; left; left--) { const time = new Date(str()); r.str(isNaN(time) ? "" : time.toLocaleString()); }
          deliver(r);
          break;
        }
        case 66: n.checked = u8() === 1; break;
        case 67: copy(u32(), str()); break;
        case 68: { const name = str(); stored(() => localStorage.removeItem(name)); break; }
        case 70: {
          const all = document.createDocumentFragment();
          for (let left = u32(); left; left--) {
            const el = document.createElement("div");
            el.className = str(u16());
            styled(el, u16() + at);
            el.append(...spans(u32()));
            all.append(el);
          }
          n.replaceChildren(all);
          break;
        }
        case 100: pick(id, n); break;
        case 101: { const file = files.get(id); if (file?.url) URL.revokeObjectURL(file.url); files.delete(id); break; }
        case 102: {
          const key = u32(), path = str(), head = str(), list = [];
          for (let left = u32(); left; left--) list.push(files.get(u32())?.file);
          ask(key, path, { method: "POST", headers: { Accept: "application/json", "Content-Type": "application/octet-stream" }, body: new Blob([head, ...list]) }, list);
          break;
        }
        case 79: places.set(n, { moved: Date.now() }); placed.observe(n); break;
        case 71: { const key = u32(), inner = nodes.get(u32()); deliver(scrolled(id, n, inner, 0, undefined, key)); break; }
        case 72: watchScroll(id, n, nodes.get(u32())); break;
        case 73: ask(u32(), str()); break;
        case 74: { const key = u32(); gets.get(key)?.abort(); gets.delete(key); break; }
        case 75: keepRoom(n, nodes.get(u32()), nodes.get(u32())); break;
        case 76: n.blur(); break;
        case 77: { const s = getSelection(); kept_range = { range: holds(n, s) ? s.getRangeAt(0).cloneRange() : undefined, ends: endsOf(s) }; break; }
        case 78: {
          const s = getSelection();
          if (kept_range?.range && s.isCollapsed) { s.removeAllRanges(); s.addRange(kept_range.range); }
          kept_range = undefined;
          break;
        }
        case 80: n.append(str()); break;
        case 81: {
          const r = news(LINKS), count = u32();
          r.u32(count);
          for (let left = count; left; left--) { const text = str(); r.str(stored(() => new URL(text))?.href); }
          deliver(r);
          break;
        }
        case 82: {
          const file = fileAt(str()), small = u8() === 1;
          if (n.localName === "a") { n.href = `${file}?download=1`; n.download = ""; break; }
          if (n.localName === "video") { n.muted = small; n.src = small ? `${file}#t=0.1` : file; break; }
          n.addEventListener("error", () => { if (small) n.src = file; else if (n.localName === "audio") deliver(news(BROKEN).u32(id)); }, { once: true });
          n.src = small ? `${file}/thumb` : file;
          break;
        }
        case 83: {
          const key = u32(), file = fileAt(str()), most = u32();
          reply(key, file, { headers: { Range: `bytes=0-${most - 1}` } }, async (r) => new TextDecoder().decode(new Uint8Array(await r.arrayBuffer()).subarray(0, most)), 0);
          break;
        }
        case 84: {
          const key = u32(), path = str(), body = str();
          const change = body && { method: "POST", body, headers: { "Content-Type": "application/json" } };
          reply(key, `/api/tickets/${path}`, { cache: "no-store", ...change }, (r) => r.text(), 15_000, ANSWERED);
          break;
        }
        case 85: { const r = news(ZONES), count = u32(); r.u32(count); for (let left = count; left; left--) r.f64(-new Date(f64()).getTimezoneOffset() || 0); deliver(r); break; }
        case 86: history.replaceState(history.state, "", str()); break;
        case 87: location.replace(str() || "#"); break;
        case 88: n.scrollIntoView({ block: "nearest" }); break;
        case 89: putPlace = holdPlace(n); break;
        case 90: putPlace?.(); putPlace = undefined; break;
        case 91: {
          const link = document.createElement("a");
          link.href = `${fileAt(str())}?download=1`;
          link.download = "";
          link.hidden = true;
          document.body.append(link);
          link.click();
          link.remove();
          break;
        }
        case 92: post(u32(), str(), str(), "DELETE"); break;
        case 93: push(u32(), u8(), raw(u32()).slice()); break;
        case 96: if (u8() === 1) whenIdle(fetchTerminal); else fetchTerminal(); break;
        // A view that a script of its own draws.
        case 97: { const number = u32(), body = raw(u32()).slice(); openTerminal(number, n, body); break; }
        case 98: { const number = u32(), word = u32(), body = raw(u32()).slice(); terminals.get(number)?.then((t) => { if (terminals.has(number)) t?.take[word](body); }); break; }
        case 99: { const number = u32(); terminals.get(number)?.then((t) => t?.close()); terminals.delete(number); break; }
        case 95: { const name = str(); if (name) dataset.theme = name; else delete dataset.theme; themed(); break; }
        case 94: { const list = []; for (let left = u32(); left; left--) list.push(fileAt(str())); forgetFiles(list); break; }
        case 103: {
          const r = news(MARKS), count = u32();
          r.u32(count);
          for (let left = count; left; left--) {
            const list = pieces(str());
            r.u32(list.length);
            for (const [hidden, text] of list) r.u8(hidden ? 1 : 0).str(text);
          }
          deliver(r);
          break;
        }
        default: throw new Error(`unknown command ${op}`);
      }
    }
  };
  // What the browser may refuse, such as storage that is turned off.
  const stored = (use) => { try { return use(); } catch { return undefined; } };

  // Everything a terminal needs, at once: by itself the browser asks for the module only once it has the script.
  // If this fails, nobody hears of it, and opening a terminal asks again.
  const fetchTerminal = () => {
    import("./bloodterm/preload.js").then((m) => m.preload()).catch(() => {});
    import("./bloodterm/view.js").then((m) => m.prepare()).catch(() => {});
  };
  // Safari has no way to ask for an idle moment.
  const whenIdle = (act) => { if (window.requestIdleCallback) requestIdleCallback(act); else setTimeout(act, 500); };
  // Its script comes apart from the page's. Without it the module says so, and has only Reader.
  const openTerminal = (number, place, body) => {
    fetchTerminal();
    // WebKit never asks again for a script that it once failed to get, but the server has the same
    // files at a second address. It is also there for a page that is newer than the program.
    const script = import("./bloodterm/view.js").catch(() => import("/bloodterm/view.js"));
    const tell = (kind, bytes) => { if (terminals.has(number)) deliver(news(SAID).u32(number).u32(kind).bytes(bytes)); };
    terminals.set(number, script.then((m) => (terminals.has(number) ? m.open(place, body, tell) : undefined)).catch((error) => {
      console.error(error);
      tell(FAILED, new Uint8Array(Uint16Array.of(place.clientWidth, place.clientHeight).buffer));
    }));
  };
  // The browser's own bar gets its colour from the styles, as the rest does.
  const { dataset } = document.documentElement;
  const colorBar = () => {
    const paper = getComputedStyle(document.documentElement).getPropertyValue("--paper").trim();
    document.querySelector("meta[name=theme-color]")?.setAttribute("content", paper);
  };
  const themed = () => { colorBar(); deliver(news(THEMED).str(dataset.theme)); };
  const connect = (number, path) => {
    const s = new WebSocket(new URL(path, location.href.replace(/^http/, "ws")));
    const say = (what, text, code = 0) => deliver(news(SOCKET).u32(number).u8(what).u32(code).str(text));
    s.binaryType = "arraybuffer";
    sockets.set(number, s);
    s.addEventListener("open", () => say(0));
    s.addEventListener("message", ({ data }) => typeof data === "string" ? say(1, data) : deliver(news(SOCKET).u32(number).u8(2).u32(0).u32(data.byteLength).bytes(new Uint8Array(data))));
    s.addEventListener("close", ({ code, reason }) => { sockets.delete(number); say(3, reason, code); });
  };
  const post = async (key, path, body, method = "POST") => {
    let status = 0, text = "";
    try {
      const headers = { Accept: "application/json", "Content-Type": "application/json" };
      const r = await request(path, { method, cache: "no-store", credentials: "same-origin", signal, headers, body });
      status = r.status;
      text = await r.text();
    } catch { /* No answer, or only a part of it, is what the report says then. */ }
    deliver(news(REPLIED).u32(key).u32(status).str(text));
  };
  const copy = async (key, text) => {
    let done = true;
    try { await navigator.clipboard.writeText(text); } catch { done = false; }
    deliver(news(ANSWER).u32(key).u8(done ? 1 : 0));
  };
  // Does one thing about notifications, then says what the browser allows and has.
  const push = async (key, act, applicationServerKey) => {
    const able = "serviceWorker" in navigator && "PushManager" in window && "Notification" in window;
    let done = true, has;
    try {
      // First of all, while the tap still counts.
      if (act === 2) await Notification.requestPermission();
      const workers = navigator.serviceWorker, register = () => workers.register("/service-worker.js", { scope: "/" });
      if (act === 1) await (await register()).update();
      if (act === 3) {
        const at = await register();
        await workers.ready;
        await at.pushManager.subscribe({ applicationServerKey, userVisibleOnly: true });
      }
      has = await (await workers.getRegistration("/"))?.pushManager.getSubscription();
      if (act === 4) { await has?.unsubscribe(); has = undefined; }
    } catch { done = false; }
    const flag = (x) => (x ? 1 : 0), permission = "Notification" in window ? Notification.permission : "denied";
    deliver(news(PUSH).u32(key).u8(flag(done)).u8(flag(able)).u8(flag(navigator.standalone === true)).f64(navigator.maxTouchPoints ?? 0)
      .str(permission).str(navigator.platform).str(navigator.userAgent).str(has ? JSON.stringify(has) : ""));
  };
  // Asks the browser for a passkey and passes on all that it gives.
  const passkey = async (key, make, publicKey) => {
    let r;
    try {
      const made = await navigator.credentials[make ? "create" : "get"]({ publicKey, signal }), x = made.response;
      const algorithm = x.getPublicKeyAlgorithm?.(), transports = x.getTransports?.() ?? [];
      r = news(PASSKEY).u32(key).u8(1).str(made.id).str(made.type).u8(made.authenticatorAttachment ? 1 : 0).str(made.authenticatorAttachment);
      for (const part of [made.rawId, x.clientDataJSON, x.attestationObject, x.authenticatorData ?? x.getAuthenticatorData?.(), x.signature,
        x.userHandle, x.getPublicKey?.()]) r.part(part);
      r.u8(algorithm == null ? 0 : 1).f64(algorithm ?? 0).u32(transports.length);
      for (const transport of transports) r.str(transport);
      r.str(JSON.stringify(made.getClientExtensionResults()));
    } catch (error) {
      r = news(PASSKEY).u32(key).u8(0).str(error?.name);
    }
    deliver(r);
  };
  const ask = async (key, path, options, list = []) => {
    const mine = new AbortController();
    gets.set(key, mine);
    let status = 0, text = "";
    try {
      // A file can be gone or changed since it was chosen. Sent from the disk, it would break off in the middle.
      try { for (const file of list) await file.slice(0, 1).arrayBuffer(); } catch (error) { status = UNREADABLE; throw error; }
      const r = await request(path, { cache: "no-store", credentials: "same-origin", signal: mine.signal, ...options });
      text = await r.text();
      status = r.status;
    } catch { /* Without an answer the status stays as it is. */ }
    if (gets.get(key) !== mine) return;
    gets.delete(key);
    deliver(news(REPLIED).u32(key).u32(status).str(text));
  };
  // Files stay here. The module knows each by a number.
  const pick = (id, n) => {
    n.onchange = n.oncancel = () => {
      // Chosen for a terminal that no longer shows. Another one may have this number by now.
      if (!n.isConnected) return;
      const r = news(PICKED).u32(id).u32(n.files.length);
      for (const file of n.files) {
        const url = file.type.startsWith("image/") ? URL.createObjectURL(file) : "";
        files.set(++lastFile, { file, url });
        r.u32(lastFile).f64(file.size).str(file.name).str(url);
      }
      n.value = "";
      deliver(r);
    };
    // This click is not a person's, and the module passes over taps now.
    picking = true;
    n.click();
    picking = false;
  };
  // The browser's selection holds text of `n`.
  const holds = (n, s) => !s.isCollapsed && n.contains(s.anchorNode);
  const endsOf = (s) => [s.anchorNode, s.anchorOffset, s.focusNode, s.focusOffset];
  const scrolled = (id, n, inner, what, e, key = 0) => {
    const touch = e?.touches?.[0];
    return news(SCROLLED).u32(id).u8(what).u32(key).f64(n.scrollTop).f64(n.scrollHeight).f64(n.clientHeight).u8(holds(inner, getSelection()) ? 1 : 0)
      .u8(e ? held(e) : 0).u8(e?.buttons ?? 0).f64(e?.deltaY ?? 0).u8(e?.touches?.length ?? 0).f64(touch?.clientX ?? 0).f64(touch?.clientY ?? 0);
  };
  const watchScroll = (id, n, inner) => {
    const mine = new AbortController(), options = { passive: true, signal: mine.signal };
    const say = (what) => (e) => deliver(scrolled(id, n, inner, what, e));
    watched.set(id, mine);
    ["scroll", "wheel", "touchstart", "touchmove", "touchend", "touchcancel"].forEach((name, i) => n.addEventListener(name, say(Math.min(i + 1, 5)), options));
    document.addEventListener("selectionchange", (e) => {
      if (kept_range && endsOf(getSelection()).some((x, i) => x !== kept_range.ends[i])) kept_range.range = undefined;
      say(7)(e);
    }, options);
    const near = new IntersectionObserver((list) => { if (list.some((x) => x.isIntersecting)) say(6)(); }, { root: n, rootMargin: "160px 0px 0px" });
    near.observe(n.firstElementChild);
    // Whoever reads the end still sees it when there is less room or the phone turns. Lines wrap another
    // way then, so only what was measured before tells whether they do, and a scroll that comes before
    // the observer tells nothing.
    let width = n.clientWidth, height = n.clientHeight, at_end = n.scrollHeight - n.scrollTop - height < 32;
    n.addEventListener("scroll", () => {
      if (n.clientWidth === width && n.clientHeight === height) at_end = n.scrollHeight - n.scrollTop - height < 32;
    }, options);
    const room = new ResizeObserver(() => {
      width = n.clientWidth; height = n.clientHeight;
      if (at_end) n.scrollTop = n.scrollHeight;
    });
    room.observe(n);
    mine.signal.addEventListener("abort", () => { near.disconnect(); room.disconnect(); });
  };
  // Where the last line with text in `n` ends, below the top of `n`. Text for a screen reader is in a
  // box of a pixel.
  const endOfText = (n) => {
    const words = document.createTreeWalker(n, NodeFilter.SHOW_TEXT), range = document.createRange(), from = n.getBoundingClientRect().top;
    let end = 0;
    while (words.nextNode()) {
      if (!words.currentNode.data.trim() || words.currentNode.parentElement.getBoundingClientRect().height < 2) continue;
      range.selectNode(words.currentNode);
      end = Math.max(end, range.getBoundingClientRect().bottom - from);
    }
    return end;
  };
  // The terminal `n` shares its room with Reader's `scroll` and the message box around `input`. It gets
  // another height only when the box opens or closes, or the screen changes, and one for all that comes
  // together, such as the box and the keyboard. A box that grows with its text covers the terminal,
  // which then moves up, but no further than its last line needs.
  const keepRoom = (n, scroll, input) => {
    // The message box, and the panel for files after it. At most one of them shows.
    const box = input.parentElement, panel = box.nextElementSibling, room = scroll.parentElement;
    const open = () => [box, panel].find((el) => !el.hidden);
    let was, settling;
    const slide = () => {
      const covered = n.offsetHeight - scroll.offsetHeight;
      n.style.top = covered > 0 ? `${-Math.max(0, Math.min(covered, endOfText(n) - scroll.offsetHeight))}px` : "0";
    };
    const fit = () => {
      settling = undefined;
      const height = room.clientHeight - (open() ? parseFloat(getComputedStyle(open()).minHeight) : 0);
      if (height > 0) n.style.height = `${height}px`;
      slide();
    };
    const changed = () => {
      // Its page was left.
      if (!n.isConnected) { sizes.disconnect(); lines.disconnect(); clearTimeout(settling); return; }
      // Half of what the keyboard leaves, and room for some lines of the terminal.
      const others = [...room.children].reduce((sum, el) => sum + (el === scroll ? 0 : el.offsetHeight), 0) - input.offsetHeight;
      input.style.maxHeight = `${Math.min((visualViewport?.height ?? innerHeight) / 2, room.clientHeight - others - 72)}px`;
      if (was !== open()) { was = open(); clearTimeout(settling); settling = setTimeout(fit, 400); }
      if (settling) slide(); else fit();
    };
    const sizes = new ResizeObserver(changed);
    for (const el of [room, scroll, box, panel, n]) sizes.observe(el);
    const lines = new MutationObserver(() => { if (n.offsetHeight > scroll.offsetHeight) slide(); });
    lines.observe(n, { childList: true, characterData: true, subtree: true });
    // What comes with the page is still to come, such as the row of the agent's keys, and the terminal
    // measures its room before the browser tells of a new size. A program would hear of two.
    queueMicrotask(() => { was = open(); fit(); });
  };
  const fileAt = (id) => `/api/shared/${encodeURIComponent(id)}`;
  // Asking for each address again, past the browser's copy, gets a refusal in its place. A few files
  // go at a time, since a browser refuses thousands of requests at once.
  const forgetFiles = async (list) => {
    while (list.length) {
      const urls = list.splice(0, 10).flatMap((file) => [file, `${file}?download=1`, `${file}/thumb`]);
      await Promise.allSettled(urls.map(async (url) => {
        await (await fetch(url, { cache: "reload", credentials: "same-origin", signal })).body?.cancel();
      }));
    }
  };
  // Gives up after `most` milliseconds, or never for 0. An answer that comes later is never read.
  const reply = (key, url, options, read, most = 15_000, kind = REPLIED) => {
    const limit = new AbortController(), timer = most && setTimeout(() => limit.abort(), most);
    const say = (status, body) => {
      const r = news(kind).u32(key).u32(status);
      deliver((kind === ANSWERED ? r.u8(limit.signal.aborted ? 1 : 0) : r).str(body));
    };
    fetch(url, { credentials: "same-origin", signal: AbortSignal.any([signal, limit.signal]), ...options })
      .then(async (r) => [r.status, await read(r)]).catch(() => [0, ""]).then(([status, body]) => { clearTimeout(timer); say(status, body); });
  };
  // What the person types in while it is on the screen, or else what they read at its top, stays
  // where it is while parts above it change. Not every browser sees to that.
  let putPlace;
  const holdPlace = (root) => {
    if (!root.isConnected) return undefined;
    let scroller = root.parentElement;
    while (scroller && !(/auto|scroll/.test(getComputedStyle(scroller).overflowY) && scroller.scrollHeight > scroller.clientHeight)) scroller = scroller.parentElement;
    const view = visualViewport, from = view?.offsetTop ?? 0;
    const { top, bottom } = scroller?.getBoundingClientRect() ?? { top: from, bottom: from + (view?.height ?? innerHeight) };
    const active = document.activeElement, box = active !== document.body && root.contains(active) ? active.getBoundingClientRect() : undefined;
    const focused = box && box.bottom > top && box.top < bottom;
    let anchor = focused ? active : undefined;
    for (let parts = focused ? [] : [...root.children]; parts.length; parts = [...anchor.children]) {
      const part = parts.find((el) => { const b = el.getBoundingClientRect(); return b.top < top && b.bottom > top; });
      if (!part) break;
      anchor = part;
    }
    if (!anchor) return undefined;
    const before = anchor.getBoundingClientRect().top;
    return () => {
      const now = anchor.isConnected ? anchor : focused && document.activeElement;
      const moved = now ? now.getBoundingClientRect().top - before : 0;
      if (moved) (scroller ?? window).scrollBy(0, moved);
    };
  };
  const sayViewport = () => deliver(news(VIEWPORT).u8(visualViewport ? 1 : 0).f64(visualViewport?.height ?? 0).f64(visualViewport?.offsetTop ?? 0));
  const viewport = (on) => {
    for (const what of ["resize", "scroll"]) visualViewport?.[on ? "addEventListener" : "removeEventListener"](what, sayViewport, { signal });
    if (on) sayViewport();
  };
  // Where the elements are that a tap may miss, and when each last moved. None moves without one
  // of them changing its size.
  const notePlaces = () => {
    for (const [el, known] of places) {
      if (!el.isConnected) { places.delete(el); placed.unobserve(el); continue; }
      const place = [el.offsetLeft, el.offsetTop, el.offsetWidth, el.offsetHeight].join();
      if (known.place !== undefined && known.place !== place) known.moved = Date.now();
      known.place = place;
    }
  };
  const placed = new ResizeObserver(notePlaces);
  // A finger on a button takes the focus from what is typed in, which closes the phone's keyboard and
  // moves everything. If that came before the click, the click would miss the button. So the focus goes
  // to the button only with the click, just before the page hears of it, and what counts for a tap is
  // where the button was when the finger came down. An iPhone never gives a tapped button the focus.
  let pressed;
  const tapped = (e) => e.target.closest("button, summary, a");
  const sinceMoved = (e) => {
    if (!places.size || !(e instanceof MouseEvent)) return LONG;
    if (e.type === "click" && pressed && pressed.button === tapped(e)) return pressed.since + performance.now() - pressed.at;
    notePlaces();
    for (let n = e.target; n; n = n.parentNode) if (places.has(n)) return Math.min(Date.now() - places.get(n).moved, LONG);
    return LONG;
  };
  document.addEventListener("pointerdown", (e) => {
    const button = tapped(e);
    pressed = undefined;
    if (button) pressed = { button, since: sinceMoved(e), at: performance.now(), finger: e.pointerType === "touch" && !IPHONE, holds: false };
  }, { capture: true, signal });
  document.addEventListener("mousedown", (e) => {
    if (e.defaultPrevented || !pressed?.finger || pressed.button !== tapped(e) || !document.activeElement?.matches("input, textarea")) return;
    e.preventDefault();
    pressed.holds = true;
  }, { signal });
  // The browser gives a second tap on a key that is off no mousedown, and takes the focus itself.
  document.addEventListener("touchend", (e) => {
    const button = tapped(e);
    if (e.cancelable && button?.disabled && button.hasAttribute("data-stay") && document.activeElement?.matches("input, textarea")) e.preventDefault();
  }, { capture: true, passive: false, signal });
  document.addEventListener("click", (e) => {
    // A word that the phone's keyboard is still composing goes before the key.
    if (tapped(e)?.hasAttribute("data-stay")) document.activeElement?.dispatchEvent(new Event("finish", { bubbles: true }));
    if (!pressed?.holds || pressed.button !== tapped(e)) return;
    pressed.holds = false;
    // A key beside the terminal is for who types there, so the phone's keyboard stays.
    if (!pressed.button.hasAttribute("data-stay")) pressed.button.focus({ preventScroll: true, focusVisible: false });
  }, { capture: true, signal });

  for (const [id, name] of [[5, "#notifications"], [6, "#over"]]) {
    const el = document.querySelector(name);
    if (el) { nodes.set(id, el); ids.set(el, id); }
  }
  colorBar();
  deliver(news(START).str(navigator.platform).str(location.hash).str(navigator.userAgentData?.platform).str(navigator.userAgent));
  // Another tab chose a theme.
  addEventListener("storage", (e) => { if (e.key === "shepherdr.theme") { if (e.newValue) dataset.theme = e.newValue; else delete dataset.theme; themed(); } }, { signal });
}

// The module can't speak when it couldn't start or has stopped, so these words are here. They
// take the place of any page, so nothing of its look or size may stay. It looks as when a terminal can't be shown.
export function fail(root, error) {
  console.error(error);
  const panel = document.createElement("section"), message = document.createElement("p"), button = document.createElement("button");
  document.body.removeAttribute("class");
  root.removeAttribute("style");
  root.removeAttribute("inert");
  for (const over of document.querySelectorAll("#notifications, #over")) over.replaceChildren();
  root.className = "terminal-state-screen";
  panel.className = "state-panel terminal-unavailable";
  message.setAttribute("role", "alert");
  message.textContent = "Shepherdr stopped working on this page.";
  button.textContent = "Reload";
  button.addEventListener("click", () => location.reload());
  panel.append(message, button);
  root.replaceChildren(panel);
}

// A character that may show nothing, look like a plain space, or turn the text around it: by its
// Unicode properties, so new ones count too, and also the ones Unicode doesn't know yet. Last are
// blanks that it counts as visible.
const UNSEEN = /(?![ \n\t])[\p{C}\p{Z}\p{Default_Ignorable_Code_Point}\p{Variation_Selector}\u2800\ufffc\u{13441}\u{13442}\u{16fe4}\u{1d159}]/u;
// One emoji by Unicode's rules for sequences: plain, with a skin tone, or a symbol that a selector
// turns into one. Joiners between emoji make them one. The person sees what is in it as the emoji,
// but not a joiner or a selector anywhere else.
const EMOJI = /(?:\p{Emoji_Modifier_Base}\p{Emoji_Modifier}|(?=\p{Emoji})\p{Extended_Pictographic}(?:(?<!\p{Emoji_Presentation})\ufe0f)?)/u.source;
const PIECE = new RegExp(`(${EMOJI}(?:\\u200d${EMOJI})*)|.`, "gsu");

// Whether a combining mark belongs on this letter, which already has marks. Any other may show
// nothing there, or cover what is around it. An accent must make one letter with it. Scripts with
// marks of their own can put a few on a letter, but not on a Latin one.
const joins = (letter, marks, next) => letter !== "" && (Array.from((letter + marks + next).normalize("NFC")).length === 1 ||
  (/[\p{L}\p{N}]/u.test(letter) && !/[\p{Script=Latin}\p{Script=Common}]/u.test(letter) && !/\p{Script_Extensions=Inherited}/u.test(next) && Array.from(marks).length < 4));

// A text in pieces, each with whether it is one character that a person couldn't see.
function pieces(text) {
  const list = [];
  let plain = "", letter = "", marks = "";
  for (const [character, joined] of text.matchAll(PIECE)) {
    const combines = !joined && /\p{M}/u.test(character);
    if (!joined && (UNSEEN.test(character) || (combines && !joins(letter, marks, character)))) {
      if (plain) list.push([false, plain]);
      list.push([true, character]);
      plain = letter = marks = "";
      continue;
    }
    plain += character;
    if (combines) marks += character;
    else [letter, marks] = [joined ? "" : character, ""];
  }
  if (plain) list.push([false, plain]);
  return list;
}
