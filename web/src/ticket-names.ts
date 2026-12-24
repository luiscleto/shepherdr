import { element } from "./dom";
import { fullName, keepAgent, placeText, type SharedFrom } from "./shared-model";
import { plainFrom, terminalKey, type LiveTerminal, type TicketWho } from "./tickets-model";

export type Terminals = ReadonlyMap<string, LiveTerminal>;

// liveFrom is a terminal as Home names it now, with its recorded names once it
// is gone, and the live terminal while there is one. While another kind of
// agent is in it, other is set: it keeps its recorded names, as that agent isn't
// the one recorded, and its live terminal has no status.
export function liveFrom(from: SharedFrom, terminals: Terminals): { from: SharedFrom; live?: LiveTerminal; other?: true } {
  const live = from.current ? terminals.get(terminalKey(from.herdr, from.current)) : undefined;
  if (!live) return { from };
  if (live.from.agent && from.agent && live.from.agent !== from.agent) {
    const { status: _status, ...rest } = live;
    return { from, live: rest, other: true };
  }
  return { from: keepAgent(live.from, from.agent), live };
}

// away says the agent recorded for a terminal that is there isn't in it now: it
// has no agent, or another kind.
export function away(from: SharedFrom, terminals: Terminals): boolean {
  const { live, other } = liveFrom(from, terminals);
  return other === true || live !== undefined && live.status === undefined;
}

// WhoName is who in one line: a terminal, such as lantern / art · claude-code,
// or one of Shepherdr's own words for the rest.
export interface WhoName {
  own: boolean;
  text: string;
}

export const you: WhoName = { own: true, text: "you" };

export function whoName(who: TicketWho, terminals: Terminals): WhoName {
  if (who.from) return { own: false, text: fullName(liveFrom(who.from, terminals).from) };
  return { own: true, text: who.kind === "person" ? "You" : who.kind === "shepherdr" ? "Shepherdr" : "Outside Herdr" };
}

// sharedBy is who shared a file.
export function sharedBy(from: SharedFrom | undefined, terminals: Terminals): WhoName {
  return whoName(from ? { from: plainFrom(from), kind: "terminal" } : { kind: "outside" }, terminals);
}

// nameNode shows a name. Only Shepherdr's own words are plain: a terminal's
// name is always bold, so it can't pass for one of them.
export function nameNode(document: Document, { own, text }: WhoName): HTMLElement {
  return own ? element(document, "span", "t-own", text) : bold(document, text);
}

// bold puts an untrusted name in its own direction, so it can't reorder the
// text around it.
export function bold(document: Document, text: string): HTMLElement {
  const strong = element(document, "strong");
  strong.append(element(document, "bdi", undefined, text));
  return strong;
}

// listName is a terminal's full name in a list, with its place standing out.
export function listName(document: Document, from: SharedFrom): HTMLElement {
  const name = element(document, "span");
  name.append(bold(document, placeText(from)), " · ", element(document, "bdi", undefined, from.agent || "terminal"));
  return name;
}

// agentName is a live agent in a list to pick from: its name, what tells it from
// others with the same one, and its Herdr status.
export function agentName(document: Document, { from, hint, status }: LiveTerminal): HTMLElement[] {
  const name = listName(document, from);
  if (hint) name.append(element(document, "small", undefined, hint));
  return [name, ...(status ? [element(document, "span", `status status-${status}`, status)] : [])];
}

// terminalName is a terminal's line in a list: its name and its agent's Herdr
// status.
export function terminalName(document: Document, from: SharedFrom, live: LiveTerminal | undefined): HTMLElement {
  const line = element(document, "span", "who");
  line.append(listName(document, from));
  if (live?.status) line.append(element(document, "span", `status status-${live.status}`, live.status));
  return line;
}
