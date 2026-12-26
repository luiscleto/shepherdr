#!/bin/sh
# Builds everything that the page needs: page.sh NEW_FOLDER. BLOOD names the compiler when it isn't
# `blood`.
set -eu
blood=${BLOOD:-blood}
mkdir "$1"
out=$(cd "$1" && pwd)
cd "$(dirname "$0")/.."
exec bash page/shell/build.sh "$blood" "$out"
