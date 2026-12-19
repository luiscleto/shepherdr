import { element } from "./dom";
import { agentText, keepAgent, placeText, type SharedFrom } from "./shared-model";
import { terminalKey, type LiveTerminal, type TicketWho } from "./tickets-model";

export type Terminals = ReadonlyMap<string, LiveTerminal>;

// liveFrom is a terminal as Home names it now, with its recorded names once it
// is gone, and the live terminal while there is one.
export function liveFrom(from: SharedFrom, terminals: Terminals): { from: SharedFrom; live?: LiveTerminal } {
  const live = from.current ? terminals.get(terminalKey(from.herdr, from.current)) : undefined;
  return live ? { from: keepAgent(live.from, from.agent), live } : { from };
}

// whoText is who in one line: lantern / art · claude-code.
export function whoText(who: TicketWho, terminals: Terminals): string {
  if (who.kind === "person") return "You";
  if (who.kind === "shepherdr") return "Shepherdr";
  if (!who.from) return "Outside Herdr";
  const { from } = liveFrom(who.from, terminals);
  const agent = agentText(from);
  return agent ? `${placeText(from)} · ${agent}` : placeText(from);
}

// bold puts an untrusted name in its own direction, so it can't reorder the
// text around it.
export function bold(document: Document, text: string): HTMLElement {
  const strong = element(document, "strong");
  strong.append(element(document, "bdi", undefined, text));
  return strong;
}

// terminalName is a terminal's line in a list: its name, its agent and the
// agent's Herdr status.
export function terminalName(document: Document, from: SharedFrom, live: LiveTerminal | undefined): HTMLElement {
  const line = element(document, "span", "who");
  const name = element(document, "span");
  name.append(bold(document, placeText(from)));
  const agent = agentText(from);
  if (agent) name.append(" · ", element(document, "bdi", undefined, agent));
  line.append(name);
  if (live?.status) line.append(element(document, "span", `status status-${live.status}`, live.status));
  return line;
}
