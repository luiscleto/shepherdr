#!/usr/bin/env bash
# Puts the Blood compiler that this project is written for in a new folder, checked against the
# checksum below, and fetches the packages that blood/package.lock names, which it checks itself.
#
#     scripts/release/toolchain.sh NEW_FOLDER        the compiler is NEW_FOLDER/blood
set -euo pipefail
version=0.0.26
folder=$1
# From SHA256SUMS.txt of the release. There is no compiler for Intel Macs.
case "$(uname -s) $(uname -m)" in
"Linux x86_64") system=linux-x86_64 sum=48d8559540831112ae35d5699db990eec5176566eee8e3ac29505fd34e62c1e6 ;;
"Linux aarch64") system=linux-arm64 sum=5dfb7513c951b806aa32caf6c2bfedefd07e509571634624f5f27062ad219870 ;;
"Darwin arm64") system=macos-arm64 sum=d057a989731a975d68da322a5cee546b72dff5a0553ae9a7df0bf3cdbe2bf028 ;;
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
