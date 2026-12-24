import { element } from "./dom";
import { away, bold, liveFrom, nameNode, type Terminals } from "./ticket-names";
import { fullName, placeText, type SharedFrom } from "./shared-model";
import type { LiveTerminal, TicketAnswer, TicketDelivery, TicketSummary, TicketUnsent, TicketWatcher } from "./tickets-model";

// What Shepherdr types into a terminal when the person sends an answer or tells
// an agent about a new ticket. The server builds the same text and types nothing
// if this one differs; internal/tickets/testdata/sent.json holds both to it.

// keptNote is a note as Shepherdr keeps it: without the control characters that
// could act on a terminal, and nothing at all if it shows nothing.
function keptNote(note: string): string {
  const kept = note.replace(/[\u0000-\u0008\u000b-\u001f\u007f-\u009f]/g, "");
  return /^[\s\p{Cf}\p{Default_Ignorable_Code_Point}\p{Variation_Selector}\u2800\u{16fe4}\u{1d159}]*$/u.test(kept) ? "" : kept;
}

// fenced has a mark before every line, so none can pass for Shepherdr's.
function fenced(text: string): string {
  return text.split(/\r\n|[\n\r\u2028\u2029]/).map((line) => `  | ${line}\n`).join("");
}

export function answerText(number: number, { kind, note, option }: Pick<TicketAnswer, "kind" | "note" | "option">): string {
  const kept = keptNote(note);
  return `[Shepherdr] Ticket #${number} was answered.\n` +
    (kind === "choice" ? `Choice:\n${fenced(option)}` : kind === "approved" ? "Approved\n" : "Changes asked\n") +
    (kept ? `Note from the person:\n${fenced(kept)}` : "") +
    `Details: shepherdr ticket show ${number}`;
}

// unseen is a character that may show nothing, look like a plain space, or turn
// the text around it: by its Unicode properties, so new ones count too, and also
// the ones Unicode doesn't know yet. Last are blanks that it counts as visible.
const unseen = /(?![ \n\t])[\p{C}\p{Z}\p{Default_Ignorable_Code_Point}\p{Variation_Selector}\u2800\ufffc\u{13441}\u{13442}\u{16fe4}\u{1d159}]/u;

// emoji is one emoji by Unicode's rules for sequences: plain, with a skin tone,
// or a symbol that a selector turns into one, such as the heart. Joiners between
// emoji make them one, such as a family. The person sees what is in it as the
// emoji, but not a joiner or a selector anywhere else.
const emoji = /(?:\p{Emoji_Modifier_Base}\p{Emoji_Modifier}|(?=\p{Emoji})\p{Extended_Pictographic}(?:(?<!\p{Emoji_Presentation})\ufe0f)?)/u.source;
const piece = new RegExp(`(${emoji}(?:\\u200d${emoji})*)|.`, "gsu");

// joins says the combining mark next belongs on letter, which already has marks.
// Any other may show nothing there, or cover what is around it. An accent
// must make one letter with it, as in é. Scripts with marks of their own can put
// a few on a letter, but not on a Latin one.
function joins(letter: string, marks: string, next: string): boolean {
  if (!letter) return false;
  if (Array.from((letter + marks + next).normalize("NFC")).length === 1) return true;
  return /[\p{L}\p{N}]/u.test(letter) && !/[\p{Script=Latin}\p{Script=Common}]/u.test(letter) &&
    !/\p{Script_Extensions=Inherited}/u.test(next) && Array.from(marks).length < 4;
}

// markedText shows untrusted text with nothing hidden in it: a character that a
// person couldn't see is shown by its code, in a box it can't act outside of. The
// content of the result is still exactly the text.
export function markedText(document: Document, text: string): Array<HTMLElement | string> {
  const shown: Array<HTMLElement | string> = [];
  let plain = "";
  let letter = "";
  let marks = "";
  for (const [character, joined] of text.matchAll(piece)) {
    if (joined) {
      plain += joined;
      letter = marks = "";
      continue;
    }
    const combines = /\p{M}/u.test(character);
    if (unseen.test(character) || combines && !joins(letter, marks, character)) {
      const mark = element(document, "span", "t-mark", character);
      mark.dataset.code = `U+${character.codePointAt(0)!.toString(16).toUpperCase().padStart(4, "0")}`;
      shown.push(...(plain ? [plain] : []), mark);
      plain = letter = marks = "";
      continue;
    }
    plain += character;
    if (combines) marks += character;
    else [letter, marks] = [character, ""];
  }
  return plain ? [...shown, plain] : shown;
}

// sentText shows a text to send in the order it is typed.
export function sentText(document: Document, text: string): HTMLElement {
  const shown = element(document, "pre");
  shown.dir = "ltr";
  shown.append(...markedText(document, text));
  return shown;
}

// answeredLine is the one line for an agent that can't get the whole answer now.
export function answeredLine(number: number): string {
  return `Shepherdr: ticket ${number} was answered. Read it with: shepherdr ticket show ${number}`;
}

// assignedPreview is the line about a new ticket, which has no number yet.
export const assignedPreview = "Shepherdr: ticket N is assigned to you. Read it with: shepherdr ticket show N";

// canTell says the line about a new ticket may be typed to this agent now.
export function canTell({ herdr, status }: LiveTerminal, oldCore: boolean): boolean {
  return herdr === "core" && !oldCore && (status === "idle" || status === "working" || status === "done");
}

const reasons: Record<TicketUnsent, string> = {
  assigning_off: "assigning tickets to other agents was turned off",
  blocked: "its agent was blocked",
  changed: "its agent's status changed just before",
  closed: "its terminal had closed",
  dropped: "the ticket was dropped",
  error: "its agent was in error",
  no_agent: "its agent had ended",
  off: "waking was turned off",
  old_core: "its Herdr Core was older than 0.1.20",
  other_agent: "a different agent was there",
  outside: "it was asked from outside Herdr",
  reassigned: "the ticket was no longer assigned to it",
  restarted: "Shepherdr restarted",
  signed_out: "this device was signed out just then",
  too_many: "waking stopped after too many wakes",
  tui: "Shepherdr doesn't type into Herdr TUI terminals",
  unknown: "its agent's status was unknown",
  unreachable: "Shepherdr couldn't reach its Herdr",
  unsupported: "this Herdr can't do that",
  unwatched: "it no longer watches this ticket",
};

// unconfirmedWhy is the end of a sentence about a text that may not have arrived.
export const unconfirmedWhy = (why: TicketUnsent | undefined): string => why ? `: ${reasons[why]}` : "";

// wakeWhy is the end of a sentence about a wake that went wrong.
export const wakeWhy = (why: TicketUnsent | undefined): string => why ? ` — ${reasons[why]}` : "";

// wokenBy are the watchers that a change of the person's wakes, without except.
export function wokenBy(watchers: readonly TicketWatcher[], except?: SharedFrom): SharedFrom[] {
  return watchers.filter(({ from, wakes }) => wakes && from.source !== except?.source).map(({ from }) => from);
}

// wakesOnceBack says a change of the person's wakes some watcher once Herdr Core
// can be reached again: Shepherdr wakes Herdr app agents then.
export function wakesOnceBack(watchers: readonly TicketWatcher[]): boolean {
  return watchers.some(({ from }) => from.herdr === "core" && from.agent !== undefined);
}

// allAway says that none of the agents woken is in its terminal now.
export function allAway(woken: readonly SharedFrom[], terminals: Terminals): boolean {
  return woken.length > 0 && woken.every((from) => away(from, terminals));
}

// whenWoken ends a sentence about waking one agent or several, with when. The
// assignee of an Open or Started ticket is woken while it works too. back says
// none of them is there now.
export function whenWoken(ticket: TicketSummary, woken: readonly SharedFrom[], one: boolean, back = false): string {
  const assignee = ticket.state === "open" || ticket.state === "started" ? ticket.assignee?.who.from?.source : undefined;
  const working = assignee !== undefined && woken.some(({ source }) => source === assignee);
  const first = back ? "back and " : "";
  if (one) return working ? `once it is ${first}working, idle or done.` : `once it is ${first}idle or done.`;
  return `once they are ${first}idle or done${working ? back ? ", or working for the agent assigned to it" : ", or right away for the agent assigned to it" : ""}.`;
}

// wokenText names terminals in a sentence. An agent that isn't there now is
// named with its kind, as that is who is woken, and markAway says that it is
// woken once it is back.
export function wokenText(document: Document, woken: readonly SharedFrom[], terminals: Terminals, markAway: boolean): Array<Node | string> {
  return woken.flatMap((from, index) => {
    const hint = liveFrom(from, terminals).live?.hint;
    const gone = away(from, terminals);
    return [index === 0 ? "" : index === woken.length - 1 ? " and " : ", ", gone ? bold(document, fullName(liveFrom(from, terminals).from)) : placeNode(document, from, terminals),
      hint ? ` (${hint})` : "", gone && markAway ? " (once it is back)" : ""];
  });
}

// wakesText names who a change wakes, and when. Agents that are there come
// first, and those that aren't follow in their own sentence.
export function wakesText(document: Document, ticket: TicketSummary, woken: readonly SharedFrom[], terminals: Terminals): Array<Node | string> {
  const gone = woken.filter((from) => away(from, terminals));
  if (gone.length === woken.length) return [...wokenText(document, woken, terminals, false), ` ${whenWoken(ticket, woken, woken.length === 1, true)}`];
  const here = woken.filter((from) => !away(from, terminals));
  return [...wokenText(document, here, terminals, false), ` ${whenWoken(ticket, here, here.length === 1)}`,
    ...(gone.length > 0 ? [" ", ...wokenText(document, gone, terminals, false), gone.length === 1 ? " is woken once it is back." : " are woken once they are back."] : [])];
}

// notSentText says what wasn't sent to whom, and why.
export function notSentText(document: Document, to: SharedFrom | undefined, why: TicketUnsent, terminals: Terminals): Array<Node | string> {
  return ["Not sent to ", to ? placeNode(document, to, terminals) : "the agent you picked", `: ${reasons[why]}`];
}

// whyUnsendable says before the tap why an answer can't be sent.
export function whyUnsendable(document: Document, asked: SharedFrom | undefined, why: TicketUnsent, terminals: Terminals): Array<Node | string> {
  const there = asked ? placeNode(document, asked, terminals) : "The terminal that asked";
  switch (why) {
    case "outside": return ["This was asked from ", nameNode(document, { own: true, text: "Outside Herdr" }), ", so there is no terminal to send it to."];
    case "tui": return ["Shepherdr doesn't type into Herdr TUI terminals."];
    case "closed": return ["The terminal that asked isn't there now."];
    case "no_agent": return [there, " has no agent now."];
    case "other_agent": return ["A different agent is in ", there, " now."];
    case "blocked": return [there, " is blocked, and typing there could answer its own question."];
    case "error": return [there, " is in error."];
    case "old_core": return ["Shepherdr needs Herdr Core 0.1.20 or newer to type into a terminal, and this one is older."];
    case "unreachable": return ["Herdr can't be reached now."];
    default: return ["Shepherdr can't type into that terminal now."];
  }
}

// deliveryText says how sending an answer or telling an agent went.
export function deliveryText(document: Document, { result, to, why }: TicketDelivery, terminals: Terminals): Array<Node | string> {
  const name = to ? placeNode(document, to, terminals) : "the agent you picked";
  switch (result) {
    case "sending": return ["Sending to ", name, "…"];
    case "sent": return ["Sent to ", name, "."];
    case "unconfirmed": return ["Couldn't confirm that this reached ", name, unconfirmedWhy(why), why ? "." : ". Somebody may have been typing there.", " Check that terminal."];
    case "not_sent": return [...notSentText(document, to, why ?? "unreachable", terminals), "."];
  }
}

// createdText says that a ticket was created and, once known, how telling its
// agent went.
export function createdText(document: Document, number: number, delivery: TicketDelivery | undefined, terminals: Terminals): Array<Node | string> {
  const created = `Ticket #${number} created`;
  switch (delivery?.result) {
    case "sent": return [`${created} and sent to `, delivery.to ? placeNode(document, delivery.to, terminals) : "the agent you picked"];
    case "not_sent": return [`${created}. Not sent: ${reasons[delivery.why ?? "unreachable"]}`];
    case "unconfirmed": return [`${created}. Couldn't confirm it was sent`];
    default: return [created];
  }
}

// placeNode is a terminal's space and tab, as Home names it now.
export function placeNode(document: Document, from: SharedFrom, terminals: Terminals): HTMLElement {
  return bold(document, placeText(liveFrom(from, terminals).from));
}
