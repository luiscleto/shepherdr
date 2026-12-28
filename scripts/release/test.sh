#!/usr/bin/env bash
# Runs the tests of every package, one package at a time because the checkers need much memory.
#
#     scripts/release/test.sh BLOOD CHECKER [PART/PARTS]
#
# CHECKER is --asan or --tsan. 2/3 runs the second third of the packages, for machines side by side.
set -euo pipefail
blood=$1 checker=$2 part=${3:-1/1}
[[ "$part" =~ ^([1-9])/([1-9])$ ]]
mine=${BASH_REMATCH[1]} parts=${BASH_REMATCH[2]}
((mine <= parts))
# The usual folder on a Mac has too long a name for the sockets that tests make in it.
# Each checker has its own.
if [[ "$OSTYPE" == darwin* ]]; then
	TMPDIR=$HOME/.${checker:2:2}
	mkdir -p "$TMPDIR"
fi
export TMPDIR=${TMPDIR:-${RUNNER_TEMP:?set TMPDIR to a folder on disk}}
cd "$(dirname "$0")/../../blood"
"$blood" check
number=0 failed=()
while read -r package; do
	compgen -G "$package/*.blood" >/dev/null
	grep -q '^test "' "$package"/*.blood || continue
	number=$((number + 1))
	((number % parts == mine % parts)) || continue
	started=$SECONDS
	echo "== $package"
	"$blood" test "$package" "$checker" || failed+=("$package")
	echo "== $package took $((SECONDS - started)) s"
done < <(sed -n 's/^ *"\([^"]*\)"$/\1/p' workspace.blood)
((number > 0))
if ((${#failed[@]})); then
	echo "failed: ${failed[*]}" >&2
	exit 1
fi
