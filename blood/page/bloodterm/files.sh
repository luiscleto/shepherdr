#!/bin/bash
# Puts bloodterm's own files and the view in a page's folder.   page/bloodterm/files.sh FOLDER
# BLOODTERM names the release's file. Otherwise it is downloaded once and kept in the cache folder.
# The files' names start with `kept-bloodterm-`, and the program has them at /kept/HASH/bloodterm/,
# because two are named like files of the page.
set -euo pipefail
version=0.3.3
sum=94ddd7e0d1201bfcddb09ab4ed4ee6c0d7c8c08b7b324f501c373d50ea7309c2
here=$(cd "${0%/*}" && pwd) out=$1
file=${BLOODTERM:-${XDG_CACHE_HOME:-$HOME/.cache}/bloodterm-$version.tgz}
check() { echo "$sum  $1" | $(command -v sha256sum || echo shasum -a 256) -c - >/dev/null; }    # a Mac has only the second
if [ ! -e "$file" ]; then
  mkdir -p "${file%/*}"
  # Other builds may download it at the same time.
  part=$file.$$.part
  curl -sSfL --max-time 60 -o "$part" "https://github.com/luiscleto/bloodterm/releases/download/v$version/bloodterm-$version.tgz"
  check "$part"
  mv "$part" "$file"
fi
check "$file"
# Left out: its fonts, because the page has one, its own themes, and what is for TypeScript.
for name in terminal.js terminal.css core.js dom.js find.js findbar.js gpu.js layout.js links.js mouse.js options.js overlay.js \
  pictures.js pinch.js preload.js program.js reader.js rows.js select.js theme.js touch.js trail.js typing.js bloodterm.wasm; do
  tar -xzOf "$file" "package/web/$name" > "$out/kept-bloodterm-$name"
done
tar -xzOf "$file" package/LICENSE package/NOTICE.md > "$out/kept-bloodterm-LICENSE.txt"
cp "$here/view.js" "$out/kept-bloodterm-view.js"
