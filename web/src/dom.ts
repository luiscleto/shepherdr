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

// openSheet shows a dialog over the page, in host, and returns what closes
// it. A tap outside it calls dismiss.
export function openSheet(host: HTMLElement, title: string, content: readonly HTMLElement[], dismiss: () => void, returnFocus: HTMLElement | null): () => void {
  const document = host.ownerDocument;
  const layer = element(document, "div", "home-action-layer shared-sheet");
  const panel = element(document, "section", "home-action-panel");
  panel.setAttribute("role", "dialog");
  panel.setAttribute("aria-modal", "true");
  const heading = element(document, "h2", "home-action-title", title);
  heading.id = "shared-sheet-title";
  panel.setAttribute("aria-labelledby", heading.id);
  panel.append(heading, ...content);
  layer.append(panel);
  layer.addEventListener("click", (event) => { if (event.target === layer) dismiss(); });
  host.querySelector(".shared-sheet")?.remove();
  host.append(layer);
  return () => {
    sheetClosed.set(document, Date.now());
    layer.remove();
    if (returnFocus?.isConnected) returnFocus.focus({ preventScroll: true });
  };
}
