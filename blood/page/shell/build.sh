#!/bin/bash
# Puts the page's files in a folder.   page/shell/build.sh BLOOD FOLDER   (from blood/)
# Browsers keep the files named `kept-`: see app/keep. The others have an address that never changes, so
# browsers ask for them each time.
# A third word, `menus`, builds the page with every menu item, only to compare menus.
set -euo pipefail
blood=$1 out=$2 kind=${3:-app}
mkdir -p "$out"
"$blood" build "page.shell.$kind" --opt z --lto full --emit cdylib --target wasm32-unknown-unknown -o "$out/kept-page.wasm"
cp page/shell/index.html assets/service-worker.js assets/IBM-Plex-Mono-LICENSE.txt assets/manifest.webmanifest \
  assets/icon.svg assets/icon-192.png assets/icon-512.png assets/apple-touch-icon.png "$out"
for file in js/theme.js js/start.js js/page.js assets/page.css assets/theme-bloodhound.css assets/terminal.css \
  assets/IBMPlexMono-Regular.woff2 assets/IBMPlexMono-Bold.woff2; do
  cp "$file" "$out/kept-${file##*/}"
done
bash page/bloodterm/files.sh "$out"
