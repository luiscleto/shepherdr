import { terminalPaste, terminalSubmission } from "./terminal-input";
import { isCommand, keyPurpose, knownAgent, readAgentRow, rowKeyLabel, type KnownAgent } from "./terminal/agent-rows";
import { coreCanSend, keyLabel, spokenKeyLabel, type KeyResult, type KeySelection } from "./terminal/keys";
import { KeysSheet } from "./terminal/keys-sheet";
import { LinkSheet } from "./terminal/link-sheet";
import { doubleTap, ignoreRest, ignoreTaps, sheetClosedSince, sheetJustClosed, tapsIgnored } from "./dom";
import { settingsAction } from "./settings-action";
import { isWheelReport, personInputFilter, type TerminalDimensions } from "./terminal/adapter";
import { BloodtermAdapter } from "./terminal/bloodterm-adapter";
import { terminalReaderForDevice } from "./terminal/device";
import { sendTerminalFiles, uploadStateAfterLastFileRemoved } from "./terminal/file-uploads";
import { terminalOwnershipAction, type TerminalOwnership } from "./terminal/ownership";
import { readerActionAvailability, type ReaderInputState } from "./terminal/reader-availability";
import { ReaderInputQueue } from "./terminal/reader-input";
import { nameMessageAction, ReaderView, readerMessageAction, setIconButton, type ReaderDraft } from "./terminal/reader-view";
import { TerminalSession, type SessionMode } from "./terminal/session";
import { readTerminalView, saveTerminalView } from "./terminal/view-preference";
import { currentlyFrom, sortFiles, unseenCount, type SharedFile, type SharedTerminal } from "./shared-model";
import { SharedFilesAction } from "./shared-view";
import type { SpaceTicketsItem } from "./projects-model";
import { itemLabel } from "./projects-view";
import { CreatedNotice } from "./created-notice";
import type { TicketFilter } from "./tickets-model";
import { ticketsIcon } from "./tickets-view";

export interface TerminalPageTarget {
  // The server's short key for the agent running here, for its shortcut row.
  agentKey?: string;
  agentStatus?: string;
  herdr: "tui" | "core";
  paneID: string;
  terminalID: string;
  title: string;
  workspaceID: string;
}

interface TerminalPageOptions {
  onHome(): void;
  onNotifications?(): void;
  onShared?(): void;
  onFilteredTickets?(filter: TicketFilter): void;
  onNewTicket?(): void;
  onOpenTicket?(number: number): void;
  // shared is the shared files list when the page opens, if one has
  // arrived: files already here bring no notice. Without it, the first list
  // the page is given counts as already here.
  shared?: readonly SharedFile[];
  // draft is Reader's unsent message from this terminal's previous page.
  draft?: ReaderDraft;
  // message goes into the composer, unsent, once the page can take it,
  // after any draft.
  message?: string;
  // since is when the person came to this page, if that was earlier than now.
  since?: number;
}

function element<K extends keyof HTMLElementTagNameMap>(tag: K, className?: string, text?: string): HTMLElementTagNameMap[K] {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

function action(text: string, run: () => void, className?: string): HTMLButtonElement {
  const node = element("button", className, text);
  node.type = "button";
  node.addEventListener("click", run);
  return node;
}

// says is a button's name now: one button can become another, as Release does.
function says(button: Element): string {
  return button.getAttribute("aria-label") ?? button.textContent ?? "";
}

// The size a core terminal keeps while this page controls it (section 4 of
// docs/herdr-core-plan.md).
const coreSizeNote = "While you control here, the Herdr app window shows this screen's size. Release gives it back.";

// A page the browser keeps for Back must not hold its terminal open. Leaving
// closes the terminal page as any leave does, and returning opens it again.
export function closeTerminalWhileCached(target: Window, close: () => void, reopen: () => void): void {
  target.addEventListener("pagehide", event => { if ((event as PageTransitionEvent).persisted) close(); });
  target.addEventListener("pageshow", event => { if ((event as PageTransitionEvent).persisted) reopen(); });
}

export class TerminalPage {
  readonly paneID: string;
  readonly terminalID: string;
  readonly herdr: "tui" | "core";
  #agentStatus: string | undefined;
  #workspaceID: string;
  #host: HTMLElement;
  #surface: HTMLDivElement;
  #title: HTMLHeadingElement;
  #status: HTMLSpanElement;
  #controlAction: HTMLButtonElement;
  #toggle: HTMLButtonElement | undefined;
  #message: HTMLButtonElement | undefined;
  // Opens and closes the terminal's own search. Reader has none.
  #search: HTMLButtonElement;
  #searching = false;
  // Switches what touching the terminal does: open the keyboard, or only what a
  // mouse would. Nothing remembers it for the next visit.
  #mouse: HTMLButtonElement | undefined;
  #touchIsMouse = false;
  #shortcuts: HTMLButtonElement[] = [];
  #keysSheet: KeysSheet | undefined;
  #linkSheet: LinkSheet;
  #savedShortcuts = element("span", "terminal-saved-shortcuts");
  #commandBar = element("nav", "terminal-command-bar");
  #agentBar = element("nav", "terminal-command-bar terminal-agent-bar");
  #agent: KnownAgent | undefined;
  #agentKeys: HTMLButtonElement[] = [];
  #agentCommands: HTMLButtonElement[] = [];
  // What the agent row shows, empty while it is hidden.
  #agentRow = "";
  // Where the header's and the key rows' controls are, and the terminal or Reader
  // above the rows, and when each last moved or came.
  #places = new Map<Node, { place?: string; movedAt: number }>();
  #placesObserver = new ResizeObserver(() => this.#notePlaces());
  // The button a tap began on, and what it said, if it had not just moved then.
  #pressed: { button: Element; says: string } | undefined;
  #finger = false;
  // When Shared from here was last dismissed, so that the terminal is where it was.
  #dismissedAt = -Infinity;
  #mobile: boolean;
  #readerVisible: boolean;
  #reader: ReaderView | undefined;
  #readerInput: ReaderInputQueue | undefined;
  #readerTextQueued = false;
  #terminal: BloodtermAdapter;
  #terminalMount: HTMLDivElement;
  #layoutObserver: ResizeObserver | undefined;
  #session: TerminalSession | undefined;
  #typedRequests = new Set<number>();
  #typingTimer: number | undefined;
  // What told the program that the terminal got or lost the focus and has not
  // arrived.
  #focusReports = new Set<number>();
  // Files go on a connection of their own, so they wait until all of that and
  // everything typed has arrived.
  #filesWait: ((result: "arrived" | "ended" | "unconfirmed") => void) | undefined;
  // What came from the terminal while a key waits for its answer, and whether a
  // person typed any of it. It goes out behind the key, or not at all.
  #kept: string[] = [];
  #keptTyping = false;
  #ownership: TerminalOwnership = "waiting";
  #desiredControl = true;
  #ready = false;
  #destroyed = false;
  #generation = 0;
  #retry: number | undefined;
  #lastDimensions: TerminalDimensions | undefined;
  #hasConnected = false;
  #newOutput = false;
  #uploadAbort: AbortController | undefined;
  #uploadAttempt = 0;
  #uploadState: ReaderInputState = "ready";
  #uploadIntent: "insert" | "submit" = "submit";
  #sharedAction: SharedFilesAction | undefined;
  #ticketsMenu: HTMLElement | undefined;
  #ticketsButton: HTMLButtonElement | undefined;
  #ticketsPopover: HTMLElement | undefined;
  #ticketsItems = "";
  // On a narrow screen the header's buttons are in a strip that More opens.
  #more: HTMLButtonElement;
  #moreDot = element("span", "terminal-more-dot");
  #strip = element("div", "terminal-header-strip");
  // When the Tickets menu opened in the strip's place or got other items, so that
  // they are now where something else was. The strip itself opens where nothing was,
  // and a double tap on More lands on More again.
  #ticketsChangedAt = -Infinity;
  #headerKeydown = (event: KeyboardEvent): void => {
    if (event.key !== "Escape") return;
    if (!this.#stripOpen() && this.#ticketsPopover?.hidden !== false) {
      // In the search's box the search does that itself, and in the terminal the key
      // is the program's.
      if (!this.#searching || !(event.target as Element).closest(".terminal-header")) return;
      event.preventDefault();
      return this.#terminal.search(false);
    }
    event.preventDefault();
    this.#closeTickets(true);
    this.#closeStrip(true);
  };
  #headerPointerdown = (event: Event): void => {
    const target = event.target as Node | null;
    if (!this.#ticketsMenu?.contains(target)) this.#closeTickets(false);
    if (!this.#strip.contains(target) && !this.#more.contains(target)) this.#closeStrip(false);
  };
  // #notices are over the top of the terminal, one below the other, so the terminal
  // keeps its size. The header's strip and menus open over them.
  #notices = element("div", "terminal-notices");
  // createdNotice is for tickets created from here.
  readonly createdNotice: CreatedNotice;
  #sharedNotice: HTMLDivElement | undefined;
  #sharedNoticeText: HTMLSpanElement | undefined;
  #sharedShow: HTMLButtonElement | undefined;
  // The files known before this visit, once a list has arrived.
  #sharedKnown: Set<string> | undefined;
  #sharedDismissed = new Set<string>();
  #pendingMessage: string | undefined;
  // focusFrom is when the person came here or asked for control. If a sheet has
  // closed since, they may still be typing what was for it, so a terminal that
  // connects then leaves the focus to them.
  #focusFrom: number;
  #visibilityChanged = (): void => {
    this.#session?.inView(document.visibilityState === "visible");
    this.#fitAgain();
  };
  #viewportChanged = (): void => {
    if (this.#mobile && window.visualViewport) {
      this.#host.style.height = `${window.visualViewport.height}px`;
      this.#host.style.top = `${window.visualViewport.offsetTop}px`;
    }
    this.#layout();
  };

  constructor(host: HTMLElement, target: TerminalPageTarget, options: TerminalPageOptions) {
    this.#host = host;
    this.#focusFrom = options.since ?? Date.now();
    this.#agentStatus = target.agentStatus;
    this.#agent = knownAgent(target.agentKey);
    this.paneID = target.paneID;
    this.terminalID = target.terminalID;
    this.herdr = target.herdr;
    this.#workspaceID = target.workspaceID;
    this.#mobile = terminalReaderForDevice();
    // On a phone, swipes navigate Herdr TUI history, and none is kept here. Herdr
    // Core has no scroll command, so a core terminal keeps history here everywhere,
    // which starts with core's.
    const core = target.herdr === "core";
    this.#terminal = new BloodtermAdapter(this.#mobile && !core ? 0 : 50_000, !core, this.#mobile);
    this.#readerVisible = this.#mobile && (readTerminalView() ?? "reader") === "reader";
    const header = element("header", "terminal-header");
    const title = element("div", "terminal-title");
    this.#title = element("h1", undefined, target.title);
    this.#status = element("span", "terminal-connection");
    title.append(this.#title, this.#status);
    this.#controlAction = action("Control", () => this.#ownershipAction(), "terminal-control-action");
    this.#controlAction.hidden = true;
    const settings = settingsAction(document, () => options.onNotifications?.(), "terminal-notifications");
    this.#more = this.#mountStrip();
    this.#search = action("", () => this.#terminal.search(!this.#searching), "terminal-search");
    setIconButton(this.#search, "Search", "search");
    header.append(action("Home", options.onHome, "terminal-home"), title, this.#search, this.#more, this.#strip);
    if (options.onFilteredTickets) this.#strip.append(this.#mountTickets(options.onFilteredTickets, options.onNewTicket));
    if (options.onShared) {
      const openShared = options.onShared;
      this.#sharedAction = new SharedFilesAction(document, openShared, "terminal-shared", "Shared files from this terminal");
      this.#strip.append(this.#sharedAction.element);
    }
    if (this.#mobile) {
      this.#toggle = action("", () => this.#switchView(), "terminal-view-toggle");
      this.#strip.append(this.#toggle);
    }
    this.#strip.append(settings);
    this.#surface = element("div", "terminal-production-surface");
    this.#surface.setAttribute("aria-label", target.title);
    this.#terminalMount = element("div", "terminal-full-mount");
    this.#guardHeldKeys();
    // A person typing or pasting here; the terminal's own replies to a
    // program reach onData too, but they are not a person's input.
    const personInput = personInputFilter();
    for (const type of ["keydown", "keyup", "beforeinput", "paste"] as const) {
      this.#terminalMount.addEventListener(type, (event) => {
        // The terminal's search has its own box.
        if ((event.target as Element).closest(".bt-find")) return;
        const person = personInput(type);
        if (!this.#canType()) return;
        if (this.#readerInput?.keyWaits()) this.#keptTyping ||= type !== "keyup";
        else if (person) this.#fitAgain();
      }, true);
    }
    this.#guardTaps(header, options.since ?? -Infinity);
    this.#watch(this.#surface, ...header.querySelectorAll("button"));
    this.#surface.append(this.#terminalMount);
    if (options.onShared) this.#notices.append(this.#mountSharedNotice(options.onShared));
    this.createdNotice = new CreatedNotice(this.#notices, (number) => options.onOpenTicket?.(number));
    this.#surface.append(this.#notices);
    host.className = `terminal-screen ${this.#mobile ? "terminal-reader-page terminal-shared-page" : "terminal-desktop-page"}`;
    host.replaceChildren(header, this.#surface);
    this.#linkSheet = new LinkSheet(host);
    if (this.#mobile) this.#mountReader();
    else this.#readerInput = new ReaderInputQueue({
      onFailed: () => undefined, onForwarded: () => undefined, onLog: () => undefined,
      onOccupied: () => undefined, onSending: () => undefined, onUncertain: () => undefined,
      onState: () => this.#render(), onKeyResult: result => this.#keyDone(result),
    }, { session: () => this.#ownership === "controlling" ? this.#session : undefined,
      occupied: () => this.#ownership === "occupied", acquire: takeover => this.#acquire(takeover), core: this.herdr === "core" });
    this.#mountKeyActions();
    this.#present();
    this.#render();
    document.addEventListener("visibilitychange", this.#visibilityChanged);
    void this.#mountTerminal();
    if (options.shared) this.setShared(options.shared);
    if (options.draft) this.#reader?.restoreDraft(options.draft);
    if (options.message) this.#fillMessage(options.message);
  }

  // #guardHeldKeys ignores the repeats of a key that was pressed elsewhere and is
  // still down when the terminal gets the focus, such as the one that closed a
  // sheet over it or opened this page.
  #guardHeldKeys(): void {
    const pressed = new Set<string>();
    this.#terminalMount.addEventListener("keydown", event => {
      if (!event.repeat) pressed.add(event.code);
      else if (!pressed.has(event.code)) {
        event.stopImmediatePropagation();
        event.preventDefault();
      }
    }, true);
    this.#terminalMount.addEventListener("keyup", event => pressed.delete(event.code), true);
    this.#terminalMount.addEventListener("focusout", () => pressed.clear());
  }

  // #watch keeps the places of controls that were just added. Their first place is
  // news to the person, except while the page is being built, before its Keys
  // sheet.
  #watch(...controls: HTMLElement[]): void {
    const movedAt = this.#keysSheet ? Date.now() : -Infinity;
    for (const control of controls) {
      this.#places.set(control, { movedAt });
      this.#placesObserver.observe(control);
    }
  }

  // #notePlaces notes what moved, whatever moved it. Nothing here moves without
  // something watched changing its size, so it runs whenever one does. A row that
  // the person scrolls has not moved.
  #notePlaces(): void {
    for (const [node, known] of this.#places) {
      const control = node as HTMLElement;
      if (!control.isConnected) {
        this.#places.delete(control);
        this.#placesObserver.unobserve(control);
        continue;
      }
      const place = [control.offsetLeft, control.offsetTop, control.offsetWidth, control.offsetHeight].join();
      if (known.place !== undefined && known.place !== place) known.movedAt = Date.now();
      known.place = place;
    }
  }

  // #justMoved says that what was tapped moved or came so lately that the tap may
  // be meant for what was there before. A tap that began on the same button before
  // it moved is meant for it: the tap itself can close the keyboard, which moves
  // everything. The notices stay at the top of the terminal when its end moves.
  #justMoved(event: Event): boolean {
    if (Date.now() - this.#ticketsChangedAt < doubleTap && this.#strip.contains(event.target as Node)) return true;
    this.#notePlaces();
    if (event.type === "click" && this.#pressed) {
      const button = (event.target as Element).closest("button");
      if (button === this.#pressed.button && says(button) === this.#pressed.says) return false;
    }
    for (let node = event.target as Node | null; node && node !== this.#notices; node = node.parentNode) {
      const known = this.#places.get(node);
      if (known) return Date.now() - known.movedAt < doubleTap;
    }
    return false;
  }

  #tapBegan = (event: Event): void => {
    this.#finger = (event as PointerEvent).pointerType === "touch";
    const button = (event.target as Element).closest("button");
    this.#pressed = button && !this.#justMoved(event) ? { button, says: says(button) } : undefined;
  };

  // #guardTaps ignores a tap meant for what was here before: the second half of a
  // double tap that opened this page, at opened, or closed a sheet, menu or notice
  // over it, and a tap on what has #justMoved. It would press a key, or send
  // Msg.
  #guardTaps(header: HTMLElement, opened: number): void {
    const justOpened = () => Date.now() - opened < doubleTap;
    document.addEventListener("pointerdown", this.#tapBegan, true);
    for (const part of [header, this.#commandBar, this.#agentBar, this.#surface]) {
      part.addEventListener("click", event => {
        const moved = this.#justMoved(event);
        this.#pressed = undefined;
        if (!moved && (part === header || !justOpened() && !tapsIgnored(document))) return;
        event.stopImmediatePropagation();
        event.preventDefault();
      }, true);
    }
    // A program can ask for taps on the terminal itself. On a desktop, such a
    // click still gives the terminal the focus, and nothing else, and one that
    // closes a menu is an ordinary click. A drag that has begun goes on.
    const justClosed = () => this.#mobile ? tapsIgnored(document) : sheetJustClosed(document) || Date.now() - this.#dismissedAt < doubleTap;
    let dragging = false;
    for (const type of ["mousemove", "mousedown"] as const) {
      this.#terminalMount.addEventListener(type, event => {
        if (type === "mousemove" && dragging && event.buttons !== 0) return;
        const ignored = justOpened() || justClosed() || this.#justMoved(event);
        dragging = type === "mousedown" && !ignored;
        if (!ignored) return;
        event.stopImmediatePropagation();
        if (type === "mousemove") return;
        event.preventDefault();
        if (!this.#mobile) this.#terminal.focus();
      }, true);
    }
    // bloodterm takes a tap from the touch itself, before the browser makes a click
    // of it. The browser still scrolls with that finger.
    this.#terminalMount.addEventListener("touchstart", event => {
      if (justOpened() || justClosed() || this.#justMoved(event)) event.stopImmediatePropagation();
    }, { capture: true, passive: true });
  }

  // draft is Reader's unsent message and pending files, for this terminal's
  // next page. A desktop page has no composer of its own. A message whose
  // files are sending is not a draft: its result is not known yet. While they
  // still wait for typed letters, nothing has gone out, and nothing will.
  draft(): ReaderDraft | undefined {
    if (this.#uploadState === "requesting" && !this.#filesWait) return undefined;
    const draft = this.#reader?.draft();
    return draft?.text || draft?.files.length ? draft : undefined;
  }

  // #mountStrip is More, which opens and closes the strip. The style shows it
  // only where the buttons don't fit beside the title, and the strip's buttons
  // in the header everywhere else.
  #mountStrip(): HTMLButtonElement {
    const more = action("⋮", () => {
      if (this.#stripOpen()) return this.#closeStrip(false);
      more.setAttribute("aria-expanded", "true");
    }, "terminal-more");
    more.title = "More";
    more.setAttribute("aria-expanded", "false");
    this.#strip.id = "terminal-header-strip";
    more.setAttribute("aria-controls", this.#strip.id);
    this.#moreDot.setAttribute("aria-hidden", "true");
    this.#moreDot.hidden = true;
    more.setAttribute("aria-label", "More");
    more.append(this.#moreDot);
    // A choice closes the strip before the button acts, so what it opens
    // returns focus to More and not to a button that is gone. The rest of a double
    // tap must not press that either, such as beside a sheet, which closes it.
    this.#strip.addEventListener("click", (event) => {
      if (!this.#stripOpen() || !(event.target as Element).closest("button")) return;
      this.#closeStrip(true);
      ignoreRest(document, tapsIgnored);
    }, true);
    document.addEventListener("keydown", this.#headerKeydown, true);
    document.addEventListener("pointerdown", this.#headerPointerdown, true);
    return more;
  }

  #stripOpen(): boolean { return this.#more.getAttribute("aria-expanded") === "true"; }

  #closeStrip(restoreFocus: boolean): void {
    if (!this.#stripOpen()) return;
    this.#more.setAttribute("aria-expanded", "false");
    ignoreTaps(document);
    if (restoreFocus) this.#more.focus({ preventScroll: true });
  }

  // #renderMore says on More what the buttons behind it would show.
  #renderMore(newFiles: number): void {
    this.#moreDot.hidden = newFiles === 0;
    this.#more.setAttribute("aria-label", newFiles === 0 ? "More" : `More, ${newFiles} new shared ${newFiles === 1 ? "file" : "files"}`);
  }

  // #mountTickets is the button whose menu has New ticket and opens the tickets of
  // this terminal's space. It shows once setTickets says the terminal has one.
  #mountTickets(open: (filter: TicketFilter) => void, create: (() => void) | undefined): HTMLElement {
    const menu = element("div", "workspace-menu terminal-tickets");
    menu.hidden = true;
    const trigger = action("", () => {
      const popover = this.#ticketsPopover!;
      if (!popover.hidden) return this.#closeTickets(false);
      this.#ticketsReturn = document.activeElement === this.#more ? this.#more : trigger;
      if (this.#ticketsReturn === this.#more) this.#ticketsChangedAt = Date.now();
      popover.hidden = false;
      trigger.setAttribute("aria-expanded", "true");
      popover.querySelector("button")?.focus({ preventScroll: true });
    }, "shared-files-action terminal-tickets-button");
    trigger.title = "Tickets";
    trigger.setAttribute("aria-label", "Tickets");
    trigger.setAttribute("aria-haspopup", "menu");
    trigger.setAttribute("aria-expanded", "false");
    trigger.append(ticketsIcon(document));
    const popover = element("div", "workspace-menu-popover");
    popover.setAttribute("role", "menu");
    popover.hidden = true;
    menu.append(trigger, popover);
    this.#ticketsMenu = menu;
    this.#ticketsButton = trigger;
    this.#ticketsPopover = popover;
    this.#openTickets = open;
    this.#newTicket = create;
    return menu;
  }

  #openTickets: ((filter: TicketFilter) => void) | undefined;
  #newTicket: (() => void) | undefined;
  #ticketsReturn: HTMLButtonElement | undefined;

  #closeTickets(restoreFocus: boolean): void {
    if (!this.#ticketsPopover || this.#ticketsPopover.hidden) return;
    this.#ticketsPopover.hidden = true;
    ignoreTaps(document);
    this.#ticketsButton?.setAttribute("aria-expanded", "false");
    if (restoreFocus) this.#ticketsReturn?.focus({ preventScroll: true });
  }

  // setTickets gives the Tickets button its space's items, after New ticket. A
  // terminal outside every space has undefined, and no button.
  setTickets(items: readonly SpaceTicketsItem[] | undefined): void {
    const key = JSON.stringify(items) ?? "";
    if (!this.#ticketsMenu || key === this.#ticketsItems) return;
    this.#ticketsItems = key;
    this.#ticketsMenu.hidden = items === undefined;
    if (!this.#ticketsPopover!.hidden) this.#ticketsChangedAt = Date.now();
    const focused = this.#ticketsPopover!.contains(document.activeElement);
    const item = (label: Array<Node | string>, restoreFocus: boolean, run: () => void) => {
      const node = action("", () => {
        this.#closeTickets(restoreFocus);
        if (this.#ticketsReturn === this.#more) ignoreRest(document, tapsIgnored);
        run();
      });
      node.setAttribute("role", "menuitem");
      node.append(...label);
      return node;
    };
    this.#ticketsPopover!.replaceChildren(
      ...(items ? [item(["New ticket"], true, () => this.#newTicket?.())] : []),
      ...(items ?? []).map((one) => item(itemLabel(document, one), false, () => this.#openTickets?.(one.filter))));
    if (items === undefined) this.#closeTickets(false);
    else if (focused) this.#ticketsPopover!.querySelector("button")?.focus({ preventScroll: true });
  }

  #sharedTerminal(): SharedTerminal {
    return { herdr: this.herdr, paneID: this.paneID, terminalID: this.terminalID };
  }

  // The notice for files this terminal shares while the page is open.
  #mountSharedNotice(openShared: () => void): HTMLDivElement {
    const notice = element("div", "reader-history-banner shared-here-banner");
    notice.hidden = true;
    const text = element("span");
    text.setAttribute("role", "status");
    const show = action("Show files", openShared);
    const dismiss = element("button", "reader-history-close reader-icon-button");
    dismiss.type = "button";
    setIconButton(dismiss, "Dismiss", "close");
    dismiss.addEventListener("click", () => {
      for (const id of this.#sharedArrivals) this.#sharedDismissed.add(id);
      notice.hidden = true;
      this.#dismissedAt = Date.now();
      ignoreTaps(document);
    });
    notice.append(text, show, dismiss);
    this.#sharedNotice = notice;
    this.#sharedNoticeText = text;
    this.#sharedShow = show;
    return notice;
  }

  #sharedArrivals: string[] = [];

  // setShared shows this terminal's unseen count and a notice for files it
  // shared during this visit.
  setShared(files: readonly SharedFile[]): void {
    this.#sharedKnown ??= new Set(files.map((file) => file.id));
    const known = this.#sharedKnown;
    const here = this.#sharedTerminal();
    const mine = files.filter((file) => currentlyFrom(file, here));
    const unseen = unseenCount(mine);
    this.#sharedAction?.setCount(unseen);
    if (this.#sharedAction) this.#renderMore(unseen);
    const arrivals = sortFiles(mine.filter((file) => !known.has(file.id) && !this.#sharedDismissed.has(file.id)), "newest");
    this.#sharedArrivals = arrivals.map((file) => file.id);
    const notice = this.#sharedNotice;
    const text = this.#sharedNoticeText;
    if (!notice || !text) return;
    notice.hidden = arrivals.length === 0;
    if (arrivals.length === 0) return;
    text.replaceChildren("Shared from here: ", element("strong", undefined, arrivals[0].name));
    if (arrivals.length > 1) text.append(` and ${arrivals.length - 1} more`);
  }

  // fillMessage puts text in the composer without sending it. On a phone
  // that is Reader's composer, after any text already there; on a desktop, whose terminal takes typing
  // directly, it is pasted at the cursor once this page controls the
  // terminal, without Enter.
  #fillMessage(text: string): void {
    if (this.#mobile && this.#reader) {
      if (!this.#readerVisible) this.#switchView();
      this.#reader.showComposer();
      this.#reader.appendText(text);
      return;
    }
    this.#pendingMessage = text;
  }

  updateTarget(title: string, agentStatus?: string, agentKey?: string): void {
    this.#title.textContent = title;
    this.#surface.setAttribute("aria-label", title);
    this.#agentStatus = agentStatus;
    if (agentKey !== this.#agent?.key) {
      this.#agent = knownAgent(agentKey);
      this.#keysSheet?.setAgent(this.#agent);
      this.#renderAgentRow();
    }
    this.#render();
  }

  destroy(): void {
    this.#destroyed = true;
    this.#generation++;
    this.createdNotice.hide();
    document.removeEventListener("keydown", this.#headerKeydown, true);
    document.removeEventListener("pointerdown", this.#headerPointerdown, true);
    document.removeEventListener("pointerdown", this.#tapBegan, true);
    if (this.#retry !== undefined) window.clearTimeout(this.#retry);
    this.#retry = undefined;
    void this.#session?.disconnect();
    this.#session = undefined;
    this.#readerInput?.clearTarget();
    if (this.#typingTimer !== undefined) window.clearTimeout(this.#typingTimer);
    this.#typedRequests.clear();
    this.#uploadAttempt++;
    this.#uploadAbort?.abort();
    this.#layoutObserver?.disconnect();
    this.#placesObserver.disconnect();
    document.removeEventListener("visibilitychange", this.#visibilityChanged);
    window.visualViewport?.removeEventListener("resize", this.#viewportChanged);
    window.visualViewport?.removeEventListener("scroll", this.#viewportChanged);
    this.#reader?.destroy();
    this.#keysSheet?.destroy();
    this.#linkSheet.destroy();
    this.#terminal.destroy();
    this.#host.replaceChildren();
    this.#host.style.height = "";
    this.#host.style.top = "";
  }

  #mountReader(): void {
    const mount = element("div", "terminal-reader-mount");
    this.#surface.append(mount);
    const reader = new ReaderView(mount, {
      onLog: () => undefined,
      onStatus: () => undefined,
      onNewOutput: (available) => { this.#newOutput = available; this.#render(); },
      onPendingFilesEmpty: () => {
        const previous = this.#uploadState;
        this.#uploadState = uploadStateAfterLastFileRemoved(this.#uploadState);
        if (previous !== this.#uploadState) reader.clearInputRecovery();
        this.#render();
      },
      onLayout: () => this.#layout(),
      onOpenTerminal: () => { if (this.#readerVisible) this.#switchView(); },
      onInsertFiles: () => { void this.#sendFiles("insert", false); return true; },
      onSubmit: (text, files) => {
        if (this.#readerInput?.state() !== "ready") return false;
        if (files.length) { void this.#sendFiles("submit", false); return true; }
        this.#readerTextQueued = true;
        this.#terminal.finishInput();
        this.#fitAgain();
        const accepted = this.#readerInput?.enqueueBatch(terminalSubmission(text)) ?? false;
        if (!accepted) this.#readerTextQueued = false;
        return accepted;
      },
    }, { collapsibleComposer: true, endpoint: "/api/terminal/read", herdr: this.herdr });
    this.#reader = reader;
    this.#notices.prepend(reader.historyHint);
    const input = new ReaderInputQueue({
      onFailed: (message) => reader.inputFailed(message, () => { void input.retry(false); }),
      onForwarded: () => {
        reader.inputForwarded(this.#readerTextQueued);
        if (this.#readerTextQueued) reader.hideComposer();
        this.#readerTextQueued = false;
        this.#render();
      },
      onLog: () => undefined,
      onKeyResult: result => this.#keyDone(result),
      onOccupied: (message) => reader.inputOccupied(message, () => {
        if (window.confirm("Take control? The current controller will lose input.")) void input.retry(true);
      }),
      onSending: (count) => reader.inputSending(count),
      onState: () => this.#render(),
      onUncertain: (message) => {
        this.#readerTextQueued = false;
        reader.inputUncertain(message + this.#dropKept(), () => input.dismissUncertain());
      },
    }, {
      session: () => this.#ownership === "controlling" ? this.#session : undefined,
      occupied: () => this.#ownership === "occupied",
      acquire: (takeover) => this.#acquire(takeover),
      typing: () => this.#typedRequests.size > 0,
      core: this.herdr === "core",
    });
    this.#readerInput = input;
    this.#message = readerMessageAction(() => {
      if (this.#readerVisible) reader.showComposer();
      else reader.showFileInsertion();
    });
    reader.setPresentation(this.#readerVisible);
    void reader.open(this.paneID, this.terminalID);
  }

  #mountKeyActions(): void {
    const controls = this.#commandBar;
    controls.setAttribute("aria-label", "Terminal commands");
    if (this.#message) controls.append(this.#message);
    if (this.#mobile) {
      this.#mouse = action("", () => {
        this.#touchIsMouse = !this.#touchIsMouse;
        this.#present();
        this.#terminal.touchAsMouse(this.#touchIsMouse);
      }, "terminal-write-text terminal-view-toggle");
      controls.append(this.#mouse);
    }
    const sendKeys = action("Keys", () => this.#keysSheet?.open(), "terminal-send-keys");
    const enter = action("Enter", () => this.#sendKey({ base: "enter" }));
    enter.setAttribute("aria-label", "Enter");
    this.#shortcuts.push(enter);
    controls.append(sendKeys, this.#controlAction, this.#savedShortcuts);
    this.#watch(...controls.querySelectorAll("button"), enter);
    this.#agentBar.hidden = true;
    // A finger on a key leaves the focus in what is typed in, so the phone's
    // keyboard stays for what comes after the key. A program that asked is also not
    // told of a lost focus, for which Herdr Core would hold the key for 3 s.
    for (const row of [this.#savedShortcuts, this.#agentBar]) {
      row.addEventListener("mousedown", event => {
        if (this.#finger && document.activeElement?.matches("input, textarea")) event.preventDefault();
      });
      // A key that is off hears no mousedown.
      row.addEventListener("touchend", event => {
        const off = (event.target as Element).closest("button:disabled");
        if (off && event.cancelable && document.activeElement?.matches("input, textarea")) event.preventDefault();
      }, { passive: false });
    }
    this.#host.append(controls, this.#agentBar);
    this.#renderAgentRow();
    this.#keysSheet = new KeysSheet(this.#host, {
      send: key => this.#sendKey(key),
      changed: keys => {
        this.#shortcuts = [enter];
        this.#savedShortcuts.replaceChildren();
        for (const key of keys) {
          if (this.herdr === "core" && !coreCanSend(key)) continue;
          const label = keyLabel(key);
          const shortcut = action(key.base === "backspace" ? label.replace("Backspace", "⌫") : label, () => this.#sendKey(key));
          if (key.base === "backspace") shortcut.setAttribute("aria-label", label);
          this.#shortcuts.push(shortcut);
          this.#savedShortcuts.append(shortcut);
          this.#watch(shortcut);
        }
        this.#savedShortcuts.insertBefore(enter, this.#savedShortcuts.children.item(1));
        this.#render();
      },
      agentChanged: () => this.#renderAgentRow(),
      dismiss: () => this.#readerInput?.dismissUncertain(),
      core: this.herdr === "core",
    });
    this.#keysSheet.setAgent(this.#agent);
  }

  // The row under the shortcut bar for the agent running here. It is rebuilt
  // only when what it shows changes, so a finger on it keeps its button.
  #renderAgentRow(): void {
    const agent = this.#agent;
    const items = agent ? readAgentRow(agent).filter(item => isCommand(item) || this.herdr !== "core" || coreCanSend(item)) : [];
    const row = agent && items.length ? JSON.stringify([agent.key, items]) : "";
    if (row === this.#agentRow) return;
    this.#agentRow = row;
    this.#agentKeys = [];
    this.#agentCommands = [];
    this.#agentBar.replaceChildren();
    this.#agentBar.hidden = row === "";
    this.#commandBar.classList.toggle("above-agent-row", row !== "");
    if (!agent || row === "") return;
    this.#agentBar.setAttribute("aria-label", `${agent.name} shortcuts`);
    if (agent.accent) this.#agentBar.style.setProperty("--agent", agent.accent);
    else this.#agentBar.style.removeProperty("--agent");
    for (const item of items) {
      if (isCommand(item)) {
        const command = action(item.command, () => this.#tapCommand(item.command), "agent-command");
        this.#agentCommands.push(command);
        this.#agentBar.append(command);
        continue;
      }
      const label = rowKeyLabel(item);
      const purpose = keyPurpose(agent.key, item);
      const shortcut = action(item.base === "backspace" ? label.replace("Backspace", "⌫") : label, () => this.#sendKey(item));
      shortcut.setAttribute("aria-label", [spokenKeyLabel(label), purpose].filter(Boolean).join(", "));
      if (purpose) shortcut.append(element("small", undefined, purpose));
      this.#agentKeys.push(shortcut);
      this.#agentBar.append(shortcut);
    }
    this.#agentBar.scrollLeft = 0;
    this.#watch(...this.#agentKeys, ...this.#agentCommands);
    this.#render();
  }

  // A command is never sent. Reader fills an empty message; the full terminal
  // gets it at the cursor, as Insert files does, without Enter.
  #tapCommand(command: string): void {
    if (this.#readerVisible) { this.#reader?.fillCommand(command); return; }
    if (!this.#canTypeCommand()) return;
    this.#terminal.finishInput();
    if (this.#readerInput?.keyWaits()) this.#keptTyping = true;
    else this.#fitAgain();
    this.#type(terminalPaste(command));
    if (!this.#mobile) this.#terminal.focus();
  }

  #canTypeCommand(): boolean { return this.#uploadState === "ready" && this.#canType(); }

  #canSendKey(): boolean {
    return this.#ownership === "controlling" && this.#uploadState === "ready" && this.#readerInput?.state() === "ready";
  }

  #sendKey(key: KeySelection): void {
    if (!this.#canSendKey()) return;
    this.#terminal.finishInput();
    this.#fitAgain();
    this.#readerInput?.sendKey(key);
  }

  // Herdr Core can hold a key for seconds, and what was typed after it must not go
  // out if it fails, so that waits here.
  #keyDone(result: KeyResult): void {
    if (result === "accepted") {
      const kept = this.#kept;
      this.#forgetKept();
      for (const data of kept) this.#send(data);
    }
    this.#keysSheet?.result(result, this.#dropKept());
  }

  // #dropKept gives what to say about it, if a person typed any.
  #dropKept(): string {
    const typed = this.#keptTyping && this.#kept.length > 0;
    this.#forgetKept();
    return typed ? " What you typed after it was not sent." : "";
  }

  #forgetKept(): void {
    this.#kept = [];
    this.#keptTyping = false;
  }

  // Herdr Core gives the terminal the size of the viewer used last. While
  // this page is in view and controlling, the server keeps this screen's size
  // against the Herdr app window. Taking control, coming back into view,
  // switching views and this screen's own input ask for it again, so the
  // latest person's input decides between two Shepherdr screens; the server
  // skips an unchanged size. Going out of view lets the size go.
  #fitAgain(): void {
    if (this.herdr === "core" && this.#ownership === "controlling" && this.#lastDimensions) {
      this.#session?.resizeAgain(this.#lastDimensions, document.visibilityState === "visible");
    }
  }

  async #mountTerminal(): Promise<void> {
    await this.#terminal.mount(this.#terminalMount, {
      onData: (data) => this.#type(data),
      onResize: (dimensions) => {
        this.#lastDimensions = dimensions;
        if (this.#ownership === "controlling") this.#session?.resize(dimensions);
        if (!this.#hasConnected && this.#ready) void this.#connect(this.#desiredControl ? "control" : "observe");
      },
      // A core terminal scrolls in the page; Herdr Core has no scroll command.
      onScroll: this.herdr === "core" ? undefined : (scroll) => this.#canType() && this.#session?.scroll(scroll) === true,
      onLink: (uri) => this.#linkSheet.open(uri),
      onSearch: (open) => {
        this.#searching = open;
        if (!open) ignoreTaps(document);
        this.#render();
      },
    });
    if (this.#destroyed) { this.#terminal.destroy(); return; }
    this.#ready = true;
    if (this.#mobile) {
      this.#layoutObserver = new ResizeObserver(() => this.#layout());
      this.#layoutObserver.observe(this.#surface);
      const scroll = this.#surface.querySelector(".reader-scroll");
      if (scroll) this.#layoutObserver.observe(scroll);
      window.visualViewport?.addEventListener("resize", this.#viewportChanged);
      window.visualViewport?.addEventListener("scroll", this.#viewportChanged);
    }
    this.#viewportChanged();
    this.#present();
    this.#render();
    if (this.#lastDimensions && !this.#hasConnected) void this.#connect(this.#desiredControl ? "control" : "observe");
  }

  #type(data: string): void {
    if (!this.#canType()) return;
    if (!this.#readerInput?.keyWaits()) this.#send(data);
    // The key may end the program, and the shell would show wheel reports as text.
    else if (!isWheelReport(data)) this.#kept.push(data);
  }

  #send(data: string): void {
    const requestID = this.#session?.input(data);
    if (!this.#mobile || requestID === undefined) return;
    // A key, a message or files tapped now wait for what a person typed. Only files
    // wait for the terminal's own word that it got or lost the focus, too.
    if (data === "\x1b[I" || data === "\x1b[O") this.#focusReports.add(requestID);
    else {
      this.#typedRequests.add(requestID);
      if (this.#typingTimer === undefined) this.#waitForTyping();
    }
  }

  #layout(): void {
    if (!this.#ready || this.#destroyed) return;
    const height = this.#reader?.contentHeight();
    if (height !== undefined && Number.isFinite(height) && height > 0) this.#terminalMount.style.height = `${height}px`;
    this.#terminal.fit();
  }

  #switchView(): void {
    if (this.#uploadState === "requesting") return;
    this.#readerVisible = !this.#readerVisible;
    saveTerminalView(this.#readerVisible ? "reader" : "terminal");
    this.#reader?.setPresentation(this.#readerVisible);
    this.#present();
    this.#render();
    this.#fitAgain();
  }

  #present(): void {
    this.#terminalMount.style.visibility = this.#readerVisible ? "hidden" : "visible";
    this.#terminalMount.inert = this.#readerVisible;
    this.#terminalMount.style.pointerEvents = this.#readerVisible ? "none" : "auto";
    if (this.#toggle) setIconButton(this.#toggle, this.#readerVisible ? "Full terminal" : "Reader", this.#readerVisible ? "terminal" : "phone");
    if (this.#message) nameMessageAction(this.#message, this.#readerVisible);
    if (this.#mouse) {
      setIconButton(this.#mouse, "Use touch as a mouse", this.#touchIsMouse ? "mouse" : "keyboard");
      this.#mouse.setAttribute("aria-pressed", String(this.#touchIsMouse));
      this.#mouse.hidden = this.#readerVisible;
    }
    if (this.#readerVisible && this.#searching) this.#terminal.search(false);
    this.#terminal.setInputEnabled(this.#canType());
  }

  #canType(): boolean {
    return !this.#readerVisible && this.#ownership === "controlling" && this.#uploadState !== "requesting" &&
      (this.#readerInput?.state() === "ready" || this.#readerInput?.keyWaits() === true);
  }

  async #connect(mode: SessionMode): Promise<boolean> {
    if (this.#destroyed || !this.#lastDimensions) return false;
    const generation = ++this.#generation;
    this.#hasConnected = true;
    if (this.#retry !== undefined) window.clearTimeout(this.#retry);
    this.#retry = undefined;
    const previous = this.#session;
    this.#session = undefined;
    if (previous) this.#readerInput?.disconnected(previous);
    this.#unconfirmedTyping();
    this.#forgetFocusReports();
    this.#ownership = mode === "observe" ? (this.#ownership === "occupied" ? "occupied" : "waiting") : "requesting";
    this.#render();
    await previous?.disconnect();
    if (this.#destroyed || generation !== this.#generation) return false;
    return new Promise<boolean>((resolve) => {
      let received = false;
      let lastStatus = "";
      const session = new TerminalSession(mode, {
        onFrame: (frame, bytes) => {
          if (this.#session !== session) return;
          this.#terminal.receiveDimensions({ cols: frame.width, rows: frame.height }, mode !== "observe");
          if (frame.full) this.#terminal.replace(bytes);
          else this.#terminal.write(bytes);
          this.#reader?.refreshSoon();
          if (received) return;
          received = true;
          session.inView(document.visibilityState === "visible");
          if (mode !== "observe") {
            this.#ownership = "controlling";
            if (this.#lastDimensions) session.resize(this.#lastDimensions);
            this.#fitAgain();
          }
          else if (this.#ownership !== "occupied") this.#ownership = "observing";
          this.#render();
          if (!this.#mobile && mode !== "observe") {
            // Whoever types in the search goes on with that.
            const searches = this.#searching && this.#terminalMount.contains(document.activeElement);
            if (!sheetClosedSince(document, this.#focusFrom) && !searches) this.#terminal.focus();
            const message = this.#pendingMessage;
            this.#pendingMessage = undefined;
            if (message && this.#canType()) this.#terminal.paste(message);
          }
          resolve(mode !== "observe");
        },
        onInputForwarded: (requestID) => {
          this.#focusReports.delete(requestID);
          if (this.#typedRequests.delete(requestID)) this.#typingArrived();
          if (this.#focusReports.size === 0 && this.#typedRequests.size === 0) this.#filesWait?.("arrived");
          this.#readerInput?.forwarded(session, requestID);
        },
        onKeyResult: (requestID, result) => this.#readerInput?.keyResult(session, requestID, result),
        onStatus: (message) => { lastStatus = message; },
        onLog: (event) => {
          if (event !== "session.close" || this.#session !== session) return;
          this.#session = undefined;
          this.#readerInput?.disconnected(session);
          this.#unconfirmedTyping();
          this.#forgetFocusReports();
          this.#reader?.pauseLiveRefresh();
          const occupied = lastStatus.includes("already has an attached client") || lastStatus.includes("taken over");
          if (occupied) {
            this.#desiredControl = false;
            this.#ownership = "occupied";
            void this.#connect("observe");
          } else if (!this.#mobile && mode !== "observe") {
            this.#desiredControl = false;
            this.#ownership = "waiting";
            void this.#connect("observe");
          } else {
            this.#ownership = "waiting";
            this.#scheduleReconnect();
          }
          this.#render();
          resolve(false);
        },
      }, { endpoint: "/api/terminal", herdr: this.herdr, terminalID: this.terminalID });
      this.#session = session;
      session.connect(this.paneID, this.#lastDimensions!);
    });
  }

  // A connection that ended confirms nothing any more.
  #forgetFocusReports(): void {
    this.#focusReports.clear();
    this.#filesWait?.("ended");
  }

  #scheduleReconnect(): void {
    if (this.#destroyed || this.#retry !== undefined) return;
    this.#retry = window.setTimeout(() => {
      this.#retry = undefined;
      this.#reader?.connectionReset();
      void this.#connect(this.#desiredControl ? "control" : "observe");
    }, 1_000);
  }

  #waitForTyping(): void {
    this.#typingTimer = window.setTimeout(() => this.#unconfirmedTyping(), 2_500);
  }

  // Something typed has arrived. Nothing around the terminal changes with it. The
  // time for the rest starts anew, or typing on without a pause would use it up.
  #typingArrived(): void {
    if (this.#typingTimer !== undefined) window.clearTimeout(this.#typingTimer);
    this.#typingTimer = undefined;
    if (this.#typedRequests.size > 0) return this.#waitForTyping();
    this.#readerInput?.typingArrived();
  }

  // Nothing goes out after letters that may be lost. A message and files that
  // waited for them stay as they are.
  #unconfirmedTyping(): void {
    if (this.#typingTimer !== undefined) window.clearTimeout(this.#typingTimer);
    this.#typingTimer = undefined;
    if (this.#typedRequests.size === 0) return;
    this.#typedRequests.clear();
    this.#filesWait?.("unconfirmed");
    this.#readerInput?.inputUnconfirmed();
  }

  #acquire(takeover: boolean): Promise<boolean> {
    this.#desiredControl = true;
    this.#focusFrom = Date.now();
    return this.#connect(takeover ? "takeover" : "control");
  }

  #ownershipAction(): void {
    if (this.#uploadState === "requesting") return;
    if (this.#ownership === "controlling") {
      this.#desiredControl = false;
      void this.#connect("observe");
    } else if (this.#ownership === "occupied") {
      if (window.confirm("Take control? The current controller will lose input.")) void this.#acquire(true);
    } else if (this.#ownership === "observing") void this.#acquire(false);
  }

  async #sendFiles(intent: "insert" | "submit", takeover: boolean): Promise<void> {
    const reader = this.#reader;
    if (!reader || !reader.hasPendingFiles() || this.#agentStatus === undefined ||
      this.#readerInput?.state() !== "ready" || !["ready", "occupied", "failed"].includes(this.#uploadState)) return;
    this.#uploadIntent = intent;
    if (takeover && !await this.#acquire(true)) return;
    const controller = this.#ownership === "controlling" ? this.#session?.controllerHandle() : undefined;
    if (!controller) {
      if (this.#ownership === "occupied") {
        this.#uploadState = "occupied";
        reader.inputOccupied("Someone else is controlling this terminal, so the files were not sent.", () => {
          if (window.confirm("Take control? The current controller will lose input.")) void this.#sendFiles(this.#uploadIntent, true);
        });
        this.#render();
      }
      return;
    }
    this.#terminal.finishInput();
    this.#uploadState = "requesting";
    const attempt = ++this.#uploadAttempt;
    const abort = new AbortController();
    this.#uploadAbort = abort;
    reader.filesSending();
    this.#render();
    const session = this.#session;
    const waited = this.#focusReports.size === 0 && this.#typedRequests.size === 0 ? "arrived"
      : await new Promise<"arrived" | "ended" | "unconfirmed">(resolve => { this.#filesWait = resolve; });
    this.#filesWait = undefined;
    if (this.#destroyed || attempt !== this.#uploadAttempt) return;
    if (waited === "unconfirmed") {
      this.#uploadState = "ready";
      this.#uploadAbort = undefined;
      this.#render();
      return;
    }
    if (waited === "ended" || session !== this.#session) {
      this.#uploadState = "failed";
      this.#uploadAbort = undefined;
      reader.inputFailed("The terminal input stream was not available, so your input was not sent.", () => { void this.#sendFiles(intent, false); });
      this.#render();
      return;
    }
    try {
      const outcome = await sendTerminalFiles({
        herdr: this.herdr, paneID: this.paneID, terminalID: this.terminalID, workspaceID: this.#workspaceID, controller, intent,
      }, intent === "insert" ? "" : reader.draftText(), reader.pendingFiles(), false, abort.signal);
      if (this.#destroyed || attempt !== this.#uploadAttempt) return;
      if (outcome.result === "forwarded") {
        this.#uploadState = "ready";
        reader.inputForwarded(intent === "submit", true);
        reader.hideComposer();
      } else if (outcome.result === "unknown") this.#uploadUncertain(outcome.message);
      else {
        this.#uploadState = "failed";
        reader.inputFailed(outcome.message, () => { void this.#sendFiles(intent, false); });
      }
    } catch {
      if (this.#destroyed || attempt !== this.#uploadAttempt) return;
      this.#uploadUncertain("The result could not be confirmed. Check the terminal before sending the files again.");
    }
    this.#uploadAbort = undefined;
    this.#render();
  }

  #uploadUncertain(message: string): void {
    this.#uploadState = "uncertain";
    this.#reader?.inputUncertain(message, () => { this.#uploadState = "ready"; this.#render(); });
  }

  #render(): void {
    if (this.#destroyed) return;
    const state = this.#uploadState !== "ready" ? this.#uploadState : this.#readerInput?.state() ?? "ready";
    const live = this.#ownership === "controlling" || this.#ownership === "observing" || this.#ownership === "occupied";
    const availability = readerActionAvailability(live, state);
    availability.send = availability.send && (this.#ownership === "controlling" || this.#ownership === "occupied");
    this.#reader?.setActionAvailability(availability);
    this.#reader?.setFileSelectionAvailable(live && this.#agentStatus !== undefined && state === "ready");
    for (const button of [...this.#shortcuts, ...this.#agentKeys]) button.disabled = !this.#canSendKey();
    const messageReady = availability.observerReady && state === "ready";
    for (const button of this.#agentCommands) button.disabled = this.#readerVisible ? !messageReady : !this.#canTypeCommand();
    this.#keysSheet?.available(this.#canSendKey(), this.#ownership === "controlling" ?
      (state === "uncertain" ? "Check the terminal before sending again." : "Wait for the current input.") :
      this.#ownership === "observing" ? "Use Control first." : this.#ownership === "occupied" ? "Use Take over first." : "Wait for the terminal to connect.");
    if (this.#message) {
      this.#message.disabled = this.#readerVisible ? !messageReady : !availability.send;
      this.#message.hidden = !this.#readerVisible && this.#agentStatus === undefined;
    }
    this.#search.hidden = this.#readerVisible || this.#terminal.failed;
    this.#search.disabled = !this.#ready;
    this.#search.setAttribute("aria-expanded", String(this.#searching));
    // Leaving while files are sending would leave their result unknown.
    const sending = this.#uploadState === "requesting";
    if (this.#toggle) this.#toggle.disabled = sending;
    if (this.#sharedAction) this.#sharedAction.element.disabled = sending;
    if (this.#ticketsButton) this.#ticketsButton.disabled = sending;
    if (sending) this.#closeTickets(false);
    if (this.#sharedShow) this.#sharedShow.disabled = sending;
    const control = terminalOwnershipAction(this.#ownership);
    this.#controlAction.hidden = control === undefined;
    this.#controlAction.disabled = state === "forwarding" || state === "requesting";
    this.#controlAction.textContent = control === "release" ? "Release" : control === "takeover" ? "Take over" : "Control";
    this.#controlAction.title = control === "release" && this.herdr === "core" ? coreSizeNote : "";
    const status = state === "forwarding" ? "Forwarding input" : this.#uploadState === "requesting" ? "Sending files" : ({
      controlling: "Controlling", observing: "Observing", occupied: "Controlled elsewhere · observing",
      requesting: "Requesting control", waiting: this.#hasConnected ? "Reconnecting" : "Connecting",
    } satisfies Record<TerminalOwnership, string>)[this.#ownership];
    // Reader says what it doesn't show yet. The terminal shows its output itself.
    this.#status.textContent = [this.#agentStatus, status, this.#readerVisible && this.#newOutput ? "New output" : undefined].filter(Boolean).join(" · ");
    this.#terminal.setInputEnabled(this.#canType());
  }
}
