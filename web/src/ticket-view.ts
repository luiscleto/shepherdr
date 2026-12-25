import { button, doubleTap, element, icon } from "./dom";
import type { Herdr } from "./home-model";
import { formatShared, formatSize, fullName, herdrNames, sharedFileURL, sharedThumbnailURL, type SharedFile, type SharedFrom } from "./shared-model";
import { downloadShared, readSharedText, sharedAudio } from "./shared-viewer";
import { findSpace, ticketProjects, ticketSpace } from "./projects-model";
import { TicketFold } from "./ticket-fold";
import { renderMarkdown } from "./ticket-markdown";
import { allAway, answeredLine, answerText, deliveryText, markedText, notSentText, placeNode, sentText, unconfirmedWhy, wakeWhy, whenWoken, whyUnsendable, wakesOnceBack, wakesText, wokenBy, wokenText } from "./ticket-send";
import { away, bold, liveFrom, nameNode, sharedBy, terminalName, whoName, you, type Terminals, type WhoName } from "./ticket-names";
import {
  answerGoesTo,
  clockTime,
  newestFirst,
  openingPicture,
  over,
  rolesOf,
  ticketsOf,
  ticketKindLabels,
  ticketStateLabels,
  unblocks,
  unsentReason,
  waitsOn,
  type LiveTerminal,
  type TicketAnswer,
  type TicketChange,
  type TicketDetail,
  type TicketEntry,
  type TicketFile,
  type TicketGroups,
  type TicketResult,
  type TicketState,
  type TicketSummary,
  type TicketWatcher,
  type TicketWho,
} from "./tickets-model";

// TicketDraft is what the person wrote on a ticket and hasn't sent.
export interface TicketDraft {
  approval?: "approved" | "changes";
  comment: string;
  // image is the picture the person picked, and newest the newest round of
  // pictures then. A newer round replaces the pick on their next visit.
  image?: TicketPick;
  note: string;
  option?: string;
  revision: number;
}

export interface TicketPick {
  id: string;
  newest: number;
}

export interface TicketViewActions {
  addWatcher(): void;
  // after says what saving did, when it can wake agents.
  answered(after?: Array<Node | string>): void;
  assign(): void;
  // change is undefined when it was ignored, because another one is on its way
  // or the ticket has only just opened by itself.
  change(change: TicketChange, body?: Record<string, unknown>): Promise<TicketResult | undefined>;
  // early says a tap may be the rest of one that opened the ticket or closed a
  // sheet over it.
  early(): boolean;
  // moved says that what is on the ticket moved under the person's finger.
  moved(): void;
  move(): void;
  // moveTerminal opens Move tickets for a terminal that closed for good.
  moveTerminal(from: SharedFrom): void;
  openFile(id: string): void;
  // openLink asks before it opens an address from the ticket.
  openLink(address: string): void;
  openTerminal(terminal: LiveTerminal): void;
  openTicket(number: number): void;
  waitOn(): void;
}

export interface TicketViewModel {
  // files is undefined until the shared files list arrives.
  files: readonly SharedFile[] | undefined;
  // gone are the sources of the terminals that closed for good and still hold
  // unfinished tickets.
  gone: ReadonlySet<string>;
  groups: TicketGroups;
  // herdrs are the Herdrs whose terminals are in terminals.
  herdrs: ReadonlySet<Herdr>;
  // oldCore says Herdr Core is too old for Shepherdr to type into its terminals.
  oldCore: boolean;
  // saving is the person's change that is on its way.
  saving: TicketChange | undefined;
  // summary is the ticket in the live list, which knows which terminals are
  // current.
  summary: TicketSummary | undefined;
  terminals: Terminals;
  ticket: TicketDetail;
  // tickets are the live list.
  tickets: readonly TicketSummary[];
  // unsaved is the person's last change if it failed while they were away from
  // the ticket.
  unsaved: UnsavedChange | undefined;
  // waking is Wake watching agents.
  waking: boolean;
}

// UnsavedChange is a change that may not have been saved, or wasn't, with why.
export interface UnsavedChange {
  change: TicketChange;
  text: string;
  unsure: boolean;
}

function unsavedText({ change, text, unsure }: UnsavedChange): string {
  const what = change === "answer" || change === "comment" || change === "edit" ? `Your ${change}` : "Your last change";
  const kept = "What you wrote is still under Edit.";
  if (!unsure) return `${what} wasn't saved. ${text}${change === "edit" ? ` ${kept}` : ""}`;
  return `${what} may not have been saved. ` + (change === "answer" ? "Check it, then save it again." : change === "edit" ? kept
    : change === "comment" ? "Check the trail, and add it again if it isn't there."
      : "Check this ticket, and try again if nothing changed.");
}

// questionWord is what the person answers, in a sentence.
export function questionWord(ticket: Pick<TicketSummary, "kind"> | undefined): string {
  return ticket?.kind === "task" ? "task" : "question";
}

const excerptBytes = 2048;
const excerptLines = 8;
const largePicture = 4 << 20;

export function stateTag(document: Document, state: TicketState): HTMLElement {
  const look = state === "for_you" ? "tag you" : state === "finished" || state === "dropped" ? "tag fin" : "tag";
  return element(document, "span", look, ticketStateLabels[state]);
}

// aboutText is what a ticket is and where it belongs: its projects, or its space
// when it is in none.
export function aboutText(ticket: TicketSummary, groups: TicketGroups): string {
  const where = ticketProjects(ticket, groups).map(({ name }) => name).join(", ") || ticketSpace(ticket, groups);
  return [ticketKindLabels[ticket.kind], ...(where ? [where] : [])].join(" · ");
}

// Painter rebuilds a part of the page only when what it shows changes, so a
// live update leaves focus, selection and playing audio alone.
export class Painter {
  readonly #shown = new Map<HTMLElement, string>();

  paint(host: HTMLElement, shows: unknown, build: () => Array<Node | string>): void {
    const key = JSON.stringify(shows);
    if (this.#shown.get(host) === key) return;
    this.#shown.set(host, key);
    const active = host.ownerDocument.activeElement;
    const focused = active && host.contains(active) ? (active as HTMLElement).dataset.keep : undefined;
    host.replaceChildren(...build());
    if (focused !== undefined) {
      Array.from(host.querySelectorAll<HTMLElement>("[data-keep]")).find((node) => node.dataset.keep === focused)?.focus({ preventScroll: true });
    }
  }
}

// scrollerOf is what scrolls node: its nearest scrolling parent, or the page.
function scrollerOf(node: HTMLElement): Element | Window | undefined {
  const view = node.ownerDocument.defaultView;
  if (!view) return undefined;
  for (let parent = node.parentElement; parent; parent = parent.parentElement) {
    const { overflowY } = view.getComputedStyle(parent);
    if ((overflowY === "auto" || overflowY === "scroll") && parent.scrollHeight > parent.clientHeight) return parent;
  }
  return view;
}

// TicketView is one ticket: the question with its files, the person's answer,
// who it is assigned to, who watches it, its trail and comments. Agents' words
// are only ever text, and the details, comments and what to look at in a review
// also show their Markdown.
export class TicketView {
  readonly element: HTMLElement;
  readonly number: number;
  readonly #actions: TicketViewActions;
  readonly #document: Document;
  readonly #paint = new Painter();
  // #comments keeps each comment as shown, by its place in the trail, so a
  // change to a long ticket doesn't build all of its comments again.
  readonly #comments = new Map<number, { node: HTMLElement; text: string }>();
  readonly #abort = new AbortController();
  readonly #note: HTMLTextAreaElement;
  readonly #comment: HTMLTextAreaElement;
  readonly #head: HTMLElement;
  readonly #details: HTMLElement;
  readonly #main: HTMLElement;
  readonly #side: HTMLElement;
  readonly #notice: HTMLElement;
  readonly #review: HTMLElement;
  readonly #reviewBy: HTMLElement;
  readonly #reviewNote: HTMLElement;
  readonly #waitsOn: HTMLElement;
  readonly #waitsOnFeedback: HTMLElement;
  readonly #unblocks: HTMLElement;
  readonly #unsaved: HTMLElement;
  readonly #images: HTMLElement;
  readonly #files: HTMLElement;
  readonly #answer: HTMLElement;
  readonly #choices: HTMLElement;
  readonly #noteHeading: HTMLElement;
  readonly #answerFeedback: HTMLElement;
  readonly #sending: HTMLElement;
  readonly #save: HTMLButtonElement;
  readonly #send: HTMLButtonElement;
  readonly #decided: HTMLElement;
  readonly #delivery: HTMLElement;
  readonly #assigned: HTMLElement;
  readonly #project: HTMLElement;
  readonly #watchers: HTMLElement;
  readonly #watchersFold: TicketFold;
  readonly #watcherFeedback: HTMLElement;
  // stopped is whether the page last said that waking stopped, and stoppedNote
  // says so below the comment box while the person writes in it.
  #stopped = false;
  readonly #stoppedNote: HTMLElement;
  readonly #trail: HTMLElement;
  readonly #trailFold: TicketFold;
  readonly #commentHint: HTMLElement;
  readonly #commentFeedback: HTMLElement;
  readonly #commentFoot: HTMLElement;
  readonly #addComment: HTMLButtonElement;
  readonly #finish: HTMLButtonElement;
  readonly #excerpts = new Map<string, HTMLElement>();
  // #cards are the cards of the files, by file and whether it is still kept.
  readonly #cards = new Map<string, HTMLElement>();
  #approval: "approved" | "changes" | undefined;
  #option: string | undefined;
  // image is the picture the person picked. One from an earlier visit waits in
  // keptImage until the pictures are known.
  #image: TicketPick | undefined;
  #keptImage: TicketPick | undefined;
  #model: TicketViewModel | undefined;
  // changed says the question changed while the person had it open.
  #changed = false;
  // offer is what the buttons under the answer do, and offered when that last
  // changed while the person was looking.
  #offer: string | undefined;
  #offered = -Infinity;
  // savedWords say after a save without Send what the page said saving does.
  #savedWords: (() => Array<Node | string>) | undefined;

  constructor(document: Document, number: number, actions: TicketViewActions, draft: TicketDraft | undefined) {
    this.number = number;
    this.#actions = actions;
    this.#document = document;
    this.#option = draft?.option;
    this.#approval = draft?.approval;
    this.#keptImage = draft?.image;
    this.element = element(document, "div", "cols");
    this.#main = element(document, "div", "t-page t-main");
    this.#side = element(document, "div", "t-page t-side");

    this.#notice = element(document, "div", "t-notice");
    this.#notice.setAttribute("role", "status");
    this.#notice.tabIndex = -1;
    this.#notice.hidden = true;
    this.#unsaved = element(document, "div", "t-notice");
    this.#unsaved.setAttribute("role", "status");
    this.#unsaved.hidden = true;
    this.#head = element(document, "div");
    this.#details = element(document, "div");
    this.#review = element(document, "section");
    this.#reviewBy = element(document, "p", "t-by");
    this.#reviewNote = element(document, "div");
    this.#review.append(this.#reviewBy, this.#reviewNote);
    this.#images = element(document, "section");
    this.#images.setAttribute("aria-label", "Images");
    this.#files = element(document, "section");

    this.#answer = element(document, "section", "t-answer");
    this.#choices = element(document, "div");
    this.#noteHeading = element(document, "h3", undefined, "Note (optional)");
    this.#noteHeading.id = "ticket-note-heading";
    this.#note = element(document, "textarea", "t-note");
    this.#note.setAttribute("aria-labelledby", this.#noteHeading.id);
    this.#note.value = draft?.note ?? "";
    this.#note.addEventListener("input", () => this.#answerTouched());
    this.#answerFeedback = this.#feedback();
    this.#sending = element(document, "div");
    this.#save = button(document, "Save", () => void this.#saveAnswer(false));
    this.#send = button(document, "", () => void this.#saveAnswer(true), "home-action-primary");
    const answerFoot = element(document, "div", "t-foot");
    answerFoot.append(this.#answerFeedback, this.#save, this.#send);
    this.#answer.append(this.#choices, this.#noteHeading, this.#note, this.#sending, answerFoot);

    this.#decided = element(document, "section");
    this.#delivery = element(document, "p", "t-sent");
    this.#delivery.setAttribute("role", "status");
    this.#assigned = element(document, "section");
    this.#project = element(document, "section");
    this.#waitsOn = element(document, "section");
    this.#waitsOnFeedback = this.#feedback();
    this.#unblocks = element(document, "section");
    this.#watchers = element(document, "section");
    this.#watchersFold = new TicketFold(document, "ticket-watchers", this.#watchers, actions.early, actions.moved);
    this.#watcherFeedback = this.#feedback();
    this.#trail = element(document, "section");
    this.#trailFold = new TicketFold(document, "ticket-trail", this.#trail, actions.early, actions.moved);

    const comment = element(document, "section", "t-page t-comment");
    const commentHeading = element(document, "h3", undefined, "Comment");
    commentHeading.id = "ticket-comment-heading";
    this.#comment = element(document, "textarea", "t-note");
    this.#comment.setAttribute("aria-labelledby", commentHeading.id);
    this.#comment.placeholder = "Write to everyone on this ticket";
    this.#comment.value = draft?.comment ?? "";
    this.#comment.addEventListener("input", () => this.#say(this.#commentFeedback, undefined));
    this.#stoppedNote = this.#feedback();
    this.#stoppedNote.className = "t-stopped";
    this.#commentHint = element(document, "p", "t-hint");
    this.#commentFeedback = this.#feedback();
    this.#addComment = button(document, "Add comment", () => void this.#saveComment());
    this.#finish = button(document, "Mark finished", () => void this.#markFinished());
    this.#commentFoot = element(document, "div");
    this.#commentFoot.append(this.#commentFeedback, this.#addComment, this.#finish);
    comment.append(commentHeading, this.#comment, this.#stoppedNote, this.#commentHint, this.#commentFoot);

    this.#main.append(this.#notice, this.#unsaved, this.#head, this.#details, this.#decided, this.#delivery, this.#review, this.#images, this.#files, this.#answer);
    this.#side.append(this.#assigned, this.#waitsOn, this.#waitsOnFeedback, this.#unblocks, this.#project, this.#watchersFold.element, this.#watcherFeedback, this.#trailFold.element);
    this.element.append(this.#main, this.#side, comment);
  }

  destroy(): void {
    this.#abort.abort();
    this.element.remove();
  }

  // draft is what the person would lose if this view went away.
  draft(): TicketDraft | undefined {
    const revision = this.#model?.ticket.revision;
    if (revision === undefined) return undefined;
    return {
      comment: this.#comment.value, note: this.#note.value, revision,
      ...(this.#option !== undefined ? { option: this.#option } : {}),
      ...(this.#approval ? { approval: this.#approval } : {}),
      ...(this.#image ?? this.#keptImage ? { image: this.#image ?? this.#keptImage } : {}),
    };
  }

  // notify says something about the ticket above it, until it is replaced. Names
  // in it are nodes.
  notify(text: string | ReadonlyArray<Node | string> | undefined): void {
    this.#notice.hidden = text === undefined;
    this.#notice.replaceChildren(...typeof text === "string" ? [text] : text ?? []);
  }

  // focusNotice takes the focus to what the notice says.
  focusNotice(): void {
    if (this.#notice.hidden) return;
    this.#notice.scrollIntoView({ block: "nearest" });
    this.#notice.focus({ preventScroll: true });
  }

  // lookAgain clears the choice, because it was made before the question was
  // asked again or changed. The note stays. A changed question also says so
  // beside the choices and above the buttons, since the notice at the top can
  // be off the screen.
  lookAgain(changed: boolean): void {
    this.#option = undefined;
    this.#approval = undefined;
    this.#changed = changed;
    this.#answerTouched();
  }

  // saved says an answer or a comment that got no reply was saved after all.
  saved(change: TicketChange, text: string): void {
    if (change === "comment") {
      if (this.#comment.value === text) this.#comment.value = "";
      this.#say(this.#commentFeedback, "Comment added.");
      return;
    }
    if (this.#note.value === text) this.#note.value = "";
    this.lookAgain(false);
  }

  update(model: TicketViewModel): void {
    const place = this.#keepPlace();
    this.#model = model;
    const { ticket } = model;
    const forYou = ticket.state === "for_you";
    // A decision's answer sits beside its images on a wide screen; a review's, also
    // of a task, follows the files it is about.
    const home = ticket.kind === "decision" ? this.#side : this.#main;
    if (this.#answer.parentElement !== home) {
      if (home === this.#side) this.#side.prepend(this.#answer);
      else this.#files.after(this.#answer);
    }
    this.#answer.hidden = !forYou;
    // What is being saved stays as it was sent.
    this.#choices.toggleAttribute("inert", model.saving === "answer");
    this.#note.readOnly = model.saving === "answer";
    for (const control of [this.#save, this.#send, this.#addComment, this.#finish]) control.disabled = model.saving !== undefined;
    this.#renderUnsaved(model.unsaved);
    this.#renderHead(model);
    this.#renderReview(model);
    this.#renderImages(model);
    this.#renderFiles(model);
    if (forYou) this.#renderChoices(ticket);
    this.#renderSending();
    this.#renderDecided(ticket);
    this.#renderDelivery(model);
    this.#renderAssigned(model);
    this.#renderLinks(model);
    this.#renderProject(model);
    this.#renderWatchers(model);
    this.#renderTrail(model);
    this.#watchersFold.say(`Watchers (${this.#latest(model.summary, ticket).watchers.length})`);
    this.#trailFold.say(`Trail (${ticket.trail.length})`);
    this.#renderCommentHint(model);
    // The ticket's main action stays at the bottom of the screen: the answer
    // while there is one to give, else the comment.
    this.#commentFoot.className = forYou ? "t-inline" : "t-foot";
    this.#addComment.className = forYou ? "" : "home-action-primary";
    this.#finish.hidden = forYou || over(ticket);
    place();
  }

  #feedback(): HTMLElement {
    const node = element(this.#document, "p", "t-feedback");
    node.setAttribute("role", "status");
    node.hidden = true;
    return node;
  }

  #say(node: HTMLElement, text: string | undefined): void {
    node.hidden = text === undefined;
    node.textContent = text ?? "";
  }

  // #answerTouched drops what was said about the answer, except that the
  // question changed, which stays until the person chooses again.
  #answerTouched(): void {
    this.#say(this.#answerFeedback, undefined);
    this.#renderSending();
    if (!this.#changed || this.#option !== undefined || this.#approval) return;
    this.#answerFeedback.append(button(this.#document, `The ${questionWord(this.#model?.ticket)} changed. Read it again.`, () => {
      this.#notice.scrollIntoView({ block: "start" });
      this.#notice.focus({ preventScroll: true });
    }));
    this.#answerFeedback.hidden = false;
  }

  // #renderUnsaved says so above the ticket, and why beside what to tap again,
  // since the notice can be off the screen. What it asks the person to check opens.
  #renderUnsaved(unsaved: UnsavedChange | undefined): void {
    const text = unsaved ? unsavedText(unsaved) : "";
    if (this.#unsaved.textContent === text) return;
    this.#say(this.#unsaved, text || undefined);
    if (unsaved?.change === "answer" && !this.#changed) this.#say(this.#answerFeedback, unsaved.text);
    if (unsaved?.change === "comment" && unsaved.unsure) this.#trailFold.open();
    if (unsaved?.change === "watchers/add" || unsaved?.change === "watchers/remove") this.#watchersFold.open();
    if (unsaved?.change === "comment" || unsaved?.change === "finish") this.#say(this.#commentFeedback, unsaved.text);
  }

  // #changedNote is the notice right above the choices.
  #changedNote(): HTMLElement[] {
    return this.#changed ? [element(this.#document, "p", "t-changed", `This ${questionWord(this.#model?.ticket)} changed. Read it again, then choose.`)] : [];
  }

  // #words is untrusted text in its own direction.
  #words<K extends keyof HTMLElementTagNameMap>(tag: K, text: string, className?: string): HTMLElementTagNameMap[K] {
    const node = element(this.#document, tag, className, text);
    node.dir = "auto";
    return node;
  }

  #markdown(text: string): HTMLElement {
    const node = renderMarkdown(this.#document, text, this.#actions.openLink);
    // The browser lays out only the details and comments near the screen. Until
    // then each keeps about the height of its text, so scrolling a long ticket
    // brings them in a few at a time.
    const lines = text.split("\n").length + Math.floor(text.length / 45);
    node.style.containIntrinsicSize = `auto ${Math.round(lines * 1.45)}em`;
    return node;
  }

  #commentText(at: number, text: string): HTMLElement {
    const kept = this.#comments.get(at);
    if (kept?.text === text) return kept.node;
    const node = this.#markdown(text);
    this.#comments.set(at, { node, text });
    return node;
  }

  #renderHead(model: TicketViewModel): void {
    const { groups, summary, terminals, ticket } = model;
    const document = this.#document;
    const latest = this.#latest(summary, ticket);
    const kind = aboutText(latest, groups);
    // The From line names who wrote the ticket, also after it moved to another
    // terminal.
    const asked = latest.written_by;
    const from = asked.kind === "person" ? you : whoName(asked, terminals);
    const terminal = asked.from && liveFrom(asked.from, terminals);
    const holder = latest.asked_by.from;
    const moved = holder && holder.source !== asked.from?.source ? whoName(latest.asked_by, terminals) : undefined;
    const gone = this.#goneHere(model, holder, "head");
    // A task's own time is when it was created, not when a review was asked for.
    const when = formatShared(ticket.kind === "task" ? ticket.trail[0]?.at ?? ticket.asked_at : ticket.asked_at, new Date());
    const full = ticket.full && !over(ticket);
    this.#paint.paint(this.#head, [ticket.state, kind, ticket.title, from, terminal, when, gone && [gone.shows, moved]], () => {
      const about = element(document, "div", "t-by");
      about.append(stateTag(document, ticket.state), element(document, "bdi", undefined, kind));
      const by = element(document, "div", "t-by");
      const line = element(document, "span");
      line.append("From ", nameNode(document, from), ` · ${when}`);
      by.append(line, ...this.#openTerminal(terminal, "asker"));
      if (!gone) return [about, this.#words("h2", ticket.title), by];
      // Who has it now is said only when it closed too, as nowhere else names it.
      const closed = element(document, "p", "t-closed");
      closed.append(...moved ? ["Moved to ", nameNode(document, moved), `, which was closed in ${herdrNames[holder!.herdr]}.`] : [gone.reason]);
      return [about, this.#words("h2", ticket.title), by, closed, ...gone.nodes()];
    });
    // Apart from the time above, which moves on, so a link keeps the focus and a
    // wide table stays where it was scrolled to.
    this.#paint.paint(this.#details, [ticket.body, full], () => {
      const nodes: Node[] = ticket.body ? [this.#markdown(ticket.body)] : [];
      if (full) {
        nodes.push(element(document, "p", "t-hint",
          "This ticket is nearly full. Agents may not be able to add to it or ask on it again. If more is needed, they can open a new ticket."));
      }
      return nodes;
    });
  }

  // #renderReview says who wants the person to review a task, and what to look at.
  #renderReview(model: TicketViewModel): void {
    const { summary, terminals, ticket } = model;
    const document = this.#document;
    const review = ticket.kind === "task" && ticket.state === "for_you" ? this.#latest(summary, ticket).review : undefined;
    const when = review ? formatShared(review.at, new Date()) : "";
    // It names who wrote the request, also after it moved to another terminal.
    const by = review && whoName(review.written_by, terminals);
    const holder = review?.by.from;
    const gone = review ? this.#goneHere(model, holder, "review") : undefined;
    const moved = gone && holder!.source !== review!.written_by.from?.source ? whoName(review!.by, terminals) : undefined;
    this.#review.hidden = !review;
    this.#paint.paint(this.#reviewBy, [by, when, gone && [gone.shows, moved]], () => {
      if (!by) return [];
      const words = element(document, "span");
      words.append(nameNode(document, by), ` asked you to review this · ${when.charAt(0).toLowerCase()}${when.slice(1)}`);
      // Who has it now is said only when it closed too, as in the head.
      if (gone) words.append(...moved ? [" · Moved to ", nameNode(document, moved), `, which was closed in ${herdrNames[holder!.herdr]}.`] : [` · ${gone.reason}`]);
      return [words, ...gone?.nodes() ?? []];
    });
    // Apart from the line above, whose time moves on, so a link keeps the focus
    // and a wide table stays where it was scrolled to.
    this.#paint.paint(this.#reviewNote, [review?.text], () => review?.text ? [this.#markdown(review.text)] : []);
  }

  // #linkedBy says who linked a file and, while it is kept, who first shared it.
  #linkedBy(linked: TicketFile, file: SharedFile | undefined, terminals: Terminals): Array<WhoName | string> {
    const by = whoName(linked.by, terminals);
    if (!file) return ["Linked by ", by];
    if (file.from && file.from.source === linked.by.from?.source) return ["Linked and shared by ", by];
    return ["Linked by ", by, ", shared by ", sharedBy(file.from, terminals)];
  }

  // #sentence shows the names in it as names.
  #sentence(parts: ReadonlyArray<WhoName | string>): Array<Node | string> {
    return parts.map((part) => typeof part === "string" ? part : nameNode(this.#document, part));
  }

  // #renderImages shows one picture large, at first the first of the newest
  // round that is still kept, so the latest version or set of options opens at
  // its start.
  #renderImages({ files, summary, terminals, ticket }: TicketViewModel): void {
    const document = this.#document;
    const linkedFiles = this.#linked(summary, ticket);
    const linked = linkedFiles.flatMap(({ id, round }) => {
      const kept = files?.find((candidate) => candidate.id === id && candidate.kind === "image");
      return kept ? [{ file: kept, round }] : [];
    });
    const images = linked.map(({ file }) => file);
    this.#images.hidden = images.length === 0;
    const newest = Math.max(...linked.map(({ round }) => round));
    // A pick from an earlier visit stays until a newer round has pictures.
    if (this.#keptImage && images.length > 0) {
      if (this.#keptImage.newest >= newest) this.#image = this.#keptImage;
      this.#keptImage = undefined;
    }
    const shown = images.find((file) => file.id === this.#image?.id) ?? openingPicture(linkedFiles, files);
    const by = linkedFiles.find((file) => file.id === shown?.id);
    this.#paint.paint(this.#images, [images.map((file) => file.id), shown?.id], () => {
      if (!shown) return [];
      const caption = element(document, "p", "t-hint");
      const picture = element(document, "img", "t-shot");
      picture.src = sharedFileURL(shown.id);
      picture.alt = shown.name;
      const open = button(document, "", () => this.#actions.openFile(shown.id), "t-open-shot");
      open.setAttribute("aria-label", `Open ${shown.name}`);
      open.dataset.keep = "image";
      open.append(picture);
      if (images.length === 1) return [open, caption];
      const strip = element(document, "div", "t-strip");
      for (const file of images) {
        const pick = button(document, "", () => {
          this.#image = { id: file.id, newest };
          if (this.#model) this.#renderImages(this.#model);
        }, file.id === shown.id ? "on" : undefined);
        pick.setAttribute("aria-pressed", String(file.id === shown.id));
        pick.dataset.keep = file.id;
        const small = element(document, "img");
        small.alt = "";
        small.decoding = "async";
        small.loading = "lazy";
        // The list's thumbnails are cut to a small square, which can hide what
        // differs between two pictures. Only a large picture uses its own.
        const original = sharedFileURL(file.id);
        const thumbnail = file.size > largePicture ? sharedThumbnailURL(file) : undefined;
        if (thumbnail) small.addEventListener("error", () => { small.src = original; }, { once: true });
        small.src = thumbnail ?? original;
        pick.append(small, this.#words("span", file.name));
        strip.append(pick);
      }
      return [open, caption, strip];
    });
    // The picture stays while only a name changes.
    if (by) this.#images.querySelector(".t-hint")?.replaceChildren(...this.#sentence(this.#linkedBy(by, shown, terminals)));
  }

  // #renderFiles lists the files that aren't pictures, and pictures deleted from
  // Shared files, the newest round first. A card stays the same element while its
  // file does, and new ones are only put in around it, so audio keeps playing and
  // the focus stays: moving a playing element in the page can stop it.
  #renderFiles({ files, summary, terminals, ticket }: TicketViewModel): void {
    const document = this.#document;
    // Until the shared files list arrives, whether a file is still kept isn't
    // known, so nothing is said about it.
    const cards = files === undefined ? [] : newestFirst(this.#linked(summary, ticket))
      .map((linked) => ({ file: files.find((file) => file.id === linked.id), linked }))
      .filter(({ file, linked }) => !file || linked.kind !== "image");
    this.#files.hidden = cards.length === 0;
    const shown = cards.map(({ file, linked }) => {
      const key = `${linked.id} ${file ? "kept" : "gone"}`;
      const card = this.#cards.get(key) ?? this.#fileCard(linked, file);
      this.#cards.set(key, card);
      return card;
    });
    const keep = new Set(shown);
    for (const [key, card] of this.#cards) if (!keep.has(card)) this.#cards.delete(key);
    if (!this.#files.firstChild) this.#files.append(element(document, "h3", undefined, "Files"));
    for (const card of Array.from(this.#files.children).slice(1)) if (!keep.has(card as HTMLElement)) card.remove();
    let at = this.#files.firstElementChild!.nextElementSibling;
    for (const card of shown) {
      if (card === at) at = at.nextElementSibling;
      else this.#files.insertBefore(card, at);
    }
    // Times move on in place.
    cards.forEach(({ file, linked }, index) => {
      const card = shown[index]!;
      card.querySelector(".shared-from")!.replaceChildren(...this.#sentence(this.#linkedBy(linked, file, terminals)));
      card.querySelector(".shared-when")!.textContent = file
        ? `${formatShared(file.shared_at, new Date())} · ${formatSize(file.size)}` : `${linked.tag} · ${formatSize(linked.size)} · Deleted from Shared files`;
    });
  }

  // #keepPlace keeps what the person is typing in, while it is on the screen, or
  // else what they are reading at the top of the screen, where it is while
  // parts above it change, such as new files. Not every browser does that on
  // its own. Call what it returns after the change.
  #keepPlace(): () => void {
    const document = this.#document;
    const scroller = this.element.isConnected ? scrollerOf(this.element) : undefined;
    if (!scroller) return () => undefined;
    const view = document.defaultView?.visualViewport;
    const { top, bottom } = "getBoundingClientRect" in scroller ? scroller.getBoundingClientRect()
      : { top: view?.offsetTop ?? 0, bottom: (view?.offsetTop ?? 0) + (view?.height ?? scroller.innerHeight) };
    const active = document.activeElement;
    const box = active && active !== document.body && this.element.contains(active) ? active.getBoundingClientRect() : undefined;
    const focused = box && box.bottom > top && box.top < bottom ? active! : undefined;
    let anchor = focused;
    for (let parts = anchor ? [] : Array.from(this.element.children); parts.length > 0; parts = Array.from(anchor!.children)) {
      const part = parts.find((node) => {
        const box = node.getBoundingClientRect();
        return box.top < top && box.bottom > top;
      });
      if (!part) break;
      anchor = part;
    }
    if (!anchor) return () => undefined;
    const before = anchor.getBoundingClientRect().top;
    return () => {
      // A focused button that was built again has a new element in the same place.
      const now = anchor.isConnected ? anchor : focused && document.activeElement;
      const moved = now ? now.getBoundingClientRect().top - before : 0;
      if (moved !== 0) scroller.scrollBy(0, moved);
    };
  }

  #fileCard(linked: TicketFile, file: SharedFile | undefined): HTMLElement {
    const document = this.#document;
    const card = element(document, "div", file ? "t-file" : "t-file gone");
    const thumb = element(document, "span", "shared-thumb");
    thumb.append(element(document, "span", "file-kind", linked.tag));
    const main = element(document, "span", "shared-main");
    main.append(this.#words("span", linked.name, "shared-name"), element(document, "span", "shared-from"), element(document, "span", "shared-when"));
    card.append(thumb, main);
    if (!file) return card;
    if (file.kind === "audio") {
      card.append(sharedAudio(document, file, () => downloadShared(card, file.id)));
      return card;
    }
    const open = button(document, "Open", () => this.#actions.openFile(file.id));
    open.setAttribute("aria-label", `Open ${linked.name}`);
    open.dataset.keep = file.id;
    card.append(open);
    if (file.kind === "text") card.append(this.#excerpt(file.id));
    return card;
  }

  // #excerpt is the start of a text file, as plain text.
  #excerpt(id: string): HTMLElement {
    const known = this.#excerpts.get(id);
    if (known) return known;
    const excerpt = element(this.#document, "pre", "t-excerpt");
    excerpt.hidden = true;
    this.#excerpts.set(id, excerpt);
    void readSharedText(id, excerptBytes, this.#abort.signal).then(({ text }) => {
      // The last character may have been cut in half.
      excerpt.textContent = text.replace(/\ufffd+$/u, "").split("\n").slice(0, excerptLines).join("\n").trimEnd();
      excerpt.hidden = excerpt.textContent === "";
    }).catch(() => this.#excerpts.delete(id));
    return excerpt;
  }

  #renderChoices(ticket: TicketDetail): void {
    const document = this.#document;
    if (ticket.kind === "decision") {
      this.#noteHeading.hidden = false;
      this.#note.placeholder = "";
      this.#paint.paint(this.#choices, [ticket.options, this.#option, this.#changed], () => {
        const heading = element(document, "h3", undefined, "Choose one");
        heading.id = "ticket-choices-heading";
        const list = element(document, "div", "t-opts");
        list.setAttribute("role", "radiogroup");
        list.setAttribute("aria-labelledby", heading.id);
        for (const option of ticket.options) {
          const row = element(document, "label");
          const input = element(document, "input");
          input.type = "radio";
          input.name = "ticket-option";
          input.value = option;
          input.checked = option === this.#option;
          input.dataset.keep = option;
          input.addEventListener("change", () => {
            this.#option = option;
            this.#answerTouched();
            this.#renderChoices(ticket);
          });
          // It is what gets typed, so nothing may hide in it here either.
          const words = this.#words("span", "");
          words.append(...markedText(document, option));
          row.append(input, words);
          list.append(row);
        }
        return [heading, ...this.#changedNote(), list];
      });
      return;
    }
    // Asking for changes needs a note; approving doesn't.
    this.#noteHeading.hidden = true;
    this.#noteHeading.textContent = "Note";
    this.#note.placeholder = this.#approval === "changes" ? "Say what should change" : "Add a note (optional)";
    this.#paint.paint(this.#choices, ["review", this.#approval, this.#changed], () => {
      const two = element(document, "div", "t-two");
      for (const [kind, label] of [["approved", "Approve"], ["changes", "Ask for changes"]] as const) {
        const pick = button(document, label, () => {
          this.#approval = kind;
          this.#answerTouched();
          this.#renderChoices(ticket);
        }, this.#approval === kind ? "on" : undefined);
        pick.setAttribute("aria-pressed", String(this.#approval === kind));
        pick.dataset.keep = kind;
        two.append(pick);
      }
      return [element(document, "h3", undefined, "Your answer"), ...this.#changedNote(), two];
    });
  }

  #renderDecided(ticket: TicketDetail): void {
    const document = this.#document;
    const answer = ticket.answer;
    this.#decided.hidden = !answer;
    this.#paint.paint(this.#decided, [answer, answer && clockTime(answer.at, new Date())], () => {
      if (!answer) return [];
      const box = element(document, "div", "t-decided");
      const words = answer.kind === "choice" ? answer.option : answer.kind === "approved" ? "Approved" : "Asked for changes";
      box.append(this.#words("strong", words));
      if (answer.note) box.append(this.#words("q", answer.note));
      box.append(element(document, "span", undefined, clockTime(answer.at, new Date())));
      return [element(document, "h3", undefined, answer.kind === "changes" ? "Your answer" : "Decided by you"), box];
    });
  }

  // #picked is the answer as it is now, or undefined before the person chose.
  #picked(ticket: TicketDetail): Pick<TicketAnswer, "kind" | "note" | "option"> | undefined {
    const note = this.#note.value;
    if (ticket.kind === "decision") return this.#option === undefined ? undefined : { kind: "choice", note, option: this.#option };
    return this.#approval && { kind: this.#approval, note, option: "" };
  }

  // #renderSending shows exactly what Send types and where, or why the answer
  // can't be sent and whom saving it wakes.
  #renderSending(): void {
    const model = this.#model;
    if (!model || model.ticket.state !== "for_you") return;
    const document = this.#document;
    const { herdrs, summary, terminals, ticket, waking } = model;
    const latest = this.#latest(summary, ticket);
    const asked = answerGoesTo(latest);
    const reply = latest.reply ?? { form: "nothing", why: "unreachable" };
    const picked = this.#picked(ticket);
    const to = asked && reply.form !== "nothing" ? asked : undefined;
    const text = to && picked ? reply.form === "whole" ? answerText(ticket.number, picked) : answeredLine(ticket.number) : undefined;
    const where = asked && liveFrom(asked, terminals);
    // An answer that can't be sent wakes the terminal that asked too.
    const woken = waking ? wokenBy(latest.watchers, to) : [];
    const back = allAway(woken, terminals);
    const when = whenWoken(latest, woken, woken.length === 1, back);
    const offer = JSON.stringify([reply.form, to?.source]);
    if (offer !== this.#offer) {
      if (this.#offer !== undefined) this.#offered = Date.now();
      this.#offer = offer;
    }
    this.#send.hidden = !to;
    this.#send.replaceChildren(...(to ? ["Send to ", placeNode(document, to, terminals)] : []));
    this.#save.textContent = to ? "Save only" : "Save";
    this.#save.className = to ? "" : "home-action-primary";
    const watching = latest.watchers.length;
    // The wakes wait for Herdr Core.
    const later = waking && !herdrs.has("core") && wakesOnceBack(latest.watchers);
    // wakes says whom saving the answer wakes, with who as the one that does it.
    const wakes = (who: string, so = who): Array<Node | string> => later ? [`Herdr can't be reached now. ${who} wakes the agents watching it once Herdr is back.`]
      : woken.length > 0 ? [`${who} wakes `, ...wakesText(document, latest, woken, terminals), ...(woken.length < watching ? [" Others see it when they check."] : [])]
      : [waking ? `${who} wakes nobody now.` : `Waking is off, so ${so} wakes nobody.`, " Agents see it when they check this ticket."];
    this.#savedWords = to ? undefined : () => wakes("Shepherdr");
    this.#paint.paint(this.#sending, [reply, where, text, woken.map((from) => liveFrom(from, terminals)), waking, watching, when, later], () => {
      if (!to) return [element(document, "p", "t-hint")].map((hint) => {
        hint.append(...later ? [] : [...whyUnsendable(document, asked, reply.why ?? "unreachable", terminals), " "], ...wakes("Saving your answer", "saving your answer"));
        return hint;
      });
      if (text === undefined || !where) return [];
      const box = element(document, "div", "t-sending");
      const line = element(document, "div", "t-to");
      line.append(terminalName(document, where.from, where.live));
      if (where.live?.hint) line.append(element(document, "small", undefined, where.live.hint));
      box.append(line, sentText(document, text));
      if (woken.length > 0) {
        const also = element(document, "p", "t-wakes");
        also.append("Also wakes ", ...wokenText(document, woken, terminals, true), ".");
        box.append(also);
      }
      return [element(document, "h3", undefined, "What will be sent"), box, ...(reply.form === "notice"
        ? [element(document, "p", "t-hint", "This agent gets only this line now, and reads your answer with the command in it.")] : [])];
    });
  }

  // #renderDelivery says how sending went.
  #renderDelivery({ summary, terminals, ticket }: TicketViewModel): void {
    const delivery = this.#latest(summary, ticket).delivery;
    this.#delivery.hidden = !delivery;
    this.#paint.paint(this.#delivery, [delivery, delivery?.to && liveFrom(delivery.to, terminals).from], () =>
      delivery ? deliveryText(this.#document, delivery, terminals) : []);
  }

  // #latest is the ticket in the live list while it is the same one. It also
  // knows what changes without the ticket changing.
  #latest(summary: TicketSummary | undefined, ticket: TicketDetail): TicketSummary {
    return summary?.changes === ticket.changes ? summary : ticket;
  }

  // #linked is the ticket's files from the live list as soon as it has newer
  // ones, before the details catch up, so the picture and Files change together
  // with the list.
  #linked(summary: TicketSummary | undefined, ticket: TicketDetail): TicketFile[] {
    return (summary && summary.changes >= ticket.changes ? summary : ticket).files;
  }

  // #renderProject shows which projects the ticket is in, and why.
  #renderProject({ groups, summary, terminals, ticket }: TicketViewModel): void {
    const document = this.#document;
    const latest = this.#latest(summary, ticket);
    const projects = ticketProjects(latest, groups).map(({ name }) => name);
    const putBy = projects.length > 0 ? latest.put_by && (latest.put_by.kind === "person" ? you : whoName(latest.put_by, terminals)) : undefined;
    const space = findSpace(groups, latest.space);
    const place = ticketSpace(latest, groups);
    this.#paint.paint(this.#project, [projects, putBy, place, space?.closed, groups.unreadable], () => {
      const why = element(document, "span", "why");
      if (putBy) why.append("Put here by ", nameNode(document, putBy), ".");
      else if (groups.unreadable) why.append("Shepherdr can't read its projects.", ...(place ? [" Its space is ", bold(document, place), "."] : []));
      else if (!place) why.append("It has no space.");
      else if (projects.length > 0) why.append("From its space, ", bold(document, place), space?.closed ? ", which is closed." : ".");
      else why.append("Its space, ", bold(document, place), space?.closed ? ", which is closed, has no project." : ", has no project.");
      const name = element(document, "span", "who");
      const names = element(document, "span");
      if (projects.length === 0) names.append(nameNode(document, { own: true, text: "No project" }));
      projects.forEach((project, index) => names.append(...(index > 0 ? [", "] : []), bold(document, project)));
      name.append(names);
      const words = element(document, "span");
      words.append(name, why);
      const row = element(document, "li");
      row.append(words);
      if (!groups.unreadable) {
        const change = button(document, "Change", () => this.#actions.move());
        change.dataset.keep = "move";
        change.setAttribute("aria-label", "Change the project");
        row.append(change);
      }
      const list = element(document, "ul", "t-people");
      list.append(row);
      return [element(document, "h3", undefined, projects.length > 1 ? "Projects" : "Project"), list];
    });
  }

  // #openTerminal is the button beside a terminal's name while that exact terminal
  // is there.
  #openTerminal(terminal: { from: SharedFrom; live?: LiveTerminal | undefined } | undefined, keep: string): HTMLElement[] {
    const live = terminal?.live;
    if (!live) return [];
    const open = button(this.#document, "", () => this.#actions.openTerminal(live), "t-icon t-terminal");
    open.title = "Open terminal";
    open.setAttribute("aria-label", `Open terminal ${fullName(terminal.from)}${live.hint ? `, ${live.hint}` : ""}`);
    open.dataset.keep = `terminal ${keep}`;
    open.append(icon(this.#document, ["M4 4h16v16H4z", "M7 8l4 4-4 4m6 0h4"]));
    return [open];
  }

  #renderAssigned(model: TicketViewModel): void {
    const { summary, terminals, ticket } = model;
    const document = this.#document;
    const assignee = this.#latest(summary, ticket).assignee;
    const done = over(ticket);
    this.#assigned.hidden = done && !assignee;
    const terminal = assignee?.who.from && liveFrom(assignee.who.from, terminals);
    const gone = this.#goneHere(model, assignee?.who.from, "assigned");
    // why holds sentences, whose names are shown as names.
    const why: Array<Array<WhoName | string>> = [...terminal?.live?.hint ? [[terminal.live.hint]] : [], ...terminal?.other ? [["A different agent is there now"]] : []];
    if (gone) why.unshift([gone.reason.slice(0, -1)]);
    const movedAt = assignee && this.#movedHere(ticket, assignee.who);
    if (movedAt !== undefined) why.push([`Moved here by you at ${clockTime(movedAt, new Date())}`]);
    if (assignee) {
      // A ticket moved here was given by whoever assigned it, also when that is
      // the terminal that has it now.
      const itself = movedAt === undefined && assignee.who.from && assignee.by.from?.source === assignee.who.from.source;
      const at = clockTime(assignee.at, new Date());
      why.push(itself ? [`Took it at ${at}`] : ["Assigned by ", assignee.by.kind === "person" ? you : whoName(assignee.by, terminals), ` at ${at}`]);
      if (assignee.who.kind === "terminal" && ticket.state === "for_you") {
        why.push([ticket.kind === "decision" ? "Gets the ticket once you choose"
          : ticket.kind === "review" ? "Gets the ticket once you approve" : "Approving it finishes this ticket"]);
      }
    } else if (ticket.state === "for_you") {
      why.push([ticket.kind === "decision" ? "Your answer finishes this ticket" : "Approving it finishes this ticket"]);
    }
    this.#paint.paint(this.#assigned, [assignee, terminal, why, done, gone?.shows], () => {
      const row = element(document, "li");
      const words = element(document, "span");
      const name = element(document, "span", "who");
      name.append(nameNode(document, assignee ? whoName(assignee.who, terminals) : { own: true, text: "Nobody yet" }));
      words.append(terminal ? terminalName(document, terminal.from, terminal.live) : name);
      if (why.length > 0) {
        const line = element(document, "span", "why");
        why.forEach((sentence, index) => {
          line.append(index ? " " : "", ...this.#sentence(sentence), ".");
        });
        words.append(line);
      }
      const acts = element(document, "span", "t-acts");
      acts.append(...this.#openTerminal(terminal, "assignee"));
      row.append(words, acts);
      if (!done) {
        const change = button(document, assignee ? "Change" : "Assign", () => this.#actions.assign());
        change.dataset.keep = "assign";
        if (assignee) change.setAttribute("aria-label", "Change who this is assigned to");
        acts.append(change);
      }
      const list = element(document, "ul", "t-people");
      list.append(row);
      return [element(document, "h3", undefined, "Assigned to"), list, ...gone?.nodes() ?? []];
    });
  }

  // #movedHere is when the person last moved the ticket to its assignee, unless
  // it was assigned again since.
  #movedHere(ticket: TicketDetail, who: TicketWho): number | undefined {
    for (const entry of [...ticket.trail].reverse()) {
      if (entry.what === "assigned") return undefined;
      if (entry.what === "terminal_moved" && who.from && entry.whom?.from?.source === who.from.source) return entry.at;
    }
    return undefined;
  }

  // #goneHere is what a place on the ticket that names a terminal says once that
  // terminal closed for good and still holds the ticket: why, and beneath the
  // first such place, how many of its tickets aren't finished, with Move its
  // tickets.
  #goneHere({ gone, summary, ticket, tickets }: TicketViewModel, from: SharedFrom | undefined, place: "head" | "review" | "assigned"):
    { nodes: () => HTMLElement[]; reason: string; shows: unknown } | undefined {
    const latest = this.#latest(summary, ticket);
    if (!from || !gone.has(from.source) || rolesOf(latest, from.source).length === 0) return undefined;
    const reason = `Closed in ${herdrNames[from.herdr]}.`;
    const first = (["head", "review", "assigned"] as const).find((other) => other === "head" ? latest.asked_by.from?.source === from.source
      : other === "review" ? latest.kind === "task" && latest.state === "for_you" && latest.review?.by.from?.source === from.source
      : latest.assignee?.who.from?.source === from.source);
    if (first !== place) return { nodes: () => [], reason, shows: reason };
    const count = ticketsOf(tickets, from.source).length;
    return {
      nodes: () => {
        const hint = element(this.#document, "p", "t-hint t-move-hint", count === 1
          ? "This is its only unfinished ticket. You can give it to an agent that is running now."
          : `${count} of its tickets aren't finished. You can give them to an agent that is running now.`);
        const move = button(this.#document, "Move its tickets", () => this.#actions.moveTerminal(from), "t-add");
        move.setAttribute("aria-haspopup", "dialog");
        move.dataset.keep = `move ${place}`;
        return [hint, move];
      },
      reason, shows: [reason, count],
    };
  }

  // #renderLinks shows what a task waits on, and what waits on this ticket.
  #renderLinks({ summary, ticket, tickets }: TicketViewModel): void {
    const document = this.#document;
    const done = over(ticket);
    const waiting = waitsOn(tickets, this.#latest(summary, ticket));
    const held = unblocks(tickets, ticket.number);
    const shows = (linked: readonly TicketSummary[]) => linked.map(({ number, state, title }) => [number, state, title]);
    const row = (linked: TicketSummary, card: string, removable: boolean): HTMLElement => {
      const open = button(document, "", () => {
        if (!this.#actions.early()) this.#actions.openTicket(linked.number);
      }, "t-link");
      open.dataset.keep = `${card} ${linked.number}`;
      open.append(stateTag(document, linked.state), element(document, "span", "t-number", `#${linked.number}`), this.#words("span", linked.title, "t-title"));
      const item = element(document, "li");
      item.append(open);
      if (removable) {
        const remove = button(document, "", () => void this.#stopWaiting(linked.number, remove), "t-icon");
        remove.append(icon(document, ["M18 6 6 18M6 6l12 12"]));
        remove.title = "Remove";
        remove.setAttribute("aria-label", `Stop waiting on #${linked.number}`);
        remove.dataset.keep = `stop ${linked.number}`;
        item.append(remove);
      }
      return item;
    };
    const card = (heading: string, linked: readonly TicketSummary[], removable: boolean): HTMLElement[] => {
      const list = element(document, "ul", "t-people t-links");
      list.append(...linked.map((one) => row(one, heading, removable)));
      return [element(document, "h3", undefined, heading), ...(linked.length > 0 ? [list] : [])];
    };
    this.#waitsOn.hidden = ticket.kind !== "task" || done && waiting.length === 0;
    this.#paint.paint(this.#waitsOn, [shows(waiting), done], () => {
      const nodes = card("Waiting on", waiting, !done);
      if (waiting.length === 0) nodes.push(element(document, "p", "t-hint", "This waits on no other ticket."));
      if (!done) {
        const add = button(document, "Add", () => this.#actions.waitOn(), "t-add");
        add.setAttribute("aria-label", "Add a ticket this waits on");
        add.dataset.keep = "wait on";
        nodes.push(add);
      }
      return nodes;
    });
    this.#unblocks.hidden = held.length === 0;
    this.#paint.paint(this.#unblocks, shows(held), () => card("Unblocks", held, false));
  }

  // #renderCommentHint says who a comment wakes.
  #renderCommentHint({ herdrs, summary, terminals, ticket, waking }: TicketViewModel): void {
    const latest = this.#latest(summary, ticket);
    const { watchers } = latest;
    const woken = waking ? wokenBy(watchers) : [];
    const back = allAway(woken, terminals);
    const when = whenWoken(latest, woken, woken.length === 1, back);
    const later = waking && !herdrs.has("core") && wakesOnceBack(watchers);
    this.#paint.paint(this.#commentHint, [waking, watchers.length, when, woken.map((from) => liveFrom(from, terminals)), later], () => {
      if (later) return ["Herdr can't be reached now. A comment wakes the agents watching this ticket once Herdr is back."];
      if (woken.length === 0) return [`${waking ? "A comment wakes nobody now. " : ""}Agents see it when they check this ticket.`];
      return ["A comment wakes ", ...wakesText(this.#document, latest, woken, terminals),
        ...(woken.length < watchers.length ? [" Others see it when they check."] : [])];
    });
  }

  #renderWatchers({ oldCore, summary, terminals, ticket, waking }: TicketViewModel): void {
    const document = this.#document;
    const latest = this.#latest(summary, ticket);
    const stopped = waking && !oldCore && latest.waking_stopped === true;
    const woken = wokenBy(latest.watchers);
    const back = allAway(woken, terminals);
    const hint = !waking ? "Waking is off. These agents see changes when they check."
      : oldCore ? "Shepherdr doesn't wake these agents: that needs Herdr Core 0.1.20 or newer. They see changes when they check."
      : stopped ? "Waking stopped after 10 wakes. An answer or a comment from you starts it again."
      : `Shepherdr wakes these agents when this ticket changes, ${whenWoken(latest, woken, false, back)}` +
        (!back && woken.some((from) => away(from, terminals)) ? " An agent that isn't there now is woken once it is back." : "");
    const unwoken = ({ from, waiting, wakes }: TicketWatcher, live: LiveTerminal | undefined): string[] => {
      if (oldCore && from.herdr === "core") return []; // the hint says that it isn't woken
      if (waiting) return ["Waiting to wake it"];
      if (!waking || wakes || !live?.status) return [];
      return [from.herdr === "tui" ? "Shepherdr doesn't wake Herdr TUI terminals" : "a different agent is there now"];
    };
    const watchers = latest.watchers.map((watcher) => ({ watcher, ...liveFrom(watcher.from, terminals) }));
    const now = new Date();
    const reason = { asked: () => ticket.kind === "task" ? "Created this" : "Asked this", assigned: () => "Assigned", itself: (since: number) => `Watching since ${clockTime(since, now)}`, person: () => "Added by you", moved: () => "Moved here by you" };
    const rows = watchers.map(({ from, live, other, watcher }) => ({
      from, live, source: watcher.from.source,
      why: [reason[watcher.why](watcher.since), ...(live?.hint ? [live.hint] : []), ...(other ? ["a different agent is there now"] : live && !live.status ? ["no agent there now"] : []),
        ...unwoken(watcher, live)].join(" · "),
    }));
    this.#paint.paint(this.#watchers, [rows, hint], () => {
      const add = button(document, "Add a watcher", () => this.#actions.addWatcher(), "t-add");
      add.dataset.keep = "add";
      const heading = element(document, "h3", undefined, "Watchers");
      if (rows.length === 0) return [heading, element(document, "p", "t-hint", "Nobody is watching this ticket."), add];
      const list = element(document, "ul", "t-people");
      for (const { from, live, source, why } of rows) {
        const row = element(document, "li");
        const words = element(document, "span");
        words.append(terminalName(document, from, live), element(document, "span", "why", why));
        // Both are icons, so the name keeps its line on a phone.
        const remove = button(document, "", () => void this.#removeWatcher(source, remove), "t-icon");
        remove.append(icon(document, ["M18 6 6 18M6 6l12 12"]));
        remove.title = "Remove";
        remove.setAttribute("aria-label", `Remove ${fullName(from)}${live?.hint ? `, ${live.hint}` : ""} from the watchers`);
        remove.dataset.keep = source;
        const acts = element(document, "span", "t-acts");
        acts.append(...this.#openTerminal({ from, live }, source), remove);
        row.append(words, acts);
        list.append(row);
      }
      return [heading, list, element(document, "p", "t-hint", hint), add];
    });
    // The notification that waking stopped opens the ticket, and why is in here.
    // Opening it would move the comment box away while the person writes in it.
    if (stopped && !this.#stopped) {
      if (document.activeElement === this.#comment || this.#comment.value !== "") this.#say(this.#stoppedNote, hint);
      else this.#watchersFold.open();
    }
    if (!stopped) this.#say(this.#stoppedNote, undefined);
    this.#stopped = stopped;
  }

  #renderTrail({ terminals, ticket }: TicketViewModel): void {
    const document = this.#document;
    const now = new Date();
    // The trail keeps each terminal's name from that moment.
    this.#paint.paint(this.#trail, [ticket.number, ticket.changes, ticket.kind, now.toDateString()], () => {
      const list = element(document, "ol", "t-trail");
      for (const entry of [...ticket.trail].reverse()) {
        const line = element(document, "li", entry.who.kind === "shepherdr" ? "minor" : undefined);
        line.append(element(document, "time", undefined, clockTime(entry.at, now)), ...this.#entry(entry, ticket, terminals));
        list.append(line);
      }
      return [element(document, "h3", undefined, "Trail"), list];
    });
  }

  // #resumed says that a start took up a task its assignee had paused.
  #resumed(start: TicketEntry, trail: readonly TicketEntry[]): boolean {
    const before = trail.slice(0, trail.indexOf(start)).reverse().find(({ what }) => what === "started" || what === "paused" || what === "assigned");
    return before?.what === "paused";
  }

  #entry(entry: TicketEntry, ticket: TicketDetail, terminals: Terminals): Array<Node | string> {
    const document = this.#document;
    const name = (who: TicketWho) => nameNode(document, whoName(who, terminals));
    const mine = entry.who.kind === "person";
    const same = entry.whom?.from !== undefined && entry.whom.from.source === entry.who.from?.source;
    const quote = (text: string) => text ? [this.#words("q", text)] : [];
    // The command calls a question's text its body.
    const changed = entry.text.replace("body", ticket.kind === "task" ? "details" : "text").replace(/, ([^,]*)$/, " and $1");
    const whom = entry.whom;
    switch (entry.what) {
      case "created":
        return [name(entry.who), " created this"];
      case "asked":
        return [name(entry.who), ticket.kind === "decision" ? " asked you to decide" : " asked you to review"];
      case "question_changed":
        return [name(entry.who), ` changed the ${changed}`];
      case "asked_again":
        return [name(entry.who), " asked you again", ...(changed ? [`, and changed the ${changed}`] : [])];
      case "answered": {
        const answer = entry.answer;
        if (answer?.kind === "choice") return [name(entry.who), " chose ", element(document, "bdi", undefined, answer.option), ...quote(answer.note)];
        return [name(entry.who), answer?.kind === "approved" ? " approved this" : " asked for changes", ...quote(answer?.note ?? "")];
      }
      case "commented":
        return [name(entry.who), " commented", this.#commentText(ticket.trail.indexOf(entry), entry.text)];
      case "file_linked":
        return [name(entry.who), " linked ", element(document, "bdi", undefined, entry.text)];
      case "assigned":
        if (!whom && entry.text) return [name(entry.who), " assigned this to nobody, because the terminal it was assigned to had closed"];
        if (!whom) return [name(entry.who), mine ? " assigned this to nobody" : " gave this up"];
        if (same) return [name(entry.who), " took this"];
        return [name(entry.who), " assigned this to ", whom.kind === "person" ? nameNode(document, you) : name(whom)];
      case "terminal_moved":
        return [name(entry.who), " moved this from ", ...(entry.was ? [name(entry.was)] : []), " to ", ...(whom ? [name(whom)] : [])];
      case "moved":
        if (entry.text) return [name(entry.who), " moved this to the project ", bold(document, entry.text)];
        return [name(entry.who), ticket.space ? " made this follow its space again" : " took this out of its project"];
      case "sent": return ["Sent to ", ...(whom ? [name(whom)] : [])];
      case "not_sent": return notSentText(document, whom?.from, unsentReason(entry.text), terminals);
      case "unconfirmed": return ["Couldn't confirm that this reached ", ...(whom ? [name(whom)] : []), unconfirmedWhy(entry.text ? unsentReason(entry.text) : undefined)];
      case "woke": return ["Woke ", ...(whom ? [name(whom)] : [])];
      case "not_woken": return ["Didn't wake ", ...(whom ? [name(whom)] : []), wakeWhy(unsentReason(entry.text))];
      case "wake_unconfirmed": return ["Couldn't confirm waking ", ...(whom ? [name(whom)] : []), wakeWhy(entry.text ? unsentReason(entry.text) : undefined)];
      case "started": return [name(entry.who), this.#resumed(entry, ticket.trail) ? " started this again" : " started this"];
      case "paused": return [name(entry.who), " paused this"];
      case "review_asked": return [name(entry.who), " asked you to review this", ...quote(entry.text)];
      case "review_withdrawn": return [name(entry.who), " took the review back"];
      case "task_changed": return [name(entry.who), ` changed the ${changed}`];
      case "waits_on": return [name(entry.who), ` made this wait on #${entry.ticket}`];
      case "waits_on_removed": return [name(entry.who), ` took away the wait on #${entry.ticket}`];
      case "unblocked": return [name(entry.who), ` ${entry.text === "dropped" ? "dropped" : "finished"} #${entry.ticket}, so nothing holds this up now`];
      case "finished": return [name(entry.who), " finished this"];
      case "dropped": return [name(entry.who), " dropped this"];
      case "watched":
        if (mine && whom) return [name(entry.who), " added ", name(whom), " as a watcher"];
        return [name(whom ?? entry.who), " started watching"];
      case "unwatched": return [name(entry.who), " stopped watching"];
      case "watcher_removed": return [name(entry.who), " removed ", ...(whom ? [name(whom)] : []), " from the watchers"];
      case "watcher_closed": return [...(whom ? [name(whom)] : []), " closed, so it stopped watching"];
    }
  }

  // #run makes a change and says in feedback why it was refused.
  async #run(feedback: HTMLElement, change: TicketChange, body?: Record<string, unknown>): Promise<TicketResult | undefined> {
    this.#say(feedback, undefined);
    const result = await this.#actions.change(change, body);
    // A changed or already answered question says so above the ticket.
    if (result && !result.ok && result.reason !== "stale" && result.reason !== "already_answered") this.#say(feedback, result.text);
    return result;
  }

  async #saveAnswer(send: boolean): Promise<void> {
    const ticket = this.#model?.ticket;
    if (!ticket) return;
    // The buttons just changed, so the tap, or a held key, was meant for what was
    // there before.
    if (Date.now() - this.#offered < doubleTap) {
      this.#offered = Date.now();
      return;
    }
    const answer = this.#picked(ticket)?.kind;
    if (!answer) {
      if (this.#changed) this.#answerTouched();
      else this.#say(this.#answerFeedback, ticket.kind === "decision" ? "Choose one first." : "Choose Approve or Ask for changes first.");
      return;
    }
    if (answer === "changes" && this.#note.value.trim() === "") {
      this.#say(this.#answerFeedback, "Say what should change.");
      this.#note.focus();
      return;
    }
    const shown = this.#sending.querySelector("pre")?.textContent;
    const source = answerGoesTo(ticket)?.source;
    if (send && (!shown || !source)) return;
    // Saving without Send wakes whom the page said, as it said it when tapped.
    const after = send ? undefined : this.#savedWords?.();
    const result = await this.#run(this.#answerFeedback, "answer", {
      answer, revision: ticket.revision, text: this.#note.value, ...(ticket.kind === "decision" ? { option: this.#option } : {}),
      // Shepherdr checks whether Send is there and refuses a save that would do
      // something other than what the page shows.
      ...(send ? { send: { source, text: shown } } : { send_offered: !this.#send.hidden }),
    });
    if (result?.ok) {
      this.#note.value = "";
      this.#actions.answered(after);
    }
  }

  async #saveComment(): Promise<void> {
    if (this.#comment.value.trim() === "") {
      this.#say(this.#commentFeedback, "Write a comment first.");
      this.#comment.focus();
      return;
    }
    const text = this.#comment.value;
    const result = await this.#run(this.#commentFeedback, "comment", { text });
    if (result?.ok) {
      // Anything written since it was sent stays.
      if (this.#comment.value === text) this.#comment.value = "";
      this.#say(this.#commentFeedback, "Comment added.");
    }
  }

  async #markFinished(): Promise<void> {
    await this.#run(this.#commentFeedback, "finish");
  }

  async #removeWatcher(source: string, control: HTMLButtonElement): Promise<void> {
    control.disabled = true;
    await this.#run(this.#watcherFeedback, "watchers/remove", { watcher: source });
    if (!this.#watcherFeedback.hidden) this.#watchersFold.open();
    control.disabled = false;
  }

  async #stopWaiting(number: number, control: HTMLButtonElement): Promise<void> {
    if (this.#actions.early()) return;
    control.disabled = true;
    const result = await this.#run(this.#waitsOnFeedback, "waits-on/remove", { ticket: number });
    // The next row is under the finger now.
    if (result?.ok) this.#actions.moved();
    control.disabled = false;
  }
}
