#!/usr/bin/env bash
# Prepares a fresh machine of GitHub's for the other scripts: runner.sh NEW_FOLDER. The compiler is
# then NEW_FOLDER/blood.
set -euo pipefail
if [[ "$(uname -s)" == Linux ]]; then
	sudo apt-get update
	# Ubuntu 24.04 has Clang 18; libclang-rt has the two memory checkers.
	sudo apt-get install --yes --no-install-recommends clang libclang-rt-18-dev lld musl-dev
fi
exec "$(dirname "$0")/toolchain.sh" "$1"
