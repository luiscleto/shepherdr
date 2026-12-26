#!/usr/bin/env bash
# Puts the Blood compiler that this project is written for in a new folder, checked against the
# checksum below, and fetches the packages that blood/package.lock names, which it checks itself.
#
#     scripts/release/toolchain.sh NEW_FOLDER        the compiler is NEW_FOLDER/blood
set -euo pipefail
version=0.0.23
folder=$1
# From SHA256SUMS.txt of the release. There is no compiler for Intel Macs.
case "$(uname -s) $(uname -m)" in
"Linux x86_64") system=linux-x86_64 sum=22bc7b4896607dfc0d69dab91db54416b94367b81646e77d12054f682866ec9a ;;
"Linux aarch64") system=linux-arm64 sum=d91624e00ac7560d213b17b6e0e44bd147710971a15a4fbd6985bf6efb506d7e ;;
"Darwin arm64") system=macos-arm64 sum=f211878a859e2c230a952092a10b07979783afc18d68ab321f4ea927c3e34355 ;;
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
