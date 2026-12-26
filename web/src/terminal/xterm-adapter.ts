import { FitAddon } from "@xterm/addon-fit";
import { UnicodeGraphemesAddon } from "@xterm/addon-unicode-graphemes";
import { Terminal } from "@xterm/xterm";
import { terminalPaste } from "../terminal-input";
import { fullTerminalScreenReader, onTerminalScreenReaderChange } from "./screen-reader";
import {
  initialTerminalWheelState,
  localScrollMovesArea,
  localScrollRows,
  programScrollMovesArea,
  programTakesWheel,
  terminalWheelRows,
  touchScrollsArea,
  type TerminalAdapterEvents,
  type TerminalDimensions,
  type TerminalWheelState,
} from "./adapter";

export class XTermAdapter {
  #fit: FitAddon | undefined;
  #outputQueue: Array<{ data: Uint8Array; full: boolean }> = [];
  #resizeObserver: ResizeObserver | undefined;
  #terminal: Terminal | undefined;
  #wheelState: TerminalWheelState = initialTerminalWheelState();
  #localRemainder = 0;
  #wheelReport = false;
  #swipeReports = false;
  #writing = false;
  #events: TerminalAdapterEvents | undefined;
  #host: HTMLElement | undefined;
  #measured: TerminalDimensions | undefined;
  #controlling: boolean | undefined;
  #inputEnabled = true;
  #touchCleanup: (() => void) | undefined;
  #pasteCleanup: (() => void) | undefined;
  #screenReaderCleanup: (() => void) | undefined;
  #destroyed = false;
  // Where the word that is being composed starts in the terminal's input box, and
  // whether xterm is about to send one that was.
  #composedFrom: number | undefined;
  #sendingComposed = false;

  // localScroll: for Herdr Core, which has no scroll command, the wheel and
  // swipes scroll this page's own scrollback, unless a full-screen program
  // takes them as wheel reports (programTakesWheel). touch: the page is on a
  // touch device, where screen-reader support follows Settings.
  constructor(
    private readonly scrollback = 10_000,
    private readonly localScroll = false,
    private readonly touch = false,
  ) {}

  async mount(host: HTMLElement, events: TerminalAdapterEvents): Promise<void> {
    if (this.#destroyed) return;
    // Settle both local faces before xterm caches its initial cell metrics.
    // Unavailable faces use the existing fallback; one failure must not skip
    // waiting for the other face. The page may be destroyed during this wait.
    await Promise.allSettled([
      document.fonts.load('normal 400 14px "IBM Plex Mono"'),
      document.fonts.load('normal 700 14px "IBM Plex Mono"'),
    ]);
    if (this.#destroyed) return;
    const terminal = new Terminal({
      // The grapheme addon below uses xterm's unicode API, which xterm counts
      // as proposed. Page code is the only caller; output can't reach it.
      allowProposedApi: true,
      cursorBlink: true,
      fontFamily: '"IBM Plex Mono", "Cascadia Mono", monospace',
      fontSize: 14,
      // Terminal output chooses link addresses. Never use xterm's default
      // activation; the page asks before anything opens.
      linkHandler: { allowNonHttpProtocols: false, activate: (_event, uri) => this.#events?.onLink?.(uri) },
      minimumContrastRatio: 4.5,
      screenReaderMode: fullTerminalScreenReader(this.touch),
      scrollback: this.scrollback,
      // A controlling Herdr Core attach reports this background, foreground
      // and cursor (internal/herdr/core_attach.go); keep them the same.
      theme: {
        background: "#101715",
        foreground: "#e5e7df",
        cursor: "#e89b73",
        selectionBackground: "#47645b",
        black: "#1a211f",
        red: "#df8271",
        green: "#94b48b",
        yellow: "#d9b56c",
        blue: "#83a6c9",
        magenta: "#bd92ba",
        cyan: "#78b7ad",
        white: "#d9ded8",
        brightBlack: "#66726d",
        brightRed: "#f29a87",
        brightGreen: "#aed0a4",
        brightYellow: "#efcb82",
        brightBlue: "#9bbfe2",
        brightMagenta: "#d7acd1",
        brightCyan: "#92d1c6",
        brightWhite: "#f4f5ef",
      },
    });
    const fit = new FitAddon();
    terminal.loadAddon(fit);
    // Character widths follow Herdr: herdr-core 0.1.17 and the Herdr TUI 0.9.5
    // count a grapheme cluster as one character, so emoji with VS16 (✍️),
    // skin tones, flags and ZWJ sequences take two cells.
    terminal.loadAddon(new UnicodeGraphemesAddon());
    terminal.open(host);
    this.#terminal = terminal;
    this.#fit = fit;
    this.#host = host;
    this.#events = events;
    this.#screenReaderCleanup = onTerminalScreenReaderChange(() => {
      terminal.options.screenReaderMode = fullTerminalScreenReader(this.touch);
    });
    // Rendered frames do not carry application input modes. Herdr 0.9 unwraps
    // a complete paste and applies the real application's current paste mode.
    const paste = (event: ClipboardEvent): void => {
      event.preventDefault();
      event.stopImmediatePropagation();
      if (!this.#inputEnabled) return;
      const text = event.clipboardData?.getData("text/plain");
      if (text) events.onData(terminalPaste(text));
    };
    host.addEventListener("paste", paste, true);
    this.#pasteCleanup = () => host.removeEventListener("paste", paste, true);
    terminal.onData(events.onData);
    // These hear the box's events after xterm, so this timeout ends after the one in
    // which xterm sends the word.
    host.addEventListener("compositionstart", () => { this.#composedFrom = terminal.textarea?.value.length; });
    host.addEventListener("compositionend", () => {
      this.#composedFrom = undefined;
      this.#sendingComposed = true;
      setTimeout(() => { this.#sendingComposed = false; });
    });
    // With screen-reader support on, xterm types Shift+Tab but leaves the key to
    // the browser too, which then moves the focus out. While nothing can be
    // typed here, it still does.
    terminal.attachCustomKeyEventHandler((event) => {
      if (!this.touch && this.#inputEnabled && event.type === "keydown" && event.key === "Tab" && event.shiftKey) event.preventDefault();
      return true;
    });
    // xterm sends a mouse report in the old encoding (no ?1006h) as binary.
    // Only a wheel report goes on, through the same input as typing, and
    // only as plain ASCII: past column or row 95 its bytes aren't text, so
    // it is dropped, as some terminals drop reports they can't encode.
    terminal.onBinary((data) => {
      if (this.#wheelReport && /^[\x00-\x7f]+$/.test(data)) events.onData(data);
    });
    terminal.attachCustomWheelEventHandler((event) => {
      // A core terminal's wheel is handled before xterm sees it, below, and
      // reaches xterm only for a program that takes it; xterm then sends the
      // wheel report in the encoding the program asked for. Never xterm's
      // other path: without scrollback, as in the alternate screen, it would
      // type arrow keys into the program.
      if (this.localScroll) {
        const takes = !event.ctrlKey && this.#programTakesWheel();
        if (takes) {
          this.#wheelReport = true;
          queueMicrotask(() => { this.#wheelReport = false; });
        }
        return takes;
      }
      if (!events.onScroll || event.ctrlKey || event.deltaY === 0) return true;
      const screen = terminal.element?.querySelector<HTMLElement>(".xterm-screen");
      const bounds = screen?.getBoundingClientRect();
      if (!bounds || bounds.width <= 0 || bounds.height <= 0) return true;
      const result = terminalWheelRows(event.deltaY, event.deltaMode, bounds.height / terminal.rows, terminal.rows, this.#wheelState, event.altKey);
      this.#wheelState = result.state;
      if (result.lines === 0) {
        event.preventDefault();
        return false;
      }
      const column = Math.max(0, Math.min(terminal.cols - 1, Math.floor((event.clientX - bounds.left) * terminal.cols / bounds.width)));
      const row = Math.max(0, Math.min(terminal.rows - 1, Math.floor((event.clientY - bounds.top) * terminal.rows / bounds.height)));
      const accepted = events.onScroll({
        column,
        direction: result.lines < 0 ? "up" : "down",
        lines: Math.abs(result.lines),
        modifiers: (event.shiftKey ? 1 : 0) | (event.altKey ? 4 : 0) | (event.metaKey ? 8 : 0),
        row,
      });
      if (accepted) event.preventDefault();
      return !accepted;
    });
    // Whether moving up (toward older output) or down scrolls the area, when
    // the terminal is bigger than it, before the scrollback or the program.
    const movesArea = (up: boolean): boolean => {
      const overflows = host.scrollHeight > host.clientHeight + 1;
      if (this.#programTakesWheel()) {
        return programScrollMovesArea(up, host.scrollTop, host.scrollHeight - host.clientHeight - host.scrollTop, overflows);
      }
      const buffer = terminal.buffer.active;
      return localScrollMovesArea(up, host.scrollTop, buffer.viewportY, buffer.baseY, overflows);
    };
    // xterm's viewport scrolls its scrollback before any custom wheel
    // handler runs, so a core terminal takes the wheel here first. A wheel
    // a program takes, and a swipe's own reports, go on to xterm.
    const wheel = (event: WheelEvent): void => {
      if (event.ctrlKey || event.deltaY === 0 || this.#swipeReports) return;
      const area = movesArea(event.deltaY < 0);
      if (!area && this.#programTakesWheel()) return;
      event.preventDefault();
      event.stopPropagation();
      const bounds = terminal.element?.querySelector(".xterm-screen")?.getBoundingClientRect();
      if (!bounds || bounds.height <= 0) return;
      const rowHeight = bounds.height / terminal.rows;
      if (area) {
        host.scrollBy({ top: event.deltaMode === 1 ? event.deltaY * rowHeight : event.deltaMode === 2 ? event.deltaY * host.clientHeight : event.deltaY });
        return;
      }
      const result = localScrollRows(event.deltaY, event.deltaMode, rowHeight, terminal.rows, this.#localRemainder);
      this.#localRemainder = result.remainder;
      if (result.lines) terminal.scrollLines(result.lines);
    };
    if (this.localScroll) host.addEventListener("wheel", wheel, { capture: true, passive: false });
    let touch: { x: number; y: number; area?: boolean } | undefined;
    // Scrolling a core terminal's own scrollback needs no control.
    const scrolls = (): boolean => this.#inputEnabled || this.localScroll;
    const start = (event: TouchEvent): void => {
      if (event.touches.length !== 1 || !scrolls()) return;
      touch = { x: event.touches[0].clientX, y: event.touches[0].clientY };
      event.stopImmediatePropagation();
    };
    const move = (event: TouchEvent): void => {
      if (!touch || event.touches.length !== 1 || !scrolls()) return;
      const point = event.touches[0];
      if (touch.area === undefined) {
        const dx = point.clientX - touch.x, dy = point.clientY - touch.y;
        if (dx === 0 && dy === 0) return;
        touch.area = this.localScroll && Math.abs(dy) >= Math.abs(dx)
          ? movesArea(dy > 0)
          : touchScrollsArea(dx, dy, host.scrollWidth > host.clientWidth + 1, host.scrollHeight > host.clientHeight + 1);
      }
      if (touch.area) {
        event.stopImmediatePropagation();
        return;
      }
      const bounds = terminal.element?.querySelector(".xterm-screen")?.getBoundingClientRect();
      if (!bounds || bounds.height <= 0 || bounds.width <= 0) return;
      const lines = Math.trunc((touch.y - point.clientY) / (bounds.height / terminal.rows));
      event.preventDefault();
      event.stopImmediatePropagation();
      if (!lines) return;
      if (this.#programTakesWheel()) this.#sendWheel(Math.max(-1000, Math.min(1000, lines)), touch.x, point.clientY);
      else if (this.localScroll) terminal.scrollLines(Math.max(-1000, Math.min(1000, lines)));
      else events.onScroll?.({
        direction: lines < 0 ? "up" : "down", lines: Math.min(1000, Math.abs(lines)), modifiers: 0,
        column: Math.max(0, Math.min(terminal.cols - 1, Math.floor((touch.x - bounds.left) * terminal.cols / bounds.width))),
        row: Math.max(0, Math.min(terminal.rows - 1, Math.floor((point.clientY - bounds.top) * terminal.rows / bounds.height))),
      });
      touch = { x: point.clientX, y: point.clientY, area: false };
    };
    const end = (): void => { touch = undefined; };
    host.addEventListener("touchstart", start, { capture: true, passive: true });
    host.addEventListener("touchmove", move, { capture: true, passive: false });
    host.addEventListener("touchend", end, true);
    host.addEventListener("touchcancel", end, true);
    this.#touchCleanup = () => {
      host.removeEventListener("wheel", wheel, true);
      host.removeEventListener("touchstart", start, true);
      host.removeEventListener("touchmove", move, true);
      host.removeEventListener("touchend", end, true);
      host.removeEventListener("touchcancel", end, true);
    };
    // xterm moves its hidden input box to the cursor only when the cursor
    // moves. When the terminal shrinks under a still cursor, the box would
    // stay past the last row or column and keep the area scrollable into
    // blank space, so it follows the cursor here.
    terminal.onResize(({ cols, rows }) => {
      const box = terminal.textarea;
      const bounds = terminal.element?.querySelector(".xterm-screen")?.getBoundingClientRect();
      if (!box || !bounds) return;
      const rowHeight = parseFloat(box.style.height), columnWidth = bounds.width / cols;
      const cursor = terminal.buffer.active;
      if (rowHeight > 0 && parseFloat(box.style.top) > (rows - 1) * rowHeight) box.style.top = `${cursor.cursorY * rowHeight}px`;
      if (columnWidth > 0 && parseFloat(box.style.left) > (cols - 1) * columnWidth) box.style.left = `${Math.min(cursor.cursorX, cols - 1) * columnWidth}px`;
    });
    this.#resizeObserver = new ResizeObserver(() => this.fit());
    this.#resizeObserver.observe(host);
    this.fit();
  }

  #programTakesWheel(): boolean {
    const terminal = this.#terminal;
    return this.localScroll && terminal !== undefined &&
      programTakesWheel(terminal.buffer.active.type, terminal.modes.mouseTrackingMode, this.#inputEnabled);
  }

  // A swipe sends one wheel report for each row the finger moves, as Termux
  // does; Codex then moves one row per report, as a plain terminal's history
  // would. Each report takes xterm's own wheel path, so it is encoded as the
  // program asked and sent as a real wheel's report is.
  #sendWheel(reports: number, x: number, y: number): void {
    const screen = this.#terminal?.element?.querySelector(".xterm-screen");
    this.#swipeReports = true;
    try {
      for (let step = 0; screen && step < Math.abs(reports); step += 1) {
        screen.dispatchEvent(new WheelEvent("wheel", {
          bubbles: true, cancelable: true, clientX: x, clientY: y, deltaMode: WheelEvent.DOM_DELTA_LINE, deltaY: Math.sign(reports),
        }));
      }
    } finally {
      this.#swipeReports = false;
    }
  }

  fit(): void {
    const bounds = this.#host?.getBoundingClientRect();
    if (!bounds || !Number.isFinite(bounds.width) || !Number.isFinite(bounds.height) || bounds.width <= 0 || bounds.height <= 0) return;
    const proposed = this.#fit?.proposeDimensions();
    if (!proposed || !Number.isFinite(proposed.cols) || !Number.isFinite(proposed.rows) || proposed.cols < 2 || proposed.rows < 1) return;
    const dimensions = { cols: Math.min(1000, proposed.cols), rows: Math.min(1000, proposed.rows) };
    if (this.#controlling !== false) this.#terminal?.resize(dimensions.cols, dimensions.rows);
    if (this.#measured?.cols === dimensions.cols && this.#measured.rows === dimensions.rows) return;
    this.#measured = dimensions;
    this.#events?.onResize(dimensions);
  }

  receiveDimensions(dimensions: TerminalDimensions, controlling: boolean): void {
    this.#controlling = controlling;
    this.#terminal?.resize(dimensions.cols, dimensions.rows);
  }

  setInputEnabled(enabled: boolean): void {
    this.#inputEnabled = enabled;
    if (this.#terminal) this.#terminal.options.disableStdin = !enabled;
  }

  dimensions(): TerminalDimensions {
    return { cols: this.#terminal?.cols ?? 80, rows: this.#terminal?.rows ?? 24 };
  }

  focus(): void {
    this.#terminal?.focus();
  }

  // finishComposition runs then once a word that the keyboard is still composing
  // counts as typed. Emptying the box ends the composition for the browser, without
  // a word to anyone, and the key, which types nothing, ends it for xterm. So neither
  // gives the word again.
  finishComposition(then: () => void): void {
    if (this.#sendingComposed) {
      setTimeout(() => this.finishComposition(then));
      return;
    }
    const box = this.#terminal?.textarea;
    if (box && this.#composedFrom !== undefined) {
      const word = box.value.slice(this.#composedFrom);
      this.#composedFrom = undefined;
      box.value = "";
      for (const type of ["keydown", "keyup"]) box.dispatchEvent(new KeyboardEvent(type, { key: "Unidentified" }));
      if (word) this.#terminal?.input(word);
    }
    then();
  }

  paste(text: string): boolean {
    this.#terminal?.paste(text);
    return this.#terminal !== undefined;
  }

  scrollLines(lines: number): void {
    this.#terminal?.scrollLines(lines);
  }

  selection(): string {
    return this.#terminal?.getSelection() ?? "";
  }

  write(data: Uint8Array): void {
    this.#outputQueue.push({ data, full: false });
    this.#drainOutput();
  }

  replace(data: Uint8Array): void {
    this.#outputQueue = [{ data, full: true }];
    this.#drainOutput();
  }

  destroy(): void {
    this.#destroyed = true;
    this.#pasteCleanup?.();
    this.#screenReaderCleanup?.();
    this.#touchCleanup?.();
    this.#resizeObserver?.disconnect();
    this.#outputQueue = [];
    this.#terminal?.dispose();
    this.#resizeObserver = undefined;
    this.#fit = undefined;
    this.#terminal = undefined;
    this.#host = undefined;
    this.#events = undefined;
    this.#wheelState = initialTerminalWheelState();
    this.#localRemainder = 0;
    this.#wheelReport = false;
  }

  #drainOutput(): void {
    const terminal = this.#terminal;
    if (!terminal || this.#writing) return;
    const next = this.#outputQueue.shift();
    if (!next) return;
    this.#writing = true;
    if (next.full) {
      terminal.reset();
      terminal.clear();
    }
    terminal.write(next.data, () => {
      this.#writing = false;
      this.#drainOutput();
    });
  }
}
