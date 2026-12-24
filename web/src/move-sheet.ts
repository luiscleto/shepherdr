import { button, doubleTap, element } from "./dom";
import { exactKeys, fullName, herdrNames, placeText, record, type SharedFrom } from "./shared-model";
import { agentName, bold, liveFrom, type Terminals } from "./ticket-names";
import { stateTag } from "./ticket-view";
import {
  capital,
  numberList,
  plainLine,
  requestKey,
  rolesOf,
  terminalKey,
  ticketRoleLabels,
  ticketsByState,
  ticketsOf,
  type LiveTerminal,
  type TicketSummary,
} from "./tickets-model";

// Move tickets gives the unfinished tickets of a terminal that closed for good to
// an agent that is running now, which the person picks. The sheet is the
// confirmation: its button names how many tickets and exactly which agent.

// MoveSkip is why a ticket that was listed didn't move.
export type MoveSkip = "finished" | "dropped" | "deleted" | "changed";

// MoveReply is what Shepherdr answered: which tickets moved and which didn't, or
// why none did.
export interface MoveReply {
  moved: number[];
  reason?: string;
  skipped: Array<{ number: number; why: MoveSkip }>;
  text?: string;
}

const skips = new Set<unknown>(["finished", "dropped", "deleted", "changed"] satisfies MoveSkip[]);

function ticketNumber(value: unknown): value is number {
  return Number.isSafeInteger(value) && (value as number) > 0;
}

// parseMoveReply reads Shepherdr's answer to a move, or undefined for anything
// else.
export function parseMoveReply(value: unknown): MoveReply | undefined {
  const reply = record(value);
  if (!reply || !exactKeys(reply, ["moved", "skipped"], ["reason", "text"]) || !Array.isArray(reply.moved) || !Array.isArray(reply.skipped) ||
    !reply.moved.every(ticketNumber) || Object.hasOwn(reply, "reason") && typeof reply.reason !== "string" ||
    Object.hasOwn(reply, "text") && typeof reply.text !== "string") return undefined;
  const skipped: MoveReply["skipped"] = [];
  for (const candidate of reply.skipped) {
    const skip = record(candidate);
    if (!skip || !exactKeys(skip, ["number", "why"]) || !ticketNumber(skip.number) || !skips.has(skip.why)) return undefined;
    skipped.push({ number: skip.number, why: skip.why as MoveSkip });
  }
  return {
    moved: reply.moved, skipped,
    ...(typeof reply.reason === "string" && reply.reason ? { reason: reply.reason } : {}),
    ...(typeof reply.text === "string" && reply.text ? { text: reply.text } : {}),
  };
}

// MoveResult is a move as the page knows it: unsure says no reply came, so the
// tickets may have moved all the same.
export interface MoveResult {
  ok: boolean;
  reply?: MoveReply;
  unsure?: boolean;
}

const requestTime = 15_000;

// moveTickets asks Shepherdr to move them, and gives up after the time limit.
export async function moveTickets(body: Record<string, unknown>): Promise<MoveResult> {
  const limit = new AbortController();
  const timer = setTimeout(() => limit.abort(), requestTime);
  try {
    const response = await fetch("/api/tickets/move-tickets", {
      body: JSON.stringify(body), cache: "no-store", credentials: "same-origin", headers: { "Content-Type": "application/json" },
      method: "POST", mode: "same-origin", signal: limit.signal,
    });
    const reply = parseMoveReply(await response.json().catch(() => undefined));
    return { ok: response.ok && reply !== undefined, ...(reply ? { reply } : {}) };
  } catch {
    return { ok: false, unsure: true };
  } finally {
    clearTimeout(timer);
  }
}

function tickets(count: number): string {
  return `${count} ${count === 1 ? "ticket" : "tickets"}`;
}

// movedText says what a move did, with the names it shows as names, and the
// agent's tab as Move named it. left are the tickets the person unticked.
export function movedText(document: Document, reply: MoveReply, to: SharedFrom, hint: string | undefined, gone: SharedFrom, left: readonly number[]): Array<Node | string> {
  const parts: Array<Node | string> = reply.moved.length > 0
    ? ["Moved ", tickets(reply.moved.length), " to ", bold(document, fullName(to)), hint ? ` (${hint}).` : "."] : ["Nothing moved."];
  if (left.length > 0) parts.push(` ${numberList(left)} stayed with `, bold(document, fullName(gone)), ".");
  const words: Record<MoveSkip, (one: boolean) => string> = {
    changed: () => "changed meanwhile", deleted: (one) => `${one ? "was" : "were"} deleted`, dropped: (one) => `${one ? "was" : "were"} dropped`, finished: () => "had finished",
  };
  for (const why of ["finished", "dropped", "deleted", "changed"] as const) {
    const numbers = reply.skipped.filter((skip) => skip.why === why).map(({ number }) => number);
    if (numbers.length > 0) parts.push(` ${numberList(numbers)} ${words[why](numbers.length === 1)}, so ${numbers.length === 1 ? "it" : "they"} didn't move.`);
  }
  return parts;
}

export interface MoveSheetModel {
  gone: SharedFrom;
  terminals: Terminals;
  tickets: readonly TicketSummary[];
  // wakes says Shepherdr wakes agents now, and waking that Wake watching agents
  // is on.
  wakes: boolean;
  waking: boolean;
}

export interface MoveSheetActions {
  cancel(): void;
  // done is told what a move did, as the ticket shows it.
  done(text: Array<Node | string>): void;
}

// MoveSheet is the sheet's content: who closed, the running agents, its unfinished
// tickets, and Move. Names are untrusted text, each in its own direction.
export class MoveSheet {
  readonly content: HTMLElement[];
  readonly #document: Document;
  readonly #model: MoveSheetModel;
  readonly #actions: MoveSheetActions;
  readonly #agents: HTMLElement;
  readonly #none: HTMLElement;
  readonly #rows = new Map<number, { box: HTMLInputElement; removed: HTMLElement; ticket: TicketSummary }>();
  readonly #count: HTMLElement;
  readonly #wake: HTMLElement;
  readonly #feedback: HTMLElement;
  readonly #move: HTMLButtonElement;
  readonly #cancel: HTMLButtonElement;
  readonly #opened = Date.now();
  // refused are the agents Shepherdr said aren't there, so they leave the list.
  readonly #refused = new Set<string>();
  #picked: LiveTerminal | undefined;
  // changed is when what Move does last changed, so a tap meant for what was
  // there before moves nothing.
  #changed = Date.now();
  #busy = false;
  // done says the move was made, so the rest of a tap sends nothing more.
  #done = false;
  // sent is the last move asked for, and its key, sent again if no reply came.
  #sent: { body: string; key: string } | undefined;

  constructor(document: Document, model: MoveSheetModel, actions: MoveSheetActions) {
    this.#document = document;
    this.#model = model;
    this.#actions = actions;
    const gone = this.#goneName();
    const copy = element(document, "p", "home-action-copy");
    copy.append(bold(document, gone), ` was closed in ${herdrNames[model.gone.herdr]}. Give its unfinished tickets to an agent that is running now. They keep their state, files, links and trail.`);
    const giveTo = element(document, "h3", "t-move-heading", "Give them to");
    giveTo.id = "move-give-to";
    this.#agents = element(document, "div", "t-pick t-move");
    this.#agents.setAttribute("role", "group");
    this.#agents.setAttribute("aria-labelledby", giveTo.id);
    this.#none = element(document, "p", "home-action-help", "No agents are running now.");
    this.#count = element(document, "h3", "t-move-heading");
    this.#count.id = "move-tickets";
    const list = element(document, "div", "t-pick t-move t-ticks");
    list.setAttribute("role", "group");
    list.setAttribute("aria-labelledby", this.#count.id);
    for (const ticket of ticketsByState(ticketsOf(model.tickets, model.gone.source)).flatMap((group) => group.tickets)) {
      const row = element(document, "label", "t-move-ticket");
      const box = element(document, "input");
      box.type = "checkbox";
      box.checked = true;
      box.addEventListener("change", () => this.#render(true));
      const words = element(document, "span");
      const line = element(document, "span", "t-move-line");
      const title = element(document, "span", "t-title", ticket.title);
      title.dir = "auto";
      line.append(stateTag(document, ticket.state), element(document, "span", "t-number", `#${ticket.number}`), title);
      const removed = element(document, "small", undefined, "You had removed this agent from its watchers. Moving adds it back.");
      removed.hidden = true;
      words.append(line, element(document, "small", undefined, rolesOf(ticket, model.gone.source).map((role) => ticketRoleLabels[role]).join(" · ")), removed);
      row.append(box, words);
      list.append(row);
      this.#rows.set(ticket.number, { box, removed, ticket });
    }
    this.#wake = element(document, "p", "home-action-help t-move-wake");
    this.#feedback = element(document, "p", "home-action-help t-move-refused");
    this.#feedback.setAttribute("role", "status");
    this.#feedback.tabIndex = -1;
    this.#feedback.hidden = true;
    this.#move = button(document, "", () => void this.#moveThem(), "home-action-primary");
    this.#cancel = button(document, "Cancel", () => actions.cancel());
    const buttons = element(document, "div", "home-action-buttons");
    buttons.append(this.#move, this.#cancel);
    this.content = [copy, giveTo, this.#none, this.#agents, this.#count, list, this.#wake, this.#feedback, buttons];
    this.#renderAgents();
    this.#render(false);
  }

  #goneName(): string {
    return fullName(liveFrom(this.#model.gone, this.#model.terminals).from);
  }

  // #agentsNow are the running agents in Home's order, without those Shepherdr
  // said aren't there.
  #agentsNow(): LiveTerminal[] {
    return Array.from(this.#model.terminals).filter(([key, live]) => live.status !== undefined && !this.#refused.has(key)).map(([, live]) => live);
  }

  #renderAgents(): void {
    const document = this.#document;
    const agents = this.#agentsNow();
    this.#agents.replaceChildren(...agents.map((live) => {
      // Two in the same place and tab each show their tab, whatever their agents.
      const row = button(document, "", () => this.#pick(live));
      row.append(...agentName(document, { ...live, ...(live.placeHint ?? live.hint ? { hint: live.placeHint ?? live.hint } : {}) }));
      row.setAttribute("aria-pressed", String(live === this.#picked));
      row.dataset.key = terminalKey(live.herdr, { pane_id: live.paneID, terminal_id: live.terminalID });
      return row;
    }));
    this.#agents.hidden = agents.length === 0;
    this.#none.hidden = agents.length > 0;
  }

  #pick(live: LiveTerminal): void {
    // The rest of the double tap that opened the sheet lands here.
    if (this.#busy || Date.now() - this.#opened < doubleTap) return;
    this.#picked = live;
    for (const row of Array.from(this.#agents.querySelectorAll("button"))) {
      row.setAttribute("aria-pressed", String(row.dataset.key === terminalKey(live.herdr, { pane_id: live.paneID, terminal_id: live.terminalID })));
    }
    this.#feedback.hidden = true;
    this.#render(true);
  }

  // #ticked are the numbers of the tickets that stay ticked.
  #ticked(): number[] {
    return Array.from(this.#rows).filter(([, row]) => row.box.checked).map(([number]) => number);
  }

  // #render says how many tickets move, to whom, whom Shepherdr wakes and which
  // rows the agent was removed from.
  #render(changed: boolean): void {
    const document = this.#document;
    const picked = this.#picked;
    const ticked = this.#ticked();
    if (changed) this.#changed = Date.now();
    this.#count.textContent = `Tickets (${ticked.length} of ${this.#rows.size})`;
    const target: Array<Node | string> = [];
    if (picked) {
      const hint = picked.placeHint ?? picked.hint;
      target.push(" to ", element(document, "bdi", undefined, fullName(picked.from)), ...hint ? [` (${hint})`] : []);
    }
    this.#move.replaceChildren(`Move ${tickets(ticked.length)}`, ...target);
    this.#move.disabled = this.#busy || !picked || ticked.length === 0;
    const them = this.#rows.size === 1 ? "it" : "them";
    const where = picked ? picked.herdr : "core";
    this.#wake.textContent = `The agent you pick watches ${them}, and ${them === "it" ? "the ticket's answers" : "answers to their questions"} go to it. ` + (!this.#model.waking
      ? `Waking is off, so the agent sees ${them} when it checks.`
      : where === "tui" ? `Shepherdr doesn't wake Herdr TUI terminals, so the agent sees ${them} when it checks.`
      : !this.#model.wakes ? `The agent sees ${them} when it checks.`
      : this.#rows.size === 1 ? "Shepherdr wakes it once." : "Shepherdr wakes it once, with one line for all of them.");
    for (const { removed, ticket } of this.#rows.values()) {
      removed.hidden = !picked || !(ticket.removed ?? []).some((from) => from.current !== undefined && !liveFrom(from, this.#model.terminals).other &&
        terminalKey(from.herdr, from.current) === terminalKey(picked.herdr, { pane_id: picked.paneID, terminal_id: picked.terminalID }));
    }
  }

  #say(parts: Array<Node | string>): void {
    this.#feedback.replaceChildren(...parts);
    this.#feedback.hidden = false;
  }

  async #moveThem(): Promise<void> {
    const picked = this.#picked;
    const numbers = this.#ticked();
    if (this.#busy || this.#done || !picked || numbers.length === 0) return;
    // What Move does just changed, so the tap, or a held key, was meant for what
    // was there before.
    if (Date.now() - this.#changed < doubleTap) {
      this.#changed = Date.now();
      return;
    }
    const request = { gone: this.#model.gone.source, numbers, to: { agent: picked.from.agent ?? "", herdr: picked.herdr, pane_id: picked.paneID, terminal_id: picked.terminalID } };
    // The same move again, after no reply came, has the same key, so nothing moves twice.
    const body = JSON.stringify(request);
    const key = this.#sent?.body === body ? this.#sent.key : requestKey();
    this.#sent = { body, key };
    this.#busy = true;
    this.#feedback.hidden = true;
    this.#setBusy(true);
    const result = await moveTickets({ ...request, key });
    this.#busy = false;
    // The rest of a double tap that lands once the reply is in sends nothing.
    this.#changed = Date.now();
    this.#setBusy(false);
    const reply = result.reply;
    if (result.ok && reply) {
      this.#done = true;
      const left = Array.from(this.#rows.keys()).filter((number) => !numbers.includes(number)).sort((a, b) => a - b);
      this.#actions.done(movedText(this.#document, reply, picked.from, picked.placeHint ?? picked.hint, liveFrom(this.#model.gone, this.#model.terminals).from, left));
      return;
    }
    const name = bold(this.#document, fullName(picked.from));
    switch (reply?.reason) {
      case "target_gone":
      case "other_agent": {
        // Nothing stays picked, so Move never names an agent that isn't there.
        // One that closed leaves the list.
        if (reply.reason === "target_gone") this.#refused.add(terminalKey(picked.herdr, { pane_id: picked.paneID, terminal_id: picked.terminalID }));
        this.#picked = undefined;
        this.#renderAgents();
        this.#render(true);
        this.#say(reply.reason === "target_gone" ? [name, " isn't there now, so nothing moved. Pick another agent."]
          : ["A different agent is in ", bold(this.#document, placeText(picked.from)), " now, so nothing moved."]);
        break;
      }
      case "already_moved":
        this.#say(["These tickets were already moved."]);
        break;
      default:
        this.#say([result.unsure ? "Shepherdr took too long to answer, so they may have moved already. Try again: nothing moves twice."
          : reply?.text ? `${capital(plainLine(reply.text))}.` : "That didn't work. Try again."]);
    }
    this.#feedback.focus({ preventScroll: true });
    this.#feedback.scrollIntoView({ block: "nearest" });
  }

  #setBusy(busy: boolean): void {
    for (const control of [...Array.from(this.#agents.querySelectorAll("button")), ...Array.from(this.#rows.values(), (row) => row.box), this.#cancel]) {
      control.disabled = busy;
    }
    this.#render(false);
  }
}
