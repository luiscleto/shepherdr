import { button, element } from "./dom";

// TicketFold is a part of a ticket that starts closed on a phone, under a heading
// that says how much is in it and opens or closes it. Everywhere else the style
// shows the part as it is, under its own heading, and hides this one.
export class TicketFold {
  readonly element: HTMLElement;
  readonly #label: HTMLElement;
  readonly #moved: () => void;
  readonly #toggle: HTMLButtonElement;

  // early says a tap may be the rest of one on what was here before. moved is told
  // when what is below the heading moves.
  constructor(document: Document, id: string, part: HTMLElement, early: () => boolean, moved: () => void) {
    this.#moved = moved;
    part.id = id;
    this.#label = element(document, "span");
    this.#toggle = button(document, "", () => {
      if (early()) return;
      this.#toggle.setAttribute("aria-expanded", String(this.#toggle.getAttribute("aria-expanded") !== "true"));
      moved();
    }, "settings-section-toggle");
    this.#toggle.setAttribute("aria-expanded", "false");
    this.#toggle.setAttribute("aria-controls", id);
    this.#toggle.append(this.#label);
    const heading = element(document, "h3");
    heading.append(this.#toggle);
    this.element = element(document, "section", "t-fold");
    this.element.append(heading, part);
  }

  // say names the part on its heading.
  say(text: string): void {
    if (this.#label.textContent !== text) this.#label.textContent = text;
  }

  // open shows the part, because something on the page points the person to it.
  open(): void {
    const height = this.element.offsetHeight;
    this.#toggle.setAttribute("aria-expanded", "true");
    if (this.element.offsetHeight !== height) this.#moved();
  }
}
