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
linux_*)
	about=$(LC_ALL=C readelf -W -h -l -d -V "$program")
	# Loaded at a random place, with nothing both writable and executable, and what the system fills
	# in at the start read-only from then on.
	grep -q '^ *Type: *DYN' <<<"$about"
	grep -q 'GNU_RELRO' <<<"$about"
	grep -q 'BIND_NOW' <<<"$about"
	grep -q 'GNU_STACK.* RW ' <<<"$about"
	grep -E '^ *LOAD .* RWE ' <<<"$about" && exit 1
	# Only the C library, and none newer than the readme says.
	grep NEEDED <<<"$about" | grep -vE '\[(libc\.so\.6|libm\.so\.6|ld-linux-[a-z0-9-]+\.so\.[12])\]' && exit 1
	grep -F GLIBC_ABI_DT_RELR <<<"$about" && exit 1
	newest=$(grep -oE 'GLIBC_2\.[0-9]+' <<<"$about" | sort -V | tail -1)
	[[ "$(printf '%s\n' "$newest" GLIBC_2.34 | sort -V | tail -1)" == GLIBC_2.34 ]]
	;;
darwin_*)
	otool -L "$program" | tail -n +2 | grep -vF /usr/lib/libSystem.B.dylib && exit 1
	codesign --verify "$program"
	;;
esac
