import { button, doubleTap, element, icon, ignoreTaps, tapsIgnored } from "./dom";
import type { Terminals } from "./ticket-names";
import { createdText } from "./ticket-send";
import type { TicketSummary } from "./tickets-model";

// How long the notice stays, and how long its place then still takes a tap that
// was meant for it, so that doesn't press what is under it.
const shownFor = 10_000;
const goneAfter = 600;

// CreatedNotice says in its host that a ticket was created, with Open, and then how
// telling its agent went. It goes by itself or with Dismiss, and never takes the
// focus.
export class CreatedNotice {
  // #changed is when its text last changed in place.
  #changed = -Infinity;
  readonly #element: HTMLElement;
  #number = 0;
  readonly #open: HTMLButtonElement;
  #sending = false;
  readonly #text: HTMLElement;
  #told = false;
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
    // A tap meant for what was here before the notice, or before its text changed
    // and it grew, must not press it, or bring the focus here.
    for (const type of ["mousedown", "click"]) {
      this.#element.addEventListener(type, (event) => {
        if (!tapsIgnored(document) && Date.now() - this.#changed >= doubleTap) return;
        event.stopImmediatePropagation();
        event.preventDefault();
      }, true);
    }
    host.append(this.#element);
  }

  show(number: number): void {
    this.#number = number;
    this.#sending = this.#told = false;
    this.#text.replaceChildren(...createdText(this.#element.ownerDocument, number, undefined, new Map()));
    this.#open.setAttribute("aria-label", `Open ticket #${number}`);
    this.#element.classList.remove("gone", "leaving");
    ignoreTaps(this.#element.ownerDocument);
    this.#stay();
  }

  // update says how telling the agent went, once that is known. A notice that was
  // dismissed doesn't come back for it.
  update(tickets: readonly TicketSummary[], terminals: Terminals): void {
    const { classList, ownerDocument } = this.#element;
    if (this.#told || classList.contains("gone") || classList.contains("leaving")) return;
    const delivery = tickets.find(({ number }) => number === this.#number)?.delivery;
    this.#sending = delivery?.result === "sending";
    if (!delivery || this.#sending) return;
    this.#told = true;
    this.#changed = Date.now();
    this.#text.replaceChildren(...createdText(ownerDocument, this.#number, delivery, terminals));
    this.#stay();
  }

  hide(): void {
    this.#window.clearTimeout(this.#timer);
    this.#text.textContent = "";
    this.#element.classList.remove("leaving");
    this.#element.classList.add("gone");
  }

  #stay(): void {
    this.#window.clearTimeout(this.#timer);
    this.#timer = this.#window.setTimeout(() => this.#expire(), shownFor);
  }

  // Someone who has gone to its buttons with the keyboard keeps it. It also waits to
  // say how telling the agent went, which can take longer.
  #expire(): void {
    if (this.#sending || this.#element.contains(this.#element.ownerDocument.activeElement)) this.#stay();
    else this.#leave();
  }

  #leave(): void {
    this.#window.clearTimeout(this.#timer);
    this.#element.classList.add("leaving");
    this.#timer = this.#window.setTimeout(() => this.hide(), goneAfter);
  }
}
