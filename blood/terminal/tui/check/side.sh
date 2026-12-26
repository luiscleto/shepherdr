#!/usr/bin/env bash
# Compares today's Shepherdr with the Blood one.
#   side.sh SHEPHERDR BLOOD_PROGRAM HERDR HERDR_CORE PORT TESTS
# TESTS is a pattern for the names in scenes_side_test.go, such as Ends. Run it
# under env -i, with TMPDIR on disk (its path has to be short), and with go, sh
# and a few plain tools in the folder SIDE_TOOLS and on PATH.
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
root=$(cd "$here/../../../.." && pwd)
export SIDE_GO=${1:?} SIDE_BLOOD=${2:?} SIDE_HERDR=${3:?} SIDE_CORE=${4:?} SIDE_PORT=${5:?}
export SIDE_PROGRAMS=$root/blood/oracle/_record/programs
program=$TMPDIR/side-$SIDE_PORT.test
overlay=$TMPDIR/side-$SIDE_PORT.json
{
	printf '{"Replace":{"%s":"%s"' "$root/internal/server/side_scenes_test.go" "$here/_go/scenes_side_test.go"
	printf ',"%s":"%s"}}' "$root/internal/server/side_world_test.go" "$here/_go/world_side_test.go"
} >"$overlay"
cd "$root"
[ -n "${SIDE_BUILT:-}" ] || go test -vet=off -overlay "$overlay" -c -o "$program" ./internal/server
exec "${SIDE_BUILT:-$program}" -test.v -test.run "^TestSide(${6:?})\$"
