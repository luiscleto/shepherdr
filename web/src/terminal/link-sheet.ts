import { closeDialog, sheetClosing } from "../dom";

// Terminal output and tickets choose link addresses, so only web addresses can
// open, and only in a separate tab after the person has seen the exact address.
export function openableLink(uri: string): string | undefined {
  return webLink(uri)?.href;
}

function webLink(uri: string): URL | undefined {
  try {
    const url = new URL(uri);
    return url.protocol === "http:" || url.protocol === "https:" ? url : undefined;
  } catch {
    return undefined;
  }
}

export class LinkSheet {
  #dialog: HTMLDialogElement;
  #site: HTMLElement;
  #address: HTMLElement;
  #cancel: HTMLButtonElement;
  #href: string | undefined;

  constructor(host: HTMLElement, from = "the terminal") {
    const document = host.ownerDocument;
    this.#dialog = document.createElement("dialog");
    this.#site = document.createElement("span");
    this.#address = document.createElement("p");
    this.#cancel = document.createElement("button");
    this.#dialog.className = "link-sheet";
    const heading = document.createElement("h2");
    heading.id = "link-sheet-heading";
    heading.textContent = "Open link?";
    this.#dialog.setAttribute("aria-labelledby", heading.id);
    // The website comes first, on its own line: the full address can be long
    // enough to push it out of view, and a name before an @ in it is no part of
    // where the link goes.
    const site = document.createElement("p");
    site.className = "link-sheet-site";
    const label = document.createElement("small");
    label.textContent = "Website";
    site.append(label, this.#site);
    const help = document.createElement("p");
    help.textContent = `This address comes from ${from}. Check it before opening.`;
    this.#address.className = "link-sheet-address";
    const actions = document.createElement("div");
    actions.className = "link-sheet-actions";
    this.#cancel.type = "button";
    this.#cancel.textContent = "Cancel";
    this.#cancel.addEventListener("click", () => closeDialog(this.#dialog));
    const open = document.createElement("button");
    open.type = "button";
    open.className = "link-sheet-open";
    open.textContent = "Open";
    open.addEventListener("click", () => {
      if (this.#href) document.defaultView?.open(this.#href, "_blank", "noopener,noreferrer");
      closeDialog(this.#dialog);
    });
    actions.append(this.#cancel, open);
    this.#dialog.append(heading, site, help, this.#address, actions);
    this.#dialog.addEventListener("close", () => {
      sheetClosing(document);
      this.#href = undefined;
      this.#site.textContent = "";
      this.#address.textContent = "";
    });
    this.#dialog.addEventListener("click", event => { if (event.target === this.#dialog) closeDialog(this.#dialog); });
    host.append(this.#dialog);
  }

  open(uri: string): void {
    const url = webLink(uri);
    if (!url) return;
    // Both come from the one reading of the address, the browser's own.
    const href = url.href;
    this.#href = href;
    this.#site.textContent = url.host;
    // A fresh box always starts at the host; a reused one keeps the scroll
    // position from an earlier link, however that sheet was closed.
    const address = this.#dialog.ownerDocument.createElement("p");
    address.className = "link-sheet-address";
    address.textContent = href;
    this.#address.replaceWith(address);
    this.#address = address;
    if (!this.#dialog.open) this.#dialog.showModal();
    this.#cancel.focus({ preventScroll: true });
  }

  destroy(): void {
    this.#dialog.close();
    this.#dialog.remove();
  }
}
