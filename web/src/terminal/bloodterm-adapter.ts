import { openTerminal, type Bytes, type Size, type Terminal, type Theme } from "bloodterm";
import { version } from "bloodterm/package.json";
import { preload } from "bloodterm/preload.js";
import { doubleTap } from "../dom";
import { terminalPaste } from "../terminal-input";
import { initialTerminalWheelState, isWheelReport, terminalWheelRows, type TerminalAdapterEvents, type TerminalDimensions } from "./adapter";
import { openableLink } from "./link-sheet";

// scripts/build.mjs puts bloodterm's modules in a folder named after its version, so
// that this page never gets those of another one.
const wasm = `/bloodterm-${version}/bloodterm.wasm`;

// A controlling Herdr Core attach reports this background, foreground and cursor
// (internal/herdr/core_attach.go); keep them the same.
const theme: Theme = {
  base: "#101715",
  ink: "#e5e7df",
  cursor: "#e89b73",
  accent: "#e89b73",
  link: "#9bbfe2",
  pick: "#47645b",
  pickStrength: 0.7,
  ansi: [
    "#1a211f", "#df8271", "#94b48b", "#d9b56c", "#83a6c9", "#bd92ba", "#78b7ad", "#d9ded8",
    "#66726d", "#f29a87", "#aed0a4", "#efcb82", "#9bbfe2", "#d7acd1", "#92d1c6", "#f4f5ef",
  ],
};

// How far a finger may move, in pixels, and how long it may rest, in ms, and not
// swipe yet. As in bloodterm.
const still = 10;
const longPress = 420;

// Of what the terminal answers a program by itself, only this goes on, in a form
// that holds nothing a program could choose beyond numbers: that the focus came or
// went, where the cursor is, and whether a picture could be shown. Herdr answers
// the rest.
const answers = /\x1b\[[IO]|\x1b\[\d{1,5};\d{1,5}R|\x1b_G(?:[iIpr]=\d{1,10},?)+;[A-Z]{2,12}(?=[:\x1b])/g;

// loadTerminal gets the module before a terminal opens. If that fails, opening one
// tries again.
export function loadTerminal(): void {
  preload({ wasm }).catch(() => undefined);
}

// withPlainQuestion changes the private question for the cursor's place, ESC[?6n,
// which bloodterm doesn't know and Herdr Core leaves to the page, into the plain one,
// which Herdr Core answers itself. So an answer to the plain one is for the private.
function withPlainQuestion(output: Uint8Array): Uint8Array {
  const text = new TextDecoder("latin1").decode(output);
  const marks = new Set<number>();
  for (let at = text.indexOf("\x1b[?6n"); at >= 0; at = text.indexOf("\x1b[?6n", at + 1)) marks.add(at + 2);
  return marks.size ? output.filter((_, at) => !marks.has(at)) : output;
}

export class BloodtermAdapter {
  #terminal: Terminal | undefined;
  #pane: HTMLElement | undefined;
  #host: HTMLElement | undefined;
  #events: TerminalAdapterEvents | undefined;
  #measured: TerminalDimensions | undefined;
  #controlling: boolean | undefined;
  #padding: number;
  #inputEnabled = true;
  #failed = false;
  #touchIsMouse = false;
  // Something went to the program past the terminal since a finger or a wheel last
  // moved the text.
  #glideEnded = false;
  #destroyed = false;
  #listening = new AbortController();

  // herdrScrolls: Herdr has the history, so the wheel and swipes ask it to scroll.
  // Otherwise they scroll the history here, unless a full-screen program takes them.
  constructor(
    private readonly history = 50_000,
    private readonly herdrScrolls = true,
    touch = false,
  ) {
    this.#padding = touch ? 2 : 8;
  }

  async mount(host: HTMLElement, events: TerminalAdapterEvents): Promise<void> {
    if (this.#destroyed) return;
    // Settle both local faces before the first size goes to Herdr. Unavailable faces
    // use the existing fallback; one failure must not skip waiting for the other
    // face. The page may be destroyed during this wait.
    await Promise.allSettled([
      document.fonts.load('normal 400 14px "IBM Plex Mono"'),
      document.fonts.load('normal 700 14px "IBM Plex Mono"'),
    ]);
    if (this.#destroyed) return;
    this.#host = host;
    this.#events = events;
    let terminal: Terminal;
    try {
      terminal = await openTerminal(host, {
        wasm,
        theme,
        history: this.history,
        autofit: false,
        readOnly: true,
        fontFamily: '"IBM Plex Mono", "Cascadia Mono", monospace',
        fontSize: 14,
        // The styles add a phone's safe area.
        paddingX: this.#padding,
        minimumContrast: 4.5,
        // Agents move one row for each wheel report, and never get arrow keys instead.
        wheelRows: 1,
        wheelArrows: false,
        // Programs neither read nor change the clipboard.
        programCopies: false,
        schemes: ["http", "https"],
        onData: (bytes, from) => this.#say(bytes, from),
        onFit: (size) => this.#fits(size),
        touchKeyboard: !this.#touchIsMouse,
        // Once the match is drawn.
        onFind: () => requestAnimationFrame(() => requestAnimationFrame(() => this.#uncoverMatch())),
        // Terminal output chooses link addresses. The bar for a tapped link has
        // just shown the address; everywhere else the page asks before it opens.
        onLink: (uri, event) => {
          if (!(event.target as Element).closest?.(".bt-card")) return events.onLink?.(uri);
          const href = openableLink(uri);
          if (href) window.open(href, "_blank", "noopener,noreferrer");
        },
      });
    } catch {
      if (!this.#destroyed) this.#fail(host);
      return;
    }
    if (this.#destroyed) { terminal.close(); return; }
    this.#terminal = terminal;
    this.#pane = terminal.element.querySelector<HTMLElement>(".bt-pane")!;
    this.setInputEnabled(this.#inputEnabled);
    this.#takePastes(host, terminal);
    this.#guardLinkBar(host);
    this.#followSearch(host, events);
    this.#takeScrolling(host, terminal, this.#pane);
  }

  // Without a terminal, such as in a browser that runs no WebAssembly, Reader still
  // needs a connection, and that a size.
  #fail(host: HTMLElement): void {
    this.#failed = true;
    const note = document.createElement("p");
    note.className = "terminal-not-loaded";
    note.textContent = "The full terminal could not be loaded. Reload the page to try again.";
    host.replaceChildren(note);
    this.fit();
  }

  #say(bytes: Bytes, from: "user" | "terminal"): void {
    if (from === "terminal") {
      for (const [answer] of new TextDecoder().decode(bytes).matchAll(answers)) {
        this.#events?.onData(answer.endsWith("R") ? answer.replace("[", "[?") : answer.startsWith("\x1b_") ? `${answer}\x1b\\` : answer);
      }
      return;
    }
    // The oldest way to report the mouse has no text for places far to the right or
    // below, so those are dropped, as some terminals drop them.
    let data: string;
    try { data = new TextDecoder("utf-8", { fatal: true, ignoreBOM: true }).decode(bytes); } catch { return; }
    // Text glides on after a swipe, until something is typed in the terminal. What went
    // out past it may have ended the program too, and the shell behind it would show
    // more wheel reports as text.
    if (this.#glideEnded && isWheelReport(data)) return;
    this.#events?.onData(data);
  }

  // Rendered frames do not carry application input modes. Herdr 0.9 unwraps a
  // complete paste and applies the real application's current paste mode. So what a
  // person pastes is always marked, whichever way it comes.
  #takePastes(host: HTMLElement, terminal: Terminal): void {
    const paste = (event: Event, text?: string | null): void => {
      event.preventDefault();
      event.stopImmediatePropagation();
      if (!text || !this.#inputEnabled) return;
      this.finishInput();
      terminal.toLatest();
      this.#events?.onData(terminalPaste(text));
    };
    // The terminal's own search has a box too.
    const searching = (event: Event): boolean => (event.target as Element).closest(".bt-find") !== null;
    const options = { capture: true, signal: this.#listening.signal };
    host.addEventListener("paste", (event) => {
      if (!searching(event)) paste(event, event.clipboardData?.getData("text/plain"));
    }, options);
    host.addEventListener("beforeinput", (event) => {
      if (/^insertFrom(Paste|Drop)$/.test(event.inputType) && !searching(event)) paste(event, event.dataTransfer?.getData("text/plain") ?? event.data);
    }, options);
    host.addEventListener("click", (event) => {
      if ((event.target as Element).closest(".bt-bar button")?.textContent !== "Paste") return;
      event.stopImmediatePropagation();
      void navigator.clipboard.readText().catch(() => "").then((text) => {
        terminal.clearSelection();
        paste(event, text);
      });
    }, options);
  }

  // The bar about a tapped link may come up right under the finger. A press on it
  // counts only if it began once the address could be read. bloodterm itself looks at
  // when the finger leaves, so one that stays down would open the link.
  #guardLinkBar(host: HTMLElement): void {
    const bar = host.querySelector(".bt-card")!;
    let shown = 0;
    let down: { button: Element | null; at: number } | undefined;
    const changes = new MutationObserver(() => { shown = performance.now(); });
    changes.observe(bar, { attributes: true, attributeFilter: ["hidden"], childList: true, subtree: true });
    const { signal } = this.#listening;
    signal.addEventListener("abort", () => changes.disconnect());
    host.addEventListener("pointerdown", (event) => {
      down = { button: (event.target as Element).closest("button"), at: performance.now() };
    }, { capture: true, signal });
    host.addEventListener("click", (event) => {
      const button = (event.target as Element).closest(".bt-card button");
      if (!button) return;
      // A keyboard or a screen reader presses without a finger.
      const began = down?.button === button ? down.at : performance.now();
      down = undefined;
      if (began - shown >= doubleTap) return;
      event.preventDefault();
      event.stopImmediatePropagation();
    }, { capture: true, signal });
  }

  // The search is open or closed, whoever did that: the page's button, its own Close
  // or a key.
  #followSearch(host: HTMLElement, events: TerminalAdapterEvents): void {
    const bar = host.querySelector<HTMLElement>(".bt-find")!;
    const changes = new MutationObserver(() => {
      if (bar.hidden) host.querySelector<HTMLElement>(".bt-stage")!.style.translate = "";
      events.onSearch?.(!bar.hidden);
    });
    changes.observe(bar, { attributes: true, attributeFilter: ["hidden"] });
    this.#listening.signal.addEventListener("abort", () => changes.disconnect());
  }

  // The search lies over the first rows, on a phone over five. What it found there
  // comes out below it: the text scrolls, and where it has no more above, it moves
  // down as long as the search is open.
  #uncoverMatch(): void {
    const bar = this.#host?.querySelector<HTMLElement>(".bt-find"), stage = this.#host?.querySelector<HTMLElement>(".bt-stage");
    const match = this.#host?.querySelector(".bt-match.now:not([hidden])")?.getBoundingClientRect();
    if (!bar || bar.hidden || !stage || !match || !this.#pane) return;
    const over = bar.getBoundingClientRect(), moved = parseFloat(stage.style.translate.split(" ")[1]) || 0, top = match.top - moved;
    const under = top < over.bottom && match.right > over.left && match.left < over.right ? over.bottom + 4 - top : 0;
    const up = Math.min(this.#pane.scrollTop, under);
    if (up) this.#pane.scrollTop -= up;
    stage.style.translate = under > up ? `0 ${under - up}px` : "";
  }

  // Whether this movement is a full-screen program's: only while this page controls,
  // and once the area, if the terminal is bigger than it, has moved to its edge.
  // bloodterm alone would also take the history's place on the normal screen.
  #programTakes(up: boolean): boolean {
    const pane = this.#pane;
    if (!pane || !this.#inputEnabled || !this.#terminal?.state.fullScreen) return false;
    return up ? pane.scrollTop <= 0 : pane.scrollHeight - pane.clientHeight - pane.scrollTop <= 1;
  }

  #takeScrolling(host: HTMLElement, terminal: Terminal, pane: HTMLElement): void {
    const options = { capture: true, passive: false, signal: this.#listening.signal };
    for (const type of ["touchstart", "wheel"]) host.addEventListener(type, () => { this.#glideEnded = false; }, { ...options, passive: true });
    let wheel = initialTerminalWheelState();
    // Asks Herdr to scroll at a place of the terminal. Below 0 is up.
    const ask = (at: { clientX: number; clientY: number }, lines: number, modifiers = 0): boolean => {
      const bounds = pane.getBoundingClientRect(), { cell, size } = terminal;
      const inside = (offset: number, length: number, count: number) => Math.max(0, Math.min(count - 1, Math.floor(offset / length)));
      return this.#events?.onScroll?.({
        column: inside(at.clientX - bounds.left - this.#padding, cell.width, size.cols),
        direction: lines < 0 ? "up" : "down",
        lines: Math.min(1_000, Math.abs(lines)),
        modifiers,
        row: inside(at.clientY - bounds.top, cell.height, size.rows),
      }) === true;
    };
    host.addEventListener("wheel", (event) => {
      if (event.ctrlKey || event.deltaY === 0) return;
      if (!this.herdrScrolls) {
        // The browser scrolls what bloodterm doesn't hear of.
        if (!this.#programTakes(event.deltaY < 0)) event.stopImmediatePropagation();
        return;
      }
      const { lines, state } = terminalWheelRows(event.deltaY, event.deltaMode, terminal.cell.height, terminal.size.rows, wheel, event.altKey);
      wheel = state;
      if (lines !== 0 && !ask(event, lines, (event.shiftKey ? 1 : 0) | (event.altKey ? 4 : 0) | (event.metaKey ? 8 : 0))) return;
      event.preventDefault();
      event.stopImmediatePropagation();
    }, options);

    // Whether a swipe is for this page: to ask Herdr, or because bloodterm would give
    // it to a program that doesn't get it. The browser moves an area that the
    // terminal overflows, and bloodterm does everything else.
    const takes = (sideways: boolean, up: boolean): boolean => {
      if (sideways && pane.scrollWidth > pane.clientWidth + 1) return false;
      if (this.herdrScrolls) return this.#inputEnabled && (sideways || pane.scrollHeight <= pane.clientHeight + 1);
      return pane.classList.contains("program") && !this.#programTakes(up);
    };
    let finger: { x: number; y: number; at: number; swipes: boolean } | undefined;
    host.addEventListener("touchstart", (event) => {
      const [touch] = event.touches;
      finger = event.touches.length === 1 && pane.contains(event.target as Node)
        ? { x: touch.clientX, y: touch.clientY, at: performance.now(), swipes: false } : undefined;
    }, { ...options, passive: true });
    host.addEventListener("touchmove", (event) => {
      if (!finger) return;
      const [touch] = event.touches;
      const dx = touch.clientX - finger.x, dy = touch.clientY - finger.y;
      if (!finger.swipes) {
        if (Math.hypot(dx, dy) <= still) return;
        if (performance.now() - finger.at > longPress || !takes(Math.abs(dx) > Math.abs(dy), dy > 0)) { finger = undefined; return; }
        finger.swipes = true;
        // bloodterm lets go of the finger, so it neither taps nor selects.
        pane.dispatchEvent(new TouchEvent("touchcancel"));
      }
      if (event.cancelable) event.preventDefault();
      event.stopImmediatePropagation();
      const lines = Math.trunc(-dy / terminal.cell.height);
      if (!lines) return;
      finger.y -= lines * terminal.cell.height;
      if (this.herdrScrolls) ask(touch, lines); else terminal.scrollLines(lines);
    }, options);
  }

  #fits(size: Size): void {
    const dimensions = { cols: Math.min(1_000, size.cols), rows: Math.min(1_000, size.rows) };
    if (this.#controlling !== false) this.#terminal?.resize(dimensions.cols, dimensions.rows);
    if (this.#measured?.cols === dimensions.cols && this.#measured.rows === dimensions.rows) return;
    this.#measured = dimensions;
    this.#events?.onResize(dimensions);
  }

  fit(): void {
    this.#terminal?.refit();
    if (!this.#failed || !this.#host) return;
    // The size of a letter as Reader shows it.
    const { width, height } = this.#host.getBoundingClientRect();
    if (width > 0 && height > 0) this.#fits({ cols: Math.max(2, Math.floor((width - 4) / 8.4)), rows: Math.max(1, Math.floor((height - 16) / 18.2)) });
  }

  receiveDimensions(dimensions: TerminalDimensions, controlling: boolean): void {
    this.#controlling = controlling;
    this.#terminal?.resize(dimensions.cols, dimensions.rows);
  }

  setInputEnabled(enabled: boolean): void {
    this.#inputEnabled = enabled;
    if (!this.#terminal) return;
    this.#terminal.setOptions({ readOnly: !enabled });
    // While nothing typed goes out, a tap opens no keyboard.
    this.#terminal.element.querySelector<HTMLTextAreaElement>(".bt-typing")!.readOnly = !enabled;
  }

  // Whether there is no terminal, only Reader.
  get failed(): boolean { return this.#failed; }

  search(open: boolean): void {
    if (open) this.#terminal?.openFind(); else this.#terminal?.closeFind();
  }

  // Whether a touch only does what a mouse would, or also opens the keyboard. The
  // focus then opens it at once, or lets another keyboard go on typing. An open one
  // closes for certain only when the focus leaves.
  touchAsMouse(on: boolean): void {
    this.#touchIsMouse = on;
    if (this.#host?.contains(document.activeElement)) (document.activeElement as HTMLElement).blur();
    this.#terminal?.setOptions({ touchKeyboard: !on });
    this.focus();
  }

  focus(): void {
    this.#terminal?.focus();
  }

  // For what goes to the program from elsewhere. A word that the keyboard is still
  // composing counts as typed from now on, and text that glides sends nothing more.
  finishInput(): void {
    this.#glideEnded = true;
    this.#terminal?.type("");
  }

  paste(text: string): void {
    this.#terminal?.paste(text);
  }

  write(data: Uint8Array, done?: () => void): void {
    this.#terminal?.write(withPlainQuestion(data), done);
  }

  // Everything before a full frame is gone.
  replace(data: Uint8Array): void {
    this.#terminal?.write("\x1bc\x1b[3J");
    this.write(data, () => this.#showCursor());
    this.#terminal?.toLatest();
  }

  // Another screen may have made the terminal taller than this one. Its end is empty
  // then as long as the program wrote little.
  #showCursor(): void {
    if (!this.#terminal || !this.#pane) return;
    const { state: { cursor, rows }, size, cell } = this.#terminal;
    const shown = Math.floor(this.#pane.clientHeight / cell.height);
    if (cursor.row < rows - shown) this.#terminal.toRow(Math.max(rows - size.rows, cursor.row - shown + 1));
  }

  destroy(): void {
    this.#destroyed = true;
    this.#listening.abort();
    this.#terminal?.close();
    this.#terminal = undefined;
    this.#pane = undefined;
    this.#host = undefined;
    this.#events = undefined;
  }
}
