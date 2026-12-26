#!/usr/bin/env bash
# Gets Herdr 0.9.5 and Herdr Core 0.1.23 for a target, each checked against the checksum below.
#
#     scripts/release/herdrs.sh TARGET NEW_FOLDER
#
# They are then NEW_FOLDER/herdr and NEW_FOLDER/herdr-core-0.1.23/herdr-core. Herdr Core publishes its
# builds and checksums in a release manifest, not on GitHub; these are from the one of 0.1.23.
set -euo pipefail
target=$1
case "$target" in
linux_amd64)
	system=linux-x86_64
	herdr_sum=14d9e8bc8b4a9e0118d77c32266f76d461f09b40342eb23752960bd89f59929d
	core_sum=c2779a183d8dae5183e08a3492b7fcb24e95d5da26386428365a884a9c02066d
	;;
linux_arm64)
	system=linux-aarch64
	herdr_sum=17d7536f2da50859523680ef279dffcac8e4a235f4e46fe8da6c2ec44141897c
	core_sum=7ea2d4a3ed1d5b8b93331f72666aabf6e219dc73c1791a84ab4ff4a6ef93483d
	;;
darwin_amd64)
	system=macos-x86_64
	herdr_sum=5fb0a908ec7f6745e3e245738b06bfad56c46391c391ab3c0955fbead01f1369
	core_sum=e0fb56a1ed6209bfff082ad78344e2b5847fbe3122db55df355d5bbb4c2a8e33
	;;
darwin_arm64)
	system=macos-aarch64
	herdr_sum=fb77c2232a05a8035421382c894392f4174e4e38a18e48af3dd0290157c3a7e2
	core_sum=42627cb9328d181b80aaa82f64e4f404fd7df12f9f8c723269d7208d5ea76d09
	;;
*)
	echo "unknown target $target" >&2
	exit 1
	;;
esac
mkdir "$2"
folder=$(cd "$2" && pwd)
get() { # address checksum file
	curl --fail --silent --show-error --location --proto '=https' --output "$3" "$1"
	printf '%s  %s\n' "$2" "$3" | shasum -a 256 -c -
}
get "https://github.com/herdrdev/herdr/releases/download/v0.9.5/herdr-$system" "$herdr_sum" "$folder/download"
install -m 0755 "$folder/download" "$folder/herdr"
get "https://releases.herdr.dev/core/0.1.23/herdr-core-$system.tar.gz" "$core_sum" "$folder/herdr-core.tar.gz"
mkdir "$folder/herdr-core-0.1.23"
tar -xzf "$folder/herdr-core.tar.gz" -C "$folder/herdr-core-0.1.23" herdr-core
test "$("$folder/herdr" --version)" = "herdr 0.9.5"
test "$("$folder/herdr-core-0.1.23/herdr-core" --version)" = "hc 0.1.23"
