#!/usr/bin/env bash
# Checks an archive of package.sh on the kind of machine that it is for, and unpacks it.
#
#     scripts/release/unpack.sh TARGET TAG COMMIT FOLDER NEW_FOLDER
#
# FOLDER has the archive and its checksum. The program is then NEW_FOLDER/<name>/shepherdr.
set -euo pipefail
target=$1 tag=$2 commit=$3 from=$4 to=$5
name="bloodhound_${tag#bloodhound-v}_$target"
(cd "$from" && shasum -a 256 -c "$name.tar.gz.sha256")
mkdir "$to"
tar -xzf "$from/$name.tar.gz" -C "$to"
# One folder with exactly these five files, and no links.
[[ "$(cd "$to" && find . | LC_ALL=C sort | tr '\n' ' ')" == ". ./$name ./$name/CHANGELOG.md ./$name/LICENSE ./$name/README.md ./$name/THIRD-PARTY-NOTICES.txt ./$name/shepherdr " ]]
[[ "$(find "$to" -type f | wc -l | tr -d ' ')" == 5 ]]
program="$to/$name/shepherdr"
[[ -x "$program" ]]
[[ "$("$program" --version)" == "shepherdr $tag" ]]
grep -aqF "shepherdr-build tag=$tag commit=$commit modified=false target=$target compiler=blood 0.0.23 " "$program"
# It needs nothing that isn't on every such system.
case "$target" in
linux_*) file "$program" | grep -F "statically linked" ;;
darwin_*)
	otool -L "$program" | tail -n +2 | grep -vF /usr/lib/libSystem.B.dylib && exit 1
	codesign --verify "$program"
	;;
esac
