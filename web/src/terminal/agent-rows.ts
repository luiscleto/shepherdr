import agentShortcuts from "./agent-shortcuts.json";
import { keyLabel, validateKey, type KeySelection } from "./keys";

export interface RowCommand { command: string }
export type RowItem = KeySelection | RowCommand;

// KnownAgent is an agent Shepherdr knows by the server's short key. Only the
// ones with a version have shortcuts of their own; a person can pin to all.
export interface KnownAgent {
  accent?: string;
  defaults: RowItem[];
  key: string;
  name: string;
}

// The data file holds each agent's defaults with the version they were
// checked against and where they come from. "does" is the grey word under a
// key. An agent with only a name has no defaults.
interface AgentData {
  accent?: string;
  name: string;
  row?: Array<RowCommand | KeySelection & { does: string }>;
  sources?: string[];
  version?: string;
}

const data = agentShortcuts as unknown as Record<string, AgentData>;

export function isCommand(item: RowItem): item is RowCommand {
  return "command" in item;
}

export function validCommand(text: string): boolean {
  return text.startsWith("/") && [...text].length <= 200 && !/[\p{C}\p{Zl}\p{Zp}]/u.test(text);
}

function validateItem(value: unknown): RowItem | undefined {
  if (!value || typeof value !== "object" || !("command" in value)) return validateKey(value);
  const { command, ...rest } = value;
  return typeof command === "string" && validCommand(command) && Object.keys(rest).length === 0 ? { command } : undefined;
}

function validItems(values: readonly unknown[]): RowItem[] {
  return values.map(validateItem).filter((item): item is RowItem => item !== undefined);
}

export function knownAgent(key: string | undefined): KnownAgent | undefined {
  if (key === undefined || !Object.hasOwn(data, key)) return undefined;
  const { accent, name, row = [] } = data[key];
  return { accent, key, name, defaults: row.map(item => {
    if (isCommand(item)) return { ...item };
    const { does: _, ...selection } = item;
    return selection;
  }) };
}

// keyPurpose is the grey word for a key, from the shipped defaults only.
export function keyPurpose(agent: string, key: KeySelection): string | undefined {
  const wanted = JSON.stringify(validateKey(key));
  for (const item of data[agent]?.row ?? []) {
    if (isCommand(item)) continue;
    const { does, ...selection } = item;
    if (JSON.stringify(validateKey(selection)) === wanted) return does;
  }
  return undefined;
}

// rowKeyLabel writes a letter in a combination as keyboards do, Ctrl + O.
// The letter itself stays lowercase: an uppercase one means Shift.
export function rowKeyLabel(key: KeySelection): string {
  if (!/^[a-z]$/i.test(key.base) || !key.ctrl && !key.alt && !key.super) return keyLabel(key);
  const upper = key.base.toUpperCase();
  return keyLabel({ ...key, base: upper, shift: key.shift || key.base === upper });
}

const storageKey = "shepherdr.terminal.agent-shortcuts";
type EditedRows = Record<string, RowItem[]>;
let visitRows: EditedRows = {};
let rowWriteFailed = false;

// Only agents the person edited are stored, each as one ordered list.
function readEditedRows(): EditedRows {
  try {
    // A readable store may still contain older preferences after a failed write.
    if (!rowWriteFailed) {
      const parsed: unknown = JSON.parse(window.localStorage.getItem(storageKey) ?? "{}");
      const stored = parsed && typeof parsed === "object" && !Array.isArray(parsed) ? parsed as Record<string, unknown> : {};
      visitRows = {};
      for (const agent of Object.keys(data)) {
        const items = Object.hasOwn(stored, agent) ? stored[agent] : undefined;
        if (Array.isArray(items)) visitRows[agent] = validItems(items);
      }
    }
  } catch { /* Keep this visit's preferences when storage is unavailable. */ }
  return visitRows;
}

export function readAgentRow(agent: KnownAgent): RowItem[] {
  return (readEditedRows()[agent.key] ?? agent.defaults).map(item => ({ ...item }));
}

function writeEditedRows(rows: EditedRows): void {
  visitRows = rows;
  try {
    window.localStorage.setItem(storageKey, JSON.stringify(rows));
    rowWriteFailed = false;
  } catch { rowWriteFailed = true; }
}

export function saveAgentRow(agent: KnownAgent, items: readonly RowItem[]): void {
  writeEditedRows({ ...readEditedRows(), [agent.key]: validItems(items) });
}

// restoreAgentRow forgets the person's list, so the row follows the shipped
// defaults again, including later ones.
export function restoreAgentRow(agent: KnownAgent): void {
  const { [agent.key]: _, ...rest } = readEditedRows();
  writeEditedRows(rest);
}
