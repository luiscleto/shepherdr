import { button, doubleTap, element, sheetJustClosed } from "./dom";
import { formatShared, formatSize, sharedFileURL, type SharedFile } from "./shared-model";
import { LinkSheet } from "./terminal/link-sheet";
import { renderMarkdown } from "./ticket-markdown";

const viewedText = 1 << 20;

// A Markdown file has one of the names the server shows as text and Markdown.
const markdownName = /\.(?:md|markdown)$/i;
// A page with more elements than this takes seconds to lay out on a slow phone.
// A file that renders to more opens Raw, and Rendered shows its start.
const renderedElements = 30_000;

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
  // #links holds Open link? for a link in a Markdown file, from the first one
  // tapped until the preview closes. linkAsked is when one was last tapped.
  #links: HTMLElement | undefined;
  #linkSheet: LinkSheet | undefined;
  #linkAsked = -Infinity;
  #opened = -Infinity;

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
  show(file: SharedFile, from: Node, buttons: { beside?: HTMLButtonElement; openTerminal?: () => void } = {}): void {
    if (this.#file !== file.id) this.#build(file);
    const document = this.#document;
    const info = element(document, "div", "viewer-info");
    const where = element(document, "span");
    where.append("From ", from, element(document, "br"), formatShared(file.shared_at, new Date()));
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
    this.#linkSheet?.destroy();
    this.#links?.remove();
    this.#linkSheet = undefined;
    this.#links = undefined;
    this.#layer.querySelectorAll(".shared-backdrop, .viewer").forEach((node) => node.remove());
    this.#file = undefined;
    this.#foot = undefined;
    return true;
  }

  #build(file: SharedFile): void {
    this.remove();
    this.#file = file.id;
    this.#opened = Date.now();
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
      if (markdownName.test(file.name)) return this.#markdown(file.id, text);
      void this.#read(file.id, text).then((read) => {
        if (!read) return;
        text.textContent = read.text;
        if (read.more) text.append(document.createTextNode("\n\n"), this.#cut());
      });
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

  // #markdown shows a Markdown file Rendered, as ticket text is, or Raw, as its
  // exact text. Both come from the one read, and the choice lasts while the
  // preview is open.
  #markdown(id: string, raw: HTMLElement): HTMLElement {
    const document = this.#document;
    const box = element(document, "div", "viewer-md");
    const rendered = element(document, "div", "viewer-rendered", "Loading…");
    rendered.tabIndex = 0;
    const views = element(document, "div", "t-switch");
    views.setAttribute("role", "group");
    const shows = { raw: button(document, "Raw", () => show("raw")), rendered: button(document, "Rendered", () => show("rendered")) };
    // built is what Rendered shows once the file is read, or how to make it.
    let built: Array<Node | string> | (() => Array<Node | string>) | undefined;
    const show = (view: keyof typeof shows) => {
      for (const [name, pick] of Object.entries(shows)) pick.setAttribute("aria-pressed", String(name === view));
      rendered.hidden = view !== "rendered";
      raw.hidden = view !== "raw";
      if (view === "rendered" && built) {
        rendered.replaceChildren(...typeof built === "function" ? built() : built);
        built = undefined;
      }
    };
    views.append(shows.rendered, shows.raw);
    box.append(rendered, raw, views);
    show("rendered");
    void this.#read(id, raw).then((read) => {
      if (!read) {
        rendered.textContent = raw.textContent;
        return;
      }
      const { more, text } = read;
      raw.textContent = text;
      if (more) raw.append(document.createTextNode("\n\n"), this.#cut());
      const whole = this.#rendered(text);
      const elements = whole.getElementsByTagName("*").length;
      if (elements <= renderedElements) {
        built = more ? [whole, this.#cut()] : [whole];
        show(rendered.hidden ? "raw" : "rendered");
        return;
      }
      built = () => this.#start(text, elements);
      show("raw");
    });
    return box;
  }

  // #start renders as much of the start of text, to a line's end, as stays
  // within renderedElements, with a note on how much that is.
  #start(text: string, elements: number): Array<Node | string> {
    let end = text.length;
    for (let tries = 0; tries < 8; tries += 1) {
      const cut = Math.floor(end * renderedElements / elements / 1.25);
      const line = text.lastIndexOf("\n", cut);
      end = line > 0 ? line : cut;
      const start = this.#rendered(text.slice(0, end));
      elements = start.getElementsByTagName("*").length;
      if (elements <= renderedElements) return [start, this.#cut(new TextEncoder().encode(text.slice(0, end)).length)];
    }
    return [this.#cut(0)];
  }

  // #rendered is Markdown with the rules of ticket text. Front matter at the top
  // shows as it is written, like code.
  #rendered(text: string): HTMLElement {
    const document = this.#document;
    const open = (address: string) => this.#openLink(address);
    if (!/^---[ \t]*(?:\r|\n|$)/.test(text)) return renderMarkdown(document, text, open);
    const lines = text.split(/\r\n?|\n/);
    const end = lines.findIndex((line, at) => at > 0 && (line.trim() === "---" || line.trim() === "..."));
    const shown = renderMarkdown(document, end < 0 ? text : lines.slice(end + 1).join("\n"), open);
    if (end >= 0) {
      const front = element(document, "pre");
      front.dir = "auto";
      front.append(element(document, "code", undefined, lines.slice(0, end + 1).join("\n")));
      shown.prepend(front);
    }
    return shown;
  }

  // #openLink asks before it opens an address from the file. The rest of a
  // double tap on the link must not open it before the person has seen it.
  #openLink(address: string): void {
    // A tap right after the preview opened, or a sheet closed, was meant for what
    // was there before.
    if (Date.now() - this.#opened < doubleTap || sheetJustClosed(this.#document)) return;
    this.#linkAsked = Date.now();
    if (!this.#links) {
      this.#links = element(this.#document, "div");
      this.#links.addEventListener("click", (event) => {
        if (Date.now() - this.#linkAsked < doubleTap) event.stopImmediatePropagation();
      }, true);
      this.#layer.append(this.#links);
    }
    this.#linkSheet ??= new LinkSheet(this.#links, "the file");
    this.#linkSheet.open(address);
  }

  #cut(bytes?: number): HTMLElement {
    return element(this.#document, "em", "viewer-text-note", `Showing the first ${bytes === undefined ? "1 MB" : formatSize(bytes)}. Download the file to see the rest.`);
  }

  // #read reads a text file's first 1 MiB, or says on target that it can't. It
  // gives nothing once the preview closed or another file opened.
  async #read(id: string, target: HTMLElement): Promise<{ more: boolean; text: string } | undefined> {
    this.#text?.abort();
    const abort = new AbortController();
    this.#text = abort;
    try {
      const read = await readSharedText(id, viewedText, abort.signal);
      return abort.signal.aborted ? undefined : read;
    } catch {
      if (!abort.signal.aborted) target.textContent = "This file couldn't be shown. Download it to open it.";
      return undefined;
    }
  }
}
