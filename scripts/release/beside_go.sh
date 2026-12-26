#!/usr/bin/env bash
# Compares a packed Shepherdr with the released Go version on this machine, beside a real Herdr TUI
# and Herdr Core: Home, terminals, files, who shares, folders, faults and many open files. These are
# the checks of docs/bloodhound/on-a-mac.md that need no person.
#
#     scripts/release/beside_go.sh TARGET PROGRAM TOOLS NEW_FOLDER
#
# TOOLS is what herdrs.sh makes. NEW_FOLDER's path must be short,
# because sockets go below it. It uses the 18 ports from 18800, or PORT, on. About a minute and a half.
# Everything runs in folders of its own, without this environment's variables.
set -euo pipefail
target=$1 program=$2 tools=$3 port=${PORT:-18800}
version=0.10.3
case "$target" in
linux_amd64) sum=ec5d62f4de4dd92633e7c6b8132552a9d47f411802fdceb3058ff1f9ce5fd4e4 ;;
linux_arm64) sum=0e9db71fb5aadb98e4a2803fb32ab6ad73af871ec0895faf35aed74df9418dde ;;
darwin_arm64) sum=9e39a66efd0c6c0b05685219e410b100ac0a3a5b3bd1b9516b0d0c95d42a370d ;;
darwin_amd64) sum=5f9e93a39df526684af20cfc3ab0f55724e6eac4aa066faffcecef6e87078b82 ;;
*)
	echo "unknown target $target" >&2
	exit 1
	;;
esac
checks=$(cd "$(dirname "$0")/../../blood/app/check" && pwd)
mkdir "$4"
folder=$(cd "$4" && pwd)
name="shepherdr_${version}_$target"
curl --fail --silent --show-error --location --proto '=https' --output "$folder/$name.tar.gz" "https://github.com/luiscleto/shepherdr/releases/download/v$version/$name.tar.gz"
printf '%s  %s\n' "$sum" "$folder/$name.tar.gz" | shasum -a 256 -c -
tar -xzf "$folder/$name.tar.gz" -C "$folder"
go="$folder/$name/shepherdr" core="$tools/herdr-core-0.1.23/herdr-core" herdr="$tools/herdr"

# run NAME TRY FOLDER PORT [ARGUMENT...]: the last arguments go between FOLDER and PORT's place
run() {
	local check=$1 try=$2 place=$3 from=$4 status=0 started=$SECONDS
	local log="$folder/log-$check-$try.txt"
	case "$check" in
	stops) set -- "$go" "$program" "$place" "$from" ;;
	*) set -- "$go" "$program" "$core" "$place" "$from" "$herdr" ;;
	esac
	env -i PATH="$PATH" HOME="$folder" TMPDIR="$folder" LANG="${LANG:-C.UTF-8}" python3 "$checks/$check.py" "$@" >"$log" 2>&1 || status=$?
	echo "$check: $([[ $status == 0 ]] && echo passed || echo "failed with $status") after $((SECONDS - started)) s"
	return "$status"
}

failed=()
# Two groups, so that a small machine isn't what is measured. After each name comes its first port.
for group in "by_itself:0 joined:2 open_files:4" "joined_tui:0 files:2 shares:4 stops:11"; do
	started=()
	for one in $group; do
		run "${one%:*}" 1 "$folder/${one#*:}" $((port + ${one#*:})) &
		started+=("$one $!")
	done
	for one in "${started[@]}"; do wait "${one#* }" || failed+=("${one%%:*}"); done
	for one in $group; do mv "$folder/${one#*:}" "$folder/kept-${one%:*}"; done
done
# What compares two programs by the clock can fail on a busy machine. Alone it mustn't.
status=0
for check in ${failed[@]+"${failed[@]}"}; do
	echo "== $check failed beside the others, so once more alone. What it said first:"
	grep -A6 -E '^FAIL|Traceback|^failed' "$folder/log-$check-1.txt" | cut -c1-1500 | head -60
	run "$check" 2 "$folder/again" "$port" || {
		status=1
		grep -A6 -E '^FAIL|Traceback|^failed' "$folder/log-$check-2.txt" | cut -c1-1500 | head -60
	}
	mv "$folder/again" "$folder/again-$check"
done
exit "$status"
