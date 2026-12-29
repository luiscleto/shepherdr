#!/usr/bin/env bash
# Builds one target and packs it.
#
#     BLOOD=... PAGE=... scripts/release/package.sh TARGET TAG COMMIT NEW_FOLDER
#
# TARGET is linux_amd64, linux_arm64, darwin_arm64 or darwin_amd64, TAG is like bloodhound-v1.2.3, and PAGE is
# a finished page of blood/app/page.sh, made with the brotli command. NEW_FOLDER/out then has the archive and
# its checksum.
set -euo pipefail
target=$1 tag=$2 commit=$3 folder=$4
cd "$(dirname "$0")/../.."
[[ "$tag" =~ ^bloodhound-v[0-9]+\.[0-9]+\.[0-9]+$ && "$commit" =~ ^[0-9a-f]{40}$ ]]
# The program says that it comes from this commit, so it has to.
[[ "$(git rev-parse HEAD)" == "$commit" && -z "$(git status --porcelain --untracked-files=all)" ]]
# Every target serves the same Brotli forms: those of the page.
[[ -s "$PAGE/kept-page.wasm.br" ]] || {
	echo "the page in $PAGE was built without the brotli command" >&2
	exit 1
}

case "$target" in
linux_amd64) options=(--target x86_64-unknown-linux-gnu) ;;
linux_arm64) options=(--target aarch64-unknown-linux-gnu) ;;
darwin_arm64) options=(--target aarch64-apple-darwin) ;;
# Blood 0.0.23 couldn't build this one without --lto. Since 0.0.25 it can, but that hasn't run on a Mac yet.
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
# Without BLOOD_CPU it would need a processor of the last ten years or so, and without BLOOD_NO_RELR
# a Linux with glibc 2.36 instead of 2.34.
BLOOD_CPU=generic BLOOD_NO_RELR=1 RELEASE=$tag BUILD=$record blood/app/build.sh "$folder/build" --release "${options[@]}"
grep -aqF "$record" "$folder/build/shepherdr"

name="bloodhound_${tag#bloodhound-v}_$target"
mkdir "$folder/$name"
cp "$folder/build/shepherdr" blood/README.md blood/CHANGELOG.md LICENSE "$folder/$name/"
# The licences of what is compiled in. The page brings those of the font and of bloodterm.
{
	echo "This program contains Blood, https://github.com/anomalyco/blood:"
	for file in LICENSE THIRD-PARTY-NOTICES.md UNICODE-LICENSE.txt; do
		printf '\n'
		cat "$(dirname "$BLOOD")/$file"
	done
} >"$folder/$name/THIRD-PARTY-NOTICES.txt"
COPYFILE_DISABLE=1 tar -czf "$folder/out/$name.tar.gz" -C "$folder" "$name"
cd "$folder/out"
shasum -a 256 "$name.tar.gz" >"$name.tar.gz.sha256"
