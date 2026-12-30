#!/usr/bin/env bash
# Puts the Blood compiler that this project is written for in a new folder, checked against the
# checksum below, and fetches the packages that blood/package.lock names, which it checks itself.
#
#     scripts/release/toolchain.sh NEW_FOLDER        the compiler is NEW_FOLDER/blood
set -euo pipefail
version=0.0.28
folder=$1
# From SHA256SUMS.txt of the release. There is no compiler for Intel Macs.
case "$(uname -s) $(uname -m)" in
"Linux x86_64") system=linux-x86_64 sum=6722f48ec0407017595c0539682077132385607710f1657e3766884a6483365b ;;
"Linux aarch64") system=linux-arm64 sum=657610f36a2c0b04148a651f2f1308f58ef304e11f2991a4b7e0ad2207db1bce ;;
"Darwin arm64") system=macos-arm64 sum=67037f4b13d6e8eacfd9f320dac2a02f9f6fe393263bed06d02ba281db2d9ee1 ;;
*)
	echo "there is no Blood $version for $(uname -s) $(uname -m)" >&2
	exit 1
	;;
esac
mkdir "$folder"
folder=$(cd "$folder" && pwd)
archive="$folder/blood-$version-$system.tar.gz"
curl --fail --silent --show-error --location --proto '=https' --output "$archive" \
	"https://github.com/anomalyco/blood/releases/download/v$version/${archive##*/}"
printf '%s  %s\n' "$sum" "$archive" | shasum -a 256 -c -
tar -xzf "$archive" -C "$folder"
[[ "$("$folder/blood" --version)" == "blood $version "* ]]
cd "$(dirname "$0")/../../blood"
"$folder/blood" pkg fetch
