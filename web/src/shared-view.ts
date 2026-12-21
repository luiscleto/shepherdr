import { CountAction } from "./count-action";
import { button, element, escapeCloses, focusSheet, icon, ignoreTaps, openSheet, tapsIgnored } from "./dom";
import type { Herdr } from "./home-model";
import {
  agentText,
  filesFor,
  formatShared,
  formatSize,
  fromText,
  fullName,
  groupByAgent,
  keepAgent,
  placeText,
  sharedFileURL,
  sharedSortLabels,
  sharedSorts,
  sharedThumbnailURL,
  sortFiles,
  type SharedFile,
  type SharedFrom,
  type SharedRoute,
  type SharedSort,
  type SharedTarget,
} from "./shared-model";
import { downloadShared, SharedViewer } from "./shared-viewer";
import { bold } from "./ticket-names";
import { numberList, type LinkingTicket } from "./tickets-model";

const trayPaths = ["M12 3v9m-3.5-3.5L12 12l3.5-3.5", "M4 13.5h4.2l1.6 2.5h4.4l1.6-2.5H20", "M4 13.5V19h16v-5.5L17.6 6H16M8 6H6.4L4 13.5"];
const downloadPaths = ["M12 4v11m-4.5-4.5L12 15l4.5-4.5M5 20h14"];

// SharedFilesAction is the tray button that opens Shared files, with the
// number of files nobody has listed yet.
export class SharedFilesAction extends CountAction {
  constructor(document: Document, run: () => void, className: string, label = "Shared files") {
    super(document, run, { className, counted: "new", icon: icon(document, trayPaths), label, title: "Shared files" });
  }
}

export interface SharedPageModel {
  // files is undefined until the first list arrives.
  files: readonly SharedFile[] | undefined;
  // markHerdr says whether a file from this Herdr names it: both are present
  // and Home shows the other one.
  markHerdr(herdr: Herdr): boolean;
  // terminalLabel names a Terminal page's terminal before it has shared.
  terminalLabel?: SharedFrom;
  // canAsk offers Ask for a file: the filter's terminal is current.
  canAsk: boolean;
  route: SharedRoute;
  sort: SharedSort;
  // ticketsLinking are the tickets that link to any of files.
  ticketsLinking(files: readonly string[]): LinkingTicket[];
}

export interface SharedPageActions {
  askForFile(): void;
  back(): void;
  navigate(route: SharedRoute): void;
  openTerminal(herdr: Herdr, target: SharedTarget): void;
  // remove deletes ids. Without linked, the server deletes none of them if one
  // is linked to a ticket that isn't finished or dropped now.
  remove(ids: string[], linked: boolean): Promise<RemoveResult>;
  sort(sort: SharedSort): void;
}

// RemoveResult is how a delete went: linked means a ticket that isn't finished
// or dropped links to one of the files now, so nothing was deleted.
export type RemoveResult = "deleted" | "linked" | "failed";

// DeleteSheet is an open delete confirmation. It asks again from the tickets
// there are whenever they change.
interface DeleteSheet {
  // all is the label of the action that deletes every one of ids.
  all: string;
  buttons: HTMLDivElement;
  busy: boolean;
  copy: Array<Node | string>;
  feedback: HTMLParagraphElement;
  ids: string[];
  linked: HTMLDivElement;
  // shown is what the linked part was made from, to make it again only on a change.
  shown: string;
  text: HTMLParagraphElement;
}

// ListedModel is a model whose list has arrived.
interface ListedModel extends SharedPageModel {
  files: readonly SharedFile[];
}

interface RowNodes {
  download: HTMLAnchorElement;
  from: HTMLSpanElement;
  fromColumn: HTMLSpanElement;
  item: HTMLLIElement;
  menu: HTMLDivElement;
  menuTrigger: HTMLButtonElement;
  name: HTMLSpanElement;
  open: HTMLButtonElement;
  size: HTMLSpanElement;
  when: HTMLSpanElement;
  whenColumn: HTMLSpanElement;
}

// SharedPage is the Shared files page: the list with sort, filter, preview,
// download and delete. It updates in place as the list changes, keeping
// each row and its thumbnail.
export class SharedPage {
  readonly #actions: SharedPageActions;
  readonly #document: Document;
  readonly #host: HTMLElement;
  readonly #page: HTMLElement;
  readonly #backButton: HTMLButtonElement;
  readonly #subtitle: HTMLSpanElement;
  readonly #pageMenu: HTMLDivElement;
  readonly #pageMenuTrigger: HTMLButtonElement;
  readonly #pageMenuPopover: HTMLDivElement;
  readonly #filterBar: HTMLDivElement;
  readonly #tools: HTMLElement;
  readonly #sortButton: HTMLButtonElement;
  readonly #columns: HTMLDivElement;
  readonly #lists: HTMLDivElement;
  readonly #empty: HTMLElement;
  readonly #layer: HTMLDivElement;
  readonly #rows = new Map<string, RowNodes>();
  #model: ListedModel | undefined;
  #openMenu: string | undefined;
  #sheet: (() => void) | undefined;
  #sheetFiles: string[] = [];
  #deleteSheet: DeleteSheet | undefined;
  readonly #viewer: SharedViewer;
  #viewerReturn: string | undefined;
  #clock: number | undefined;
  #keydown = (event: KeyboardEvent): void => {
    if (!escapeCloses(event, this.#document)) return;
    if (this.#sheet) this.#closeSheet();
    else if (this.#openMenu !== undefined) this.#closeMenus(true);
    else if (this.#viewer.file) this.#closeViewer();
  };
  #documentClick = (event: MouseEvent): void => {
    if (this.#openMenu === undefined) return;
    const target = event.target as Node | null;
    const menu = this.#openMenu === "" ? this.#pageMenu : this.#rows.get(this.#openMenu)?.menu;
    if (menu && target && !menu.contains(target)) this.#closeMenus(false);
  };

  constructor(host: HTMLElement, actions: SharedPageActions) {
    this.#host = host;
    this.#actions = actions;
    this.#document = host.ownerDocument;
    const document = this.#document;
    this.#page = element(document, "main", "shared-page");
    const header = element(document, "header", "terminal-header shared-header");
    this.#backButton = button(document, "Home", () => this.#actions.back(), "terminal-home");
    const title = element(document, "div", "terminal-title");
    const heading = element(document, "h1", "shared-title", "Shared files");
    this.#subtitle = element(document, "span", "terminal-connection");
    title.append(heading, this.#subtitle);
    this.#pageMenu = element(document, "div", "workspace-menu shared-page-menu");
    this.#pageMenuTrigger = button(document, "⋮", () => this.#toggleMenu(""), "workspace-menu-trigger");
    this.#pageMenuTrigger.setAttribute("aria-haspopup", "menu");
    this.#pageMenuTrigger.setAttribute("aria-expanded", "false");
    this.#pageMenuTrigger.setAttribute("aria-label", "More for shared files");
    this.#pageMenuPopover = element(document, "div", "workspace-menu-popover");
    this.#pageMenuPopover.setAttribute("role", "menu");
    this.#pageMenuPopover.hidden = true;
    this.#pageMenu.append(this.#pageMenuTrigger, this.#pageMenuPopover);
    header.append(this.#backButton, title, this.#pageMenu);

    this.#filterBar = element(document, "div", "shared-filter");
    this.#tools = element(document, "section", "shared-tools");
    this.#tools.setAttribute("aria-label", "Shared files controls");
    this.#sortButton = button(document, "", () => this.#openSort(), "shared-sort");
    this.#sortButton.setAttribute("aria-haspopup", "dialog");
    this.#tools.append(this.#sortButton);
    this.#columns = element(document, "div", "shared-head");
    this.#columns.setAttribute("aria-hidden", "true");
    for (const label of ["", "Name", "From", "Shared", "Size"]) this.#columns.append(element(document, "span", undefined, label));
    this.#lists = element(document, "div", "shared-lists");
    this.#empty = element(document, "section", "shared-empty");
    this.#layer = element(document, "div", "shared-layer");
    this.#viewer = new SharedViewer(this.#layer, { back: "Back to shared files", close: () => this.#closeViewer() });
    this.#page.append(header, this.#filterBar, this.#tools, this.#columns, this.#lists, this.#empty);
    host.className = "shared-screen";
    host.replaceChildren(this.#page, this.#layer);
    document.addEventListener("keydown", this.#keydown);
    document.addEventListener("click", this.#documentClick, true);
    // Times like "2 min ago" move on while the page is open.
    this.#clock = document.defaultView?.setInterval(() => { if (this.#model) this.#renderRows(this.#model); }, 30_000);
  }

  destroy(): void {
    this.#viewer.remove();
    if (this.#clock !== undefined) this.#document.defaultView?.clearInterval(this.#clock);
    this.#document.removeEventListener("keydown", this.#keydown);
    this.#document.removeEventListener("click", this.#documentClick, true);
    this.#host.replaceChildren();
    this.#host.className = "";
  }

  update(update: SharedPageModel): void {
    const route = update.route;
    this.#backButton.textContent = route.back ? "Back" : "Home";
    this.#backButton.setAttribute("aria-label", route.back ? "Back to the terminal" : "Home");
    // Until the list arrives nothing is known about it: the page says
    // nothing and keeps the file in its address for when it does.
    if (update.files === undefined) {
      for (const node of [this.#filterBar, this.#tools, this.#columns, this.#empty, this.#pageMenu]) node.hidden = true;
      this.#subtitle.textContent = "";
      return;
    }
    const firstRender = this.#model === undefined;
    const model: ListedModel = { ...update, files: update.files };
    this.#model = model;
    const shown = this.#shown(model);
    const total = model.files.reduce((sum, file) => sum + file.size, 0);
    const shownTotal = shown.reduce((sum, file) => sum + file.size, 0);
    const files = (count: number) => `${count} ${count === 1 ? "file" : "files"}`;
    this.#subtitle.textContent = model.files.length === 0
      ? "Nothing shared"
      : route.filter
        ? `${shown.length} of ${files(model.files.length)} · ${formatSize(shownTotal)}`
        : `${files(model.files.length)} · ${formatSize(total)}`;
    this.#renderFilter(model, shown);
    this.#sortButton.textContent = sharedSortLabels[model.sort];
    this.#renderPageMenu(model, shown);
    this.#tools.hidden = shown.length === 0;
    this.#columns.hidden = shown.length === 0 || model.sort === "agent";
    this.#renderEmpty(model, shown);
    this.#renderRows(model);
    // A sheet or file that is no longer listed closes.
    if (this.#sheet && this.#sheetFiles.some((id) => !model.files.some((file) => file.id === id))) this.#closeSheet();
    if (this.#deleteSheet) this.#renderDelete(this.#deleteSheet);
    this.#renderViewer(model);
    if (firstRender && !route.file) this.#backButton.focus({ preventScroll: true });
  }

  #shown(model: ListedModel): SharedFile[] {
    return filesFor(model.files, model.route.filter);
  }

  // #filterFrom names the filtered terminal, for its bar and Delete all: a
  // live terminal by its name on Home, else by its newest file, since a file
  // may carry an older name.
  #filterFrom(model: ListedModel, shown: SharedFile[]): SharedFrom | undefined {
    const newest = sortFiles(shown, "newest")[0]?.from;
    return model.terminalLabel ? keepAgent(model.terminalLabel, newest?.agent) : newest;
  }

  #renderFilter(model: ListedModel, shown: SharedFile[]): void {
    const filter = model.route.filter;
    this.#filterBar.hidden = !filter;
    if (!filter) return;
    const document = this.#document;
    const from = this.#filterFrom(model, shown);
    const text = element(document, "p");
    text.append("From ");
    if (from) {
      text.append(element(document, "strong", undefined, placeText(from)));
      const agent = agentText(from);
      if (agent) text.append(" ", element(document, "span", "quiet-inline", `· ${agent}`));
    } else {
      text.append("this terminal");
    }
    const showAll = button(document, `Show all ${model.files.length}`, () => this.#actions.navigate({ ...(model.route.back ? { back: model.route.back } : {}) }));
    showAll.hidden = model.files.length === 0;
    this.#filterBar.replaceChildren(text, showAll);
  }

  #renderPageMenu(model: ListedModel, shown: SharedFile[]): void {
    const items: HTMLButtonElement[] = [];
    if (model.canAsk) items.push(this.#menuItem("Ask for a file", () => this.#actions.askForFile()));
    if (shown.length > 0) items.push(this.#menuItem(`Delete all shown (${shown.length})`, () => this.#confirmDeleteShown()));
    this.#pageMenu.hidden = items.length === 0;
    this.#pageMenuPopover.replaceChildren(...items);
    if (items.length === 0 && this.#openMenu === "") this.#closeMenus(false);
  }

  #renderEmpty(model: ListedModel, shown: SharedFile[]): void {
    const document = this.#document;
    this.#empty.hidden = shown.length > 0;
    if (shown.length > 0) return;
    if (!model.route.filter) {
      const command = element(document, "p");
      command.append("Ask an agent to run ", element(document, "code", undefined, "shepherdr share <file>"), ".");
      this.#empty.replaceChildren(
        element(document, "h2", undefined, "Nothing shared yet"),
        element(document, "p", undefined, "When an agent shares a file, it appears here, newest first, until you delete it."),
        command,
      );
      return;
    }
    const from = model.terminalLabel;
    const where = element(document, "p");
    where.append("Files shared from other terminals are under ", element(document, "strong", undefined, "Show all"), ".");
    this.#empty.replaceChildren(
      element(document, "h2", undefined, from ? `Nothing shared from ${placeText(from)}` : "Nothing shared from this terminal"),
      ...(model.files.length > 0 ? [where] : []),
      ...(model.canAsk ? [button(document, "Ask for a file", () => this.#actions.askForFile())] : []),
    );
  }

  #renderRows(model: ListedModel): void {
    const document = this.#document;
    const now = new Date();
    const shown = this.#shown(model);
    const live = new Set(shown.map((file) => file.id));
    for (const [id, row] of this.#rows) {
      if (!live.has(id)) {
        row.item.remove();
        this.#rows.delete(id);
        if (this.#openMenu === id) this.#openMenu = undefined;
      }
    }
    const lists: HTMLElement[] = [];
    const list = (files: SharedFile[]) => {
      const node = element(document, "ul", "shared-list");
      for (const file of files) node.append(this.#row(file, model, now).item);
      return node;
    };
    if (model.sort === "agent") {
      for (const group of groupByAgent(shown)) {
        const heading = element(document, "h2", "shared-group-heading");
        if (group.from) {
          heading.append(element(document, "strong", undefined, placeText(group.from)));
          const rest = [agentText(group.from), model.markHerdr(group.from.herdr) ? (group.from.herdr === "core" ? "Herdr Core" : "Herdr TUI") : undefined]
            .filter((part): part is string => Boolean(part));
          heading.append(` · ${[...rest, String(group.files.length)].join(" · ")}`);
        } else {
          heading.append(element(document, "strong", undefined, "Outside Herdr"), ` · ${group.files.length}`);
        }
        lists.push(heading, list(group.files));
      }
    } else if (shown.length > 0) {
      lists.push(list(sortFiles(shown, model.sort)));
    }
    // Moving a row keeps it, but can drop its focus; put focus back.
    const focused = document.activeElement as HTMLElement | null;
    this.#lists.replaceChildren(...lists);
    if (focused && focused !== document.body && !focused.isConnected) this.#backButton.focus({ preventScroll: true });
    else if (focused && focused !== document.activeElement) focused.focus({ preventScroll: true });
  }

  #row(file: SharedFile, model: ListedModel, now: Date): RowNodes {
    const document = this.#document;
    let row = this.#rows.get(file.id);
    if (!row) {
      const item = element(document, "li", "shared-item");
      const open = button(document, "", () => this.#open(file.id), "shared-open");
      const thumb = element(document, "span", "shared-thumb");
      if (file.kind === "image") {
        const image = element(document, "img");
        image.alt = "";
        image.loading = "lazy";
        image.decoding = "async";
        const original = sharedFileURL(file.id);
        const small = sharedThumbnailURL(file);
        if (small) image.addEventListener("error", () => { image.src = original; }, { once: true });
        image.src = small ?? original;
        thumb.append(image);
      } else if (file.kind === "video") {
        thumb.classList.add("video");
        const video = element(document, "video");
        video.muted = true;
        video.preload = "metadata";
        video.playsInline = true;
        video.setAttribute("aria-hidden", "true");
        video.tabIndex = -1;
        video.src = `${sharedFileURL(file.id)}#t=0.1`;
        thumb.append(video);
      } else {
        thumb.append(element(document, "span", "file-kind", file.tag));
      }
      const main = element(document, "span", "shared-main");
      const name = element(document, "span", "shared-name");
      const from = element(document, "span", "shared-from");
      const when = element(document, "span", "shared-when");
      main.append(name, from, when);
      const fromColumn = element(document, "span", "shared-col");
      const whenColumn = element(document, "span", "shared-col mono");
      const size = element(document, "span", "shared-col mono size");
      open.append(thumb, main, fromColumn, whenColumn, size);
      const download = element(document, "a", "shared-download");
      download.href = sharedFileURL(file.id, true);
      download.download = "";
      download.append(icon(document, downloadPaths));
      const menu = element(document, "div", "workspace-menu");
      const menuTrigger = button(document, "⋮", () => this.#toggleMenu(file.id), "workspace-menu-trigger");
      menuTrigger.setAttribute("aria-haspopup", "menu");
      menuTrigger.setAttribute("aria-expanded", "false");
      menu.append(menuTrigger);
      item.append(open, download, menu);
      row = { download, from, fromColumn, item, menu, menuTrigger, name, open, size, when, whenColumn };
      this.#rows.set(file.id, row);
    }
    const fromLine = fromText(file.from, file.from ? model.markHerdr(file.from.herdr) : false);
    const when = formatShared(file.shared_at, now);
    const size = formatSize(file.size);
    row.name.textContent = file.name;
    row.from.textContent = fromLine;
    row.when.textContent = `${when} · ${size}`;
    row.fromColumn.textContent = fromLine;
    row.whenColumn.textContent = when;
    row.size.textContent = size;
    row.open.setAttribute("aria-label", `Open ${file.name}, from ${fromLine}, ${when}, ${size}`);
    row.download.setAttribute("aria-label", `Download ${file.name}`);
    row.menuTrigger.setAttribute("aria-label", `Actions for ${file.name}`);
    this.#renderRowMenu(file, row);
    return row;
  }

  #renderRowMenu(file: SharedFile, row: RowNodes): void {
    const open = this.#openMenu === file.id;
    row.menuTrigger.setAttribute("aria-expanded", String(open));
    row.menu.querySelector(".workspace-menu-popover")?.remove();
    if (!open) return;
    const popover = element(this.#document, "div", "workspace-menu-popover");
    popover.setAttribute("role", "menu");
    popover.append(
      this.#menuItem("Open", () => this.#open(file.id)),
      this.#menuItem("Download", () => this.#download(file.id)),
      ...(file.from?.current ? [this.#menuItem("Open terminal", () => this.#openTerminal(file))] : []),
      this.#menuItem("Delete", () => this.#confirmDelete(file)),
    );
    row.menu.append(popover);
  }

  #menuItem(text: string, run: () => void): HTMLButtonElement {
    const item = button(this.#document, text, () => {
      this.#closeMenus(false);
      run();
    });
    item.setAttribute("role", "menuitem");
    return item;
  }

  #toggleMenu(key: string): void {
    const opening = this.#openMenu !== key;
    this.#closeMenus(false);
    if (!opening) return;
    this.#openMenu = key;
    if (key === "") {
      this.#pageMenuPopover.hidden = false;
      this.#pageMenuTrigger.setAttribute("aria-expanded", "true");
      this.#pageMenuPopover.querySelector<HTMLButtonElement>("button")?.focus();
      return;
    }
    const model = this.#model;
    const file = model?.files.find((candidate) => candidate.id === key);
    const row = this.#rows.get(key);
    if (!file || !row) return;
    this.#renderRowMenu(file, row);
    row.menu.querySelector<HTMLButtonElement>(".workspace-menu-popover button")?.focus();
  }

  #closeMenus(restoreFocus: boolean): void {
    const key = this.#openMenu;
    this.#openMenu = undefined;
    this.#pageMenuPopover.hidden = true;
    this.#pageMenuTrigger.setAttribute("aria-expanded", "false");
    if (key) {
      const row = this.#rows.get(key);
      const file = this.#model?.files.find((candidate) => candidate.id === key);
      if (row && file) this.#renderRowMenu(file, row);
      if (restoreFocus) row?.menuTrigger.focus();
    } else if (key === "" && restoreFocus) {
      this.#pageMenuTrigger.focus();
    }
  }

  #open(id: string): void {
    this.#viewerReturn = id;
    if (this.#model) this.#actions.navigate({ ...this.#model.route, file: id });
  }

  #download(id: string): void {
    downloadShared(this.#page, id);
  }

  #openTerminal(file: SharedFile): void {
    if (file.from?.current) this.#actions.openTerminal(file.from.herdr, file.from.current);
  }

  #openSort(): void {
    const model = this.#model;
    if (!model) return;
    const document = this.#document;
    const options = element(document, "div", "sheet-options");
    options.setAttribute("role", "radiogroup");
    options.setAttribute("aria-label", "Sort");
    for (const sort of sharedSorts) {
      const choice = button(document, "", () => {
        this.#closeSheet();
        this.#actions.sort(sort);
      });
      choice.setAttribute("role", "radio");
      choice.setAttribute("aria-checked", String(sort === model.sort));
      if (sort === "agent") {
        const label = element(document, "span", undefined, sharedSortLabels[sort]);
        label.append(element(document, "small", undefined, "Grouped by the terminal that shared them"));
        choice.append(label);
      } else {
        choice.textContent = sharedSortLabels[sort];
      }
      options.append(choice);
    }
    const close = button(document, "Close", () => this.#closeSheet());
    const buttons = element(document, "div", "home-action-buttons");
    buttons.append(close);
    this.#showSheet("Sort shared files", [options, buttons], [], this.#sortButton);
    options.querySelector<HTMLButtonElement>('[aria-checked="true"]')?.focus();
  }

  #confirmDelete(file: SharedFile): void {
    this.#confirm(`Delete ${file.name}?`,
      ["This removes Shepherdr's copy for every device. The file the agent shared from stays where it was."],
      "Delete", [file.id]);
  }

  // #linkedText says which tickets link to files. They keep only the names.
  #linkedText(files: string[], linked: readonly LinkingTicket[]): string {
    if (linked.length === 0) return "";
    const tickets = `${linked.length === 1 ? "Ticket" : "Tickets"} ${numberList(linked.map(({ number }) => number))}`;
    return files.length === 1
      ? ` ${tickets} ${linked.length === 1 ? "links" : "link"} to it and will show only its name.`
      : ` ${tickets} ${linked.length === 1 ? "links" : "link"} to some of them and will show only their names.`;
  }

  #confirmDeleteShown(): void {
    const model = this.#model;
    if (!model) return;
    const shown = this.#shown(model);
    const count = shown.length;
    const from = this.#filterFrom(model, shown);
    const copy = model.route.filter && from
      ? [`This removes the ${count === 1 ? "file" : `${count} files`} shared from `, bold(this.#document, fullName(from)), ", for every device. The agent's own files stay where they were."]
      : [`This removes ${count === 1 ? "this file" : `all ${count} files`} for every device. The agents' own files stay where they were.`];
    const ids = shown.map((file) => file.id);
    this.#confirm(`Delete all ${count} shown?`, copy, count === 1 ? "Delete 1 file" : `Delete ${count} files`, ids);
  }

  // #confirm asks before deleting ids. When a ticket that isn't finished or
  // dropped links to some of them, it names those tickets, and the person may
  // keep those files and delete only the others.
  #confirm(title: string, copy: Array<Node | string>, all: string, ids: string[]): void {
    const document = this.#document;
    const sheet: DeleteSheet = {
      all,
      buttons: element(document, "div", "home-action-buttons"),
      busy: false,
      copy,
      feedback: element(document, "p", "home-action-help"),
      ids,
      linked: element(document, "div", "shared-linked"),
      shown: "",
      text: element(document, "p", "home-action-copy"),
    };
    sheet.feedback.setAttribute("role", "status");
    sheet.feedback.hidden = true;
    // A tap meant for a button that was there before the tickets changed must not
    // press the one there now.
    for (const type of ["mousedown", "click"]) {
      sheet.buttons.addEventListener(type, (event) => {
        if (!tapsIgnored(document)) return;
        event.stopImmediatePropagation();
        event.preventDefault();
      }, true);
    }
    this.#renderDelete(sheet);
    this.#showSheet(title, [sheet.text, sheet.linked, sheet.feedback, sheet.buttons], ids, this.#document.activeElement as HTMLElement | null);
    this.#deleteSheet = sheet;
    sheet.buttons.querySelector<HTMLButtonElement>(".shared-cancel")?.focus();
  }

  // #renderDelete makes the confirmation's words and choices from the tickets
  // there are now, unless they are what it shows already.
  #renderDelete(sheet: DeleteSheet): void {
    if (sheet.busy) return;
    const document = this.#document;
    const { ids } = sheet;
    const linking = this.#model?.ticketsLinking(ids) ?? [];
    const open = linking.filter((ticket) => ticket.open);
    const kept = ids.filter((id) => open.some((ticket) => ticket.files.includes(id)));
    const shown = JSON.stringify([linking.map(({ number }) => number), open.map(({ number, title }) => [number, title]), kept]);
    if (shown === sheet.shown) return;
    const changed = sheet.shown !== "";
    sheet.shown = shown;
    sheet.text.replaceChildren(...sheet.copy, kept.length === 0 ? this.#linkedText(ids, linking) : "");
    sheet.linked.replaceChildren(...(kept.length === 0 ? [] : this.#linkedTickets(ids.length, kept.length, open)));
    const choose = (deleting: string[], linked: boolean) => {
      sheet.busy = true;
      for (const one of sheet.buttons.querySelectorAll("button")) one.disabled = true;
      void this.#actions.remove(deleting, linked).then((result) => {
        if (this.#deleteSheet !== sheet) return;
        sheet.busy = false;
        if (result === "deleted") {
          this.#closeSheet();
          return;
        }
        for (const one of sheet.buttons.querySelectorAll("button")) one.disabled = false;
        sheet.feedback.hidden = false;
        sheet.feedback.textContent = result === "linked"
          ? "A ticket changed, so nothing was deleted. Check the tickets above and choose again."
          : "The files weren't deleted. Try again.";
        this.#renderDelete(sheet);
      });
    };
    const others = ids.filter((id) => !kept.includes(id));
    const actions: HTMLButtonElement[] = [];
    if (kept.length > 0 && others.length > 0) {
      actions.push(button(document, `Skip ${kept.length} linked ${kept.length === 1 ? "file" : "files"}`, () => choose(others, false), "home-action-primary"));
    }
    const all = kept.length === 0 || ids.length === 1 ? sheet.all : ids.length === 2 ? "Delete both" : `Delete all ${ids.length}`;
    actions.push(button(document, all, () => choose(ids, kept.length > 0), actions.length === 0 ? "home-action-primary" : undefined));
    actions.push(button(document, "Cancel", () => this.#closeSheet(), "shared-cancel"));
    const focused = sheet.buttons.contains(document.activeElement);
    sheet.buttons.replaceChildren(...actions);
    if (!changed) return;
    ignoreTaps(document);
    const host = this.#layer.querySelector<HTMLElement>(".shared-sheet");
    if (focused && host) focusSheet(host, actions[actions.length - 1]);
  }

  // #linkedTickets names the tickets that aren't finished or dropped and link to
  // kept of count files. Their titles are only text.
  #linkedTickets(count: number, kept: number, open: readonly LinkingTicket[]): HTMLElement[] {
    const document = this.#document;
    const tickets = open.length === 1 ? "a ticket that isn't" : "tickets that aren't";
    const lead = count === 1
      ? `It's linked to ${tickets} finished or dropped:`
      : kept === count
        ? `${count === 2 ? "Both are" : `All ${count} are`} linked to ${tickets} finished or dropped:`
        : `${kept} of them ${kept === 1 ? "is" : "are"} linked to ${tickets} finished or dropped:`;
    const most = 5;
    const list = element(document, "ul", "shared-linked-tickets");
    for (const ticket of open.slice(0, most)) {
      const item = element(document, "li");
      item.append(element(document, "span", "shared-linked-number", `#${ticket.number}`), " ", element(document, "span", "shared-linked-title", ticket.title));
      list.append(item);
    }
    if (open.length > most) list.append(element(document, "li", "shared-linked-more", `and ${open.length - most} more`));
    const note = count === 1 ? "Linked tickets show only its name once it's deleted." : "Linked tickets show only the names of deleted files.";
    return [element(document, "p", "home-action-copy", lead), list, element(document, "p", "home-action-help", note)];
  }

  #showSheet(title: string, content: HTMLElement[], files: string[], returnFocus: HTMLElement | null): void {
    this.#sheetFiles = files;
    this.#deleteSheet = undefined;
    this.#sheet = openSheet(this.#layer, title, content, () => this.#closeSheet(), returnFocus);
  }

  #closeSheet(): void {
    const close = this.#sheet;
    this.#sheet = undefined;
    this.#sheetFiles = [];
    this.#deleteSheet = undefined;
    close?.();
  }

  #closeViewer(): void {
    if (this.#model) {
      const route = { ...this.#model.route };
      delete route.file;
      this.#actions.navigate(route);
    }
  }

  #renderViewer(model: ListedModel): void {
    const id = model.route.file;
    const file = id ? model.files.find((candidate) => candidate.id === id) : undefined;
    if (id && !file) {
      // The file was deleted or never listed: show the list.
      this.#removeViewer();
      this.#closeViewer();
      return;
    }
    if (!file) {
      this.#removeViewer();
      return;
    }
    this.#viewer.show(file, element(this.#document, "strong", undefined, fromText(file.from, file.from ? model.markHerdr(file.from.herdr) : false)), {
      beside: button(this.#document, "Delete", () => this.#confirmDelete(file)),
      ...(file.from?.current ? { openTerminal: () => this.#openTerminal(file) } : {}),
    });
  }

  #removeViewer(): void {
    if (!this.#viewer.remove()) return;
    const back = this.#viewerReturn ? this.#rows.get(this.#viewerReturn)?.open : undefined;
    this.#viewerReturn = undefined;
    back?.focus({ preventScroll: true });
  }
}
