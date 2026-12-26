#!/usr/bin/env bash
# Compares today's Shepherdr with the Blood one on a real, isolated Herdr Core.
#   side.sh BLOOD_PROGRAM [home lost terminals breaks calls silence load
#     hostile churn restart_control two_pages resize_output slow_and_pings long_lines input_at_end signout]
# Run it under env -i, with TMPDIR on disk (its path has to be short) and
# herdr-core and go on PATH.
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
root=$(cd "$here/../../../.." && pwd)
record=$root/blood/oracle/_record
export SIDE_BLOOD=${1:?which Blood program}
shift
export SIDE=${*:-home lost terminals breaks calls silence load hostile churn restart_control two_pages resize_output slow_and_pings long_lines input_at_end signout}
export ORACLE_PORT=${ORACLE_PORT:-13320}
work=${TMPDIR:?set TMPDIR to a folder on disk}
overlay=$work/side-overlay.json
{
	printf '{"Replace":{"%s":"%s"' "$root/internal/oracle/messages/side.go" "$here/_go/side.go"
	printf ',"%s":"%s"' "$root/internal/oracle/messages/more.go" "$here/_go/more.go"
	while IFS= read -r file; do
		printf ',"%s":"%s"\n' "$root/${file#"$record/go/"}" "$file"
	done < <(cd "$record/go" && for file in internal/oracle/*.go internal/oracle/*/*.go; do echo "$record/go/$file"; done)
	echo '}}'
} >"$overlay"
cd "$root"
go build -o "$work/shepherdr" .
go build -overlay "$overlay" -o "$work/side" ./internal/oracle/messages
exec "$work/side" none "$work/shepherdr" "$(command -v herdr-core)" none "$record/programs"
