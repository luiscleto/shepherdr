#!/usr/bin/env bash
# Puts the Blood compiler that this project is written for in a new folder, checked against the
# checksum below, and fetches the packages that blood/package.lock names, which it checks itself.
#
#     scripts/release/toolchain.sh NEW_FOLDER        the compiler is NEW_FOLDER/blood
set -euo pipefail
version=0.0.30
folder=$1
# From SHA256SUMS.txt of the release. There is no compiler for Intel Macs.
case "$(uname -s) $(uname -m)" in
"Linux x86_64") system=linux-x86_64 sum=634709a5df3dcea0b6922ad6d48c426cfe92987f1457c4a13e678ab4915cf1ab ;;
"Linux aarch64") system=linux-arm64 sum=db755c912a1de54152ba1cb7bebcc0cf7266356416df4f29e650df3bae96a387 ;;
"Darwin arm64") system=macos-arm64 sum=302e8fa1c7cdf15822870f8c4577eb7fd1f4796f06beedba6f545f2ac55007ed ;;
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
