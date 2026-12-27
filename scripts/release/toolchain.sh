#!/usr/bin/env bash
# Puts the Blood compiler that this project is written for in a new folder, checked against the
# checksum below, and fetches the packages that blood/package.lock names, which it checks itself.
#
#     scripts/release/toolchain.sh NEW_FOLDER        the compiler is NEW_FOLDER/blood
set -euo pipefail
version=0.0.25
folder=$1
# From SHA256SUMS.txt of the release. There is no compiler for Intel Macs.
case "$(uname -s) $(uname -m)" in
"Linux x86_64") system=linux-x86_64 sum=0c5e90877eda2a174500dbe02f37b35b0c5e771a7e60919b3eb42cb517fd7e84 ;;
"Linux aarch64") system=linux-arm64 sum=68a0dd09f4386ee8a39c4120857e015fc94afa1830ca98341bb7a0fb294b2249 ;;
"Darwin arm64") system=macos-arm64 sum=d480f13c805a11a829297fd5dcc9cb0cef71fbcbbacae87725dd3edaabdbe566 ;;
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
