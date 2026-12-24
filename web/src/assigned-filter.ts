import { fullName, type SharedFilter, type SharedTerminal } from "./shared-model";
import type { Herdr } from "./home-model";
import { liveFrom, type Terminals } from "./ticket-names";
import { numberList, over, plainLine, terminalKey, type AssignedTerminal, type AssignedTo, type TicketFilter, type TicketSummary } from "./tickets-model";

export function assignedTo(ticket: TicketSummary, to: AssignedTo): boolean {
  const who = ticket.assignee?.who;
  if (to === "nobody") return !who;
  if (to === "you") return who?.kind === "person";
  const from = who?.from;
  if (to.source) return from?.source === to.source;
  // Another kind of agent in that terminal before isn't this one.
  return from?.herdr === to.herdr && to.terminal !== undefined && from.current?.pane_id === to.terminal.paneID && from.current.terminal_id === to.terminal.terminalID &&
    (to.agent === undefined || from.agent === to.agent);
}

// newestFirst are the tickets assigned to a terminal, the last assigned first: it
// has the terminal's latest recorded name.
function newestFirst(tickets: readonly TicketSummary[], to: SharedFilter): TicketSummary[] {
  return tickets.filter((ticket) => assignedTo(ticket, to)).sort((a, b) => b.assignee!.at - a.assignee!.at || b.number - a.number);
}

// withSource adds a terminal's source to a filter once one of its tickets has it.
// The filter then keeps its tickets when the terminal closes, and a later terminal
// with the same IDs doesn't get them.
export function withSource(tickets: readonly TicketSummary[], filter: TicketFilter | undefined): TicketFilter | undefined {
  if (!filter || !("assigned" in filter) || typeof filter.assigned === "string" || filter.assigned.source) return filter;
  const source = newestFirst(tickets, filter.assigned)[0]?.assignee?.who.from?.source;
  return source ? { assigned: { ...filter.assigned, source } } : filter;
}

// assignedName is the terminal's name, or undefined when neither its tickets nor
// Home has one.
export function assignedName(tickets: readonly TicketSummary[], terminals: Terminals, to: SharedFilter): string | undefined {
  const from = newestFirst(tickets, to)[0]?.assignee?.who.from;
  if (from) return fullName(liveFrom(from, terminals).from);
  const { herdr, terminal } = to;
  const live = terminal && terminals.get(terminalKey(herdr, { pane_id: terminal.paneID, terminal_id: terminal.terminalID }));
  return live && fullName(live.from);
}

// assignedClosed says the terminal has closed. While its Herdr isn't in herdrs,
// nothing says so.
export function assignedClosed(tickets: readonly TicketSummary[], herdrs: ReadonlySet<Herdr>, to: SharedFilter): boolean {
  const from = newestFirst(tickets, to)[0]?.assignee?.who.from;
  return from !== undefined && !from.current && herdrs.has(to.herdr);
}

export interface AssignedRow {
  filter: TicketFilter;
  hint?: string;
}

// assignedRows are the person, each terminal with unfinished tickets assigned to
// it, and nobody. Terminals are in Home's order, and after them those that aren't
// there now, the last assigned first. Rows with the same name have a hint.
export function assignedRows(tickets: readonly TicketSummary[], terminals: Terminals, herdrs: ReadonlySet<Herdr>): AssignedRow[] {
  const order = [...terminals.keys()];
  const found = new Map<string, { at: number; hint?: string; name: string; numbers: number[]; place: number; to: SharedFilter }>();
  for (const ticket of tickets) {
    const from = ticket.assignee?.who.from;
    if (!from || over(ticket)) continue;
    const row = found.get(from.source);
    if (row) {
      row.at = Math.max(row.at, ticket.assignee!.at);
      row.numbers.push(ticket.number);
      continue;
    }
    const { herdr, source } = from;
    const { live } = liveFrom(from, terminals);
    const to: SharedFilter = { herdr, source, ...(live ? { terminal: { herdr, paneID: live.paneID, terminalID: live.terminalID } } : {}) };
    const hint = live ? live.hint : assignedClosed(tickets, herdrs, to) ? "Closed" : undefined;
    found.set(source, {
      at: ticket.assignee!.at, name: assignedName(tickets, terminals, to)!, numbers: [ticket.number],
      place: live ? order.indexOf(terminalKey(herdr, { pane_id: live.paneID, terminal_id: live.terminalID })) : order.length, to, ...(hint ? { hint } : {}),
    });
  }
  const rows = [...found.values()].sort((a, b) => a.place - b.place || b.at - a.at);
  return [
    { filter: { assigned: "you" } },
    ...rows.map(({ hint, name, numbers, to }) => {
      // Only their tickets tell closed terminals with the same name apart.
      const same = !to.terminal && rows.some((other) => other.to !== to && !other.to.terminal && other.name === name);
      const hints = [hint, same ? numberList(numbers.sort((a, b) => a - b)) : undefined].filter((part) => part !== undefined);
      return { filter: { assigned: to }, ...(hints.length > 0 ? { hint: hints.join(" · ") } : {}) };
    }),
    { filter: { assigned: "nobody" } },
  ];
}

// assignedItem is Terminal's menu item for the tickets assigned to it, or to its
// agent, the kind Home names, when it has one.
export function assignedItem({ herdr, paneID, terminalID }: SharedTerminal, agent: string | undefined): { filter: TicketFilter; own: string } {
  const kind = plainLine(agent ?? "");
  const to: AssignedTerminal = { herdr, terminal: { herdr, paneID, terminalID }, ...(kind ? { agent: kind } : {}) };
  return { filter: { assigned: to }, own: agent !== undefined ? "Assigned to this agent" : "Assigned to this terminal" };
}
