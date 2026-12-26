// Makes the SVG beside each .mmd file here, in the colours of theme.css.
//
//     node docs/bloodhound/diagrams/draw.mjs FOLDER_OF_PELE
//
// Pele (https://pele.run) is the npm package `pele`, unpacked anywhere outside the repository. The
// diagrams here were made with 1.13.0.
import { readdirSync, readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";

const { render } = await import(pathToFileURL(resolve(process.argv[2], "dist/pele.js")).href);
const here = import.meta.dirname;
const theme = readFileSync(`${here}/theme.css`, "utf8").replace(/\/\*[^]*?\*\/\s*/g, "");

for (const file of readdirSync(here).filter((name) => name.endsWith(".mmd"))) {
  const name = file.slice(0, -4);
  const { svg, width, height } = render(readFileSync(`${here}/${file}`, "utf8"), { idPrefix: name, fontFamily: "Helvetica, Arial, sans-serif", padding: 24, responsive: false });
  // A picture on a web page has no colour behind it, so each brings its own.
  const paper = `<rect width="100%" height="100%" rx="8" fill="var(--paper)"/>`;
  writeFileSync(`${here}/${name}.svg`, svg.replace(/<svg[^>]*>/, (start) => `${start}<style>${theme}</style>`).replace(/<\/desc>/, (end) => end + paper) + "\n");
  console.log(`${name}.svg ${Math.round(width)}x${Math.round(height)}`);
}
