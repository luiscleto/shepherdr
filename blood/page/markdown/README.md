# page.markdown

Shows the small part of Markdown that today's page shows, from text nobody has checked. HTML, pictures and addresses that aren't web addresses stay as they are written.

```blood
let blocks = page.markdown.read(text)                       // paragraphs, lists, tables, …
if known.want(blocks) {                                     // addresses the browser hasn't judged yet
    d.out.read_links(known.wanted.view_of())                // it answers with the report `Links`
}
let host = page.markdown.draw(mut d, blocks, known, ACT)    // a `div.t-md`, not in the page yet
```

- `Addresses` keeps what the browser made of each address. One per page is enough. When `Links` comes, `known.learn(asked, answers)`, and draw again what had unknown addresses. The browser answers before it shows anything.
- A link is a `span` with `role=link` and `tabindex=0`, and has no address in the page. A press on it, or Enter, reaches whoever handles `ACT`, with the address in `of`. Show the address and ask before opening it.
- `draw` makes new elements each time. Keep the host while the text stays the same.
- The styles are the `.t-md` ones.

What holds for any text: reading takes time in proportion to its length, lists and quotes nest at most 6 deep, at most 16 emphasis marks are open at once, and an address has at most 2,048 characters.

`check/samples.tsv` is what today's page makes of 400 texts; `check/record.mjs` records it. A larger recording can be compared with `MARKDOWN_SAMPLES=FOLDER`.
