import { button, element, icon, ignoreTaps, tapsIgnored } from "./dom";

// How long the notice stays, and how long its place then still takes a tap that
// was meant for it, so that doesn't press what is under it.
const shownFor = 10_000;
const goneAfter = 600;

// CreatedNotice says in its host that a ticket was created, with Open. It goes by
// itself or with Dismiss, and never takes the focus.
export class CreatedNotice {
  readonly #element: HTMLElement;
  #number = 0;
  readonly #open: HTMLButtonElement;
  readonly #text: HTMLElement;
  #timer: number | undefined;
  readonly #window: Window;

  constructor(host: HTMLElement, open: (number: number) => void) {
    const document = host.ownerDocument;
    this.#window = document.defaultView!;
    this.#element = element(document, "div", "created-notice gone");
    this.#text = element(document, "span");
    // It is there before its text, so screen readers say the text.
    this.#text.setAttribute("role", "status");
    this.#open = button(document, "Open", () => {
      this.hide();
      open(this.#number);
    });
    const dismiss = button(document, "", () => this.#leave(), "dismiss");
    dismiss.title = "Dismiss";
    dismiss.setAttribute("aria-label", "Dismiss");
    dismiss.append(icon(document, ["M18 6 6 18M6 6l12 12"]));
    this.#element.append(this.#text, this.#open, dismiss);
    // A tap meant for what was here before the notice must not press it, or bring
    // the focus here.
    for (const type of ["mousedown", "click"]) {
      this.#element.addEventListener(type, (event) => {
        if (!tapsIgnored(document)) return;
        event.stopImmediatePropagation();
        event.preventDefault();
      }, true);
    }
    host.append(this.#element);
  }

  show(number: number): void {
    this.#window.clearTimeout(this.#timer);
    this.#number = number;
    this.#text.textContent = `Ticket #${number} created`;
    this.#open.setAttribute("aria-label", `Open ticket #${number}`);
    this.#element.classList.remove("gone", "leaving");
    ignoreTaps(this.#element.ownerDocument);
    this.#timer = this.#window.setTimeout(() => this.#expire(), shownFor);
  }

  hide(): void {
    this.#window.clearTimeout(this.#timer);
    this.#text.textContent = "";
    this.#element.classList.remove("leaving");
    this.#element.classList.add("gone");
  }

  // Someone who has gone to its buttons with the keyboard keeps it.
  #expire(): void {
    if (this.#element.contains(this.#element.ownerDocument.activeElement)) {
      this.#timer = this.#window.setTimeout(() => this.#expire(), shownFor);
      return;
    }
    this.#leave();
  }

  #leave(): void {
    this.#window.clearTimeout(this.#timer);
    this.#element.classList.add("leaving");
    this.#timer = this.#window.setTimeout(() => this.hide(), goneAfter);
  }
}
