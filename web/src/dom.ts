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

// sheetJustClosed says a sheet closed so lately that the tap being handled may
// be the second half of the one that closed it, on what was under the sheet.
export function sheetJustClosed(document: Document): boolean {
  return Date.now() - (sheetClosed.get(document) ?? -Infinity) < doubleTap;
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
  readonly #page: Element | null;
  readonly #replace: () => boolean;

  constructor(document: Document, replace: () => boolean = () => false) {
    this.#replace = replace;
    this.#page = document.querySelector("#app");
    this.#covered = new (document.defaultView as unknown as typeof globalThis).MutationObserver(() => this.#show());
    if (this.#page) this.#covered.observe(this.#page, { attributeFilter: ["inert"] });
  }

  add(show: () => void): void {
    this.#waiting.push(show);
    this.#show();
  }

  forget(): void {
    this.forgotten += 1;
    this.#waiting = [];
  }

  destroy(): void {
    this.#covered.disconnect();
  }

  #show(): void {
    if (this.#waiting.length === 0 || this.#page?.hasAttribute("inert") && !this.#replace()) return;
    this.#waiting.shift()!();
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
  coverPage(document);
  return () => {
    sheetClosed.set(document, Date.now());
    layer.remove();
    coverPage(document);
    if (returnFocus?.isConnected) returnFocus.focus({ preventScroll: true });
  };
}
