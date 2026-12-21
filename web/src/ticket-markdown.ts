import { element } from "./dom";
import { openableLink } from "./terminal/link-sheet";

// Lists and quotes nest this deep, and this many emphasis marks can be open at
// once. Anything deeper stays text, so no ticket can build a deep page.
const maxDepth = 6;
const maxOpen = 16;
const maxAddress = 2048;

type OpenLink = (address: string) => void;

// renderMarkdown shows a small part of Markdown from untrusted text. It only
// ever makes the elements named here and fills them with text: HTML, images and
// addresses that aren't web addresses stay as written. A link has no address of
// its own for the browser to follow; tapping it only calls openLink.
export function renderMarkdown(document: Document, text: string, openLink: OpenLink): HTMLElement {
  const host = element(document, "div", "t-md");
  const renderer = new Renderer(document, openLink);
  renderer.blocks(host, text.split(/\r\n?|\n/), 0);
  renderer.direct();
  return host;
}

interface Item {
  // child is the indent from which a line belongs to the item.
  child: number;
  first: string;
  number: number | undefined;
  offset: number;
}

interface Destination {
  address: string;
  close: number;
  end: number;
}

interface Frame {
  mark: string;
  nodes: Array<Node | string>;
}

class Renderer {
  readonly #document: Document;
  readonly #openLink: OpenLink;
  // #directed is every block and link, each after the ones it is inside.
  readonly #directed: HTMLElement[] = [];

  constructor(document: Document, openLink: OpenLink) {
    this.#document = document;
    this.#openLink = openLink;
  }

  // direct lets each block and link take the direction of its own text. It runs
  // once the page is built, innermost first: a browser checks again the text
  // of everything around a node that takes its own direction whenever something
  // is added inside it, which would make a long ticket slow to show.
  direct(): void {
    for (let at = this.#directed.length - 1; at >= 0; at -= 1) this.#directed[at]!.dir = "auto";
  }

  blocks(host: HTMLElement, source: readonly string[], depth: number): void {
    const lines = source.map(expand);
    const nests = depth < maxDepth;
    let paragraph: string[] = [];
    const flush = () => {
      if (paragraph.length > 0) this.#inline(this.#block(host, "p"), paragraph.join("\n"));
      paragraph = [];
    };
    for (let at = 0; at < lines.length;) {
      const line = lines[at]!;
      if (blank(line)) {
        flush();
        at += 1;
        continue;
      }
      if (paragraph.length === 0 && indentOf(line) >= 4) {
        const from = at;
        while (at < lines.length && (blank(lines[at]!) || indentOf(lines[at]!) >= 4)) at += 1;
        this.#code(host, lines.slice(from, at).map((code) => code.slice(4)).join("\n").trimEnd());
        continue;
      }
      const fence = fenceOf(line);
      if (fence) {
        flush();
        const code: string[] = [];
        for (at += 1; at < lines.length && !closes(lines[at]!, fence); at += 1) {
          code.push(lines[at]!.slice(Math.min(indentOf(lines[at]!), indentOf(line))));
        }
        at += 1;
        this.#code(host, code.join("\n"));
        continue;
      }
      const heading = /^ {0,3}(#{1,6})(?= |\t|$)/.exec(line);
      if (heading) {
        flush();
        // The ticket's title is the page's h2.
        const tag = (["h3", "h4", "h5"] as const)[heading[1]!.length - 1] ?? "h6";
        const text = headingText(line.slice(heading[0].length));
        // An empty heading shows nothing, so it makes no element: thousands of
        // them would have no height and all come on screen at once.
        if (text) this.#inline(this.#block(host, tag), text);
        at += 1;
        continue;
      }
      if (isRule(line)) {
        flush();
        host.append(element(this.#document, "hr"));
        at += 1;
        continue;
      }
      if (nests && isQuote(line)) {
        flush();
        const from = at;
        while (at < lines.length && isQuote(lines[at]!)) at += 1;
        const quote = this.#block(host, "blockquote");
        this.blocks(quote, lines.slice(from, at).map((quoted) => quoted.replace(/^ {0,3}> ?/, "")), depth + 1);
        // An empty quote shows nothing, so it is dropped, inner ones first:
        // thousands of them would have no height and all come on screen at once.
        if (!quote.firstChild) quote.remove();
        continue;
      }
      if (nests && (paragraph.length === 0 ? itemOf(line) : interrupts(line))) {
        flush();
        at = this.#list(host, lines, at, depth);
        continue;
      }
      const aligns = line.includes("|") ? alignsOf(lines[at + 1]) : undefined;
      if (aligns && cellsOf(line).length === aligns.length) {
        flush();
        at = this.#table(host, lines, at, aligns);
        continue;
      }
      paragraph.push(line.trim());
      at += 1;
    }
    flush();
  }

  // #list shows the list that starts at a line and returns the line after it.
  #list(host: HTMLElement, lines: readonly string[], at: number, depth: number): number {
    const number = itemOf(lines[at]!)!.number;
    const list = this.#block(host, number === undefined ? "ul" : "ol");
    if (number !== undefined && number !== 1) list.setAttribute("start", String(number));
    while (at < lines.length) {
      const item = isRule(lines[at]!) ? undefined : itemOf(lines[at]!);
      if (!item || (item.number === undefined) !== (number === undefined)) break;
      const row = element(this.#document, "li");
      const task = /^\[([ xX])\]\s/.exec(item.first);
      if (task) row.className = "t-task";
      const inner = [task ? item.first.slice(task[0].length) : item.first];
      for (at += 1; at < lines.length;) {
        let next = at;
        while (next < lines.length && blank(lines[next]!)) next += 1;
        const line = lines[next];
        const indent = line === undefined ? 0 : indentOf(line);
        // A wrapped line doesn't have to be indented.
        if (line !== undefined && (indent >= item.child || next === at && !startsBlock(line))) {
          for (; at < next; at += 1) inner.push("");
          inner.push(line.slice(Math.min(indent, item.offset)));
          at += 1;
          continue;
        }
        at = next;
        break;
      }
      this.blocks(row, inner, depth + 1);
      if (task) this.#box(row, task[1] !== " ");
      list.append(row);
    }
    return at;
  }

  // #box draws a task's box in place of the dot. It can't be ticked here, so it
  // is only a picture, and screen readers hear whether the task is done.
  #box(row: HTMLElement, done: boolean): void {
    const words = element(this.#document, "span", "visually-hidden", done ? "done " : "not done ");
    // Words with their own direction don't change the direction of the text.
    words.dir = "ltr";
    const first = row.firstElementChild;
    (first?.tagName === "P" ? first : row).prepend(element(this.#document, "span", done ? "t-box t-done" : "t-box"), words);
  }

  #table(host: HTMLElement, lines: readonly string[], at: number, aligns: readonly string[]): number {
    const table = element(this.#document, "table");
    const row = (line: string, tag: "td" | "th") => {
      const cells = element(this.#document, "tr");
      // A short row stays short, so a wide heading can't multiply into cells.
      // Cells past the heading's columns are left out, as GFM does: a browser
      // lays out such cells far more slowly than ordinary ones.
      cellsOf(line).slice(0, aligns.length).forEach((text, index) => {
        const cell = this.#block(cells, tag);
        if (aligns[index]) cell.className = aligns[index];
        this.#inline(cell, text);
      });
      return cells;
    };
    const head = element(this.#document, "thead");
    const body = element(this.#document, "tbody");
    head.append(row(lines[at]!, "th"));
    for (at += 2; at < lines.length && lines[at]!.includes("|") && !startsBlock(lines[at]!); at += 1) body.append(row(lines[at]!, "td"));
    table.append(head, body);
    const scroll = element(this.#document, "div", "t-scroll");
    scroll.append(table);
    host.append(scroll);
    return at;
  }

  #code(host: HTMLElement, text: string): void {
    this.#block(host, "pre").append(element(this.#document, "code", undefined, text));
  }

  #block<K extends keyof HTMLElementTagNameMap>(host: HTMLElement, tag: K): HTMLElementTagNameMap[K] {
    const node = element(this.#document, tag);
    this.#directed.push(node);
    host.append(node);
    return node;
  }

  #inline(host: HTMLElement, text: string, inLink = false): void {
    const links = linksIn(text);
    let runs: Runs | undefined;
    const frames: Frame[] = [{ mark: "", nodes: [] }];
    const add = (node: Node | string) => {
      const { nodes } = frames.at(-1)!;
      const last = nodes.at(-1);
      if (typeof node === "string" && typeof last === "string") nodes[nodes.length - 1] = last + node;
      else nodes.push(node);
    };
    // unfold makes the last open mark text again.
    const unfold = () => {
      const { mark, nodes } = frames.pop()!;
      add(mark);
      nodes.forEach(add);
    };
    for (let at = 0; at < text.length;) {
      const character = text[at]!;
      if (character === "\\") {
        const next = text[at + 1];
        const escaped = next !== undefined && (next === "\n" || punctuation.test(next));
        add(escaped ? next : character);
        at += escaped ? 2 : 1;
        continue;
      }
      if (character === "`") {
        const ticks = runAt(text, at);
        runs ??= runsIn(text);
        const end = codeEnd(at, ticks, runs);
        add(end === undefined ? text.slice(at, at + ticks) : element(this.#document, "code", undefined, codeText(text.slice(at + ticks, end - ticks))));
        at = end ?? at + ticks;
        continue;
      }
      const image = character === "!";
      const link = image || character === "[" ? links.get(image ? at + 1 : at) : undefined;
      if (link) {
        const label = text.slice(at + (image ? 2 : 1), link.close);
        const address = webAddress(link.address);
        if (image) add(visible.test(label) ? `${label} (${link.address})` : link.address);
        else if (inLink || !address) add(text.slice(at, link.end));
        else add(this.#link(visible.test(label) ? label : address, address));
        at = link.end;
        continue;
      }
      if (character === "<" || (character === "h" || character === "H") && !word.test(text[at - 1] ?? "")) {
        const pattern = character === "<" ? bracketed : bare;
        pattern.lastIndex = at;
        const found = pattern.exec(text);
        if (found) {
          const written = found[1] ?? withoutEnd(found[0]);
          const address = inLink ? undefined : webAddress(written);
          // What ends the sentence around a bare address, such as the marks
          // that close bold, is read as usual.
          const shown = found[1] ? found[0] : written;
          add(address ? this.#link(undefined, address, written) : shown);
          at += shown.length;
          continue;
        }
      }
      if (character === "*" || character === "_" || character === "~") {
        const run = runAt(text, at);
        const { closes, opens } = flanks(text, at, run);
        let left = character === "~" ? (run === 2 ? 2 : 0) : run <= 3 ? run : 0;
        const literal = run - left;
        while (closes && left > 0) {
          const marks = frames.map(({ mark }) => mark);
          // Two marks close bold before they close italic.
          const open = left === 1 ? marks.lastIndexOf(character)
            : left === 2 && marks.includes(character.repeat(2)) ? marks.lastIndexOf(character.repeat(2))
              : Math.max(marks.lastIndexOf(character), marks.lastIndexOf(character.repeat(2)));
          if (open < 0) break;
          while (frames.length - 1 > open) unfold();
          const { mark, nodes } = frames.pop()!;
          const node = element(this.#document, character === "~" ? "s" : mark.length === 2 ? "strong" : "em");
          for (const child of nodes) node.append(child);
          add(node);
          left -= mark.length;
        }
        while (opens && left > 0 && frames.length <= maxOpen) {
          const mark = character.repeat(Math.min(left, 2));
          frames.push({ mark, nodes: [] });
          left -= mark.length;
        }
        if (left + literal > 0) add(character.repeat(left + literal));
        at += run;
        continue;
      }
      add(character);
      at += 1;
    }
    while (frames.length > 1) unfold();
    for (const node of frames[0]!.nodes) host.append(node);
  }

  // #link is tapped, never followed: without an address of its own, a long press
  // or a middle click can't open it past the confirmation.
  #link(label: string | undefined, address: string, written = address): HTMLElement {
    const node = element(this.#document, "span", "t-md-link");
    this.#directed.push(node);
    node.tabIndex = 0;
    node.setAttribute("role", "link");
    if (label === undefined) node.textContent = written;
    else this.#inline(node, label, true);
    node.addEventListener("click", () => this.#openLink(address));
    node.addEventListener("keydown", (event) => {
      if (event.key !== "Enter" || event.repeat) return;
      event.preventDefault();
      this.#openLink(address);
    });
    return node;
  }
}

const punctuation = /[!-/:-@[-`{-~]/;
const anyPunctuation = /[\p{P}\p{S}]/u;
const visible = /[\p{L}\p{N}\p{P}\p{S}]/u;
const word = /[\p{L}\p{N}]/u;
const bare = /https?:\/\/[^\s<>`"]{1,2048}/iy;
const bracketed = /<(https?:\/\/[^\s<>]{1,2048})>/iy;

// webAddress is the exact address that opens, or undefined for text that only
// looks like one, such as with another scheme or with characters hidden in it.
function webAddress(address: string): string | undefined {
  return address.length <= maxAddress && /^https?:\/\/[^\s\p{Cc}]+$/iu.test(address) ? openableLink(address) : undefined;
}

// withoutEnd leaves out what ends the sentence around an address.
function withoutEnd(address: string): string {
  let unopened = address.split(")").length - address.split("(").length;
  let end = address.length;
  for (; end > 0; end -= 1) {
    const last = address[end - 1]!;
    if (last === ")" && unopened > 0) unopened -= 1;
    else if (!"?!.,:;*_~'\"]}".includes(last)) break;
  }
  return address.slice(0, end);
}

// linksIn finds every [label](address), by where its label starts.
function linksIn(text: string): Map<number, Destination> {
  const found = new Map<number, Destination>();
  let runs: Runs | undefined;
  const open: number[] = [];
  let stops: Stops | undefined;
  for (let at = 0; at < text.length; at += 1) {
    const character = text[at];
    if (character === "\\") at += 1;
    else if (character === "`") {
      const ticks = runAt(text, at);
      runs ??= runsIn(text);
      at = (codeEnd(at, ticks, runs) ?? at + ticks) - 1;
    } else if (character === "[") open.push(at);
    else if (character === "]") {
      const start = open.pop();
      if (start === undefined || text[at + 1] !== "(") continue;
      stops ??= stopsIn(text);
      const link = destinationAt(text, at, stops);
      if (link) found.set(start, link);
    }
  }
  return found;
}

// Stops says, for each place in the text, where an address or title that
// starts there ends. Text full of "](" then costs no more than any other text.
interface Stops {
  // angle is the next ">" or line end.
  angle: Int32Array;
  // closing is the next ")" that isn't matched by a "(" after the place.
  closing: Int32Array;
  double: Int32Array;
  single: Int32Array;
  space: Int32Array;
}

function stopsIn(text: string): Stops {
  // A backslash keeps the punctuation after it as written. A destination only
  // starts after "(", a space or "<", so it reads backslashes as the text does.
  const escaped = new Uint8Array(text.length + 1);
  const depth = new Int32Array(text.length + 1);
  for (let at = 0; at < text.length; at += 1) {
    const character = text[at];
    if (character === "\\" && punctuation.test(text[at + 1] ?? "")) {
      escaped[at + 1] = 1;
      depth[at + 1] = depth[at]!;
      at += 1;
    }
    depth[at + 1] = depth[at]! + (escaped[at] ? 0 : character === "(" ? 1 : character === ")" ? -1 : 0);
  }
  const closing = new Int32Array(text.length + 1).fill(text.length);
  const nearest = new Map<number, number>();
  for (let at = text.length - 1; at >= 0; at -= 1) {
    if (text[at] === ")" && !escaped[at]) nearest.set(depth[at]!, at);
    closing[at] = nearest.get(depth[at]!) ?? text.length;
  }
  return {
    angle: nextWhere(text, (at) => text[at] === "\n" || text[at] === ">" && !escaped[at]),
    closing,
    double: nextWhere(text, (at) => text[at] === "\""),
    single: nextWhere(text, (at) => text[at] === "'"),
    space: nextWhere(text, (at) => /\s/.test(text[at]!)),
  };
}

// nextWhere is, for each place, the first place from there on where test
// holds, or the text's length.
function nextWhere(text: string, test: (at: number) => boolean): Int32Array {
  const next = new Int32Array(text.length + 1).fill(text.length);
  for (let at = text.length - 1; at >= 0; at -= 1) next[at] = test(at) ? at : next[at + 1]!;
  return next;
}

function destinationAt(text: string, close: number, stops: Stops): Destination | undefined {
  const from = skipSpace(text, close + 2);
  const bracket = text[from] === "<";
  let at = bracket ? stops.angle[from + 1]! : Math.min(stops.space[from]!, stops.closing[from]!);
  if (at === text.length || at - from > maxAddress + 2 || text[at] === "\n") return undefined;
  const address = text.slice(bracket ? from + 1 : from, at).replace(/\\([!-/:-@[-`{-~])/g, "$1");
  at = skipSpace(text, bracket ? at + 1 : at);
  const quote = text[at];
  if (quote === "\"" || quote === "'") {
    const end = (quote === "\"" ? stops.double : stops.single)[at + 1]!;
    if (end - at > maxAddress) return undefined;
    at = skipSpace(text, end + 1);
  }
  return text[at] === ")" && address ? { address, close, end: at + 1 } : undefined;
}

function skipSpace(text: string, at: number): number {
  while (text[at] === " " || text[at] === "\t") at += 1;
  return at;
}

function runAt(text: string, at: number): number {
  let end = at + 1;
  while (text[end] === text[at]) end += 1;
  return end - at;
}

// Runs is where each run of backticks starts, by its length, last first.
type Runs = Map<number, number[]>;

function runsIn(text: string): Runs {
  const runs: Runs = new Map();
  for (let at = text.indexOf("`"); at >= 0;) {
    const run = runAt(text, at);
    const starts = runs.get(run) ?? [];
    starts.push(at);
    runs.set(run, starts);
    at = text.indexOf("`", at + run);
  }
  for (const starts of runs.values()) starts.reverse();
  return runs;
}

// codeEnd is where the code that starts with these ticks ends: after the next
// run of as many. Asked in reading order, it drops the runs it has passed, so
// the text is read once however many runs it has.
function codeEnd(at: number, ticks: number, runs: Runs): number | undefined {
  const later = runs.get(ticks) ?? [];
  while (later.length > 0 && later.at(-1)! <= at) later.pop();
  const next = later.at(-1);
  return next === undefined ? undefined : next + ticks;
}

function codeText(text: string): string {
  const line = text.replaceAll("\n", " ");
  return line.startsWith(" ") && line.endsWith(" ") && !blank(line) ? line.slice(1, -1) : line;
}

// flanks says whether emphasis marks can start or end emphasis where they are.
function flanks(text: string, at: number, run: number): { closes: boolean; opens: boolean } {
  const before = text[at - 1] ?? " ";
  const after = text[at + run] ?? " ";
  const left = !/\s/.test(after) && (!anyPunctuation.test(after) || /\s/.test(before) || anyPunctuation.test(before));
  const right = !/\s/.test(before) && (!anyPunctuation.test(before) || /\s/.test(after) || anyPunctuation.test(after));
  if (text[at] !== "_") return { closes: right, opens: left };
  return { closes: right && (!left || anyPunctuation.test(after)), opens: left && (!right || anyPunctuation.test(before)) };
}

function blank(line: string): boolean {
  return line.trim() === "";
}

// expand turns the tabs a line starts with into spaces.
function expand(line: string): string {
  let spaces = 0;
  let at = 0;
  for (; line[at] === " " || line[at] === "\t"; at += 1) spaces += line[at] === " " ? 1 : 4 - spaces % 4;
  return " ".repeat(spaces) + line.slice(at);
}

function indentOf(line: string): number {
  let at = 0;
  while (line[at] === " ") at += 1;
  return at;
}

function fenceOf(line: string): string | undefined {
  const fence = /^ {0,3}(`{3,}|~{3,})/.exec(line)?.[1];
  return fence && !(fence[0] === "`" && line.trimStart().slice(fence.length).includes("`")) ? fence : undefined;
}

function closes(line: string, fence: string): boolean {
  const mark = line.trim();
  return indentOf(line) < 4 && mark.length >= fence.length && runAt(mark, 0) === mark.length && mark[0] === fence[0];
}

function headingText(text: string): string {
  const trimmed = text.trim();
  let end = trimmed.length;
  while (trimmed[end - 1] === "#") end -= 1;
  return end === 0 || /\s/.test(trimmed[end - 1]!) ? trimmed.slice(0, end).trimEnd() : trimmed;
}

function isRule(line: string): boolean {
  const marks = line.replace(/\s/g, "");
  return indentOf(line) < 4 && marks.length >= 3 && "-*_".includes(marks[0]!) && runAt(marks, 0) === marks.length;
}

function isQuote(line: string): boolean {
  return /^ {0,3}>/.test(line);
}

function itemOf(line: string): Item | undefined {
  // A longer number, such as a year, is how a sentence starts.
  const marker = /^( {0,3})(?:[-+*]|(\d{1,3})[.)])(?=\s|$)/.exec(line);
  if (!marker) return undefined;
  const rest = expand(line.slice(marker[0].length));
  const space = blank(rest) || indentOf(rest) > 4 ? 1 : indentOf(rest);
  const offset = marker[0].length + space;
  return {
    child: Math.min(offset, marker[1]!.length + 2), first: rest.slice(space),
    number: marker[2] === undefined ? undefined : Number(marker[2]), offset,
  };
}

// interrupts says that a list starts right below a line of text.
function interrupts(line: string): boolean {
  const item = itemOf(line);
  return item !== undefined && !blank(item.first) && (item.number ?? 1) === 1;
}

function startsBlock(line: string): boolean {
  return fenceOf(line) !== undefined || /^ {0,3}#{1,6}(?: |\t|$)/.test(line) || isRule(line) || isQuote(line) || itemOf(line) !== undefined;
}

// alignsOf reads the line below a table's heading, as a class for each column.
function alignsOf(line: string | undefined): string[] | undefined {
  if (!line?.includes("-")) return undefined;
  const aligns: string[] = [];
  for (const cell of cellsOf(line)) {
    if (!/^:?-+:?$/.test(cell)) return undefined;
    aligns.push(!cell.endsWith(":") ? "" : cell.startsWith(":") ? "t-center" : "t-right");
  }
  return aligns;
}

function cellsOf(line: string): string[] {
  const cells: string[] = [];
  let cell = "";
  const row = line.trim();
  for (let at = row.startsWith("|") ? 1 : 0; at < row.length; at += 1) {
    if (row[at] === "\\" && at + 1 < row.length) {
      cell += row[at + 1] === "|" ? "|" : row.slice(at, at + 2);
      at += 1;
    } else if (row[at] === "|") {
      cells.push(cell.trim());
      cell = "";
    } else cell += row[at];
  }
  return blank(cell) ? cells : [...cells, cell.trim()];
}
