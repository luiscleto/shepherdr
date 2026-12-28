// The choice in Settings. bloodterm always supports screen readers, so nothing
// follows it any more; whether it goes is the human's decision.
const preferenceKey = "shepherdr.terminal.screen-reader";

// A choice this browser couldn't store still applies for this visit.
let unsaved: boolean | undefined;

export function readTerminalScreenReader(storage: () => Storage = () => window.localStorage): boolean {
  if (unsaved !== undefined) return unsaved;
  try {
    return storage().getItem(preferenceKey) === "on";
  } catch {
    return false;
  }
}

export function saveTerminalScreenReader(on: boolean, storage: () => Storage = () => window.localStorage): void {
  try {
    if (on) storage().setItem(preferenceKey, "on");
    else storage().removeItem(preferenceKey);
    unsaved = undefined;
  } catch {
    unsaved = on;
  }
}
