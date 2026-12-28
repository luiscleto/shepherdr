// The terminal of a terminal's page: github.com/luiscleto/bloodterm, with what this page needs
// around it. page/shell/screen.blood talks to this.
import { openTerminal } from "./terminal.js";
// What it tells the page, as in page/shell/screen.blood.
const INPUT = 1, SIZE = 2, SCROLL = 3, LINK = 4, PASTE = 5, ANSWER = 7, KEY = 10, SEARCH = 9;
// How far a finger may move, in pixels, and how long it may rest, in ms, and not swipe yet. As in touch.js.
const STILL = 10, LONG_PRESS = 420;
const PASTED = "Paste";
// How a report that the wheel turned starts, in each encoding: SGR, the oldest and urxvt's.
const TURN = /^\x1b\[(<(6[4-9]|[7-9]\d);|M[`-\x7f]|(9[6-9]|1[01]\d|12[0-7]);\d+;\d+M)/;
// How long the bar about a link shows its address before a press on it counts, in ms: longer than a
// double tap. As DOUBLE_TAP in page/shell/taps.blood.
const READABLE = 600;
const FONT = '"IBM Plex Mono", "Cascadia Mono", monospace', FONT_SIZE = 14;
const encoder = new TextEncoder(), decoder = new TextDecoder();

// Each terminal waits until they are there, also one that opens while they load for another.
let loading;
const styles = () => loading ??= new Promise((done, failed) => {
  const link = document.createElement("link");
  Object.assign(link, { rel: "stylesheet", href: new URL("./terminal.css", import.meta.url), onload: done });
  link.onerror = () => { link.remove(); loading = undefined; failed(new Error("no styles")); };
  document.head.append(link);
});

// The styles and the font, before a terminal opens.
export const prepare = () => Promise.all([styles(), ...["", "bold "].map((weight) => document.fonts.load(`${weight}${FONT_SIZE}px ${FONT}`))]);

const theme = () => {
  // This theme is made after bloodterm's own, which it has without being told.
  if (document.documentElement.dataset.theme === "bloodhound") return undefined;
  const look = getComputedStyle(document.documentElement), color = (name) => look.getPropertyValue(`--terminal-${name}`).trim();
  return { ink: color("text"), base: color("paper"), cursor: color("cursor"), pick: color("selection"), pickStrength: 0.7,
    link: color(12), accent: color("cursor"), ansi: [...Array(16).keys()].map(color) };
};

// `body` says how to start: columns, rows, rows of history, 1 if a finger is the pointer, and 1 if
// Herdr has the history.
export async function open(place, body, tell) {
  const [cols, rows, history, touch, asks] = decoder.decode(body).split(" ").map(Number);
  await styles();
  const paste = (text) => { if (text) { settled = true; term.type(""); term.toLatest(); tell(PASTE, encoder.encode(text)); } };
  // A swipe goes on turning the wheel after the finger has left. What the person does next may end the
  // program, and the shell after it would get the rest as text. So from then on, `settled`, no turn
  // goes out until the next finger or wheel.
  let struck, takes = false, settled = false;
  const term = await openTerminal(place, {
    cols, rows, history, autofit: false, readOnly: true, theme: theme(),
    fontFamily: FONT, fontSize: FONT_SIZE, paddingX: touch ? 2 : 8, minimumContrast: 4.5,
    words: { paste: PASTED },
    // Programs neither read nor change the clipboard.
    programCopies: false, schemes: ["http", "https"],
    // What the person does goes on as it is. What this terminal answers by itself, the page checks.
    onData: (bytes, from) => {
      if (from !== "user") return tell(ANSWER, bytes);
      if (!TURN.test(decoder.decode(bytes.subarray(0, 20)))) settled = true;
      else if (settled) return;
      if (struck) struck.push(...bytes); else tell(INPUT, bytes);
    },
    // The program gets the size only once Herdr has it, so the page decides.
    onFit: ({ cols, rows }) => tell(SIZE, new Uint8Array(Uint16Array.of(Math.min(cols, 1000), Math.min(rows, 1000)).buffer)),
    onFind: () => requestAnimationFrame(() => requestAnimationFrame(uncover)),
    onLink: (uri, e) => {
      // The bar that this button is in showed the address. Everywhere else the page asks first.
      if (e.target.closest?.(".bt-card") && /^https?:/i.test(uri)) window.open(uri, "_blank", "noopener,noreferrer");
      else tell(LINK, encoder.encode(uri));
    },
  });
  // The search is open or closed, whoever did that: the page's button, its own Close or a key.
  const search = place.querySelector(".bt-find"), stage = place.querySelector(".bt-stage"), pane = place.querySelector(".bt-pane");
  const opening = new MutationObserver(() => {
    if (search.hidden) stage.style.translate = "";
    tell(SEARCH, Uint8Array.of(search.hidden ? 0 : 1));
  });
  opening.observe(search, { attributeFilter: ["hidden"] });
  // The search lies over the first rows, on a phone over five. What it found there comes out below
  // it: the text scrolls, and where it has no more above, it moves down as long as the search is open.
  const uncover = () => {
    const found = place.querySelector(".bt-match.now:not([hidden])")?.getBoundingClientRect(), bar = search.getBoundingClientRect();
    if (!found || search.hidden) return;
    const moved = parseFloat(stage.style.translate.split(" ")[1]) || 0, top = found.top - moved;
    const under = top < bar.bottom && found.right > bar.left && found.left < bar.right ? bar.bottom + 4 - top : 0;
    const up = Math.min(pane.scrollTop, under);
    if (up) pane.scrollTop -= up;
    stage.style.translate = under > up ? `0 ${under - up}px` : "";
  };
  // While nothing typed goes out, a tap opens no keyboard.
  const box = place.querySelector(".bt-typing");
  // It also takes none while a message is on its way.
  const enable = (on) => { takes = on; settled ||= !on; term.setOptions({ readOnly: !on }); box.readOnly = !on; };
  enable(false);
  // What a person pastes is always marked as that, so a shell doesn't run its lines. The page does it.
  const on = (name, act) => place.addEventListener(name, act, { capture: true, passive: false });
  for (const name of ["touchstart", "wheel"]) on(name, () => { settled = false; });
  // Only what goes into the terminal: the search has a box of its own.
  const instead = (e, text) => { if (e.target.closest(".bt-find")) return; e.preventDefault(); e.stopImmediatePropagation(); paste(text); };
  on("paste", (e) => instead(e, e.clipboardData.getData("text/plain")));
  on("beforeinput", (e) => { if (/^insertFrom(Paste|Drop)/.test(e.inputType)) instead(e, e.dataTransfer?.getData("text/plain") ?? e.data); });
  on("click", async (e) => {
    if (e.target.closest(".bt-bar button")?.textContent !== PASTED) return;
    e.stopImmediatePropagation();
    const text = await navigator.clipboard.readText().catch(() => "");
    term.clearSelection();
    paste(text);
  });
  // A tap on a link opens a bar over the last rows, perhaps right under the finger. The rest of a
  // double tap must not press its buttons, because nobody has read the address yet.
  // bloodterm waits as long, but counts until the finger leaves, so one that stays down would press.
  const bar = place.querySelector(".bt-card");
  let shown = 0, down;
  const reading = new MutationObserver(() => { shown = performance.now(); });
  reading.observe(bar, { attributes: true, attributeFilter: ["hidden"], childList: true, subtree: true });
  on("pointerdown", (e) => { down = { on: e.target.closest("button"), at: performance.now() }; });
  on("click", (e) => {
    const button = e.target.closest(".bt-card button");
    if (!button) return;
    // A keyboard or a screen reader may press without a finger.
    const began = down?.on === button ? down.at : performance.now();
    down = undefined;
    if (began - shown < READABLE) { e.preventDefault(); e.stopImmediatePropagation(); }
  });
  // A key beside the terminal was tapped, so what is being composed counts as typed.
  on("finish", () => term.type(""));
  if (asks) askHerdr(place, term, on, tell);
  return {
    // In the order of `Word` in page/shell/screen.blood.
    take: [
      (b) => term.write(b),
      // Everything before a full frame is gone.
      (b) => { term.write("\x1bc\x1b[3J"); term.write(b); term.toLatest(); },
      (b) => { const [cols, rows] = decoder.decode(b).split(" ").map(Number); term.resize(cols, rows); },
      (b) => enable(b[0] === 1),
      () => term.focus(),
      // A button sent text. The box for typing starts anew, or the keyboard could later take back the
      // wrong text.
      () => { settled = true; term.type(""); term.toLatest(); },
      (b) => term.paste(decoder.decode(b)),
      () => term.setTheme(theme()),
      // An open keyboard closes for certain only when the focus leaves.
      (b) => { if (place.contains(document.activeElement)) document.activeElement.blur(); term.setOptions({ touchKeyboard: b[0] === 1 }); },
      (b) => { if (b[0]) term.openFind(); else term.closeFind(); },
      // A key of the page's rows: what a keyboard would send for it now. The page looks at that before
      // it goes out.
      (b) => {
        const [held, name] = [b[0] - 48, decoder.decode(b.subarray(2))];
        let bytes = [];
        struck = [];
        settled = true;
        try {
          term.setOptions({ readOnly: false });
          term.key(name, held);
          bytes = struck;
        } finally {
          // The page waits for an answer to each key. Without bytes Herdr presses it.
          struck = undefined;
          term.setOptions({ readOnly: !takes });
          tell(KEY, Uint8Array.from(bytes));
        }
      },
    ],
    close: () => { reading.disconnect(); opening.disconnect(); term.close(); },
  };
}

// Herdr has the history, so the wheel and a finger ask it to scroll.
function askHerdr(place, term, on, tell) {
  const row = () => place.getBoundingClientRect().height / term.size.rows;
  // `unit` is 0 for pixels, 1 for rows and 2 for screens.
  const ask = (at, delta, unit, held) => {
    const box = place.getBoundingClientRect(), { size } = term, b = new DataView(new ArrayBuffer(32));
    const cell = (at, length, count) => Math.max(0, Math.min(count - 1, Math.floor(at / length * count)));
    [cell(at.clientX - box.left, box.width, size.cols), cell(at.clientY - box.top, box.height, size.rows), size.rows, held].forEach((x, i) => b.setUint16(i * 2, x, true));
    [delta, unit, row()].forEach((x, i) => b.setFloat64(8 + i * 8, x, true));
    tell(SCROLL, new Uint8Array(b.buffer));
  };
  on("wheel", (e) => {
    if (e.ctrlKey || !e.deltaY) return;
    e.preventDefault();
    e.stopImmediatePropagation();
    ask(e, e.deltaY, e.deltaMode, (e.shiftKey ? 1 : 0) | (e.altKey ? 4 : 0) | (e.metaKey ? 8 : 0));
  });
  // The terminal's own part sees where a finger goes down and that it moved, so it neither taps nor
  // selects. After that the swipe is this one's, unless the text is wider or higher than its place
  // and the finger goes that way: then the browser moves it.
  let finger;
  const pane = place.querySelector(".bt-pane");
  on("touchstart", (e) => {
    const [t] = e.touches;
    finger = e.touches.length === 1 && pane.contains(e.target) ? { x: t.clientX, y: t.clientY, last: t.clientY, at: performance.now() } : undefined;
  });
  on("touchmove", (e) => {
    if (!finger) return;
    const [t] = e.touches, dx = Math.abs(t.clientX - finger.x), dy = Math.abs(t.clientY - finger.y);
    if (!finger.swipes) {
      if (Math.hypot(dx, dy) <= STILL) return;
      const wide = pane.scrollWidth > pane.clientWidth + 1, high = pane.scrollHeight > pane.clientHeight + 1;
      if (performance.now() - finger.at > LONG_PRESS || (dx > dy ? wide : high)) { finger = undefined; return; }
      finger.swipes = true;
      if (e.cancelable) e.preventDefault();
      return;
    }
    if (e.cancelable) e.preventDefault();
    e.stopImmediatePropagation();
    const rows = Math.trunc((finger.last - t.clientY) / row());
    if (!rows) return;
    finger.last -= rows * row();
    ask(t, rows, 1, 0);
  });
}
