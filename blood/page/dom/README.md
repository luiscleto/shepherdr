# page.dom: the line to the browser

The page's logic is WebAssembly and can't touch the browser. It writes commands as bytes, `js/page.js` carries them out, and what happens in the browser comes back as bytes.

- `out.blood` has every command, `tree.blood` builds a page from them, and `report.blood` and `news.blood` read what comes back. Anything malformed reads as nothing.
- **There is no command that takes HTML.** Text is set as text, and elements, attributes and styles come from fixed lists.
- **The numbers are the interface.** Commands, tags, attributes, styles and events are numbered by their place in a list, once here and once in `js/page.js`. Add to both, at the same place.
