import { assignedRows } from "./assigned-filter";
import { CountAction } from "./count-action";
import { button, doubleTap, element, escapeCloses, focusSheet, icon, ignoreRest, ignoreTaps, openSheet, sheetJustClosed, tapsIgnored } from "./dom";
import { formatShared, sharedFileURL, sharedThumbnailURL, type SharedFile, type SharedFrom } from "./shared-model";
import { MoveSheet } from "./move-sheet";
import type { Herdr } from "./home-model";
import { SharedViewer } from "./shared-viewer";
import { LinkSheet } from "./terminal/link-sheet";
import {
  filterName,
  filterTickets,
  findSpace,
  knownFilter,
  sameFilter,
  spaceHint,
  spaceTicketsItems,
  type PlaceWord,
} from "./projects-model";
import { followLabel, itemLabel } from "./projects-view";
import { deliveryText } from "./ticket-send";
import { agentName, bold, liveFrom, nameNode, sharedBy, whoName, you, type Terminals, type WhoName } from "./ticket-names";
import { aboutText, Painter, questionWord, stateTag, TicketView, type TicketDraft, type UnsavedChange } from "./ticket-view";
import {
  assignedToPerson,
  canWaitOn,
  linksText,
  newestFirst,
  nextForYou,
  numberList,
  openingPicture,
  over,
  plainFileName,
  requestKey,
  terminalKey,
  ticketsByState,
  ticketsForYou,
  ticketStateLabels,
  unblocks,
  type LiveTerminal,
  type TicketChange,
  type TicketDelivery,
  type TicketDetail,
  type TicketFilter,
  type TicketGroups,
  type TicketList,
  type TicketResult,
  type TicketRoute,
  type TicketState,
  type TicketSummary,
} from "./tickets-model";

const ticketPaths = ["M4 6h16v4a2 2 0 0 0 0 4v4H4v-4a2 2 0 0 0 0-4z", "M14 6v2m0 3v2m0 3v2"];

function elsewhereText(count: number): string {
  return count === 1 ? "1 other ticket is for you." : `${count} other tickets are for you.`;
}

export function ticketsIcon(document: Document): SVGSVGElement {
  return icon(document, ticketPaths);
}

// TicketsAction is Home's button that opens Tickets, with the number of tickets
// for the person.
export class TicketsAction extends CountAction {
  constructor(document: Document, run: () => void) {
    super(document, run, { className: "home-tickets", counted: "for you", icon: ticketsIcon(document), label: "Tickets", title: "Tickets" });
  }
}

// SentChange is an answer or a comment that got no reply, so it may have been
// saved.
interface SentChange {
  body: Record<string, unknown>;
  change: TicketChange;
  // changes is how long the trail was when it was sent.
  changes: number;
  key: string;
}

// saved finds an answer or a comment in the ticket's trail.
function saved(ticket: TicketDetail, { body, change, changes }: SentChange): boolean {
  const same = (text: string) => text.trim() === String(body.text).trim();
  return ticket.trail.slice(changes).some(({ answer, text, what, who }) => who.kind === "person" && (change === "comment"
    ? what === "commented" && same(text)
    : answer !== undefined && answer.kind === body.answer && answer.option === (body.option ?? "") && same(answer.note)));
}

// question is everything the person answers.
function question({ body, files, kind, options, title }: TicketDetail): string {
  return JSON.stringify([kind, title, body, options, files.map(({ id }) => id)]);
}

// TicketRow is what a ticket's row on a list shows.
interface TicketRow {
  // from is who asked or created it, unless the ticket is in the person's own hands.
  from: WhoName | undefined;
  here: boolean;
  // links is what holds it up and what it holds up, or empty.
  links: string;
  number: number;
  picture: string | undefined;
  small: string | undefined;
  state: TicketState | undefined;
  sub: string;
  tag: string | undefined;
  title: string;
  when: string;
}

export interface TicketsPageActions {
  // back returns to the page the person came from. A ticket opened directly goes to
  // the list, and a list opened directly goes Home.
  back(): void;
  change(change: TicketChange, body: Record<string, unknown>): Promise<TicketResult>;
  editProjects(): void;
  home(): void;
  load(number: number): Promise<TicketResult>;
  // navigate opens a place in Tickets; replace leaves the current one out of
  // the browser's history, so Back still goes where it did.
  navigate(route: TicketRoute, replace?: boolean): void;
  newTicket(): void;
  openTerminal(terminal: LiveTerminal): void;
  showList(list: TicketList): void;
}

export interface TicketsPageModel {
  // back says this page was opened from another one than Home.
  back: boolean;
  // files is undefined until the shared files list arrives.
  files: readonly SharedFile[] | undefined;
  // gone are the sources of the terminals that closed for good and still hold
  // unfinished tickets.
  gone: ReadonlySet<string>;
  groups: TicketGroups;
  // herdrs are the Herdrs whose terminals are in terminals.
  herdrs: ReadonlySet<Herdr>;
  list: TicketList;
  // oldCore says Herdr Core is too old for Shepherdr to type into its terminals.
  oldCore: boolean;
  route: TicketRoute;
  // scroll is how far down the list was when the person left it.
  scroll: number;
  terminals: Terminals;
  // tickets is undefined until the first list arrives.
  tickets: readonly TicketSummary[] | undefined;
  // waking is Wake watching agents.
  waking: boolean;
  word: PlaceWord;
}

// TicketsPage is the For you list and one open ticket: beside each other on a
// wide screen, one at a time on a phone.
export class TicketsPage {
  readonly #actions: TicketsPageActions;
  readonly #document: Document;
  readonly #host: HTMLElement;
  readonly #page: HTMLElement;
  readonly #layer: HTMLElement;
  readonly #paint = new Painter();
  readonly #homeButton: HTMLButtonElement;
  readonly #listSubtitle: HTMLElement;
  readonly #newButton: HTMLButtonElement;
  readonly #filterButton: HTMLButtonElement;
  readonly #elsewhere: HTMLElement;
  readonly #forYouButton: HTMLButtonElement;
  readonly #allButton: HTMLButtonElement;
  readonly #list: HTMLElement;
  readonly #listSaved: HTMLElement;
  readonly #backButton: HTMLButtonElement;
  readonly #ticketTitle: HTMLElement;
  readonly #ticketSubtitle: HTMLElement;
  readonly #menu: HTMLElement;
  readonly #menuTrigger: HTMLButtonElement;
  readonly #menuPopover: HTMLElement;
  readonly #ticketSaved: HTMLElement;
  readonly #body: HTMLElement;
  readonly #missing: HTMLElement;
  readonly #viewer: SharedViewer;
  readonly #drafts = new Map<number, TicketDraft>();
  // saving is the person's change on its way for each ticket. It outlasts the
  // ticket's view, so leaving and coming back can't send another.
  readonly #saving = new Map<number, TicketChange>();
  readonly #unsure = new Map<number, SentChange[]>();
  // unsaved is the last change to each ticket that failed with nobody there to
  // be told. It is said when they are back on the ticket.
  readonly #unsaved = new Map<number, UnsavedChange>();
  // edits is what the person wrote to change a task, until it is saved.
  readonly #edits = new Map<number, { details: string; title: string }>();
  // openGroups are the groups of tickets that are over and that the person opened.
  readonly #openGroups = new Set<TicketState>();
  #showing = false;
  #model: TicketsPageModel | undefined;
  #view: TicketView | undefined;
  // linkSheet is there from the first link tapped on a ticket until it is left.
  #linkSheet: LinkSheet | undefined;
  readonly #links: HTMLElement;
  // linkAsked is when the page last asked whether to open a link.
  #linkAsked = -Infinity;
  #detail: TicketDetail | undefined;
  #loading = false;
  // failed is the list there was when loading the ticket failed. A newer list
  // tries again.
  #failed: { tickets: readonly TicketSummary[] | undefined } | undefined;
  // saved is the ticket just answered, as it was then, and the one that opened
  // after it.
  #saved: { after: Array<Node | string> | undefined; changes: number; delivery: TicketDelivery | undefined; number: number; on: number | undefined } | undefined;
  #shown: number | "list" | undefined;
  // appeared is when the open ticket first showed, if it opened by itself.
  #appeared: number | undefined;
  // entered is when the person came to the open ticket.
  #entered = 0;
  // moved is when what is on the open ticket, or on the list, last moved.
  #moved = -Infinity;
  #shownFilter: TicketFilter | undefined;
  #sheet: (() => void) | undefined;
  #clock: number | undefined;
  #keydown = (event: KeyboardEvent): void => {
    if (!escapeCloses(event, this.#document)) return;
    if (this.#sheet) this.#closeSheet();
    else if (!this.#menuPopover.hidden) this.#closeMenu(true);
    else if (this.#viewer.file) this.#closeViewer();
  };
  #documentClick = (event: MouseEvent): void => {
    if (!this.#menuPopover.hidden && !this.#menu.contains(event.target as Node | null)) this.#closeMenu(false);
  };

  constructor(host: HTMLElement, actions: TicketsPageActions) {
    this.#host = host;
    this.#actions = actions;
    this.#document = host.ownerDocument;
    const document = this.#document;
    this.#page = element(document, "main", "tickets-page");

    const side = element(document, "section", "tickets-side");
    side.setAttribute("aria-label", "Ticket list");
    this.#homeButton = button(document, "Home", () => this.#model?.route.number === undefined ? this.#back() : this.#actions.home(), "terminal-home");
    const listTitle = element(document, "div", "terminal-title");
    this.#listSubtitle = element(document, "span", "terminal-connection");
    listTitle.append(element(document, "h1", "shared-title", "Tickets"), this.#listSubtitle);
    const listHeader = element(document, "header", "terminal-header shared-header");
    this.#newButton = button(document, "New ticket", () => this.#actions.newTicket(), "t-new");
    this.#newButton.setAttribute("aria-haspopup", "dialog");
    this.#newButton.hidden = true;
    listHeader.append(this.#homeButton, listTitle, this.#newButton);
    this.#filterButton = button(document, "", () => this.#pickFilter(), "t-filter");
    this.#filterButton.setAttribute("aria-haspopup", "dialog");
    this.#filterButton.hidden = true;
    this.#elsewhere = element(document, "div");
    const lists = element(document, "div", "t-switch");
    lists.setAttribute("role", "group");
    lists.setAttribute("aria-label", "Tickets to show");
    this.#forYouButton = button(document, "For you", () => this.#showList("for_you"));
    this.#allButton = button(document, "All tickets", () => this.#showList("all"));
    lists.append(this.#forYouButton, this.#allButton);
    this.#listSaved = element(document, "div");
    this.#list = element(document, "div");
    const listBody = element(document, "div", "tickets-scroll");
    listBody.append(this.#filterButton, lists, this.#listSaved, this.#elsewhere, this.#list);
    side.append(listHeader, listBody);

    const open = element(document, "section", "tickets-open");
    open.setAttribute("aria-label", "Ticket");
    this.#backButton = button(document, "Back", () => this.#back(), "terminal-home");
    const ticketTitle = element(document, "div", "terminal-title");
    this.#ticketTitle = element(document, "h1", "shared-title");
    this.#ticketSubtitle = element(document, "span", "terminal-connection");
    ticketTitle.append(this.#ticketTitle, this.#ticketSubtitle);
    this.#menu = element(document, "div", "workspace-menu shared-page-menu");
    this.#menuTrigger = button(document, "⋮", () => this.#menuPopover.hidden ? this.#openMenu() : this.#closeMenu(false), "workspace-menu-trigger");
    this.#menuTrigger.setAttribute("aria-haspopup", "menu");
    this.#menuTrigger.setAttribute("aria-expanded", "false");
    this.#menuTrigger.setAttribute("aria-label", "More for this ticket");
    this.#menuPopover = element(document, "div", "workspace-menu-popover");
    this.#menuPopover.setAttribute("role", "menu");
    this.#menuPopover.hidden = true;
    this.#menu.append(this.#menuTrigger, this.#menuPopover);
    const header = element(document, "header", "terminal-header shared-header");
    header.append(this.#backButton, ticketTitle, this.#menu);
    this.#ticketSaved = element(document, "div");
    this.#body = element(document, "div");
    this.#missing = element(document, "section", "shared-empty");
    this.#missing.hidden = true;
    const ticketBody = element(document, "div", "tickets-scroll");
    ticketBody.append(this.#ticketSaved, this.#missing, this.#body);
    // A tap right after that was meant for what was there before, or is the rest of
    // a double tap. It presses nothing and gives nothing the focus.
    for (const body of [listBody, ticketBody]) {
      for (const type of ["mousedown", "click"] as const) {
        body.addEventListener(type, (event) => {
          if (Date.now() - this.#moved >= doubleTap) return;
          this.#moved = Date.now();
          event.stopImmediatePropagation();
          event.preventDefault();
        }, true);
      }
    }
    open.append(header, ticketBody);

    // The rest of a double tap on a link must not open it before the person has
    // seen its address.
    this.#links = element(document, "div");
    this.#links.addEventListener("click", (event) => {
      if (Date.now() - this.#linkAsked < doubleTap) event.stopImmediatePropagation();
    }, true);
    this.#page.append(side, open, this.#links);
    this.#layer = element(document, "div", "shared-layer");
    this.#viewer = new SharedViewer(this.#layer, { back: "Back to the ticket", close: () => this.#closeViewer() });
    this.show();
  }

  // show puts the page in its host, until hide.
  show(): void {
    if (this.#showing) return;
    this.#showing = true;
    const document = this.#document;
    this.#host.className = "shared-screen";
    this.#host.replaceChildren(this.#page, this.#layer);
    document.addEventListener("keydown", this.#keydown);
    document.addEventListener("click", this.#documentClick, true);
    // Times like "2 min ago" move on while the page is open.
    this.#clock = document.defaultView?.setInterval(() => { if (this.#model) this.#render(this.#model); }, 30_000);
  }

  // hide takes the page away. What the person wrote stays for when they are
  // back, as a change on its way may still fail.
  hide(): void {
    if (!this.#showing) return;
    this.#showing = false;
    this.#leaveTicket();
    this.#closeSheet();
    this.#closeMenu(false);
    this.#viewer.remove();
    this.#model = undefined;
    this.#shown = undefined;
    this.#saved = undefined;
    if (this.#clock !== undefined) this.#document.defaultView?.clearInterval(this.#clock);
    this.#document.removeEventListener("keydown", this.#keydown);
    this.#document.removeEventListener("click", this.#documentClick, true);
    this.#host.replaceChildren();
    this.#host.className = "";
  }

  update(model: TicketsPageModel): void {
    if (!this.#showing) return;
    const { filter: asked, ...at } = model.route;
    const filter = model.tickets ? knownFilter(model.groups, asked) : asked;
    this.#model = { ...model, files: model.files?.map((file) => ({ ...file, name: plainFileName(file.name) })), route: { ...at, ...(filter ? { filter } : {}) } };
    const place = model.route.number ?? "list";
    const moved = place !== this.#shown;
    if (moved) {
      this.#shown = place;
      this.#leaveTicket();
      this.#closeSheet();
      this.#closeMenu(false);
      if (this.#saved && this.#saved.on !== model.route.number) this.#saved = undefined;
      if (model.route.number !== undefined) this.#enterTicket(model.route.number);
    }
    this.#render(this.#model);
    if (moved) {
      // Back on the list, the person is where they left it, unless it has
      // something to say at the top.
      this.#document.defaultView?.scrollTo(0, place === "list" && !this.#saved ? model.scroll : 0);
      for (const scroll of Array.from(this.#page.querySelectorAll(".tickets-open .tickets-scroll"))) scroll.scrollTop = 0;
      this.#list.querySelector(".t-row.here")?.scrollIntoView({ block: "nearest" });
      // After a sheet, such as Delete, the person may still be holding Enter. On
      // these buttons that would go Home and into a terminal.
      if (!sheetJustClosed(this.#document)) (model.route.number === undefined ? this.#homeButton : this.#backButton).focus({ preventScroll: true });
    } else if (!sameFilter(filter, this.#shownFilter) && place === "list") {
      this.#document.defaultView?.scrollTo(0, model.scroll);
    }
    this.#shownFilter = filter;
  }

  // #back leaves the page. The rest of a double tap on Back, or of holding Enter on
  // it, must not press what is there on the page it returns to.
  #back(): void {
    ignoreTaps(this.#document);
    ignoreRest(this.#document, tapsIgnored);
    this.#actions.back();
  }

  // #go opens a place in Tickets with the filter that is on now.
  #go(route: TicketRoute, replace?: boolean): void {
    const filter = this.#model?.route.filter;
    this.#actions.navigate({ ...route, ...(filter ? { filter } : {}) }, replace);
  }

  // #filtered are the tickets the filter shows.
  #filtered(filter = this.#model?.route.filter): TicketSummary[] {
    return this.#model ? filterTickets(this.#model.tickets ?? [], this.#model.groups, filter) : [];
  }

  // #showList switches the list. A ticket that isn't on For you closes, so that
  // list shows.
  #showList(list: TicketList): void {
    const number = this.#model?.route.number;
    this.#actions.showList(list);
    if (list === "for_you" && number !== undefined && !ticketsForYou(this.#filtered()).some((ticket) => ticket.number === number)) {
      this.#go({});
    }
  }

  #enterTicket(number: number): void {
    // The rest of a double tap that opened the ticket, or closed a sheet over
    // it, stays on the ticket.
    const early = () => Date.now() - this.#entered < doubleTap || sheetJustClosed(this.#document);
    this.#view = new TicketView(this.#document, number, {
      addWatcher: () => this.#pickWatcher(),
      answered: (after) => this.#answered(number, after),
      assign: () => this.#pickAssignee(),
      change: async (change, body) => sheetJustClosed(this.#document) ? undefined : this.#change(number, change, body),
      early,
      move: () => this.#pickProject(),
      moveTerminal: (from) => { if (!early()) this.#moveTerminal(from); },
      moved: () => { this.#moved = Date.now(); },
      openFile: (id) => this.#go({ file: id, number }),
      openLink: (address) => {
        if (early()) return;
        this.#linkAsked = Date.now();
        this.#linkSheet ??= new LinkSheet(this.#links, "the ticket");
        this.#linkSheet.open(address);
      },
      openTerminal: (terminal) => {
        if (!early()) this.#actions.openTerminal(terminal);
      },
      openTicket: (other) => this.#go({ number: other }),
      waitOn: () => this.#pickWaitsOn(),
    }, this.#drafts.get(number));
    this.#detail = undefined;
    this.#appeared = undefined;
    this.#entered = Date.now();
    this.#moved = -Infinity;
    this.#failed = undefined;
    this.#body.replaceChildren(this.#view.element);
  }

  #closeLink(): void {
    this.#linkSheet?.destroy();
    this.#linkSheet = undefined;
  }

  #leaveTicket(): void {
    this.#closeLink();
    const view = this.#view;
    if (!view) return;
    // What they were told on the ticket they leave isn't said again.
    if (this.#detail) this.#unsaved.delete(view.number);
    const draft = view.draft();
    if (draft) this.#drafts.set(view.number, draft);
    view.destroy();
    this.#view = undefined;
    this.#detail = undefined;
  }

  // #load reads the open ticket with its trail. #render asks for it, again
  // whenever the list says the ticket has changed since.
  async #load(number: number): Promise<void> {
    if (this.#loading) return;
    this.#loading = true;
    const result = await this.#actions.load(number);
    this.#loading = false;
    if (!this.#model) return;
    if (this.#view?.number === number && !this.#held(number)) {
      if (result.ticket) this.#take(result.ticket);
      else this.#failed = { tickets: this.#model.tickets };
    }
    this.#render(this.#model);
  }

  // #held keeps the open ticket as it is while its answer is on its way. The
  // live list can have the answer first, and it isn't from elsewhere.
  #held(number: number): boolean {
    return this.#detail !== undefined && this.#saving.get(number) === "answer";
  }

  // #take shows the ticket as it is now. A question that changed, or was
  // answered elsewhere, while the person had it open says so, whatever brought
  // the ticket: any change of the person's own can be the first to show it. own
  // is that change, once made.
  #take(ticket: TicketDetail, own?: TicketChange): void {
    const view = this.#view;
    const before = this.#detail;
    if (view?.number !== ticket.number || before && ticket.changes < before.changes) return;
    this.#failed = undefined;
    this.#detail = ticket;
    const unsure = this.#unsure.get(ticket.number) ?? [];
    const late = unsure.filter((sent) => saved(ticket, sent));
    this.#unsure.set(ticket.number, unsure.filter((sent) => !late.includes(sent)));
    for (const { body, change } of late) view.saved(change, String(body.text));
    if (late.some(({ change }) => change === this.#unsaved.get(ticket.number)?.change)) this.#unsaved.delete(ticket.number);
    if (!before && this.#saved?.on === ticket.number) this.#appeared = Date.now();
    const word = questionWord(ticket);
    const seen = before?.revision ?? this.#drafts.get(ticket.number)?.revision;
    if (ticket.state === "for_you") {
      if (before && before.state !== "for_you" && ticket.kind === "task") {
        view.lookAgain(false);
        view.notify("You've been asked to review this.");
      } else if (before && before.state !== "for_you") {
        const changed = question(before) !== question(ticket);
        view.lookAgain(changed);
        view.notify(changed ? "You've been asked again, and the question has changed. Look at it again before you answer." : "You've been asked again.");
      } else if (seen !== undefined && seen !== ticket.revision) {
        view.lookAgain(true);
        view.notify(`This ${word} has changed. Look at it again before you answer.`);
      }
    } else if (before?.state === "for_you" && own !== "answer" && own !== "drop") {
      view.notify(late.some(({ change }) => change === "answer") ? "Your earlier answer was saved after all. The answer below is the one that counts." : ticket.answer
        ? "This was already answered, in another window or on another device. The answer below is the one that counts."
        : ticket.state === "dropped" ? `This ${word} was dropped.` : word === "task" ? "This no longer waits for your review." : undefined);
    }
  }

  // #change makes one change at a time to a ticket, and ignores any other.
  async #change(number: number, change: TicketChange, body: Record<string, unknown> = {}): Promise<TicketResult | undefined> {
    if (this.#saving.has(number) || this.#appeared !== undefined && Date.now() - this.#appeared < doubleTap) return undefined;
    const view = this.#view;
    this.#saving.set(number, change);
    this.#unsaved.delete(number);
    if (this.#model) this.#render(this.#model);
    const result = await this.#send(number, change, body);
    this.#saving.delete(number);
    if (result.ticket) this.#take(result.ticket, result.ok ? change : undefined);
    if (this.#view !== view) {
      if (result.ok && change === "comment") this.#forgetComment(number, String(body.text));
      this.#tellLater(number, change, result);
    }
    if (this.#model) this.#render(this.#model);
    return result;
  }

  // #forgetComment clears a comment that was saved after the person left its
  // ticket, also if they are back on it. Anything else they wrote stays.
  #forgetComment(number: number, text: string): void {
    const draft = this.#drafts.get(number);
    if (draft?.comment === text) this.#drafts.set(number, { ...draft, comment: "" });
    if (this.#view?.number === number) this.#view.saved("comment", text);
  }

  // #tellLater keeps a failure for when the person is on the ticket. A changed or
  // already answered question says so itself.
  #tellLater(number: number, change: TicketChange, { ok, reason, text, unsure }: TicketResult): void {
    if (ok || reason === "stale" || reason === "already_answered") return;
    this.#unsaved.set(number, { change, text: text ?? "That didn't work. Try again.", unsure: unsure === true });
  }

  // #send sends one change. An answer or a comment has a key, the same one when
  // it is sent again because no reply came, so it is saved only once.
  async #send(number: number, change: TicketChange, body: Record<string, unknown>): Promise<TicketResult> {
    if (change !== "answer" && change !== "comment") return this.#actions.change(change, { ...body, number });
    const unsure = () => this.#unsure.get(number) ?? [];
    const again = unsure().find((other) => other.change === change && JSON.stringify(other.body) === JSON.stringify(body));
    const sent = again ?? { body, change, changes: this.#detail?.changes ?? 0, key: requestKey() };
    const reply = await this.#actions.change(change, { ...body, key: sent.key, number });
    // The live list can have shown it saved before the wait for a reply ended.
    const detail = this.#detail;
    const result = reply.unsure && detail?.number === number && saved(detail, sent) ? { ok: true, ticket: detail } : reply;
    this.#unsure.set(number, [...unsure().filter((other) => other !== sent), ...(result.unsure ? [sent] : [])]);
    return result;
  }

  // #answered opens the next ticket for the person, or the list. Someone who
  // has left the answered ticket meanwhile stays where they are.
  #answered(number: number, after?: Array<Node | string>): void {
    const view = this.#view?.number === number ? this.#view : undefined;
    // A comment they haven't sent is still there when they come back.
    const draft = view?.draft() ?? this.#drafts.get(number);
    if (draft?.comment.trim()) this.#drafts.set(number, { comment: draft.comment, note: "", revision: draft.revision });
    else this.#drafts.delete(number);
    if (!view) return;
    const next = nextForYou(this.#filtered(), { asked_at: this.#detail?.asked_at ?? 0, number });
    this.#saved = { after, changes: this.#detail?.changes ?? 0, delivery: this.#detail?.delivery, number, on: next };
    // The next ticket has nothing chosen, even from an earlier visit, so only a
    // choice made now can be saved.
    const kept = next === undefined ? undefined : this.#drafts.get(next);
    if (next !== undefined && kept) {
      const { approval: _approval, option: _option, ...rest } = kept;
      this.#drafts.set(next, rest);
    }
    this.#closeLink();
    view.destroy();
    this.#view = undefined;
    this.#go(next === undefined ? {} : { number: next }, true);
  }

  #render(model: TicketsPageModel): void {
    const number = model.route.number;
    const tickets = model.tickets;
    const { filter } = model.route;
    // Beside an open ticket, whose own button is Back, this one goes Home.
    this.#homeButton.textContent = number === undefined && model.back ? "Back" : "Home";
    const visible = this.#filtered();
    const list = ticketsForYou(visible);
    const summary = tickets?.find((ticket) => ticket.number === number);
    this.#page.classList.toggle("has-ticket", number !== undefined);
    // A ticket that isn't on the list in view opens on its own. One whose answer
    // is on its way may have left it already.
    const all = model.list === "all";
    this.#page.classList.toggle("in-list", number === undefined || this.#held(number) || (all ? visible : list).some((ticket) => ticket.number === number));
    this.#listSubtitle.textContent = tickets ? `${list.length} for you · ${visible.filter((ticket) => !over(ticket)).length} not finished` : "";
    this.#forYouButton.textContent = tickets ? `For you · ${list.length}` : "For you";
    this.#forYouButton.setAttribute("aria-pressed", String(!all));
    this.#allButton.setAttribute("aria-pressed", String(all));
    this.#newButton.hidden = tickets === undefined;
    this.#renderFilter(model);
    const elsewhere = filter && list.length === 0 ? ticketsForYou(tickets ?? []).length : 0;
    this.#renderElsewhere(model, all ? elsewhere : 0);
    this.#renderList(model, all ? ticketsByState(visible) : [{ tickets: list }], elsewhere);
    this.#renderSaved(number === undefined ? this.#listSaved : this.#ticketSaved, model);
    if (number === undefined) {
      this.#viewer.remove();
      return;
    }

    const gone = tickets !== undefined && !summary;
    if (!gone && !this.#held(number) && (!this.#detail || summary && summary.changes > this.#detail.changes) && (!this.#failed || this.#failed.tickets !== tickets)) {
      void this.#load(number);
    }
    const ticket = gone ? undefined : this.#detail;
    const shown = ticket ?? summary;
    const at = list.findIndex((candidate) => candidate.number === number);
    this.#ticketTitle.textContent = `Ticket #${number}`;
    this.#ticketSubtitle.textContent = !shown ? "" : at >= 0 ? `${at + 1} of ${list.length} for you` : aboutText(shown, model.groups);
    this.#menu.hidden = !shown;
    this.#renderMissing(number, gone);
    if (this.#view) {
      this.#view.element.hidden = !ticket;
      if (ticket) this.#view.update({ files: model.files, gone: model.gone, groups: model.groups, herdrs: model.herdrs, oldCore: model.oldCore, saving: this.#saving.get(number), summary, terminals: model.terminals, ticket, tickets: tickets ?? [], unsaved: this.#unsaved.get(number), waking: model.waking });
    }
    this.#renderViewer(model, ticket);
  }

  #renderMissing(number: number, gone: boolean): void {
    const failed = !this.#detail && this.#failed !== undefined;
    this.#missing.hidden = !gone && !failed;
    this.#paint.paint(this.#missing, [number, gone, failed], () => gone
      ? [element(this.#document, "h2", undefined, `There's no ticket #${number}`), element(this.#document, "p", undefined, "It may have been deleted.")]
      : [element(this.#document, "h2", undefined, "This ticket couldn't be loaded"), button(this.#document, "Try again", () => {
        this.#failed = undefined;
        if (this.#model) this.#render(this.#model);
      })]);
  }

  // #renderSaved says that the last answer is saved, and how sending it goes.
  #renderSaved(host: HTMLElement, { terminals, tickets }: TicketsPageModel): void {
    const saved = this.#saved;
    const latest = saved && tickets?.find((ticket) => ticket.number === saved.number);
    const delivery = latest && latest.changes >= saved.changes ? latest.delivery : saved?.delivery;
    for (const other of [this.#listSaved, this.#ticketSaved]) if (other !== host) this.#paint.paint(other, "", () => []);
    this.#paint.paint(host, saved ? [saved.number, delivery, delivery?.to && liveFrom(delivery.to, terminals).from] : "", () => {
      if (!saved) return [];
      const box = element(this.#document, "div", "t-saved");
      box.setAttribute("role", "status");
      const text = element(this.#document, "p");
      text.append(element(this.#document, "strong", undefined, `Your answer to #${saved.number} is saved.`), " ",
        ...(delivery ? deliveryText(this.#document, delivery, terminals)
          : saved.after?.map((part) => typeof part === "string" ? part : part.cloneNode(true)) ?? ["The agent sees it when it checks the ticket."]));
      const show = button(this.#document, "Show", () => this.#go({ number: saved.number }));
      show.setAttribute("aria-label", `Show ticket #${saved.number}`);
      box.append(text, show);
      return [box];
    });
  }

  // #renderFilter names the filter on its button.
  #renderFilter(model: TicketsPageModel): void {
    const { closed, name, own } = filterName(model, model.route.filter);
    this.#filterButton.hidden = model.tickets === undefined;
    this.#filterButton.classList.toggle("on", model.route.filter !== undefined);
    this.#paint.paint(this.#filterButton, [closed, name, own], () => {
      const text = element(this.#document, "span");
      text.append(...(name === undefined ? [nameNode(this.#document, { own: true, text: own })] : [element(this.#document, "small", undefined, `${own} `), bold(this.#document, name)]));
      if (closed) text.append(element(this.#document, "small", undefined, " · Closed"));
      return [text];
    });
    this.#filterButton.setAttribute("aria-label", `Show: ${name === undefined ? own : `${own} ${name}`}${closed ? " · Closed" : ""}`);
  }

  #showAll(): HTMLButtonElement {
    return button(this.#document, "Show all", () => this.#actions.navigate({}));
  }

  // #renderElsewhere says over All tickets that the filter leaves out every
  // ticket for the person.
  #renderElsewhere(model: TicketsPageModel, count: number): void {
    this.#paint.paint(this.#elsewhere, [count, model.word], () => {
      if (count === 0) return [];
      const box = element(this.#document, "div", "t-saved");
      box.append(element(this.#document, "p", undefined, elsewhereText(count)), this.#showAll());
      return [box];
    });
  }

  // #renderList shows groups of tickets. Those with a state have a heading, and
  // their tickets carry the state too. elsewhere is how many tickets are for the
  // person when the filter shows none of them.
  #renderList(model: TicketsPageModel, groups: ReadonlyArray<{ state?: TicketState; tickets: readonly TicketSummary[] }>, elsewhere: number): void {
    const document = this.#document;
    const now = new Date();
    const rowFor = (ticket: TicketSummary, grouped: boolean): TicketRow => {
      // The ticket opens on the same picture.
      const picture = openingPicture(ticket.files, model.files);
      const review = ticket.kind === "task" && ticket.state === "for_you" ? ticket.review : undefined;
      const when = formatShared(review?.at ?? ticket.asked_at, now);
      const from = review?.written_by ?? ticket.written_by;
      // Tickets in the person's own hands need no answer, so they always carry
      // their state.
      const mine = assignedToPerson(ticket) && ticket.state !== "for_you" && !over(ticket);
      return {
        from: mine ? undefined : from.kind === "person" ? you : whoName(from, model.terminals),
        here: ticket.number === model.route.number,
        links: linksText(model.tickets ?? [], ticket),
        number: ticket.number,
        picture: picture?.id,
        small: picture && sharedThumbnailURL(picture),
        state: grouped || mine ? ticket.state : undefined,
        sub: `#${ticket.number} · ${aboutText(ticket, model.groups)}`,
        tag: newestFirst(ticket.files)[0]?.tag,
        title: ticket.title,
        when: `${when.charAt(0).toLowerCase()}${when.slice(1)}`,
      };
    };
    const lists = groups.filter((group) => group.tickets.length > 0)
      .map(({ state, tickets }) => {
        // What is over starts closed, under how many there are.
        const folds = state === "finished" || state === "dropped";
        const open = !folds || this.#openGroups.has(state);
        return { count: tickets.length, folds, open, rows: open ? tickets.map((ticket) => rowFor(ticket, state !== undefined)) : [], state };
      });
    const filtered = model.route.filter !== undefined;
    this.#paint.paint(this.#list, model.tickets && [model.list, lists, filtered, elsewhere], () => {
      if (model.tickets === undefined) return [];
      if (lists.length === 0 && filtered) {
        const empty = element(document, "section", "shared-empty");
        empty.append(element(document, "h2", undefined, model.list === "all" ? "No tickets here" : "Nothing for you here"));
        if (model.list !== "all" && elsewhere > 0) empty.append(element(document, "p", undefined, elsewhereText(elsewhere)));
        // Over All tickets, that is said above.
        if (model.list !== "all" || elsewhere === 0) empty.append(this.#showAll());
        return [empty];
      }
      if (lists.length === 0) {
        const empty = element(document, "section", "shared-empty");
        empty.append(
          element(document, "h2", undefined, model.list === "all" ? "No tickets yet" : "Nothing for you right now"),
          element(document, "p", undefined, model.list === "all"
            ? "When an agent needs you to decide something or review its work, its ticket appears here. So do tasks, from you or from agents."
            : "When an agent needs you to decide something or review its work, its ticket appears here. So do tasks assigned to you."),
        );
        return [empty];
      }
      return lists.flatMap(({ count, folds, open, rows, state }) => {
        const items = element(document, "ul", "t-list");
        items.append(...rows.map((row) => this.#row(row)));
        if (state === undefined) return [items];
        if (folds) {
          items.id = `tickets-${state}`;
          items.hidden = !open;
          const toggle = button(document, `${ticketStateLabels[state]} (${count})`, () => this.#foldGroup(state), "settings-section-toggle");
          toggle.setAttribute("aria-expanded", String(open));
          toggle.setAttribute("aria-controls", items.id);
          toggle.dataset.keep = state;
          const heading = element(document, "h2", "t-group t-group-fold");
          heading.append(toggle);
          return [heading, items];
        }
        const heading = element(document, "h2", "t-group", `${ticketStateLabels[state]} `);
        heading.append(element(document, "span", undefined, String(count)));
        return [heading, items];
      });
    });
  }

  // #foldGroup opens or closes a group of tickets that are over.
  #foldGroup(state: TicketState): void {
    if (!this.#openGroups.delete(state)) this.#openGroups.add(state);
    if (this.#model) this.#render(this.#model);
    this.#moved = Date.now();
  }

  #row(row: TicketRow): HTMLElement {
    const document = this.#document;
    const open = button(document, "", () => this.#go({ number: row.number }), row.tag ? "t-row" : "t-row plain");
    if (row.here) {
      open.classList.add("here");
      open.setAttribute("aria-current", "true");
    }
    open.dataset.keep = String(row.number);
    if (row.tag) {
      const thumb = element(document, "span", "shared-thumb");
      if (row.picture) {
        const image = element(document, "img");
        image.alt = "";
        image.loading = "lazy";
        const original = sharedFileURL(row.picture);
        if (row.small) image.addEventListener("error", () => { image.src = original; }, { once: true });
        image.src = row.small ?? original;
        thumb.append(image);
      } else {
        thumb.append(element(document, "span", "file-kind", row.tag));
      }
      open.append(thumb);
    }
    const title = element(document, "span", "t-name", row.title);
    title.dir = "auto";
    const line = element(document, "span", "t-line");
    if (row.state) line.append(stateTag(document, row.state));
    const from = element(document, "span");
    if (row.from) from.append("From ", nameNode(document, row.from), ` · ${row.when}`);
    else from.append("Assigned to you");
    line.append(from);
    if (row.links) line.append(element(document, "span", "t-held", row.links));
    open.append(title, element(document, "bdi", "t-sub", row.sub), line);
    const item = element(document, "li");
    item.append(open);
    return item;
  }

  #renderViewer(model: TicketsPageModel, ticket: TicketDetail | undefined): void {
    const id = model.route.file;
    if (!id) {
      this.#viewer.remove();
      return;
    }
    if (!ticket || !model.files) return;
    const file = ticket.files.some((linked) => linked.id === id) ? model.files.find((candidate) => candidate.id === id) : undefined;
    if (!file) {
      this.#closeViewer();
      return;
    }
    this.#viewer.show(file, nameNode(this.#document, sharedBy(file.from, model.terminals)));
  }

  #closeViewer(): void {
    this.#viewer.remove();
    const number = this.#model?.route.number;
    if (this.#model?.route.file && number !== undefined) this.#go({ number }, true);
  }

  #openMenu(): void {
    const ticket = this.#detail;
    if (!ticket) return;
    const item = (text: string | Array<Node | string>, run: () => void) => {
      const node = button(this.#document, "", () => {
        this.#closeMenu(false);
        run();
      });
      node.append(...[text].flat());
      node.setAttribute("role", "menuitem");
      return node;
    };
    const { groups, word } = this.#model!;
    const waking = this.#wakes();
    const dropped = `Agents ${waking ? "that watch it are woken to see" : "see"} that it's dropped${waking ? "" : " when they check"}. It can't be opened again.`;
    const space = findSpace(groups, this.#current()?.space);
    const held = unblocks(this.#model?.tickets ?? [], ticket.number).filter((other) => !over(other)).map(({ number }) => number);
    const frees = held.length === 0 ? "" : ` ${numberList(held)} ${held.length === 1 ? "waits" : "wait"} on this. Deleting it takes that wait away and wakes nobody.`;
    this.#menuPopover.replaceChildren(
      ...spaceTicketsItems(groups, space, word).map((entry) =>
        item(itemLabel(this.#document, entry), () => this.#actions.navigate({ filter: entry.filter }))),
      // An agent's task is in that agent's words.
      ...(ticket.kind === "task" && ticket.asked_by.kind === "person" && !over(ticket) ? [item("Edit", () => this.#editTask(ticket))] : []),
      ...(over(ticket) ? [] : [item("Drop", () => this.#confirm(`Drop #${ticket.number}?`,
        ticket.state === "for_you" && ticket.kind !== "task"
          ? `Use this when you won't answer. ${dropped}`
          : `Use this when it won't be done. ${dropped}`,
        "Drop ticket", "drop"))]),
      item("Delete", () => this.#confirm(`Delete #${ticket.number}?`,
        "This removes the ticket with its answer, comments and trail, for you and for agents, on every device. Its files stay in Shared files." + frees,
        "Delete ticket", "delete")),
    );
    this.#menuPopover.hidden = false;
    this.#menuTrigger.setAttribute("aria-expanded", "true");
    this.#menuPopover.querySelector<HTMLButtonElement>("button")?.focus();
  }

  #closeMenu(restoreFocus: boolean): void {
    this.#menuPopover.hidden = true;
    this.#menuTrigger.setAttribute("aria-expanded", "false");
    if (restoreFocus) this.#menuTrigger.focus();
  }

  #closeSheet(): void {
    const close = this.#sheet;
    this.#sheet = undefined;
    close?.();
  }

  // #openSheet shows a sheet of buttons that run changes. A refused change
  // leaves it open and says why.
  #openSheet(title: string, copy: string, build: (run: (change: TicketChange, body?: Record<string, unknown>, done?: () => void) => void) => HTMLElement[]): void {
    const document = this.#document;
    const number = this.#model?.route.number;
    if (number === undefined || this.#saving.has(number)) return;
    const feedback = element(document, "p", "home-action-help");
    feedback.setAttribute("role", "status");
    feedback.hidden = true;
    const run = (change: TicketChange, body?: Record<string, unknown>, done?: () => void) => {
      const controls = content.flatMap((node) => Array.from(node.querySelectorAll("button")));
      for (const control of controls) control.disabled = true;
      void this.#change(number, change, body).then((result) => {
        // Another ticket's sheet may be open by now.
        if (this.#sheet !== sheet) return;
        if (result?.ok) {
          this.#closeSheet();
          done?.();
          return;
        }
        for (const control of controls) control.disabled = false;
        if (!result) return;
        feedback.hidden = false;
        feedback.textContent = result.text ?? "That didn't work. Try again.";
      });
    };
    const content = [element(document, "p", "home-action-copy", copy), ...build(run)];
    content.splice(content.length - 1, 0, feedback);
    const sheet = openSheet(this.#layer, title, content, () => this.#closeSheet(), document.activeElement as HTMLElement | null);
    this.#sheet = sheet;
  }

  #cancel(): HTMLButtonElement {
    return button(this.#document, "Cancel", () => this.#closeSheet());
  }

  #confirm(title: string, copy: string, action: string, change: "drop" | "delete"): void {
    const cancel = this.#cancel();
    this.#openSheet(title, copy, (run) => {
      const buttons = element(this.#document, "div", "home-action-buttons");
      buttons.append(button(this.#document, action, () => run(change, undefined, () => {
        if (change === "delete") this.#go({}, true);
      }), "home-action-primary"), cancel);
      return [buttons];
    });
    cancel.focus();
  }

  // #editTask changes the title and details of a task the person created. What
  // they wrote is there again on the next Edit if it couldn't be saved.
  #editTask(ticket: TicketDetail): void {
    const { number } = ticket;
    if (this.#saving.has(number)) return;
    const document = this.#document;
    const kept = this.#edits.get(number);
    const form = element(document, "form", "home-action-form");
    const title = element(document, "input");
    title.type = "text";
    title.autocomplete = "off";
    title.value = kept?.title ?? ticket.title;
    const details = element(document, "textarea", "t-note");
    details.value = kept?.details ?? ticket.body;
    const field = (text: string, control: HTMLElement) => {
      const label = element(document, "label", "home-action-field");
      label.append(element(document, "span", undefined, text), control);
      return label;
    };
    const waking = this.#wakes();
    const help = element(document, "p", "home-action-help", `Agents that watch this ${waking ? "are woken to see" : "see"} that it changed${waking ? "" : " when they check"}.` +
      (ticket.state === "for_you" ? " You'll be asked to look at it again before you answer." : ""));
    const feedback = element(document, "p", "home-action-help");
    feedback.setAttribute("role", "status");
    const say = (text: string) => {
      feedback.hidden = text === "";
      feedback.textContent = text;
    };
    say("");
    const save = button(document, "Save", () => undefined, "home-action-primary");
    save.type = "submit";
    const cancel = button(document, "Cancel", () => {
      this.#edits.delete(number);
      this.#closeSheet();
    });
    const buttons = element(document, "div", "home-action-buttons");
    buttons.append(cancel, save);
    form.append(field("Title", title), field("Details (optional)", details), help, feedback, buttons);
    let saving = false;
    const unchanged = () => title.value === ticket.title && details.value === ticket.body;
    const submit = async () => {
      if (saving) return;
      if (title.value.trim() === "") {
        say("Give it a title.");
        title.focus();
        return;
      }
      if (unchanged()) {
        this.#edits.delete(number);
        this.#closeSheet();
        ignoreRest(document);
        return;
      }
      saving = true;
      say("");
      this.#edits.set(number, { details: details.value, title: title.value });
      save.disabled = cancel.disabled = title.readOnly = details.readOnly = true;
      focusSheet(this.#layer);
      const result = await this.#change(number, "edit", { text: details.value, title: title.value });
      saving = false;
      save.disabled = cancel.disabled = title.readOnly = details.readOnly = false;
      if (result?.ok) this.#edits.delete(number);
      if (this.#sheet !== sheet) {
        // They closed it meanwhile, so the ticket says that it failed.
        if (result) this.#tellLater(number, "edit", result);
        if (this.#model) this.#render(this.#model);
        return;
      }
      if (result?.ok) {
        this.#closeSheet();
        ignoreRest(document);
        return;
      }
      say(result?.text ?? "That didn't work. Try again.");
      focusSheet(this.#layer, save);
    };
    form.addEventListener("submit", (event) => {
      event.preventDefault();
      void submit();
    });
    // A tap beside the sheet doesn't throw away what the person wrote.
    const sheet = openSheet(this.#layer, "Edit task", [form], () => { if (!saving && unchanged()) this.#closeSheet(); }, this.#menuTrigger);
    this.#sheet = sheet;
    title.focus({ preventScroll: true });
  }

  // #pickWaitsOn lists the unfinished tickets that this task can wait on.
  #pickWaitsOn(): void {
    const ticket = this.#current();
    if (!ticket) return;
    const document = this.#document;
    const { circles, tickets } = canWaitOn(this.#model?.tickets ?? [], ticket);
    const opened = Date.now();
    const cancel = this.#cancel();
    const copy = "The task can still be started while it waits." +
      (this.#wakes() && ticket.assignee?.who.kind === "terminal" ? " Once everything it waits on is finished or dropped, Shepherdr wakes the agent it is assigned to, unless that is in the Herdr TUI." : "") +
      (circles ? " Tickets that already wait on this one aren't listed." : "");
    this.#openSheet("Wait on a ticket", copy, (run) => {
      const list = element(document, "div", "t-pick t-links");
      for (const { number, state, title } of tickets) {
        // The rest of a double tap on Add lands here.
        const row = button(document, "", () => { if (Date.now() - opened >= doubleTap) run("waits-on/add", { ticket: number }); }, "t-link");
        const words = element(document, "span", "t-title", title);
        words.dir = "auto";
        row.append(stateTag(document, state), element(document, "span", "t-number", `#${number}`), words);
        list.append(row);
      }
      const buttons = element(document, "div", "home-action-buttons");
      buttons.append(cancel);
      return [...(tickets.length > 0 ? [list] : [element(document, "p", "home-action-help", "There are no other unfinished tickets it can wait on.")]), buttons];
    });
    cancel.focus();
  }

  // #pick lists live agents, after any other rows, and runs change with the
  // exact terminal the person taps.
  #pick(title: string, copy: string, agents: LiveTerminal[], change: "assign" | "watchers/add", others: Array<[string, string]> = []): void {
    const document = this.#document;
    const cancel = this.#cancel();
    this.#openSheet(title, copy, (run) => {
      const list = element(document, "div", "t-pick");
      for (const [label, to] of others) {
        const row = button(document, "", () => run(change, { to }));
        row.append(nameNode(document, { own: true, text: label }));
        list.append(row);
      }
      for (const agent of agents) {
        const row = button(document, "", () => run(change, {
          terminal: { herdr: agent.herdr, pane_id: agent.paneID, terminal_id: agent.terminalID }, ...(change === "assign" ? { to: "terminal" } : {}),
        }));
        row.append(...agentName(document, agent));
        list.append(row);
      }
      const buttons = element(document, "div", "home-action-buttons");
      buttons.append(cancel);
      return [...(list.childElementCount > 0 ? [list] : [element(document, "p", "home-action-help", "No other agents are running now.")]), buttons];
    });
    cancel.focus();
  }

  // #pickFilter lists what the tickets can be filtered by, with how many are for
  // the person in each, and Edit projects. Only an assignee's row has words of
  // Shepherdr's before the name: the headings say what the others are.
  #pickFilter(): void {
    const model = this.#model;
    if (!model) return;
    const document = this.#document;
    const { groups, word } = model;
    const rows: Array<{ filter?: TicketFilter; heading?: string; hint?: string }> = [{}];
    if (!groups.unreadable) {
      groups.projects.forEach(({ id }, index) => rows.push({ filter: { project: id }, ...(index === 0 ? { heading: "Projects" } : {}) }));
      rows.push({ filter: { project: "none" } });
      groups.spaces.filter((space) => !space.closed).forEach((space, index) => {
        const hint = spaceHint(groups, space);
        rows.push({ filter: { space: space.key }, ...(hint ? { hint } : {}), ...(index === 0 ? { heading: word === "space" ? "Spaces" : "Workspaces" } : {}) });
      });
      if (this.#filtered({ space: "closed" }).length > 0) rows.push({ filter: { space: "closed" } });
    }
    assignedRows(model.tickets ?? [], model.terminals, model.herdrs).forEach((row, index) => rows.push({ ...row, ...(index === 0 ? { heading: "Assigned" } : {}) }));
    const list = element(document, "div", "t-pick t-filters");
    for (const { filter, heading, hint } of rows) {
      if (heading) list.append(element(document, "h3", undefined, heading));
      const { name, own } = filterName(model, filter);
      const row = button(document, "", () => {
        this.#closeSheet();
        // A ticket the filter leaves out closes, so the list shows.
        const number = model.route.number;
        const stays = number !== undefined && this.#filtered(filter).some((ticket) => ticket.number === number);
        this.#actions.navigate({ ...(filter ? { filter } : {}), ...(stays ? { number } : {}) });
      });
      if (sameFilter(filter, model.route.filter)) row.setAttribute("aria-current", "true");
      const text = element(document, "span");
      if (name === undefined) text.append(nameNode(document, { own: true, text: own }));
      else text.append(...(filter && "assigned" in filter ? [nameNode(document, { own: true, text: own }), " "] : []), bold(document, name));
      if (hint) text.append(element(document, "small", undefined, hint));
      row.append(text);
      const count = ticketsForYou(filterTickets(model.tickets ?? [], groups, filter)).length;
      if (count > 0) row.append(element(document, "span", "t-count", `${count} for you`));
      list.append(row);
    }
    const buttons = element(document, "div", "home-action-buttons");
    const edit = button(document, "Edit projects", () => {
      this.#closeSheet();
      this.#actions.editProjects();
    });
    const cancel = this.#cancel();
    buttons.append(edit, cancel);
    this.#sheet = openSheet(this.#layer, "Show tickets", [list, buttons], () => this.#closeSheet(), this.#filterButton);
    (list.querySelector<HTMLButtonElement>("[aria-current]") ?? cancel).focus({ preventScroll: true });
  }

  // #pickProject moves the open ticket to one project, or lets it follow its
  // space again.
  #pickProject(): void {
    const ticket = this.#current();
    const model = this.#model;
    if (!ticket || !model) return;
    const document = this.#document;
    const { groups, word } = model;
    const space = findSpace(groups, ticket.space);
    const cancel = this.#cancel();
    this.#openSheet("Project", `A ticket follows its ${word} into every project with that ${word}, unless you put it in one.`, (run) => {
      const list = element(document, "div", "t-pick");
      if (ticket.put_by) {
        const row = button(document, "", () => run("move", { project: "" }));
        row.append(followLabel(document, groups, space, word));
        list.append(row);
      }
      for (const project of groups.projects) {
        if (ticket.put_by && ticket.projects.includes(project.id)) continue;
        const row = button(document, "", () => run("move", { project: project.id }));
        const name = element(document, "span");
        name.append(bold(document, project.name));
        row.append(name);
        list.append(row);
      }
      const buttons = element(document, "div", "home-action-buttons");
      buttons.append(button(document, "Edit projects", () => {
        this.#closeSheet();
        this.#actions.editProjects();
      }), cancel);
      return [...(list.childElementCount > 0 ? [list] : [element(document, "p", "home-action-help", "There are no projects yet.")]), buttons];
    });
    cancel.focus();
  }

  // #agents are the live agent terminals except those already taken. Another kind
  // of agent in a taken terminal before isn't this one.
  #agents(taken: ReadonlyArray<TicketSummary["watchers"][number]["from"]>): LiveTerminal[] {
    const terminals = this.#model?.terminals ?? new Map<string, LiveTerminal>();
    const keys = new Set(taken.flatMap((from) => from.current && !liveFrom(from, terminals).other ? [terminalKey(from.herdr, from.current)] : []));
    return Array.from(terminals).filter(([key, live]) => live.status !== undefined && !keys.has(key)).map(([, live]) => live);
  }

  #pickWatcher(): void {
    const ticket = this.#current();
    if (!ticket) return;
    this.#pick("Add a watcher", "This agent finds the ticket on its list of watched tickets, and " +
      (this.#wakes() ? "Shepherdr wakes it when the ticket changes, unless it is in the Herdr TUI." : "sees changes when it checks."),
      this.#agents(ticket.watchers.map((watcher) => watcher.from)), "watchers/add");
  }

  #pickAssignee(): void {
    const ticket = this.#current();
    if (!ticket) return;
    const who = ticket.assignee?.who;
    this.#pick("Assign to", `Whoever ${ticket.kind === "task" ? "does this task" : "acts on the answer"}. An agent you pick also watches the ticket${this.#wakes() ? ", and Shepherdr wakes it to say so, unless it is in the Herdr TUI" : ""}.${ticket.kind === "task" && ticket.state === "for_you" ? " Assigning it to someone else ends the request for your review." : ""}`,
      this.#agents(who?.from ? [who.from] : []), "assign",
      [...(who?.kind === "person" ? [] : [["You", "person"] as [string, string]]), ...(who ? [["Nobody", "nobody"] as [string, string]] : [])]);
  }

  // #moveTerminal opens Move tickets for a terminal that closed for good. What
  // the move did shows above the ticket it was opened from.
  #moveTerminal(gone: SharedFrom): void {
    const model = this.#model;
    const number = model?.route.number;
    if (!model || number === undefined || this.#saving.has(number)) return;
    const document = this.#document;
    const sheet = new MoveSheet(document, { gone, terminals: model.terminals, tickets: model.tickets ?? [], wakes: this.#wakes(), waking: model.waking }, {
      cancel: () => this.#closeSheet(),
      done: (text) => {
        if (this.#sheet === close) this.#closeSheet();
        if (this.#view?.number !== number) return;
        this.#view.notify(text);
        this.#view.focusNotice();
      },
    });
    const close = openSheet(this.#layer, "Move tickets", sheet.content, () => this.#closeSheet(), document.activeElement as HTMLElement | null);
    this.#sheet = close;
    focusSheet(this.#layer);
  }

  // #wakes says whether Shepherdr wakes agents now.
  #wakes(): boolean {
    return this.#model?.waking === true && !this.#model.oldCore;
  }

  // #current is the open ticket as the live list has it.
  #current(): TicketSummary | undefined {
    const number = this.#model?.route.number;
    return this.#model?.tickets?.find((ticket) => ticket.number === number) ?? this.#detail;
  }
}
