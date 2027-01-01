#!/bin/bash
# Puts bloodterm's own files and the view in a page's folder.   page/bloodterm/files.sh FOLDER
# BLOODTERM names the release's file. Otherwise it is downloaded once and kept in the cache folder.
# The files' names start with `kept-bloodterm-`, and the program has them at /kept/HASH/bloodterm/,
# because one is named like a file of the page.
set -euo pipefail
version=0.7.4
sum=3129ec029af798da7ad0b3d45e63100df8abf228326bda34bc107dcc83546ca6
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
# Left out: its fonts, because the page has one, its own themes, and what this page never asks for.
# Only a search with a regular expression asks for pattern.wasm.
for name in terminal.js terminal.css preload.js bloodterm.wasm pattern.wasm; do
  tar -xzOf "$file" "package/web/$name" > "$out/kept-bloodterm-$name"
done
tar -xzOf "$file" package/LICENSE package/NOTICE.md > "$out/kept-bloodterm-LICENSE.txt"
cp "$here/view.js" "$out/kept-bloodterm-view.js"
