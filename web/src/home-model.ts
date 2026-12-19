import type { WorkspaceAction } from "./workspace-actions";

export type AgentStatus = "working" | "blocked" | "error" | "idle" | "done" | "unknown";
export type Herdr = "tui" | "core";
export type HomeMode = "all" | "blocked" | "error" | "pinned";
// TemporaryView is a temporary view of Home: only blocked, error or pinned agents.
export type TemporaryView = Exclude<HomeMode, "all">;
export type Connection = "reconnecting" | "live" | "not_running" | "incompatible";
export type TerminalAction = "split_terminal" | "rename_terminal" | "close_terminal" | "pin_agent" | "unpin_agent";

export interface Agent {
  kind: string;
  name: string;
  // Herdr Core only: pinned to the top of the Herdr app's agent lists.
  pinned?: true;
  status: AgentStatus;
}

export interface Terminal {
  actions: TerminalAction[];
  agent?: Agent;
  // A known agent's short key, only for the agent shortcut row.
  agent_key?: string;
  manual_name?: string;
  pane_id: string;
  terminal_id: string;
  title: string;
}

export interface Tab {
  current: boolean;
  id: string;
  label: string;
  // The name a person gave a Herdr Core tab; without one the app names it after its program or agent.
  manual_name?: string;
  number: number;
  terminals: Terminal[];
}

export interface Workspace {
  actions: WorkspaceAction[];
  agent_counts?: AgentCounts;
  checkout_path?: string;
  group_agent_counts?: AgentCounts;
  id: string;
  label: string;
  manual_name?: string;
  number: number;
  tabs: Tab[];
  worktrees?: Workspace[];
}

export interface AgentCounts {
  working?: number;
  blocked?: number;
  error?: number;
  idle?: number;
  done?: number;
  unknown?: number;
}

// Only Herdr Core with the Herdr app offers an action for Home as a whole:
// New space.
export type HomeAction = "create_space";

export interface Home {
  actions?: HomeAction[];
  // "closed" while the Herdr app window is closed: New space, New terminal and
  // New tab then start in Herdr Core, and the app adds them when it next opens.
  app_window?: "closed";
  blocked_count: number;
  error_count: number;
  working_count: number;
  workspaces: Workspace[];
}

// HomeState is one Herdr's state. Each Home message carries both.
export interface HomeState {
  // can_open_terminals says whether the Terminal page can open this Herdr's
  // terminals.
  can_open_terminals: boolean;
  connection: Connection;
  detail?: string;
  gap: number;
  has_home: boolean;
  herdr_version: string;
  home: Home;
  last_known: boolean;
}

export interface HomeSides {
  core: HomeState;
  tui: HomeState;
}

export interface HomeFrame extends HomeSides {
  epoch: string;
}

// suggestedFolders is New space's list on both sides: the repository folders
// open in the Herdr TUI, then in Herdr Core, each once. A Herdr that isn't
// live adds none.
export function suggestedFolders(sides: HomeSides): string[] {
  const folders = [sides.tui, sides.core]
    .filter((state) => state.connection === "live" && !state.last_known)
    .flatMap((state) => state.home.workspaces.map((workspace) => workspace.checkout_path))
    .filter((path): path is string => path !== undefined);
  return Array.from(new Set(folders));
}

export const herdrNames: Readonly<Record<Herdr, string>> = { tui: "Herdr TUI", core: "Herdr Core" };

export function emptyHomeState(): HomeState {
  return {
    can_open_terminals: false,
    connection: "reconnecting",
    gap: 0,
    has_home: false,
    herdr_version: "",
    home: { blocked_count: 0, error_count: 0, working_count: 0, workspaces: [] },
    last_known: false,
  };
}

// A Herdr is settled once Shepherdr has finished its first attempt to reach it.
export function herdrSettled(state: HomeState): boolean {
  return state.connection !== "reconnecting" || state.has_home;
}

// A Herdr is present once Shepherdr has had a Home from it, or while it
// answers but can't be used.
export function herdrPresent(state: HomeState): boolean {
  return state.has_home || state.connection === "incompatible";
}

export function herdrSwitchShown(sides: HomeSides): boolean {
  return herdrPresent(sides.tui) && herdrPresent(sides.core);
}

// chooseHerdr picks the Herdr Home shows first: undefined until both are
// settled, then the remembered one if present, else the only present one,
// else Herdr Core when both are present, else the Herdr TUI.
export function chooseHerdr(sides: HomeSides, remembered: Herdr | undefined): Herdr | undefined {
  if (!herdrSettled(sides.tui) || !herdrSettled(sides.core)) return undefined;
  if (remembered && herdrPresent(sides[remembered])) return remembered;
  if (herdrPresent(sides.core)) return "core";
  return "tui";
}

const rememberedHerdrKey = "shepherdr.home.herdr";

export function readRememberedHerdr(storage: () => Storage): Herdr | undefined {
  try {
    const value = storage().getItem(rememberedHerdrKey);
    return value === "tui" || value === "core" ? value : undefined;
  } catch {
    return undefined;
  }
}

export function rememberHerdr(storage: () => Storage, herdr: Herdr): void {
  try {
    storage().setItem(rememberedHerdrKey, herdr);
  } catch {
    // Without storage the choice lasts for this visit.
  }
}

export interface TerminalEntry {
  tab: Tab;
  terminal: Terminal;
  workspace: Workspace;
}

export interface HomePlace {
  focusPane?: string;
  focusWorkspace?: string;
  scroll: number;
}

export function automaticAllTerminalsPlace(
  mode: HomeMode,
  viewCount: number,
  allTerminalsPlace: HomePlace,
): HomePlace | undefined {
  return mode !== "all" && viewCount === 0 ? allTerminalsPlace : undefined;
}

export function viewCount(mode: HomeMode, home: Home): number {
  if (mode === "blocked") return home.blocked_count;
  if (mode === "error") return home.error_count;
  if (mode === "pinned") return pinnedCount(home);
  return 0;
}

export function pinnedCount(home: Home): number {
  return allTerminals(home).filter(({ terminal }) => terminal.agent?.pinned === true).length;
}

// inView says whether a terminal belongs in a temporary view of Home.
export function inView(terminal: Terminal, view: TemporaryView): boolean {
  return view === "pinned" ? terminal.agent?.pinned === true : terminal.agent?.status === view;
}

export function allTerminals(home: Home): TerminalEntry[] {
  return allWorkspaces(home).flatMap((workspace) =>
    workspace.tabs.flatMap((tab) => tab.terminals.map((terminal) => ({ tab, terminal, workspace }))),
  );
}

export function allWorkspaces(home: Home): Workspace[] {
  return home.workspaces.flatMap((workspace) => [workspace, ...(workspace.worktrees ?? [])]);
}

export function findTerminal(home: Home, paneID: string): TerminalEntry | undefined {
  return allTerminals(home).find(({ terminal }) => terminal.pane_id === paneID);
}

export function terminalCount(workspace: Workspace): number {
  return workspace.tabs.reduce((total, tab) => total + tab.terminals.length, 0);
}

export function showTabHeadings(workspace: Workspace): boolean {
  return workspace.tabs.filter((tab) => tab.terminals.length > 0).length > 1;
}

export function visibleTabs(workspace: Workspace, only?: TemporaryView): Array<{ tab: Tab; terminals: Terminal[] }> {
  return workspace.tabs
    .map((tab) => ({
      tab,
      terminals: only ? tab.terminals.filter((terminal) => inView(terminal, only)) : tab.terminals,
    }))
    .filter(({ terminals }) => terminals.length > 0);
}

// In Herdr Core, a space with several tabs lists its tabs as rows under the
// space instead of one row with a terminal picker.
export function listsTabs(herdr: Herdr, workspace: Workspace): boolean {
  return herdr === "core" && showTabHeadings(workspace);
}

// tabRowKey names one tab's row on Home; workspace and tab ids are opaque.
export function tabRowKey(workspaceID: string, tabID: string): string {
  return JSON.stringify([workspaceID, tabID]);
}

export function tabAgentCounts(tab: Tab): AgentCounts {
  const counts: AgentCounts = {};
  for (const terminal of tab.terminals) {
    if (terminal.agent) counts[terminal.agent.status] = (counts[terminal.agent.status] ?? 0) + 1;
  }
  return counts;
}

// homeRowFor says which Home row stands for a terminal: its own row when it
// opens directly, else the row whose picker lists it.
export function homeRowFor(entry: TerminalEntry, herdr: Herdr): { pane: string } | { workspace: string } {
  if (listsTabs(herdr, entry.workspace)) {
    return entry.tab.terminals.length === 1
      ? { pane: entry.terminal.pane_id }
      : { workspace: tabRowKey(entry.workspace.id, entry.tab.id) };
  }
  return terminalCount(entry.workspace) === 1 ? { pane: entry.terminal.pane_id } : { workspace: entry.workspace.id };
}

export function spaceWord(herdr: Herdr): string {
  return herdr === "core" ? "space" : "workspace";
}

export function accessibleTerminalName(entry: TerminalEntry, tabsShown: boolean, herdr: Herdr = "tui"): string {
  const parts = [`Open ${entry.terminal.title}`, `${spaceWord(herdr)} ${entry.workspace.label}`];
  if (tabsShown) parts.push(`tab ${entry.tab.label}`);
  if (entry.terminal.agent) {
    if (entry.terminal.agent.name !== "" && entry.terminal.agent.name !== entry.terminal.title) {
      parts.push(entry.terminal.agent.name);
    }
    parts.push(entry.terminal.agent.status);
    if (entry.terminal.agent.pinned) parts.push("pinned");
  }
  return parts.join(", ");
}

// accessibleTabTerminalName names a tab row that opens the tab's one terminal.
export function accessibleTabTerminalName(entry: TerminalEntry): string {
  const parts = [`Open ${entry.tab.label}`, `space ${entry.workspace.label}`];
  if (entry.terminal.title !== entry.tab.label) parts.push(entry.terminal.title);
  if (entry.terminal.agent) {
    if (entry.terminal.agent.name !== "" && entry.terminal.agent.name !== entry.terminal.title &&
      entry.terminal.agent.name !== entry.tab.label) {
      parts.push(entry.terminal.agent.name);
    }
    parts.push(entry.terminal.agent.status);
    if (entry.terminal.agent.pinned) parts.push("pinned");
  }
  return parts.join(", ");
}
