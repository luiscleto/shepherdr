#!/usr/bin/env bash
# Builds one target and packs it.
#
#     BLOOD=... PAGE=... scripts/release/package.sh TARGET TAG COMMIT NEW_FOLDER
#
# TARGET is linux_amd64, linux_arm64, darwin_arm64 or darwin_amd64, TAG is like bloodhound-v1.2.3, and PAGE is
# a finished page of blood/app/page.sh. NEW_FOLDER/out then has the archive and its checksum.
set -euo pipefail
target=$1 tag=$2 commit=$3 folder=$4
cd "$(dirname "$0")/../.."
[[ "$tag" =~ ^bloodhound-v[0-9]+\.[0-9]+\.[0-9]+$ && "$commit" =~ ^[0-9a-f]{40}$ ]]
# The program says that it comes from this commit, so it has to.
[[ "$(git rev-parse HEAD)" == "$commit" && -z "$(git status --porcelain --untracked-files=all)" ]]

case "$target" in
linux_amd64) options=(--target x86_64-unknown-linux-musl) ;;
linux_arm64) options=(--target aarch64-unknown-linux-musl) ;;
darwin_arm64) options=(--target aarch64-apple-darwin) ;;
# Blood 0.0.23 can't build this one without --lto.
darwin_amd64) options=(--target x86_64-apple-darwin --lto full) ;;
*)
	echo "unknown target $target" >&2
	exit 1
	;;
esac
mkdir "$folder"
folder=$(cd "$folder" && pwd)
mkdir "$folder/out"
record="shepherdr-build tag=$tag commit=$commit modified=false target=$target compiler=$("$BLOOD" --version)"
# musl has known faults in iconv and regcomp, which vulnerabilities.py accepts because nothing here
# calls them. So the linker has to say what it took. Blood uses the newest clang-NN on PATH, and
# BLOOD_CC would change more than the linking.
if [[ "$target" == linux_* ]]; then
	clang=$(compgen -c clang- | grep -E '^clang-[0-9]+$' | sort -t - -k 2 -n | tail -1) || clang=clang
	mkdir "$folder/first"
	cat >"$folder/first/$clang" <<-EOF
		#!/bin/sh
		case " \$* " in *" -static "*) set -- "\$@" "-Wl,-Map=$folder/link.map" ;; esac
		exec "$(command -v "$clang")" "\$@"
	EOF
	chmod +x "$folder/first/$clang"
	PATH="$folder/first:$PATH"
fi
# Without BLOOD_CPU it would need a processor of the last ten years or so.
BLOOD_CPU=generic RELEASE=$tag BUILD=$record blood/app/build.sh "$folder/build" --release "${options[@]}"
grep -aqF "$record" "$folder/build/shepherdr"
if [[ "$target" == linux_* ]]; then
	grep -qE 'libc\.a[(:]getaddrinfo\.l?o' "$folder/link.map"
	if grep -E 'libc\.a[(:](iconv|regcomp)\.l?o' "$folder/link.map"; then
		echo "musl's iconv or regcomp is in the program; see vulnerabilities.py" >&2
		exit 1
	fi
fi

name="bloodhound_${tag#bloodhound-v}_$target"
mkdir "$folder/$name"
cp "$folder/build/shepherdr" blood/README.md blood/CHANGELOG.md LICENSE "$folder/$name/"
# The licences of what is compiled in: Blood, and musl on Linux. The page brings those of the font
# and of bloodterm.
{
	echo "This program contains Blood, https://github.com/anomalyco/blood:"
	for file in LICENSE THIRD-PARTY-NOTICES.md UNICODE-LICENSE.txt; do
		printf '\n'
		cat "$(dirname "$BLOOD")/$file"
	done
	if [[ "$target" == linux_* ]]; then
		printf '\nIt also contains musl, https://musl.libc.org:\n\n'
		cat "${MUSL_LICENSE:-/usr/share/doc/musl-dev/copyright}"
	fi
} >"$folder/$name/THIRD-PARTY-NOTICES.txt"
COPYFILE_DISABLE=1 tar -czf "$folder/out/$name.tar.gz" -C "$folder" "$name"
cd "$folder/out"
shasum -a 256 "$name.tar.gz" >"$name.tar.gz.sha256"
