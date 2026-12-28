import { createHash } from "node:crypto";
import { copyFile, mkdir, readFile, readdir, rm, writeFile } from "node:fs/promises";
import { join, relative } from "node:path";

import { build } from "esbuild";

await rm("dist", { force: true, recursive: true });
await mkdir("dist", { recursive: true });
await build({ bundle: true, entryPoints: ["src/main.ts"], format: "esm", loader: { ".woff2": "file" }, minify: true, outfile: "dist/app.js" });

for (const name of [
  "index.html",
  "IBM-Plex-Mono-LICENSE.txt",
  "manifest.webmanifest",
  "service-worker.js",
  "icon.svg",
  "icon-192.png",
  "icon-512.png",
  "apple-touch-icon.png",
]) {
  await copyFile(`src/${name}`, `dist/${name}`);
}

// bloodterm's modules and licence. The folder's name changes with the version, so the server lets
// browsers keep them, and an old page never gets new ones (bloodterm-adapter.ts).
const bloodterm = "node_modules/bloodterm";
const { version } = JSON.parse(await readFile(`${bloodterm}/package.json`, "utf8"));
await mkdir(`dist/bloodterm-${version}`);
// Written, not copied: the package marks one of them as executable.
for (const name of ["bloodterm.wasm", "pattern.wasm"]) await writeFile(`dist/bloodterm-${version}/${name}`, await readFile(`${bloodterm}/web/${name}`));
await writeFile(`dist/bloodterm-${version}/LICENSE.txt`, `${await readFile(`${bloodterm}/LICENSE`, "utf8")}\n${await readFile(`${bloodterm}/NOTICE.md`, "utf8")}`);

const files = (await readdir("dist", { recursive: true, withFileTypes: true }))
  .filter((entry) => entry.isFile())
  .map((entry) => relative("dist", join(entry.parentPath, entry.name)))
  .sort();
const manifest = [];
for (const name of files) {
  const digest = createHash("sha256").update(await readFile(`dist/${name}`)).digest("hex");
  manifest.push(`${digest}  ${name}`);
}
await writeFile("dist/manifest.sha256", `${manifest.join("\n")}\n`);
