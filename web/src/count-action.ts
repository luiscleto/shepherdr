import { button, element } from "./dom";

export interface CountActionOptions {
  className: string;
  // counted follows the number in the button's accessible name, as in "3 new".
  counted: string;
  icon: SVGSVGElement;
  label: string;
  title: string;
}

// CountAction is an icon button with a number bubble. Zero shows no number.
export class CountAction {
  readonly element: HTMLButtonElement;
  readonly #badge: HTMLSpanElement;
  readonly #counted: string;
  readonly #label: string;

  constructor(document: Document, run: () => void, { className, counted, icon, label, title }: CountActionOptions) {
    this.#counted = counted;
    this.#label = label;
    this.element = button(document, "", run, `shared-files-action ${className}`);
    this.element.title = title;
    this.#badge = element(document, "span", "shared-count-badge");
    this.#badge.setAttribute("aria-hidden", "true");
    this.element.append(icon, this.#badge);
    this.setCount(0);
  }

  setCount(count: number): void {
    this.#badge.hidden = count === 0;
    this.#badge.textContent = count > 99 ? "99+" : String(count);
    this.element.setAttribute("aria-label", count === 0 ? this.#label : `${this.#label}, ${count} ${this.#counted}`);
  }
}
