#!/usr/bin/env bash
# Records samples from today's Shepherdr. See README.md.
#   record.sh rules|messages|passkeys|xterm|tickets [output folder]
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
root=$(cd "$here/../.." && pwd)
part=${1:?which part: rules, messages, passkeys, xterm or tickets}
export ORACLE_OUT=${2:-$here}
mkdir -p "$ORACLE_OUT"
ORACLE_OUT=$(cd "$ORACLE_OUT" && pwd)
work=${TMPDIR:?set TMPDIR to a folder on disk}
# The first port. A part uses up to six from here on.
export ORACLE_PORT=${ORACLE_PORT:-13140}

# Lays the files under _record/go over the module for one go command, so the
# recorders can reach unexported rules and the source stays as it is. Those for
# tickets make up the processes of the machine, so no other part has them.
layers=(go)
[ "$part" != tickets ] || layers+=(tickets)
overlay=$work/oracle-overlay-$part.json
{
	echo '{"Replace":{'
	comma=
	for layer in "${layers[@]}"; do
		while IFS= read -r file; do
			printf '%s"%s":"%s"\n' "$comma" "$root/${file#"$here/_record/$layer/"}" "$file"
			comma=,
		done < <(find "$here/_record/$layer" -name '*.go' | sort)
	done
	echo '}}'
} >"$overlay"

cd "$root"
case $part in
rules)
	go test -vet=off -overlay "$overlay" -count=1 -run '^TestRecord' ./internal/tickets ./internal/notifications ./internal/uploads ./internal/shares ./internal/server
	;;
messages)
	core=$(command -v herdr-core) || { echo "herdr-core isn't on PATH" >&2; exit 2; }
	mkdir -p "$ORACLE_OUT/messages"
	go build -o "$work/shepherdr" .
	go build -overlay "$overlay" -o "$work/oracle-messages" ./internal/oracle/messages
	# Each scene has its own Herdr Core, Shepherdr and port. One scene runs at a
	# time, or as many as ORACLE_JOBS says.
	port=$ORACLE_PORT failed=0 running=0
	for scene in ${ORACLE_SCENES:-home home-lost home-app-closed terminal terminal-refusals signed-in}; do
		ORACLE_SCENE=$scene ORACLE_PORT=$port "$work/oracle-messages" "$ORACLE_OUT/messages" "$work/shepherdr" "$core" "${HERDR_APP:-none}" "$here/_record/programs" >"$work/oracle-$scene.log" 2>&1 &
		port=$((port + 1)) running=$((running + 1))
		if [ "$running" -ge "${ORACLE_JOBS:-1}" ]; then
			wait -n || failed=1
			running=$((running - 1))
		fi
	done
	while [ "$running" -gt 0 ]; do
		wait -n || failed=1
		running=$((running - 1))
	done
	tail -n 3 "$work"/oracle-*.log
	[ "$failed" = 0 ] || exit 1
	# The Home messages must follow from the recorded Herdr Core replies.
	[ -n "${ORACLE_SCENES:-}" ] || go test -vet=off -overlay "$overlay" -count=1 -v -run '^TestCheckMessages$' ./internal/herdr
	;;
xterm)
	core=$(command -v herdr-core) || { echo "herdr-core isn't on PATH" >&2; exit 2; }
	mkdir -p "$ORACLE_OUT/xterm" "$ORACLE_OUT/messages"
	go build -o "$work/shepherdr" .
	go build -overlay "$overlay" -o "$work/oracle-messages" ./internal/oracle/messages
	CHROMIUM=${CHROMIUM:-/usr/lib/chromium/chromium} ORACLE_SCENE=xterm "$work/oracle-messages" "$ORACLE_OUT" "$work/shepherdr" "$core" none "$here/_record/programs"
	;;
passkeys)
	mkdir -p "$ORACLE_OUT/passkeys"
	go build -o "$work/shepherdr" .
	go build -overlay "$overlay" -o "$work/oracle-passkeys" ./internal/oracle/passkeys
	"$work/oracle-passkeys" "$ORACLE_OUT/passkeys/browser.tsv" "$work/shepherdr" "${CHROMIUM:-/usr/lib/chromium/chromium}"
	go test -vet=off -overlay "$overlay" -count=1 -v -run '^TestRecordPasskeys$|^TestCheckPasskeys$' ./internal/access
	;;
tickets)
	go test -vet=off -overlay "$overlay" -count=1 -run '^TestRecordHistories$|^TestRecordCommands' ./internal/server ./internal/tickets
	;;
*)
	echo "unknown part $part" >&2
	exit 2
	;;
esac
