import type { AgentStatus, Herdr, HomeSides } from "./home-model";
import { allTerminals, type TerminalEntry } from "./home-model";
import {
  boundedString,
  clock,
  exactKeys,
  fullName,
  herdrNames,
  months,
  parseFrom,
  placeText,
  record,
  sameDay,
  serverEpochPattern,
  sharedIDPattern,
  sourcePattern,
  sharedKinds,
  terminalFrom,
  type SharedFile,
  type SharedFilter,
  type SharedFrom,
  type SharedKind,
  type SharedTarget,
} from "./shared-model";

// A ticket is a question an agent asked the person with `shepherdr ticket`, or a
// task either of them created. Every title, body, option, comment and name in it
// is untrusted text.
export type TicketKind = "decision" | "review" | "task";
export type TicketState = "open" | "started" | "paused" | "for_you" | "finished" | "dropped";

// TicketWho is who did something: a terminal, a caller Outside Herdr, the
// person, or Shepherdr itself.
export interface TicketWho {
  from?: SharedFrom;
  kind: "terminal" | "outside" | "person" | "shepherdr";
}

export interface TicketAssignee {
  at: number;
  by: TicketWho;
  who: TicketWho;
}

export interface TicketWatcher {
  from: SharedFrom;
  since: number;
  // waiting says a wake is on its way to it, and wakes that a change that wakes
  // watchers would wake it now.
  waiting?: true;
  wakes?: true;
  // moved is a watch that came with a move: it holds a closed terminal's roles.
  why: "asked" | "assigned" | "itself" | "person" | "moved";
}

export interface TicketFile {
  // by is who linked it. Who shared it is in the list of shared files, whose
  // source by has when that terminal linked it.
  by: TicketWho;
  id: string;
  kind: SharedKind;
  name: string;
  // round counts the person's answers and comments before it was linked.
  round: number;
  size: number;
  tag: string;
}

export interface TicketAnswer {
  at: number;
  kind: "choice" | "approved" | "changes";
  note: string;
  option: string;
}

// TicketReview is a terminal asking the person to review a task it works on.
export interface TicketReview {
  at: number;
  by: TicketWho;
  // text is what the agent wrote to look at.
  text: string;
  // written_by is who wrote the latest request for this review. After the person
  // moved the ticket, by is another terminal.
  written_by: TicketWho;
}

// TicketUnsent is why nothing is typed into a terminal. The last five are only for
// wakes.
export type TicketUnsent = "outside" | "tui" | "closed" | "no_agent" | "other_agent" | "blocked" | "error" | "unknown" | "changed" | "unreachable" | "unsupported" | "old_core" | "signed_out" |
  "dropped" | "reassigned" | "unwatched" | "off" | "too_many" | "restarted" | "assigning_off";

// TicketReply is what may be typed now into the terminal that asked: the whole
// answer, one fixed line, or nothing and why.
export interface TicketReply {
  form: "whole" | "notice" | "nothing";
  why?: TicketUnsent;
}

// TicketDelivery is how sending the answer, or telling the agent about a new
// ticket, went. It is missing when the person chose only to save it.
export interface TicketDelivery {
  result: "sending" | "sent" | "not_sent" | "unconfirmed";
  // to is missing when the agent the person picked was gone already.
  to?: SharedFrom;
  why?: TicketUnsent;
}

// TicketSummary is a ticket in the list the Home connection sends.
export interface TicketSummary {
  answer?: TicketAnswer;
  // asked_at is when it last became For you, or a task was created, and asked_by
  // who asked or created it.
  asked_at: number;
  asked_by: TicketWho;
  assignee?: TicketAssignee;
  // changed_at is when someone last did anything to the ticket.
  changed_at: number;
  // changes goes up with every change to the ticket.
  changes: number;
  delivery?: TicketDelivery;
  files: TicketFile[];
  kind: TicketKind;
  number: number;
  options: string[];
  // projects are the IDs of the projects it is in, as the server works out.
  projects: string[];
  // put_by is who put it in its project, unless it follows its space.
  put_by?: TicketWho;
  // removed are the terminals the person removed from its watchers.
  removed?: SharedFrom[];
  // reply is there while the question waits for the person.
  reply?: TicketReply;
  // review is there while a task waits for the person's review.
  review?: TicketReview;
  // revision goes up whenever the question, its options or files change.
  revision: number;
  // space is the key of its space, or empty for none.
  space: string;
  state: TicketState;
  title: string;
  // waits_on are the numbers of the tickets that this task waits on, also those
  // that are over.
  waits_on: number[];
  // waking_stopped says it woke agents too often, so it wakes nobody until the
  // person answers it or comments.
  waking_stopped?: true;
  watchers: TicketWatcher[];
  // written_by is who wrote its title and details. After the person moved the
  // ticket, asked_by is another terminal.
  written_by: TicketWho;
}

// TicketProject is a name and the spaces linked to it. Its name is untrusted.
export interface TicketProject {
  by: TicketWho;
  id: string;
  name: string;
  // revision goes up with every edit.
  revision: number;
  // spaces are the keys of the linked spaces.
  spaces: string[];
}

// TicketSpace is an open space or workspace, or a closed one that a ticket or a
// project uses.
export interface TicketSpace {
  closed: boolean;
  herdr: Herdr;
  // id is the space as Home lists it. A closed one has none.
  id?: string;
  key: string;
  name: string;
  // parent is the key of the workspace Home groups this worktree under.
  parent?: string;
}

// TicketGroups are what tickets can be filtered by: projects by name, and
// spaces in Home's order with the closed ones last, the last closed first.
export interface TicketGroups {
  projects: TicketProject[];
  spaces: TicketSpace[];
  // unreadable says Shepherdr can't read its projects, so they can't change.
  unreadable: boolean;
}

export type TicketEntryKind = "created" | "asked" | "question_changed" | "asked_again" | "answered" | "commented" | "file_linked" | "assigned" |
  "started" | "finished" | "dropped" | "watched" | "unwatched" | "watcher_removed" | "watcher_closed" | "moved" | "sent" | "not_sent" | "unconfirmed" |
  "woke" | "not_woken" | "wake_unconfirmed" | "review_asked" | "review_withdrawn" | "task_changed" | "paused" | "terminal_moved" | LinkEntryKind;

// LinkEntryKind are the entries about another ticket.
type LinkEntryKind = "waits_on" | "waits_on_removed" | "unblocked";

export interface TicketEntry {
  answer?: TicketAnswer;
  at: number;
  text: string;
  // ticket is the number of the other ticket, in entries about one.
  ticket?: number;
  // was is the terminal that closed, whose roles the person moved to whom.
  was?: TicketWho;
  what: TicketEntryKind;
  who: TicketWho;
  whom?: TicketWho;
}

// TicketDetail is one ticket as its page loads it.
export interface TicketDetail extends TicketSummary {
  body: string;
  // full says agents may have no room left to ask on this ticket again.
  full: boolean;
  trail: TicketEntry[];
}

export const ticketStateLabels: Record<TicketState, string> = {
  dropped: "Dropped",
  finished: "Finished",
  for_you: "For you",
  open: "Open",
  paused: "Paused",
  started: "Started",
};

export const ticketKindLabels: Record<TicketKind, string> = { decision: "Decision", review: "Review", task: "Task" };

const entryKinds = new Set<TicketEntryKind>(["created", "asked", "question_changed", "asked_again", "answered", "commented", "file_linked", "assigned",
  "started", "finished", "dropped", "watched", "unwatched", "watcher_removed", "watcher_closed", "moved", "sent", "not_sent", "unconfirmed",
  "woke", "not_woken", "wake_unconfirmed", "review_asked", "review_withdrawn", "task_changed", "paused", "terminal_moved", "waits_on", "waits_on_removed", "unblocked"]);
const linkEntryKinds = new Set<unknown>(["waits_on", "waits_on_removed", "unblocked"] satisfies LinkEntryKind[]);

// Characters that take up room but draw nothing: the Hangul fillers, the empty
// braille pattern and the null notehead. Enough of them push the rest of a name
// out of sight.
const blanks = /[\p{Cc}\u2028\u2029\u115f\u1160\u2800\u3164\uffa0\u{1d159}]/gu;

// plainLine is an untrusted name on one line, without the control characters,
// direction marks and invisible characters that could disturb the text around
// it. Joiners and variation selectors stay beside something visible: some emoji
// and spellings need them.
export function plainLine(value: string): string {
  const line = value
    .replace(blanks, " ")
    .replace(/(?![\u200c\u200d\ufe00-\ufe0f])[\p{Cf}\p{Default_Ignorable_Code_Point}]/gu, "")
    .replace(/\s+/gu, " ")
    .trim();
  return /[^\s\u200c\u200d\ufe00-\ufe0f]/u.test(line) ? line : "";
}

export function plainFileName(name: string): string {
  return plainLine(name) || "File";
}

// plainFrom is a terminal with its names as plain lines.
export function plainFrom(from: SharedFrom): SharedFrom {
  const tab = plainLine(from.tab ?? "");
  const agent = plainLine(from.agent ?? "");
  const { agent: _agent, tab: _tab, ...rest } = from;
  return { ...rest, place: plainLine(from.place) || "Terminal", ...(tab ? { tab } : {}), ...(agent ? { agent } : {}) };
}

function parseWho(value: unknown): TicketWho | undefined {
  const who = record(value);
  if (!who || !exactKeys(who, ["kind"], ["from"])) return undefined;
  if (who.kind === "terminal") {
    const from = parseFrom(who.from);
    return from && { from: plainFrom(from), kind: "terminal" };
  }
  if (Object.hasOwn(who, "from") || who.kind !== "outside" && who.kind !== "person" && who.kind !== "shepherdr") return undefined;
  return { kind: who.kind };
}

function whole(value: unknown): value is number {
  return Number.isSafeInteger(value) && (value as number) >= 0;
}

function parseAnswer(value: unknown): TicketAnswer | undefined {
  const answer = record(value);
  if (!answer || !exactKeys(answer, ["at", "kind"], ["note", "option"]) || !whole(answer.at) ||
    answer.kind !== "choice" && answer.kind !== "approved" && answer.kind !== "changes") return undefined;
  const note = answer.note ?? "";
  const option = answer.option ?? "";
  if (!boundedString(note, 16384) || !boundedString(option)) return undefined;
  return { at: answer.at, kind: answer.kind, note, option };
}

const unsentKinds = new Set<TicketUnsent>(["outside", "tui", "closed", "no_agent", "other_agent", "blocked", "error", "unknown", "changed", "unreachable", "unsupported", "old_core", "signed_out",
  "dropped", "reassigned", "unwatched", "off", "too_many", "restarted", "assigning_off"]);

// unsentReason reads why nothing was typed. One this page doesn't know is unknown.
export function unsentReason(value: unknown): TicketUnsent {
  return unsentKinds.has(value as TicketUnsent) ? value as TicketUnsent : "unreachable";
}

function parseReply(value: unknown): TicketReply | undefined {
  const reply = record(value);
  if (!reply || !exactKeys(reply, ["form"], ["why"]) || reply.form !== "whole" && reply.form !== "notice" && reply.form !== "nothing") return undefined;
  return { form: reply.form, ...(reply.form === "nothing" ? { why: unsentReason(reply.why) } : {}) };
}

function parseReview(value: unknown): TicketReview | undefined {
  const review = record(value);
  if (!review || !exactKeys(review, ["at", "by", "written_by"], ["text"]) || !whole(review.at)) return undefined;
  const by = parseWho(review.by);
  const writtenBy = parseWho(review.written_by);
  const text = review.text ?? "";
  return by && writtenBy && boundedString(text, 16384) ? { at: review.at, by, text, written_by: writtenBy } : undefined;
}

// ticketNumber reads another ticket's number.
function ticketNumber(value: unknown): number | undefined {
  return whole(value) && value > 0 ? value : undefined;
}

function parseDelivery(value: unknown): TicketDelivery | undefined {
  const delivery = record(value);
  const result = delivery?.result;
  if (!delivery || !exactKeys(delivery, ["result"], ["to", "why"]) ||
    result !== "sending" && result !== "sent" && result !== "not_sent" && result !== "unconfirmed") return undefined;
  const to = Object.hasOwn(delivery, "to") ? parseFrom(delivery.to) : undefined;
  if (Object.hasOwn(delivery, "to") && !to) return undefined;
  return { result, ...(to ? { to: plainFrom(to) } : {}), ...(result === "not_sent" || result === "unconfirmed" && delivery.why ? { why: unsentReason(delivery.why) } : {}) };
}

function parseAssignee(value: unknown): TicketAssignee | undefined {
  const assignee = record(value);
  if (!assignee || !exactKeys(assignee, ["at", "by", "who"]) || !whole(assignee.at)) return undefined;
  const by = parseWho(assignee.by);
  const who = parseWho(assignee.who);
  return by && who && { at: assignee.at, by, who };
}

function parseWatcher(value: unknown): TicketWatcher | undefined {
  const watcher = record(value);
  if (!watcher || !exactKeys(watcher, ["from", "since", "why"], ["waiting", "wakes"]) || !whole(watcher.since)) return undefined;
  const from = parseFrom(watcher.from);
  const why = watcher.why;
  if (!from || why !== "asked" && why !== "assigned" && why !== "itself" && why !== "person" && why !== "moved") return undefined;
  return { from: plainFrom(from), since: watcher.since, why, ...(watcher.waiting === true ? { waiting: true } : {}), ...(watcher.wakes === true ? { wakes: true } : {}) };
}

function parseFile(value: unknown): TicketFile | undefined {
  const file = record(value);
  if (!file || !exactKeys(file, ["by", "id", "kind", "name", "size", "tag"], ["round"]) || typeof file.id !== "string" || !sharedIDPattern.test(file.id) ||
    !sharedKinds.has(file.kind as SharedKind) || !boundedString(file.name, 1024) || !whole(file.size) || !boundedString(file.tag, 8) ||
    Object.hasOwn(file, "round") && !whole(file.round)) return undefined;
  const by = parseWho(file.by);
  return by && { by, id: file.id, kind: file.kind as SharedKind, name: plainFileName(file.name), round: whole(file.round) ? file.round : 0, size: file.size, tag: file.tag };
}

// parseAll reads every item of a list, or none of it.
function parseAll<T>(value: unknown, parse: (item: unknown) => T | undefined): T[] | undefined {
  if (!Array.isArray(value)) return undefined;
  const items: T[] = [];
  for (const candidate of value) {
    const item = parse(candidate);
    if (item === undefined) return undefined;
    items.push(item);
  }
  return items;
}

// The server's own ID for a project or key for a space.
const keyPattern = /^[0-9a-f]{16}$/;

function parseKey(value: unknown): string | undefined {
  return typeof value === "string" && keyPattern.test(value) ? value : undefined;
}

const summaryKeys = ["asked_at", "asked_by", "changed_at", "changes", "files", "kind", "number", "projects", "revision", "state", "title", "watchers", "written_by"] as const;
const optionalSummaryKeys = ["answer", "assignee", "delivery", "options", "put_by", "removed", "reply", "review", "space", "waits_on", "waking_stopped"] as const;

function parseSummary(value: unknown, required: readonly string[] = [], optional: readonly string[] = []): TicketSummary | undefined {
  const ticket = record(value);
  if (!ticket || !exactKeys(ticket, [...summaryKeys, ...required], [...optionalSummaryKeys, ...optional]) ||
    !whole(ticket.number) || ticket.number === 0 || !whole(ticket.asked_at) || !whole(ticket.changed_at) || !whole(ticket.changes) || !whole(ticket.revision) ||
    typeof ticket.kind !== "string" || !Object.hasOwn(ticketKindLabels, ticket.kind) || typeof ticket.state !== "string" || !Object.hasOwn(ticketStateLabels, ticket.state) ||
    !boundedString(ticket.title)) return undefined;
  const askedBy = parseWho(ticket.asked_by);
  const writtenBy = parseWho(ticket.written_by);
  const removed = parseAll(ticket.removed ?? [], (from) => { const parsed = parseFrom(from); return parsed && plainFrom(parsed); });
  const files = parseAll(ticket.files, parseFile);
  const watchers = parseAll(ticket.watchers, parseWatcher);
  const options = parseAll(ticket.options ?? [], (option) => boundedString(option) ? option : undefined);
  const answer = Object.hasOwn(ticket, "answer") ? parseAnswer(ticket.answer) : undefined;
  const assignee = Object.hasOwn(ticket, "assignee") ? parseAssignee(ticket.assignee) : undefined;
  const projects = parseAll(ticket.projects, parseKey);
  const putBy = Object.hasOwn(ticket, "put_by") ? parseWho(ticket.put_by) : undefined;
  const space = Object.hasOwn(ticket, "space") ? parseKey(ticket.space) : "";
  const reply = Object.hasOwn(ticket, "reply") ? parseReply(ticket.reply) : undefined;
  const delivery = Object.hasOwn(ticket, "delivery") ? parseDelivery(ticket.delivery) : undefined;
  const review = Object.hasOwn(ticket, "review") ? parseReview(ticket.review) : undefined;
  const waitsOn = parseAll(ticket.waits_on ?? [], ticketNumber);
  if (!waitsOn || Object.hasOwn(ticket, "review") && !review || Object.hasOwn(ticket, "reply") && !reply || Object.hasOwn(ticket, "delivery") && !delivery) return undefined;
  if (!askedBy || !writtenBy || !removed || !files || !watchers || !options || !projects || space === undefined || Object.hasOwn(ticket, "put_by") && !putBy ||
    Object.hasOwn(ticket, "answer") && !answer || Object.hasOwn(ticket, "assignee") && !assignee) return undefined;
  return {
    asked_at: ticket.asked_at, asked_by: askedBy, changed_at: ticket.changed_at, changes: ticket.changes, files, kind: ticket.kind as TicketKind, number: ticket.number,
    options, projects, revision: ticket.revision, space, state: ticket.state as TicketState, title: ticket.title, waits_on: waitsOn, watchers, written_by: writtenBy,
    ...(removed.length > 0 ? { removed } : {}),
    ...(answer ? { answer } : {}), ...(assignee ? { assignee } : {}), ...(putBy ? { put_by: putBy } : {}),
    ...(reply ? { reply } : {}), ...(review ? { review } : {}), ...(delivery ? { delivery } : {}), ...(ticket.waking_stopped === true ? { waking_stopped: true } : {}),
  };
}

function parseProject(value: unknown): TicketProject | undefined {
  const project = record(value);
  if (!project || !exactKeys(project, ["by", "id", "name", "revision", "spaces"]) || !boundedString(project.name) || !whole(project.revision)) return undefined;
  const id = parseKey(project.id);
  const by = parseWho(project.by);
  const spaces = parseAll(project.spaces, parseKey);
  if (!id || !by || !spaces) return undefined;
  return { by, id, name: plainLine(project.name) || "Project", revision: project.revision, spaces };
}

function parseSpace(value: unknown): TicketSpace | undefined {
  const space = record(value);
  if (!space || !exactKeys(space, ["herdr", "key", "name"], ["closed", "id", "parent"]) || space.herdr !== "core" && space.herdr !== "tui" ||
    !boundedString(space.name) || Object.hasOwn(space, "id") && !boundedString(space.id)) return undefined;
  const key = parseKey(space.key);
  const parent = Object.hasOwn(space, "parent") ? parseKey(space.parent) : "";
  if (!key || parent === undefined) return undefined;
  return {
    closed: space.closed === true, herdr: space.herdr, key, name: plainLine(space.name) || "Space",
    ...(space.id ? { id: space.id as string } : {}), ...(parent ? { parent } : {}),
  };
}

// LatestProjects are the latest active projects of the terminals that have one,
// each project's ID by terminalKey.
export type LatestProjects = ReadonlyMap<string, string>;

function parseLatest(value: unknown): [string, string] | undefined {
  const latest = record(value);
  if (!latest || !exactKeys(latest, ["herdr", "pane_id", "project", "terminal_id"]) || latest.herdr !== "core" && latest.herdr !== "tui" ||
    !boundedString(latest.pane_id) || !boundedString(latest.terminal_id)) return undefined;
  const project = parseKey(latest.project);
  return project === undefined ? undefined : [terminalKey(latest.herdr, { pane_id: latest.pane_id, terminal_id: latest.terminal_id }), project];
}

export interface TicketsMessage {
  // assigning is Let agents assign tickets to each other, for every device.
  assigning: boolean;
  // gone are the sources of the terminals that closed for good and still hold
  // unfinished tickets, by Shepherdr's own read.
  gone: ReadonlySet<string>;
  groups: TicketGroups;
  latest: LatestProjects;
  // oldCore says Herdr Core is too old for Shepherdr to type into its terminals.
  oldCore: boolean;
  tickets: TicketSummary[];
  // waking is Wake watching agents, for every device.
  waking: boolean;
}

// parseTicketsMessage reads the complete ticket list the Home connection
// sends, or undefined for any other or malformed message.
export function parseTicketsMessage(value: unknown): TicketsMessage | undefined {
  const message = record(value);
  if (!message || message.type !== "tickets" || !exactKeys(message, ["epoch", "gone", "latest", "projects", "spaces", "tickets", "type"], ["assigning", "old_core", "projects_unreadable", "waking"]) ||
    typeof message.epoch !== "string" || !serverEpochPattern.test(message.epoch)) return undefined;
  const tickets = parseAll(message.tickets, (ticket) => parseSummary(ticket));
  const projects = parseAll(message.projects, parseProject);
  const spaces = parseAll(message.spaces, parseSpace);
  const latest = parseAll(message.latest, parseLatest);
  const gone = parseAll(message.gone, (source) => typeof source === "string" && sourcePattern.test(source) ? source : undefined);
  return tickets && projects && spaces && latest && gone && {
    assigning: message.assigning === true, gone: new Set(gone),
    groups: { projects, spaces, unreadable: message.projects_unreadable === true }, latest: new Map(latest), oldCore: message.old_core === true, tickets, waking: message.waking === true,
  };
}

function parseEntry(value: unknown): TicketEntry | undefined {
  const entry = record(value);
  if (!entry || !exactKeys(entry, ["at", "what", "who"], ["answer", "text", "ticket", "was", "whom"]) || !whole(entry.at) ||
    !entryKinds.has(entry.what as TicketEntryKind)) return undefined;
  const who = parseWho(entry.who);
  const whom = Object.hasOwn(entry, "whom") ? parseWho(entry.whom) : undefined;
  const was = Object.hasOwn(entry, "was") ? parseWho(entry.was) : undefined;
  const answer = Object.hasOwn(entry, "answer") ? parseAnswer(entry.answer) : undefined;
  const text = entry.text ?? "";
  const ticket = ticketNumber(entry.ticket);
  if (ticket === undefined && (Object.hasOwn(entry, "ticket") || linkEntryKinds.has(entry.what))) return undefined;
  if (!who || !boundedString(text, 16384) || Object.hasOwn(entry, "whom") && !whom || Object.hasOwn(entry, "was") && !was || Object.hasOwn(entry, "answer") && !answer) return undefined;
  // A linked file's entry has the file's name, and a move the project's.
  return { at: entry.at, text: entry.what === "file_linked" ? plainFileName(text) : entry.what === "moved" ? plainLine(text) : text, what: entry.what as TicketEntryKind, who, ...(ticket ? { ticket } : {}), ...(whom ? { whom } : {}), ...(was ? { was } : {}), ...(answer ? { answer } : {}) };
}

export function parseTicketDetail(value: unknown): TicketDetail | undefined {
  const summary = parseSummary(value, ["trail"], ["body", "full"]);
  const detail = record(value);
  const trail = parseAll(detail?.trail, parseEntry);
  const body = detail?.body ?? "";
  if (!summary || !trail || !boundedString(body, 16384)) return undefined;
  return { ...summary, body, full: detail?.full === true, trail };
}

// newestFirst puts the files of the newest round first, each round in the
// order its files were linked.
export function newestFirst<T extends Pick<TicketFile, "round">>(files: readonly T[]): T[] {
  return [...files].sort((a, b) => b.round - a.round);
}

// openingPicture is the picture a ticket opens on, and the list shows: the first
// still in Shared files of the newest round that has one.
export function openingPicture(linked: readonly TicketFile[], files: readonly SharedFile[] | undefined): SharedFile | undefined {
  let opening: { file: SharedFile; round: number } | undefined;
  for (const { id, round } of linked) {
    const file = files?.find((candidate) => candidate.id === id && candidate.kind === "image");
    if (file && (!opening || round > opening.round)) opening = { file, round };
  }
  return opening?.file;
}

export function over(ticket: TicketSummary): boolean {
  return ticket.state === "finished" || ticket.state === "dropped";
}

export function assignedToPerson(ticket: TicketSummary): boolean {
  return ticket.assignee?.who.kind === "person";
}

// answerGoesTo is the terminal that gets the person's answer: the one that asked
// the question, or for a task the one that asked for its review. That is often not
// the one that created the task, which must never get it.
export function answerGoesTo(ticket: TicketSummary): SharedFrom | undefined {
  return ticket.kind === "task" ? ticket.review?.by.from : ticket.asked_by.from;
}

// TicketRole is a place on a ticket where a terminal holds it, and the only
// places a move gives to another terminal.
export type TicketRole = "asked" | "created" | "review" | "assigned";

export const ticketRoleLabels: Record<TicketRole, string> = { asked: "Asked you", assigned: "Assigned", created: "Created", review: "Asked for a review" };

// rolesOf are the roles the terminal with this source holds in an unfinished
// ticket.
export function rolesOf(ticket: TicketSummary, source: string): TicketRole[] {
  if (over(ticket)) return [];
  const roles: TicketRole[] = [];
  if (ticket.asked_by.from?.source === source) roles.push(ticket.kind === "task" ? "created" : "asked");
  if (ticket.review?.by.from?.source === source) roles.push("review");
  if (ticket.assignee?.who.from?.source === source) roles.push("assigned");
  return roles;
}

// ticketsOf are the unfinished tickets in which that terminal holds a role.
export function ticketsOf(tickets: readonly TicketSummary[], source: string): TicketSummary[] {
  return tickets.filter((ticket) => rolesOf(ticket, source).length > 0);
}

// waitsOn are the tickets that this one waits on, and unblocks those that wait on
// it, both as far as they are in the list. Deleted ones hold nothing up.
export function waitsOn(tickets: readonly TicketSummary[], { waits_on }: Pick<TicketSummary, "waits_on">): TicketSummary[] {
  return waits_on.flatMap((number) => tickets.find((ticket) => ticket.number === number) ?? []);
}

export function unblocks(tickets: readonly TicketSummary[], number: number): TicketSummary[] {
  return tickets.filter((ticket) => ticket.waits_on.includes(number)).sort((a, b) => a.number - b.number);
}

// canWaitOn are the unfinished tickets that this one could wait on too, the newest
// first, without those that wait on it already: that would be a circle. circles
// says whether there are any of those.
export function canWaitOn(tickets: readonly TicketSummary[], { number, waits_on }: Pick<TicketSummary, "number" | "waits_on">): { circles: boolean; tickets: TicketSummary[] } {
  const behind = new Set([number]);
  for (const one of behind) for (const ticket of unblocks(tickets, one)) behind.add(ticket.number);
  const others = tickets.filter((ticket) => ticket.number !== number && !over(ticket) && !waits_on.includes(ticket.number));
  const free = others.filter((ticket) => !behind.has(ticket.number)).sort((a, b) => b.number - a.number);
  return { circles: free.length < others.length, tickets: free };
}

// linksText says on a list what holds an unfinished ticket up, and what it holds
// up.
export function linksText(tickets: readonly TicketSummary[], ticket: TicketSummary): string {
  if (over(ticket)) return "";
  const most = 5;
  const names = (linked: readonly TicketSummary[]) => {
    const numbers = linked.filter((one) => !over(one)).map(({ number }) => `#${number}`);
    return numbers.length > most ? `${numbers.slice(0, most).join(", ")} and ${numbers.length - most} more` : numbers.join(", ");
  };
  const waiting = names(waitsOn(tickets, ticket));
  const held = names(unblocks(tickets, ticket.number));
  return [...(waiting ? [`Waiting on ${waiting}`] : []), ...(held ? [`Unblocks ${held}`] : [])].join(" · ");
}

// waitingSince is when a ticket started to need the person.
function waitingSince(ticket: TicketSummary): number {
  return ticket.state === "for_you" ? ticket.asked_at : ticket.assignee?.at ?? ticket.asked_at;
}

// ticketsForYou are the questions waiting for the person and the unfinished
// tickets assigned to them, the longest waiting first.
export function ticketsForYou(tickets: readonly TicketSummary[]): TicketSummary[] {
  return tickets
    .filter((ticket) => ticket.state === "for_you" || assignedToPerson(ticket) && !over(ticket))
    .sort((a, b) => waitingSince(a) - waitingSince(b) || a.number - b.number);
}

const stateOrder: readonly TicketState[] = ["for_you", "open", "started", "paused", "finished", "dropped"];

// ticketsByState are all tickets in groups, without the empty ones. For you
// holds exactly ticketsForYou, in its order; every other ticket is in its state,
// the newest change first.
export function ticketsByState(tickets: readonly TicketSummary[]): Array<{ state: TicketState; tickets: TicketSummary[] }> {
  const forYou = ticketsForYou(tickets);
  const rest = tickets.filter((ticket) => !forYou.includes(ticket)).sort((a, b) => b.changed_at - a.changed_at || b.number - a.number);
  return stateOrder.map((state) => ({
    state,
    tickets: state === "for_you" ? forYou : rest.filter((ticket) => ticket.state === state),
  })).filter((group) => group.tickets.length > 0);
}

// TicketList is which list the Tickets page shows.
export type TicketList = "for_you" | "all";

const listKey = "shepherdr.tickets.list";

// Each browser remembers its list.
export function readTicketList(storage: () => Storage): TicketList {
  try {
    return storage().getItem(listKey) === "all" ? "all" : "for_you";
  } catch {
    return "for_you";
  }
}

export function rememberTicketList(storage: () => Storage, list: TicketList): void {
  try {
    storage().setItem(listKey, list);
  } catch {
    // The choice lasts for this visit.
  }
}

// nextForYou is the ticket to open once this question is answered: the one after
// it on the list, or the first when it was the last. The list may have lost the
// answered one already, so its place comes from when it was asked.
export function nextForYou(tickets: readonly TicketSummary[], { asked_at, number }: Pick<TicketSummary, "asked_at" | "number">): number | undefined {
  const rest = ticketsForYou(tickets).filter((ticket) => ticket.number !== number);
  const after = rest.find((ticket) => waitingSince(ticket) > asked_at || waitingSince(ticket) === asked_at && ticket.number > number);
  return (after ?? rest[0])?.number;
}

// LinkingTicket is a ticket that links to some of the files asked about.
export interface LinkingTicket {
  // files are the ones of those files that it links to.
  files: string[];
  number: number;
  // open says it isn't finished or dropped.
  open: boolean;
  title: string;
}

// ticketsLinking are the tickets that link to any of files, lowest number first.
export function ticketsLinking(tickets: readonly TicketSummary[], files: readonly string[]): LinkingTicket[] {
  const wanted = new Set(files);
  return tickets.flatMap((ticket) => {
    const linked = ticket.files.filter((file) => wanted.has(file.id)).map((file) => file.id);
    return linked.length === 0 ? [] : [{ files: linked, number: ticket.number, open: !over(ticket), title: ticket.title }];
  }).sort((a, b) => a.number - b.number);
}

// numberList writes ticket numbers as "#3, #4 and #9", or the first few of
// many and how many more there are.
export function numberList(numbers: readonly number[]): string {
  const most = 5;
  const names = numbers.slice(0, most).map((number) => `#${number}`);
  if (numbers.length > most) names.push(`${numbers.length - most} more`);
  return names.length < 2 ? names.join("") : `${names.slice(0, -1).join(", ")} and ${names[names.length - 1]}`;
}

// LiveTerminal is a terminal on Home now.
export interface LiveTerminal {
  from: SharedFrom;
  herdr: Herdr;
  // hint tells terminals with the same shown name apart, and placeHint those in
  // the same place and tab, whatever their agents.
  hint?: string;
  placeHint?: string;
  paneID: string;
  status?: AgentStatus;
  terminalID: string;
  // workspaceID is the space it is in, as Home lists it.
  workspaceID: string;
}

export function terminalKey(herdr: Herdr, target: Pick<SharedTarget, "pane_id" | "terminal_id">): string {
  return JSON.stringify([herdr, target.pane_id, target.terminal_id]);
}

// liveHerdrs are the Herdrs whose terminals Home knows now.
export function liveHerdrs(sides: HomeSides): Set<Herdr> {
  return new Set((["core", "tui"] as const).filter((herdr) => {
    const state = sides[herdr];
    return state.has_home && state.connection === "live" && !state.last_known;
  }));
}

// liveTerminals are the terminals of both Herdrs as Home names them, by
// terminalKey. Terminals that show the same name each get a hint, and those in
// the same place and tab a placeHint.
export function liveTerminals(sides: HomeSides): Map<string, LiveTerminal> {
  const groups = new Map<string, Array<{ entry: TerminalEntry; live: LiveTerminal }>>();
  const places = new Map<string, Array<{ entry: TerminalEntry; live: LiveTerminal }>>();
  const result = new Map<string, LiveTerminal>();
  for (const herdr of liveHerdrs(sides)) {
    for (const entry of allTerminals(sides[herdr].home)) {
      const { pane_id, terminal_id, agent } = entry.terminal;
      const live: LiveTerminal = {
        from: plainFrom(terminalFrom(herdr, entry)), herdr, paneID: pane_id, terminalID: terminal_id, workspaceID: entry.workspace.id,
        ...(agent ? { status: agent.status } : {}),
      };
      result.set(terminalKey(herdr, { pane_id, terminal_id }), live);
      const name = fullName(live.from);
      groups.set(name, [...groups.get(name) ?? [], { entry, live }]);
      // Only agents are picked by their place, so only they are told apart there.
      const place = placeText(live.from);
      if (agent) places.set(place, [...places.get(place) ?? [], { entry, live }]);
    }
  }
  for (const group of groups.values()) for (const [index, hint] of sameNameHints(group).entries()) group[index]!.live.hint = hint;
  for (const group of places.values()) for (const [index, hint] of sameNameHints(group).entries()) group[index]!.live.placeHint = hint;
  return result;
}

// sameNameHints tell apart terminals that show the same name: their Herdr and
// their place in Home's order, as far as those differ. One alone needs none.
function sameNameHints(group: ReadonlyArray<{ entry: TerminalEntry; live: LiveTerminal }>): string[] {
  if (group.length < 2) return [];
  const hints = group.map((self) => {
    const { entry, live } = self;
    const parts: string[] = [];
    if (group.some((other) => other.live.herdr !== live.herdr)) parts.push(herdrNames[live.herdr]);
    if (group.some((other) => other.entry.tab.id !== entry.tab.id)) parts.push(`tab ${entry.tab.number}`);
    if (group.some((other) => other !== self && other.entry.tab.id === entry.tab.id)) {
      parts.push(`terminal ${entry.tab.terminals.indexOf(entry.terminal) + 1}`);
    }
    return parts.join(", ");
  });
  return hints.map((hint, index) => {
    const unique = hint !== "" && hints.filter((other) => other === hint).length === 1;
    return capital(unique ? hint : `${hint ? `${hint}, ` : ""}${index + 1} of ${group.length} in Home's order`);
  });
}

export function capital(text: string): string {
  return text.charAt(0).toUpperCase() + text.slice(1);
}

// clockTime is when something happened: the time today, else with the date.
export function clockTime(at: number, now: Date): string {
  const date = new Date(at);
  if (sameDay(date, now)) return clock(date);
  const year = date.getFullYear() === now.getFullYear() ? "" : ` ${date.getFullYear()}`;
  return `${months[date.getMonth()]} ${date.getDate()}${year}, ${clock(date)}`;
}

// AssignedTo is whose tickets are shown: the person's, nobody's, or one exact
// terminal's, by its opaque source once known, else by its current IDs and, for
// an agent's, its kind.
export type AssignedTo = "you" | "nobody" | AssignedTerminal;

export interface AssignedTerminal extends SharedFilter {
  agent?: string;
}

// TicketFilter is the one project or space whose tickets are shown: its ID or
// key, or "none" for no project and "closed" for every closed space. Or it is who
// they are assigned to.
export type TicketFilter = { project: string } | { space: string } | { assigned: AssignedTo };

// parseAssigned reads the filter from the address, as assignedParameters wrote it.
function parseAssigned(parameters: URLSearchParams): TicketFilter | undefined {
  const named = parameters.get("assigned");
  if (named === "you" || named === "nobody") return { assigned: named };
  if (named !== "core" && named !== "tui") return undefined;
  const herdr: Herdr = named;
  const paneID = parameters.get("pane");
  const terminalID = parameters.get("terminal_id");
  const source = parameters.get("source") ?? "";
  const agent = plainLine(parameters.get("agent") ?? "");
  const to: AssignedTerminal = {
    herdr, ...(/^[0-9a-f]{24}$/.test(source) ? { source } : {}), ...(paneID && terminalID ? { terminal: { herdr, paneID, terminalID }, ...(agent ? { agent } : {}) } : {}),
  };
  return to.source || to.terminal ? { assigned: to } : undefined;
}

function assignedParameters(to: AssignedTo): string {
  if (typeof to === "string") return `&assigned=${to}`;
  const { agent, herdr, source, terminal } = to;
  return `&${new URLSearchParams({
    assigned: herdr, ...(source ? { source } : {}), ...(terminal ? { pane: terminal.paneID, terminal_id: terminal.terminalID, ...(agent ? { agent } : {}) } : {}),
  })}`;
}

// TicketRoute is the Tickets page's place in the address: the list, or one
// ticket, with one of its files open, and the filter on the list. list is only
// there when the place has its own list, whatever this browser last chose.
export interface TicketRoute {
  file?: string;
  filter?: TicketFilter;
  list?: TicketList;
  number?: number;
}

export function parseTicketRoute(hash: string): TicketRoute | undefined {
  if (hash !== "#tickets" && !hash.startsWith("#tickets&") && !hash.startsWith("#ticket=")) return undefined;
  const parameters = new URLSearchParams(hash.slice(1));
  const project = parameters.get("project") ?? "";
  const space = parameters.get("space") ?? "";
  const filter: TicketFilter | undefined = project === "none" || keyPattern.test(project) ? { project }
    : space === "closed" || keyPattern.test(space) ? { space } : parseAssigned(parameters);
  const number = parameters.get("ticket") ?? "";
  const file = parameters.get("file") ?? "";
  const list = parameters.get("list");
  return {
    ...(filter ? { filter } : {}),
    ...(list === "all" || list === "for_you" ? { list } : {}),
    ...(/^[1-9][0-9]{0,8}$/.test(number) ? { number: Number(number), ...(sharedIDPattern.test(file) ? { file } : {}) } : {}),
  };
}

export function ticketHash({ file, filter, list, number }: TicketRoute): string {
  const shown = !filter ? "" : "project" in filter ? `&project=${filter.project}` : "space" in filter ? `&space=${filter.space}` : assignedParameters(filter.assigned);
  return (number === undefined ? "#tickets" : `#ticket=${number}${file ? `&file=${file}` : ""}`) + shown + (list ? `&list=${list}` : "");
}

// TicketResult is what a ticket request came back with: the ticket as it is
// now, when there is one, and why nothing changed when it was refused.
export interface TicketResult {
  ok: boolean;
  reason?: string;
  text?: string;
  ticket?: TicketDetail;
  // unsure says no reply came, so the change may have been made all the same.
  unsure?: boolean;
}

// requestTime is how long the person waits for a reply at most.
const requestTime = 15_000;

// requestKey names one change for Shepherdr. Sent again with the same key, the
// change is still made only once.
export function requestKey(): string {
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) => byte.toString(16).padStart(2, "0")).join("");
}

// TicketChange is one of the person's changes, by its route.
export type TicketChange = "answer" | "assign" | "watchers/add" | "watchers/remove" | "comment" | "finish" | "drop" | "delete" | "move" | "edit" | "waits-on/add" | "waits-on/remove";

// ticketRequest sends a request and gives up on it after the time limit. A reply
// that comes later is never read.
export async function ticketRequest(path: string, body?: Record<string, unknown>): Promise<TicketResult> {
  const limit = new AbortController();
  const timer = setTimeout(() => limit.abort(), requestTime);
  try {
    const response = await fetch(`/api/tickets/${path}`, {
      cache: "no-store",
      credentials: "same-origin",
      mode: "same-origin",
      signal: limit.signal,
      ...(body ? { body: JSON.stringify(body), headers: { "Content-Type": "application/json" }, method: "POST" } : {}),
    });
    const value = record(await response.json().catch(() => undefined));
    if (!value) throw new Error("no reply");
    const ticket = value.ticket === undefined ? undefined : parseTicketDetail(value.ticket);
    const text = typeof value.text === "string" && value.text ? `${capital(plainLine(value.text))}.` : "That didn't work. Try again.";
    return {
      ok: response.ok,
      ...(ticket ? { ticket } : {}),
      ...(response.ok ? {} : { text }),
      ...(typeof value.reason === "string" ? { reason: value.reason } : {}),
    };
  } catch {
    const text = limit.signal.aborted ? "Shepherdr took too long to answer, so this may not be saved. Try again." : "Shepherdr couldn't be reached. Try again.";
    return { ok: false, text, unsure: true };
  } finally {
    clearTimeout(timer);
  }
}
