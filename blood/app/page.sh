#!/bin/sh
# Builds everything that the page needs: page.sh NEW_FOLDER. BLOOD names the compiler when it isn't
# `blood`. With the `brotli` command, each file also gets a Brotli form beside it. A finished page has
# them already, so whoever builds a program from one doesn't need the command.
set -eu
blood=${BLOOD:-blood}
mkdir "$1"
out=$(cd "$1" && pwd)
cd "$(dirname "$0")/.."
bash page/shell/build.sh "$blood" "$out"
if command -v brotli >/dev/null; then
	for file in "$out"/*; do
		# `app/keep` still changes this one.
		[ "$file" = "$out/index.html" ] || brotli -q 11 -o "$file.br" "$file"
	done
else
	echo "page.sh: there is no brotli command, so the page has gzip only" >&2
fi
