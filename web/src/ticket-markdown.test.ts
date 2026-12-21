import assert from "node:assert/strict";
import test from "node:test";

import { Window } from "happy-dom";

import { renderMarkdown } from "./ticket-markdown.ts";

// The elements a ticket can make. Nothing here loads, runs or takes input.
const allowed = new Set(["BLOCKQUOTE", "CODE", "DIV", "EM", "H3", "H4", "H5", "H6", "HR", "LI", "OL", "P", "PRE", "S", "SPAN", "STRONG", "TABLE", "TBODY", "TD", "TH", "THEAD", "TR", "UL"]);
const windows: Window[] = [];
// A window's own close() frees only a window that a script opened, so each
// rendering would stay in memory until the file ends.
const close = async () => { for (const window of windows.splice(0)) await window.happyDOM.close(); };
test.afterEach(close);
const attributes = new Set(["class", "dir", "role", "start", "tabindex"]);

function render(text: string) {
  const window = new Window({ url: "http://localhost/" });
  windows.push(window);
  const opened: string[] = [];
  // took is the renderer's time on this thread alone, in ms: other work on a
  // busy machine doesn't count, and neither do the checks here.
  const started = process.threadCpuUsage();
  const host = renderMarkdown(window.document as unknown as Document, text, (address) => opened.push(address));
  const { user, system } = process.threadCpuUsage(started);
  const all = [...host.querySelectorAll<HTMLElement>("*")];
  assert.deepEqual(all.filter(({ tagName }) => !allowed.has(tagName)).map(({ tagName }) => tagName), []);
  assert.deepEqual(all.flatMap((node) => node.getAttributeNames()).filter((name) => !attributes.has(name)), []);
  const links = [...host.querySelectorAll<HTMLElement>("[role=link]")];
  return { host, links, opened, text: host.textContent ?? "", took: (user + system) / 1000 };
}

// shape writes what was made as tags around the text.
function shape(text: string): string {
  const write = (node: Node): string => node.nodeType === 3 ? node.textContent ?? ""
    : `<${(node as Element).tagName.toLowerCase()}>${[...node.childNodes].map(write).join("")}</>`;
  return [...render(text).host.childNodes].map(write).join("");
}

function taps(text: string): string[] {
  const { links, opened } = render(text);
  for (const link of links) link.click();
  return opened;
}

test("the subset renders", () => {
  for (const [text, expected] of [
    ["# One #\n###### Six\n#no", "<h3>One</><h6>Six</><p>#no</>"],
    ["**bold** *it* _it_ ~~gone~~ ***both*** `a*b*`", "<p><strong>bold</> <em>it</> <em>it</> <s>gone</> <em><strong>both</></>".replace("<em><strong>both</></>", "<strong><em>both</></>") + " <code>a*b*</></>"],
    ["snake_case_name 2 * 3 * 4 **open \\*kept\\*", "<p>snake_case_name 2 * 3 * 4 **open *kept*</>"],
    ["**a *b*** **c *d** e*", "<p><strong>a <em>b</></> <strong>c *d</> e*</>"],
    ["one\ntwo\n\nthree", "<p>one\ntwo</><p>three</>"],
    ["- a\n  - b\n    wrapped\n- c\nlazy\n\ntext", "<ul><li><p>a</><ul><li><p>b\nwrapped</></></></><li><p>c\nlazy</></></><p>text</>"],
    ["1. a\n  - b\n2. c\n\n   more", "<ol><li><p>a</><ul><li><p>b</></></></><li><p>c</><p>more</></></>"],
    ["- [ ] todo\n- [x] done\n- [X]\tdone\n- [x]\n- [y] no", "<ul><li><p><span></><span>not done </>todo</></><li><p><span></><span>done </>done</></><li><p><span></><span>done </>done</></><li><p>[x]</></><li><p>[y] no</></></>"],
    ["> a\n> > b\nc", "<blockquote><p>a</><blockquote><p>b</></></><p>c</>"],
    ["```js\n<b>*x*\n\n  y\n```\nz", "<pre><code><b>*x*\n\n  y</></><p>z</>"],
    ["a\n\n\tcode\n\n---\n~~~\nopen", "<p>a</><pre><code>code</></><hr></><pre><code>open</></>"],
    ["| A | B |\n|:-:|--:|\n| `x\\|y` | **2** |\n| short |\nafter", "<div><table><thead><tr><th>A</><th>B</></></><tbody><tr><td><code>x|y</></><td><strong>2</></></><tr><td>short</></></></></><p>after</>"],
    ["In\n2026. It rained\n2026. Again", "<p>In\n2026. It rained\n2026. Again</>"],
  ] as const) assert.equal(shape(text), expected);
  assert.equal(render("7. a\n8. b").host.querySelector("ol")?.getAttribute("start"), "7");
});

test("HTML and images stay text", () => {
  for (const text of [
    "<script>alert(1)</script>", "<img src=x onerror=alert(1)>", "<iframe src=\"//evil.example\"></iframe>", "<style>*{display:none}</style>",
    "<a href=x>y</a>", "<!-- hidden -->", "<svg/onload=alert(1)>", "&lt;b&gt; &#106;", "<details open ontoggle=alert(1)>",
  ]) {
    assert.equal(shape(text), `<p>${text}</>`);
    assert.equal(shape(`| a |\n|---|\n| ${text} |`).includes(text), true);
  }
  assert.equal(shape("![a *cat*](https://evil.example/x.png)"), "<p>a *cat* (https://evil.example/x.png)</>");
  assert.equal(shape("![](data:image/png;base64,AA)"), "<p>data:image/png;base64,AA</>");
  assert.deepEqual(taps("![x](https://evil.example/x.png)"), []);
  const badge = render("[![build](https://img.example/b.svg)](https://ci.example/)");
  assert.deepEqual([badge.text, badge.links.length], ["build (https://img.example/b.svg)", 1]);
});

test("only web addresses can be tapped, and the rest shows as written", () => {
  for (const address of [
    "javascript:alert(1)", "JAVASCRIPT:alert(1)", "JaVaScRiPt:alert(1)", "data:text/html,https://evil.example", "vbscript:x", "file:///etc/passwd",
    "java&#115;cript:alert(1)", "&#106;avascript:alert(1)", "javascript&colon;alert(1)", "java\\script:alert(1)", "<java\tscript:alert(1)>", "\u0001javascript:alert(1)", "< javascript:alert(1)>",
    "ht\ttps://evil.example", "<ht\ttps://evil.example>", "\u0001https://evil.example", "<https://evil.example/a b>", "https://evil.example/\u0000", "blob:https://evil.example/x",
    "//evil.example", "docs/plan.md", "#ticket=1", "mailto:a@b.example", "https://", "https:evil.example", "view-source:https://evil.example",
  ]) {
    const text = `[tap](${address})`;
    const { host, links } = render(text);
    assert.deepEqual([address, links.length, host.querySelectorAll("a, [href], [src]").length], [address, 0, 0]);
    if (!address.includes("\\")) assert.equal(host.textContent, text);
  }
  for (const text of ["javascript:alert(1)", "<javascript:alert(1)>", "xhttps://evil.example", "[a][b]\n\n[b]: javascript:alert(1)"]) assert.deepEqual(taps(text), []);
});

test("a link opens its own address, whatever its text says", () => {
  const swapped = render("[https://good.example](https://evil.example)");
  assert.equal(swapped.links[0]?.textContent, "https://good.example");
  swapped.links[0]!.click();
  assert.deepEqual(swapped.opened, ["https://evil.example/"]);
  for (const [text, expected] of [
    ["See https://a.example/x_(y), then (HTTPS://b.example/z).", ["https://a.example/x_(y)", "https://b.example/z"]],
    ["<https://a.example/> **https://b.example**", ["https://a.example/", "https://b.example/"]],
    ["[a](<https://a.example/(> 'title') [b]( https://b.example/(c) \"t\" )", ["https://a.example/(", "https://b.example/(c)"]],
    ["[a][b]\n\n[b]: https://b.example", ["https://b.example/"]],
    ["[ ](https://evil.example) [\u200b](https://evil.example)", ["https://evil.example/", "https://evil.example/"]],
    ["[https://good.example@evil.example](https://good.example@evil.example/\u202e)", ["https://good.example@evil.example/%E2%80%AE"]],
    ["[[a](https://a.example)](https://b.example)", ["https://b.example/"]],
    ["`https://a.example` ``[a](https://a.example)``", []],
  ] as const) assert.deepEqual(taps(text), expected);
  assert.equal(render("[ ](https://evil.example)").text, "https://evil.example/");
  assert.equal(shape("[**https://good.example**](https://evil.example)"), "<p><span><strong>https://good.example</></></>");
  const { links, opened } = render("https://a.example");
  const window = links[0]!.ownerDocument.defaultView as unknown as typeof globalThis;
  for (const key of ["Enter", "a"]) links[0]!.dispatchEvent(new window.KeyboardEvent("keydown", { key }));
  assert.deepEqual(opened, ["https://a.example/"]);
});

test("each block and link takes the direction of its own text", () => {
  const { host } = render("שלום\n\n- hello [עולם](https://a.example)\n\n> | a |\n> |---|\n> | b |");
  const directed = [...host.querySelectorAll("[dir]")].map((node) => `${node.tagName}:${node.getAttribute("dir")}`);
  assert.deepEqual(directed, ["P:auto", "UL:auto", "P:auto", "SPAN:auto", "BLOCKQUOTE:auto", "TH:auto", "TD:auto"]);
});

// Each hostile shape costs about as much for each character at its full size as
// at a quarter of it, however fast the machine. A renderer that reads the text
// again for each part of it costs four times as much for each character, and an
// exponential one far more.
test("hostile nesting and length stay small and quick", async () => {
  const many = 10_000;
  const depth = (root: Element): number => {
    let deepest = 0;
    for (const leaf of root.querySelectorAll("*")) {
      let level = 0;
      for (let node: Element | null = leaf; node && node !== root; node = node.parentElement) level += 1;
      deepest = Math.max(deepest, level);
    }
    return deepest;
  };
  const shapes: Record<string, (size: number) => string> = {
    backslashes: (size) => "\\".repeat(size), brackets: (size) => "[".repeat(size) + "](".repeat(size), bold: (size) => "**a ".repeat(size) + "b**".repeat(size),
    code: (size) => "`a` ".repeat(size), columns: (size) => `${"|a".repeat(size)}\n${"|-".repeat(size)}\n${"|\n".repeat(size)}`,
    emphasis: (size) => "*a _b ".repeat(size) + "c_ d*".repeat(size), fences: (size) => "```\n".repeat(size), images: (size) => "![".repeat(size) + "](x)".repeat(size),
    items: (size) => "- a\n".repeat(size), line: (size) => "x".repeat(size * 20), links: (size) => "[a](https://a.example/".repeat(size),
    list: (size) => "- ".repeat(size) + "a", numbers: (size) => "1. ".repeat(size) + "a", opens: (size) => "[](".repeat(size),
    quote: (size) => ">".repeat(size) + "a", quoteList: (size) => "> - ".repeat(size) + "a", spaces: (size) => `#${" ".repeat(size)}#${" ".repeat(size)}x`,
    stars: (size) => "*".repeat(size), strike: (size) => "~~a ".repeat(size),
    steps: (size) => Array.from({ length: size / 25 }, (_, index) => `${" ".repeat(index * 2)}- a`).join("\n"),
    ticks: (size) => Array.from({ length: size * 3 / 100 }, (_, index) => "`".repeat(index + 1)).join("a"),
    title: (size) => "[a](https://a.example \"".repeat(size / 10), urls: (size) => "https://".repeat(size),
  };
  for (const [name, shape] of Object.entries(shapes)) {
    const small = shape(many / 4);
    let quarter = Infinity;
    for (let tries = 0; tries < 3; tries += 1) {
      quarter = Math.min(quarter, render(small).took);
      await close();
    }
    // A pause for garbage can come in any one rendering, so a full one that
    // seems slow is tried once more. Short ones are hard to time: 20 ms is spare.
    const text = shape(many);
    const most = 2.5 * quarter * text.length / small.length + 20;
    let { host, took } = render(text);
    if (took > most) {
      await close();
      ({ host, took } = render(text));
    }
    assert.equal(took <= most, true, `${name} took ${took} ms, at most ${most} ms`);
    assert.equal(host.querySelectorAll("*").length <= many * 4 + 50, true, `${name} made too much`);
    if (!["columns", "items", "fences", "links"].includes(name)) assert.equal(depth(host) < 60, true, `${name} is too deep`);
    await close();
  }
  assert.equal(render(">".repeat(many) + "a").text.length > many - 20, true);
});

// A browser lays out cells past a table's columns, and empty headings and
// quotes, far more slowly than their count suggests, so a ticket can't make them at all.
test("a row has at most its heading's cells, and empty headings and quotes make nothing", () => {
  const { host } = render(`|a|b|\n|-|-|\n${"|".repeat(50)}\n|x|y|z|w|`);
  assert.deepEqual([...host.querySelectorAll("tr")].map((row) => row.children.length), [2, 2, 2]);
  assert.equal(render("#\n".repeat(4000) + "##  #\n###\t\n# x").host.querySelectorAll("*").length, 1);
  assert.equal(render(">\n\n".repeat(200)).host.querySelectorAll("blockquote").length, 0);
  assert.equal(render(">>>>>>\n\n".repeat(100) + "> #\n").host.querySelectorAll("blockquote").length, 0);
  assert.equal(render(">> a\n\n> b").host.querySelectorAll("blockquote").length, 3);
});

// Every "](" once read the address after it again, up to its longest length:
// hundreds of checks for each character of link-like text.
test("link-like text is read a few times, whatever its length", () => {
  const window = new Window({ url: "http://localhost/" });
  windows.push(window);
  const test = RegExp.prototype.test;
  let checks = 0;
  RegExp.prototype.test = function (this: RegExp, value: string) {
    checks += 1;
    return test.call(this, value);
  };
  const perCharacter: number[] = [];
  try {
    const opens = "[](".repeat(2730);
    for (const text of [opens, `[${opens}](https://a.example)`, `${opens}${")".repeat(2730)}`]) {
      checks = 0;
      renderMarkdown(window.document as unknown as Document, text, () => {});
      perCharacter.push(Math.ceil(checks / text.length));
    }
  } finally {
    RegExp.prototype.test = test;
  }
  assert.deepEqual(perCharacter.map((count) => count <= 4), [true, true, true], `checks for each character: ${perCharacter}`);
});

test("a task's box is a picture with its state in words, not a control", () => {
  const { host, opened } = render("- [x] done\n- [ ] open\n  - [x] inner\n- [ ] > quoted");
  const boxes = [...host.querySelectorAll<HTMLElement>(".t-box")];
  assert.deepEqual(boxes.map((box) => box.className), ["t-box t-done", "t-box", "t-box t-done", "t-box"]);
  const words = [...host.querySelectorAll<HTMLElement>(".visually-hidden")].map((node) => `${node.dir}:${node.textContent}`);
  assert.deepEqual(words, ["ltr:done ", "ltr:not done ", "ltr:done ", "ltr:not done "]);
  for (const box of boxes) box.click();
  assert.deepEqual([opened.length, host.querySelectorAll("input, [tabindex], [role]").length, boxes.every((box) => box.childNodes.length === 0)], [0, 0, true]);
});
