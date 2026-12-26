const svgNamespace = "http://www.w3.org/2000/svg";

export function element<K extends keyof HTMLElementTagNameMap>(document: Document, tag: K, className?: string, text?: string): HTMLElementTagNameMap[K] {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

export function button(document: Document, text: string, run: () => void, className?: string): HTMLButtonElement {
  const node = element(document, "button", className, text);
  node.type = "button";
  node.addEventListener("click", run);
  return node;
}

// icon draws decorative line paths on a 24 by 24 grid.
export function icon(document: Document, paths: readonly string[]): SVGSVGElement {
  const svg = document.createElementNS(svgNamespace, "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("aria-hidden", "true");
  svg.setAttribute("focusable", "false");
  for (const value of paths) {
    const path = document.createElementNS(svgNamespace, "path");
    path.setAttribute("d", value);
    svg.append(path);
  }
  return svg;
}

// A double tap's second half lands this long after the first at most.
export const doubleTap = 600;

const sheetClosed = new WeakMap<Document, number>();
const tapsFrom = new WeakMap<Document, number>();

// sheetClosing notes that a sheet or dialog closes now.
export function sheetClosing(document: Document): void {
  sheetClosed.set(document, Date.now());
  ignoreTaps(document);
}

// closeDialog closes one of the browser's own dialogs.
export function closeDialog(dialog: HTMLDialogElement): void {
  if (dialog.open) sheetClosing(dialog.ownerDocument);
  dialog.close();
}

// ignoreTaps notes that something over the page goes away or appears now, such as
// a menu or a notice, so a tap meant for what was there must not press what is
// there now.
export function ignoreTaps(document: Document): void {
  tapsFrom.set(document, Date.now());
}

// tapsIgnored says this tap may be such a tap.
export function tapsIgnored(document: Document): boolean {
  return Date.now() - (tapsFrom.get(document) ?? -Infinity) < doubleTap;
}

// sheetJustClosed says a sheet closed so lately that the tap being handled may
// be the second half of the one that closed it, on what was under the sheet.
export function sheetJustClosed(document: Document): boolean {
  return Date.now() - (sheetClosed.get(document) ?? -Infinity) < doubleTap;
}

// ignoreRest ignores the rest of the press that closed a sheet, or a menu with
// closed as tapsIgnored, on whatever has its place or the focus now: a key that is
// still down until it is pressed again, and the second half of a double tap.
export function ignoreRest(document: Document, closed = sheetJustClosed): void {
  const drop = (event: Event) => {
    event.preventDefault();
    event.stopImmediatePropagation();
  };
  const key = (event: KeyboardEvent) => event.repeat ? drop(event) : document.removeEventListener("keydown", key, true);
  const click = (event: Event) => closed(document) ? drop(event) : document.removeEventListener("click", click, true);
  document.addEventListener("keydown", key, true);
  document.addEventListener("click", click, true);
}

// focusWithClick lets a finger on a button take the focus from what is typed in
// only with its click. Before it, the phone's keyboard would close and the page
// move, and the browser would give the click to what is under the finger then. A
// mouse and the keyboard are as ever. An iPhone gives a tapped button no focus.
export function focusWithClick(document: Document): void {
  if (globalThis.CSS?.supports("-webkit-touch-callout", "none")) return;
  const tapped = (event: Event) => (event.target as Element).closest<HTMLElement>("button, summary, a");
  let finger: HTMLElement | null = null;
  let waits = false;
  document.addEventListener("pointerdown", (event) => {
    finger = event.pointerType === "touch" ? tapped(event) : null;
    waits = false;
  }, true);
  document.addEventListener("mousedown", (event) => {
    if (event.defaultPrevented || !finger || finger !== tapped(event) || !document.activeElement?.matches("input, textarea")) return;
    event.preventDefault();
    waits = true;
  });
  document.addEventListener("click", (event) => {
    if (waits && finger === tapped(event)) finger?.focus({ preventScroll: true, focusVisible: false });
    waits = false;
  }, true);
}

// sheetClosedSince says a sheet closed at time or after it.
export function sheetClosedSince(document: Document, time: number): boolean {
  return (sheetClosed.get(document) ?? -Infinity) >= time;
}

// coverPage makes the page inert while a sheet outside it is open. A sheet can
// stay over a page opened after it, and that page, such as a terminal, must not
// take the focus and the keys. Call it whenever such a sheet opens or closes.
export function coverPage(document: Document): void {
  const page = document.querySelector("#app");
  const sheets = Array.from(document.querySelectorAll(".home-action-layer, .notification-layer"));
  page?.toggleAttribute("inert", sheets.some((sheet) => !page.contains(sheet)));
}

// focusSheet brings the focus back into the sheet in host, to target or else to
// the sheet itself. Focus on something in it that can be used stays there.
export function focusSheet(host: HTMLElement, target?: HTMLElement): void {
  const panel = host.querySelector<HTMLElement>(".home-action-panel");
  const focused = host.ownerDocument.activeElement;
  if (!panel || focused !== panel && panel.contains(focused) && !focused?.matches(":disabled")) return;
  (target ?? panel).focus({ preventScroll: true });
}

const lastSheet = new WeakMap<Document, Element>();
const returnedSheet = new WeakMap<Document, Element>();
const usedEscapes = new WeakSet<Event>();

// escapeCloses says whether this key press may close the sheet or menu that asks.
// One press closes one thing: not also what shows when that is gone, nor what is
// under a browser dialog, which closes by itself. Holding the key closes no more.
export function escapeCloses(event: KeyboardEvent, document: Document): boolean {
  if (event.key !== "Escape" || event.repeat || usedEscapes.has(event) || document.querySelector("dialog[open]")) return false;
  if (returnedSheet.get(document)?.isConnected && sheetJustClosed(document)) return false;
  usedEscapes.add(event);
  return true;
}

// FailedSheets brings back the sheets that the person closed while their change
// was on its way, because that failed. Over another sheet one would take away what
// the person is writing there, so it waits, unless replace says that the open one
// has nothing to lose. The person may be typing in the page by now, such as in a
// terminal, so a sheet that comes back must not return the focus when it closes.
export class FailedSheets {
  // forgotten counts how often they were forgotten, such as on signing out. A
  // change from before that says nothing.
  forgotten = 0;
  #waiting: Array<() => void> = [];
  readonly #covered: MutationObserver;
  readonly #document: Document;
  readonly #page: Element | null;
  readonly #replace: () => boolean;

  constructor(document: Document, replace: () => boolean = () => false) {
    this.#document = document;
    this.#replace = replace;
    this.#page = document.querySelector("#app");
    this.#covered = new (document.defaultView as unknown as typeof globalThis).MutationObserver((changes) => {
      // A browser dialog that Escape closes says so only later.
      if (changes.some(({ target }) => (target as Element).matches("dialog:not([open])"))) sheetClosing(document);
      this.#show();
    });
    if (this.#page) this.#covered.observe(this.#page, { attributeFilter: ["inert", "open"], subtree: true });
  }

  add(show: () => void): void {
    this.#waiting.push(show);
    this.#show();
  }

  // drop takes a sheet off the wait, because the person has it open again or is
  // done with it, and says whether it was waiting.
  drop(show: () => void): boolean {
    const waiting = this.#waiting.length;
    this.#waiting = this.#waiting.filter((one) => one !== show);
    return this.#waiting.length < waiting;
  }

  forget(): void {
    this.forgotten += 1;
    this.#waiting = [];
  }

  destroy(): void {
    this.#covered.disconnect();
  }

  #show(): void {
    if (this.#waiting.length === 0 || this.#page?.hasAttribute("inert") && !this.#replace() || this.#document.querySelector("dialog[open]")) return;
    const early = sheetJustClosed(this.#document);
    this.#waiting.shift()!();
    const sheet = lastSheet.get(this.#document);
    if (!early || !sheet) return;
    // The rest of a double tap on the sheet before it must not close this one,
    // or save it again.
    returnedSheet.set(this.#document, sheet);
    sheet.addEventListener("click", (event) => {
      if (!sheetJustClosed(this.#document)) return;
      event.stopImmediatePropagation();
      event.preventDefault();
    }, true);
  }
}

// openSheet shows a dialog over the page, in host, and returns what closes
// it, and gives the focus to returnFocus. A tap outside it calls dismiss.
export function openSheet(host: HTMLElement, title: string, content: readonly HTMLElement[], dismiss: () => void, returnFocus: HTMLElement | null): () => void {
  const document = host.ownerDocument;
  const layer = element(document, "div", "home-action-layer shared-sheet");
  const panel = element(document, "section", "home-action-panel");
  panel.setAttribute("role", "dialog");
  panel.setAttribute("aria-modal", "true");
  panel.tabIndex = -1;
  const heading = element(document, "h2", "home-action-title", title);
  heading.id = "shared-sheet-title";
  panel.setAttribute("aria-labelledby", heading.id);
  panel.append(heading, ...content);
  layer.append(panel);
  layer.addEventListener("click", (event) => { if (event.target === layer) dismiss(); });
  host.querySelector(".shared-sheet")?.remove();
  host.append(layer);
  lastSheet.set(document, layer);
  coverPage(document);
  return () => {
    sheetClosing(document);
    layer.remove();
    coverPage(document);
    if (returnFocus?.isConnected) returnFocus.focus({ preventScroll: true });
  };
}
