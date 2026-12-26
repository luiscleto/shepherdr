#!/usr/bin/env bash
# Compares Home from made-up states of Herdr Core with today's Go.
#   project.sh FUZZ_PROGRAM [COUNT] [SEED]
# Run it under env -i, with TMPDIR on disk and go, cmp and mkdir on PATH.
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
root=$(cd "$here/../../../.." && pwd)
program=${1:?which Blood program}
export SIDE_COUNT=${2:-50000} SIDE_SEED=${3:-1}
export SIDE_CASES=${TMPDIR:?set TMPDIR to a folder on disk}/cases-$SIDE_SEED
mkdir -p "$SIDE_CASES"
printf '{"Replace":{"%s":"%s"}}' "$root/internal/herdr/project_side_test.go" "$here/_go/project_side_test.go" >"$SIDE_CASES/overlay.json"
cd "$root"
go test -vet=off -overlay "$SIDE_CASES/overlay.json" -count=1 -v -run '^TestSideProject$' ./internal/herdr
"$program" cases "$SIDE_CASES/cases" >"$SIDE_CASES/blood"
cmp "$SIDE_CASES/go" "$SIDE_CASES/blood" && echo "all $SIDE_COUNT equal"
