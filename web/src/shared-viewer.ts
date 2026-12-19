import { button, element } from "./dom";
import { formatShared, formatSize, sharedFileURL, type SharedFile } from "./shared-model";

const viewedText = 1 << 20;

// readSharedText reads a text file's first bytes, up to limit, as plain text,
// and says whether there is more.
export async function readSharedText(id: string, limit: number, signal: AbortSignal): Promise<{ more: boolean; text: string }> {
  const response = await fetch(sharedFileURL(id), {
    credentials: "same-origin", headers: { Range: `bytes=0-${limit - 1}` }, signal,
  });
  if (!response.ok) throw new Error("text unavailable");
  const bytes = new Uint8Array(await response.arrayBuffer()).slice(0, limit);
  const total = Number(response.headers.get("Content-Range")?.split("/")[1] ?? bytes.length);
  return { more: Number.isFinite(total) && total > bytes.length, text: new TextDecoder("utf-8", { fatal: false }).decode(bytes) };
}

export function downloadShared(host: HTMLElement, id: string): void {
  const link = element(host.ownerDocument, "a");
  link.href = sharedFileURL(id, true);
  link.download = "";
  link.hidden = true;
  host.append(link);
  link.click();
  link.remove();
}

// sharedAudio plays a shared audio file, or offers it as a download when the
// browser can't.
export function sharedAudio(document: Document, file: { id: string; name: string }, download: () => void): HTMLAudioElement {
  const audio = element(document, "audio");
  audio.controls = true;
  audio.preload = "metadata";
  audio.setAttribute("aria-label", file.name);
  audio.addEventListener("error", () => {
    const note = element(document, "p", undefined, "This browser couldn't play this file. Download it to open it.");
    note.setAttribute("role", "status");
    audio.replaceWith(note, button(document, "Download", download, "home-action-primary"));
  }, { once: true });
  audio.src = sharedFileURL(file.id);
  return audio;
}

export interface SharedViewerActions {
  // back names where Back goes.
  back: string;
  close(): void;
}

// SharedViewer previews one shared file over the page, in layer.
export class SharedViewer {
  readonly #actions: SharedViewerActions;
  readonly #document: Document;
  readonly #layer: HTMLElement;
  #file: string | undefined;
  #foot: HTMLElement | undefined;
  #text: AbortController | undefined;

  constructor(layer: HTMLElement, actions: SharedViewerActions) {
    this.#actions = actions;
    this.#document = layer.ownerDocument;
    this.#layer = layer;
  }

  get file(): string | undefined {
    return this.#file;
  }

  // show opens file, or updates where it is from when it is open already.
  // buttons go beside Download.
  show(file: SharedFile, from: string, buttons: { beside?: HTMLButtonElement; openTerminal?: () => void } = {}): void {
    if (this.#file !== file.id) this.#build(file);
    const document = this.#document;
    const info = element(document, "div", "viewer-info");
    const where = element(document, "span");
    where.append("From ", element(document, "strong", undefined, from), element(document, "br"), formatShared(file.shared_at, new Date()));
    info.append(where);
    if (buttons.openTerminal) info.append(button(document, "Open terminal", buttons.openTerminal));
    const actions = element(document, "div", "viewer-actions");
    actions.append(
      button(document, "Download", () => downloadShared(this.#layer, file.id), "home-action-primary"),
      ...(buttons.beside ? [buttons.beside] : []),
    );
    this.#foot?.replaceChildren(info, actions);
  }

  // remove closes the preview and reports whether one was open.
  remove(): boolean {
    if (this.#file === undefined) return false;
    this.#text?.abort();
    this.#layer.querySelectorAll(".shared-backdrop, .viewer").forEach((node) => node.remove());
    this.#file = undefined;
    this.#foot = undefined;
    return true;
  }

  #build(file: SharedFile): void {
    this.remove();
    this.#file = file.id;
    const document = this.#document;
    const backdrop = element(document, "div", "shared-backdrop");
    backdrop.addEventListener("click", () => this.#actions.close());
    const viewer = element(document, "section", "viewer");
    viewer.setAttribute("role", "dialog");
    viewer.setAttribute("aria-modal", "true");
    viewer.setAttribute("aria-label", file.name);
    const header = element(document, "header", "terminal-header");
    const back = button(document, "Back", () => this.#actions.close(), "terminal-home");
    back.setAttribute("aria-label", this.#actions.back);
    const title = element(document, "div", "terminal-title");
    title.append(element(document, "h1", "shared-title viewer-name", file.name), element(document, "span", "terminal-connection", `${file.tag} · ${formatSize(file.size)}`));
    header.append(back, title);
    const stage = element(document, "div", "viewer-stage");
    stage.append(this.#stage(file));
    this.#foot = element(document, "div", "viewer-foot");
    viewer.append(header, stage, this.#foot);
    this.#layer.prepend(backdrop, viewer);
    back.focus({ preventScroll: true });
  }

  #stage(file: SharedFile): HTMLElement {
    const document = this.#document;
    const url = sharedFileURL(file.id);
    const download = () => downloadShared(this.#layer, file.id);
    if (file.kind === "image") {
      const image = element(document, "img");
      image.src = url;
      image.alt = file.name;
      return image;
    }
    if (file.kind === "video") {
      const video = element(document, "video");
      video.src = url;
      video.controls = true;
      video.playsInline = true;
      video.preload = "metadata";
      return video;
    }
    if (file.kind === "text") {
      const text = element(document, "pre", "viewer-text", "Loading…");
      text.tabIndex = 0;
      void this.#loadText(file.id, text);
      return text;
    }
    const card = element(document, "div", "viewer-doc");
    card.append(element(document, "div", "doc-glyph", file.tag), element(document, "h2", undefined, file.name));
    if (file.kind === "audio") {
      card.append(sharedAudio(document, file, download));
      return card;
    }
    const note = file.kind === "pdf"
      ? "Download the PDF to open it in your phone's or computer's PDF viewer."
      : "Shepherdr doesn't show this kind of file. Download it to open it.";
    card.append(
      element(document, "p", undefined, note),
      button(document, "Download", download, "home-action-primary"),
    );
    return card;
  }

  // Text shows as plain text, never rendered, up to its first 1 MiB.
  async #loadText(id: string, target: HTMLElement): Promise<void> {
    this.#text?.abort();
    const abort = new AbortController();
    this.#text = abort;
    try {
      const { more, text } = await readSharedText(id, viewedText, abort.signal);
      target.textContent = text;
      if (more) {
        target.append(this.#document.createTextNode("\n\n"), element(this.#document, "em", "viewer-text-note", "Showing the first 1 MB. Download the file to see the rest."));
      }
    } catch {
      if (!abort.signal.aborted) target.textContent = "This file couldn't be shown. Download it to open it.";
    }
  }
}
