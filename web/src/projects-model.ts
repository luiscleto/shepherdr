import type { Herdr } from "./home-model";
import { herdrNames } from "./shared-model";
import type { TicketFilter, TicketGroups, TicketProject, TicketSpace, TicketSummary } from "./tickets-model";

// PlaceWord is what the page calls a space: workspace when the Herdr TUI is the
// only Herdr there.
export type PlaceWord = "space" | "workspace";

export const noGroups: TicketGroups = { projects: [], spaces: [], unreadable: false };

export function sameFilter(a: TicketFilter | undefined, b: TicketFilter | undefined): boolean {
  return JSON.stringify(a) === JSON.stringify(b);
}

export function findSpace(groups: TicketGroups, key: string | undefined): TicketSpace | undefined {
  return key ? groups.spaces.find((space) => space.key === key) : undefined;
}

// openSpace is the space Home lists with this ID.
export function openSpace(groups: TicketGroups, herdr: Herdr, id: string): TicketSpace | undefined {
  return groups.spaces.find((space) => space.herdr === herdr && space.id === id);
}

// projectsWith are the projects that include a space. Linking a workspace covers
// its worktrees.
export function projectsWith(groups: TicketGroups, space: TicketSpace): TicketProject[] {
  return groups.projects.filter(({ spaces }) => spaces.includes(space.key) || space.parent !== undefined && spaces.includes(space.parent));
}

// knownFilter is the filter while what it names is there. A project that was
// deleted filters nothing.
export function knownFilter(groups: TicketGroups, filter: TicketFilter | undefined): TicketFilter | undefined {
  if (!filter) return undefined;
  if ("project" in filter) return filter.project === "none" || groups.projects.some(({ id }) => id === filter.project) ? filter : undefined;
  return filter.space === "closed" || findSpace(groups, filter.space) ? filter : undefined;
}

// filterTickets are the tickets a filter shows. The server has already worked
// out each ticket's projects.
export function filterTickets<T extends TicketSummary>(tickets: readonly T[], groups: TicketGroups, filter: TicketFilter | undefined): T[] {
  return tickets.filter((ticket) => {
    if (!filter) return true;
    if ("project" in filter) return filter.project === "none" ? ticket.projects.length === 0 : ticket.projects.includes(filter.project);
    return filter.space === "closed" ? findSpace(groups, ticket.space)?.closed === true : ticket.space === filter.space;
  });
}

// FilterName is a filter in words: Shepherdr's own, and after them the project's
// or space's name.
export interface FilterName {
  name?: string;
  own: string;
}

export function filterName(groups: TicketGroups, filter: TicketFilter | undefined, word: PlaceWord): FilterName {
  if (!filter) return { own: `All projects and ${word}s` };
  if ("project" in filter) {
    const project = groups.projects.find(({ id }) => id === filter.project);
    return project ? { name: project.name, own: "Project" } : { own: "No project" };
  }
  const space = findSpace(groups, filter.space);
  if (!space) return { own: `Closed ${word}s` };
  return { name: space.name, own: space.closed ? `Closed ${word}` : word === "space" ? "Space" : "Workspace" };
}

// ticketSpace is the name of a ticket's space, or empty for none. When projects
// can't be read, it is the name the asker's space had.
export function ticketSpace(ticket: TicketSummary, groups: TicketGroups): string {
  return findSpace(groups, ticket.space)?.name ?? (groups.unreadable ? ticket.asked_by.from?.place ?? "" : "");
}

export function ticketProjects(ticket: TicketSummary, groups: TicketGroups): TicketProject[] {
  return groups.projects.filter(({ id }) => ticket.projects.includes(id));
}

// spaceHint tells a space from others with the same name, and says what it is a
// worktree of.
export function spaceHint(groups: TicketGroups, space: TicketSpace): string | undefined {
  const parts: string[] = [];
  const parent = findSpace(groups, space.parent);
  if (parent) parts.push(`Worktree of ${parent.name}`);
  if (!space.closed) {
    const same = groups.spaces.filter((other) => !other.closed && other.name === space.name);
    if (same.some((other) => other.herdr !== space.herdr)) parts.push(herdrNames[space.herdr]);
    const here = same.filter((other) => other.herdr === space.herdr);
    if (here.length > 1) parts.push(`${here.indexOf(space) + 1} of ${here.length} in Home's order`);
  }
  return parts.length > 0 ? parts.join(" · ") : undefined;
}

// SpaceTicketsItem is a menu item that opens Tickets with a filter.
export interface SpaceTicketsItem {
  filter: TicketFilter;
  own: string;
  // project is the project's name, shown after own.
  project?: string;
}

// spaceTicketsItems are the items for a space: its tickets, and those in each of
// its projects.
export function spaceTicketsItems(groups: TicketGroups, space: TicketSpace | undefined, word: string): SpaceTicketsItem[] {
  if (!space || groups.unreadable) return [];
  return [
    { filter: { space: space.key }, own: `Tickets for this ${word}` },
    ...projectsWith(groups, space).map(({ id, name }) => ({ filter: { project: id }, own: "Tickets in", project: name })),
  ];
}
