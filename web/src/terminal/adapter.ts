export interface TerminalDimensions {
  cols: number;
  rows: number;
}

export interface TerminalScroll {
  column: number;
  direction: "down" | "up";
  lines: number;
  modifiers: number;
  row: number;
}

const maximumScrollLines = 1_000;
const defaultFastScrollSensitivity = 5;
const likelyTrackpadScale = 0.3;

export interface TerminalWheelState {
  applicationRemainder: number;
  historyRemainder: number;
  pendingHistoryLines: number;
}

export function initialTerminalWheelState(): TerminalWheelState {
  return { applicationRemainder: 0, historyRemainder: 0, pendingHistoryLines: 0 };
}

export function terminalWheelRows(
  delta: number,
  deltaMode: number,
  rowHeight: number,
  viewportRows: number,
  state: TerminalWheelState,
  altKey = false,
): { lines: number; state: TerminalWheelState } {
  if (!Number.isFinite(delta) || !Number.isFinite(rowHeight) || rowHeight <= 0 ||
    !Number.isFinite(state.applicationRemainder) || !Number.isFinite(state.historyRemainder) ||
    !Number.isFinite(state.pendingHistoryLines)) {
    return { lines: 0, state: initialTerminalWheelState() };
  }
  const rows = deltaMode === 1 ? delta : deltaMode === 2 ? delta * viewportRows : delta / rowHeight;
  const historyTotal = rows + state.historyRemainder;
  const wholeHistoryRows = Math.trunc(historyTotal);
  const pendingHistoryLines = state.pendingHistoryLines + wholeHistoryRows;
  let applicationRemainder = state.applicationRemainder;
  let emit = rows !== 0;
  if (deltaMode === 0) {
    // Herdr uses lines for host history, but one command becomes one application wheel event.
    // Gate commands at an application's rate while retaining the full host-history distance.
    let applicationRows = rows;
    if (Math.abs(delta) < 50) {
      if (altKey) applicationRows *= defaultFastScrollSensitivity;
      applicationRows *= likelyTrackpadScale;
    }
    const applicationTotal = applicationRows + applicationRemainder;
    emit = Math.trunc(applicationTotal) !== 0;
    applicationRemainder = applicationTotal - Math.trunc(applicationTotal);
  }
  const nextState = {
    applicationRemainder,
    historyRemainder: historyTotal - wholeHistoryRows,
    pendingHistoryLines: emit ? 0 : pendingHistoryLines,
  };
  if (!emit) return { lines: 0, state: nextState };
  const lines = pendingHistoryLines === 0 ? (delta < 0 ? -1 : 1) : pendingHistoryLines;
  return {
    lines: Math.max(-maximumScrollLines, Math.min(maximumScrollLines, lines)),
    state: nextState,
  };
}

// One person's input can raise several DOM events: a keydown, then the
// beforeinput or paste it causes. The filter answers true once per input. An
// IME may send beforeinput with no keydown, which counts on its own.
export function personInputFilter(): (type: "keydown" | "keyup" | "beforeinput" | "paste") => boolean {
  let keyDown = false;
  return (type) => {
    if (type === "keyup") {
      keyDown = false;
      return false;
    }
    const caused = type !== "keydown" && keyDown;
    keyDown = type === "keydown";
    return !caused;
  };
}

// Whether this tells a program that the wheel turned, in either form that a terminal
// has for it.
export const isWheelReport = (data: string): boolean => /^\x1b\[(?:<(?:6[4-9]|[7-9]\d);|M[`-\x7f])/.test(data);

export interface TerminalAdapterEvents {
  onData(data: string): void;
  onResize(dimensions: TerminalDimensions): void;
  onScroll?(scroll: TerminalScroll): boolean;
  onLink?(uri: string): void;
  // The terminal's search opened or closed, whoever did that.
  onSearch?(open: boolean): void;
}
