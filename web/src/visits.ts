// Back returns to the page the person came from. The browser's history has that
// page, so a page opened from another here only notes in its own history entry
// where it was opened from. A page opened directly has no note.
interface Visit {
  // from is the address of the page before this one.
  from?: string;
  // scroll is how far down the person was when they last left for another page.
  scroll?: number;
}

const visit = (): Visit => (window.history.state as Visit | null) ?? {};

// goingBack is true from asking the browser to go back until it has, so asking
// again meanwhile doesn't go back twice.
let goingBack = false;

function back(): void {
  if (goingBack) return;
  goingBack = true;
  window.history.back();
}

// startVisits makes the page the browser just loaded one opened directly, also
// when it is a reload.
export function startVisits(): void {
  window.history.replaceState(null, "");
  window.addEventListener("popstate", () => { goingBack = false; });
}

// openPage opens another page here.
export function openPage(hash: string): void {
  const from = window.location.hash;
  window.history.replaceState({ ...visit(), scroll: window.scrollY }, "");
  window.location.hash = hash;
  if (window.location.hash === from) return;
  goingBack = false;
  window.history.replaceState({ from }, "");
}

// replacePage opens a page in place of this one, so Back still goes where it did.
// When that is the page asked for, this one only closes.
export function replacePage(hash: string): void {
  const { from } = visit();
  if (from === hash) return back();
  window.location.replace(hash || "#");
  window.history.replaceState(from === undefined ? null : { from }, "");
}

// goBack returns to the page the person came from, or shows fallback when this one
// was opened directly.
export function goBack(fallback: string): void {
  if (visit().from === undefined) replacePage(fallback);
  else back();
}

// cameFrom is the address of the page this one was opened from, if any.
export function cameFrom(): string | undefined {
  return visit().from;
}

// leftAt is how far down the person was when they left this page, if they did.
export function leftAt(): number | undefined {
  return visit().scroll;
}
