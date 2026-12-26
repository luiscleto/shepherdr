// Records what today's page makes of many texts, for `markdown_tests.blood`.
//   node page/markdown/check/record.mjs WORK_FOLDER COUNT > page/markdown/check/samples.tsv     (from blood/)
// An address counts as one here when it has a dot, and shows in lower case: only a browser has the
// real rule, and the test uses the same.
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
const [work, count] = process.argv.slice(2), source = new URL("../../../../web/src/", import.meta.url);
mkdirSync(`${work}/terminal`, { recursive: true });
for (const name of ["dom", "ticket-markdown", "terminal/link-sheet"]) {
  writeFileSync(`${work}/${name}.ts`, readFileSync(new URL(`${name}.ts`, source), "utf8").replace(/from "(\..*)"/g, 'from "$1.ts"'));
}
globalThis.URL = class { constructor(s) { if (!s.includes(".")) throw new Error(); this.protocol = "http:"; this.href = s.toLowerCase(); } };
const { renderMarkdown } = await import(`${work}/ticket-markdown.ts`);

class El {
  kids = []; attrs = {}; presses = [];
  constructor(tag) { this.tag = tag; }
  append(...list) { for (const x of list) { if (x instanceof El) x.up = this; this.kids.push(x); } }
  prepend(...list) { for (const x of list) x.up = this; this.kids.unshift(...list); }
  remove() { this.up.kids = this.up.kids.filter((x) => x !== this); }
  setAttribute(name, value) { this.attrs[name] = value; }
  addEventListener(name, call) { this.presses[name] = call; }
  set className(x) { this.attrs.class = x; }
  set dir(x) { this.attrs.dir = x; }
  set tabIndex(x) { this.attrs.tabindex = `${x}`; }
  set textContent(x) { this.kids = x === "" ? [] : [x]; }
  get firstChild() { return this.kids[0]; }
  get firstElementChild() { return this.kids.find((x) => x instanceof El); }
  get tagName() { return this.tag.toUpperCase(); }
}
let pressed;
const shape = (x) => {
  if (!(x instanceof El)) return x;
  pressed = "";
  x.presses.click?.();
  const attrs = Object.entries({ ...x.attrs, ...(pressed && { opens: pressed }) }).sort(([a], [b]) => (a < b ? -1 : 1)).map(([k, v]) => ` ${k}=${v}`);
  return `<${x.tag}${attrs.join("")}>${x.kids.map(shape).join("")}</>`;
};
let state = 7n;
const below = (n) => { state = (state * 1103515245n + 12345n) % 2147483648n; return Number(state / 65536n) % n; };
const pieces = ["a", "b c", " ", "  ", "    ", "\n", "\n", "\n\n", "\t", "*", "**", "***", "_", "__", "~~", "~", "`", "``", "```", "```js\n", "~~~\n", "# ", "### ", "#", "- ", "+ ", "1. ", "2) ", "12. ",
  "1234. ", "- [ ] ", "- [x] ", "[x]", "> ", ">", "---\n", "***\n", "|", " | ", "|-|-|\n", "|:-:|--:|\n", "| a | b |\n", "\\", "\\|", "\\*", "[", "](", ")", "(", "[a](", "![", "!", "<", ">", "https://a.example/x",
  "HTTP://B.example", "https://bad", "<https://a.example/(>", "\"t\"", "'t'", "javascript:alert(1)", "http", "h", "é", "\u00a0", "\u2028", "\ufeff", "\u0301", "\u0903", "\u00bd", "\u2164", "日本", "，", "€", "😀", "\u0000", "\u200b", ".", ",", ":", "x_y", "\r", "\r\n", "&lt;", "<b>"];
const texts = [];
for (let i = 0; i < Number(count); i++) texts.push(Array.from({ length: 1 + below(i % 10 === 0 ? 120 : 24) }, () => pieces[below(pieces.length)]).join(""));
// The longest addresses fill megabytes, so only a large recording has them.
if (texts.length > 5000) for (const n of [2040, 2041, 2042, 2048, 2049, 2050, 2051]) for (const c of ["x", "é", "😀"]) {
  const long = "https://a." + c.repeat(n - 10);
  texts.push(`${long} z`, `<${long}>`, `[a](${long})`, `[a](https://a.example "${c.repeat(n)}")`);
}
const field = (s) => Buffer.from(s, "utf8").toString("latin1").replace(/[^ -[\]-~]/g, (c) => (c === "\\" ? "\\\\" : `\\x${c.charCodeAt(0).toString(16).padStart(2, "0")}`));
console.log("text\tshape");
for (const text of texts) console.log(`${field(text)}\t${field(shape(renderMarkdown({ createElement: (tag) => new El(tag) }, text, (address) => { pressed = address; })))}`);
