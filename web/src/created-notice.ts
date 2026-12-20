import { button, element } from "./dom";

// How long the notice stays, and how long its place then still takes a tap that
// was meant for it, so that doesn't press what is under it.
const shownFor = 10_000;
const goneAfter = 600;

// CreatedNotice says over any page that a ticket was created, with Open. It goes
// by itself and never takes the focus.
export class CreatedNotice {
  readonly #element: HTMLElement;
  readonly #open: (number: number) => void;
  readonly #text: HTMLElement;
  #number = 0;
  #timer: number | undefined;
  readonly #window: Window;

  constructor(host: HTMLElement, open: (number: number) => void) {
    const document = host.ownerDocument;
    this.#open = open;
    this.#window = document.defaultView!;
    this.#element = element(document, "div", "created-notice");
    this.#text = element(document, "span");
    // It is there before its text, so screen readers say the text.
    this.#text.setAttribute("role", "status");
    this.#element.append(this.#text, button(document, "Open", () => {
      this.hide();
      this.#open(this.#number);
    }));
    this.#element.classList.add("gone");
    host.append(this.#element);
  }

  show(number: number): void {
    this.#window.clearTimeout(this.#timer);
    this.#number = number;
    this.#text.textContent = `Ticket #${number} created`;
    this.#element.classList.remove("gone", "leaving");
    this.#timer = this.#window.setTimeout(() => this.#leave(), shownFor);
  }

  hide(): void {
    this.#window.clearTimeout(this.#timer);
    this.#text.textContent = "";
    this.#element.classList.remove("leaving");
    this.#element.classList.add("gone");
  }

  // Someone who has gone to Open with the keyboard keeps it.
  #leave(): void {
    if (this.#element.contains(this.#element.ownerDocument.activeElement)) {
      this.#timer = this.#window.setTimeout(() => this.#leave(), shownFor);
      return;
    }
    this.#element.classList.add("leaving");
    this.#timer = this.#window.setTimeout(() => this.hide(), goneAfter);
  }
}
