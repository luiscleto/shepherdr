import { element } from "./dom";
import { bold, liveFrom, nameNode, type Terminals } from "./ticket-names";
import { placeText, type SharedFrom } from "./shared-model";
import type { LiveTerminal, TicketAnswer, TicketDelivery, TicketUnsent } from "./tickets-model";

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

// sentText shows a text to send in the order it is typed. A character that shows
// nothing or turns the text around it is shown by its code, in a box it can't act
// outside of. The content of the result is still exactly the text.
export function sentText(document: Document, text: string): HTMLElement {
  const shown = element(document, "pre");
  shown.dir = "ltr";
  // Split this way, every second part is one of those characters.
  text.split(/([\u00ad\u061c\u180e\u200b\u200e\u200f\u202a-\u202e\u2060-\u206f\ufeff])/u).forEach((part, index) => {
    if (index % 2 === 0) {
      shown.append(part);
      return;
    }
    const mark = element(document, "span", "t-mark", part);
    mark.dataset.code = `U+${part.charCodeAt(0).toString(16).toUpperCase().padStart(4, "0")}`;
    shown.append(mark);
  });
  return shown;
}

// answeredLine is the one line for an agent that can't get the whole answer now.
export function answeredLine(number: number): string {
  return `Shepherdr: ticket ${number} was answered. Read it with: shepherdr ticket show ${number}`;
}

// assignedPreview is the line about a new ticket, which has no number yet.
export const assignedPreview = "Shepherdr: ticket N is assigned to you. Read it with: shepherdr ticket show N";

// canTell says the line about a new ticket may be typed to this agent now.
export function canTell({ herdr, status }: LiveTerminal): boolean {
  return herdr === "core" && (status === "idle" || status === "working" || status === "done");
}

const reasons: Record<TicketUnsent, string> = {
  blocked: "its agent was blocked",
  changed: "its agent's status changed just before",
  closed: "its terminal had closed",
  error: "its agent was in error",
  no_agent: "its agent had ended",
  other_agent: "a different agent was there",
  outside: "it was asked from outside Herdr",
  signed_out: "this device was signed out just then",
  tui: "Shepherdr doesn't type into Herdr TUI terminals",
  unknown: "its agent's status was unknown",
  unreachable: "Shepherdr couldn't reach its Herdr",
  unsupported: "this Herdr can't do that",
};

// notSentText says what wasn't sent to whom, and why.
export function notSentText(document: Document, to: SharedFrom | undefined, why: TicketUnsent, terminals: Terminals): Array<Node | string> {
  return ["Not sent to ", to ? placeNode(document, to, terminals) : "the agent you picked", `: ${reasons[why]}`];
}

// whyOnlySaved says before the tap why an answer is only saved.
export function whyOnlySaved(document: Document, asked: SharedFrom | undefined, why: TicketUnsent, terminals: Terminals): Array<Node | string> {
  const there = asked ? placeNode(document, asked, terminals) : "The terminal that asked";
  const so = " Your answer will only be saved.";
  switch (why) {
    case "outside": return ["This was asked from ", nameNode(document, { own: true, text: "Outside Herdr" }), ", so there is no terminal to send it to.", so];
    case "tui": return ["Shepherdr doesn't type into Herdr TUI terminals.", so];
    case "closed": return ["The terminal that asked isn't there now.", so];
    case "no_agent": return [there, " has no agent now.", so];
    case "other_agent": return [there, " has a different agent now.", so];
    case "blocked": return [there, " is blocked, and typing there could answer its own question.", so];
    case "error": return [there, " is in error.", so];
    default: return ["Shepherdr can't type into that terminal now.", so];
  }
}

// deliveryText says how sending an answer or telling an agent went.
export function deliveryText(document: Document, { result, to, why }: TicketDelivery, terminals: Terminals): Array<Node | string> {
  const name = to ? placeNode(document, to, terminals) : "the agent you picked";
  switch (result) {
    case "sending": return ["Sending to ", name, "…"];
    case "sent": return ["Sent to ", name, "."];
    case "unconfirmed": return ["Couldn't confirm that this reached ", name, ". Somebody may have been typing there. Check that terminal."];
    case "not_sent": return [...notSentText(document, to, why ?? "unreachable", terminals), "."];
  }
}

// placeNode is a terminal's space and tab, as Home names it now.
export function placeNode(document: Document, from: SharedFrom, terminals: Terminals): HTMLElement {
  return bold(document, placeText(liveFrom(from, terminals).from));
}
