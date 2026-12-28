#!/usr/bin/env bash
# Puts together what the tries left behind, for somebody who can't look at the machine: every log and
# picture below a folder, and on a Mac the system's reports of crashes.
#
#     scripts/release/logs.sh FOLDER NEW_FOLDER PART...
#
# The PARTs are the folders in FOLDER to look through.
set -euo pipefail
mkdir "$2"
from=$(cd "$1" && pwd) to=$(cd "$2" && pwd)
cd "$from"
for part in "${@:3}"; do
	[[ -d "$part" ]] || continue
	# Sockets, pipes and programs aren't for reading.
	find "$part" -type f \( -name '*.log' -o -name '*.txt' -o -name '*.json' -o -name '*.png' -o -name log \) -size -4096k -print0 |
		tar --null -T - -cf - | tar -xf - -C "$to"
done
for reports in "$HOME/Library/Logs/DiagnosticReports" /Library/Logs/DiagnosticReports; do
	[[ -d "$reports" ]] || continue
	mkdir -p "$to/crashes"
	find "$reports" -type f \( -name 'shepherdr*' -o -name 'herdr*' -o -name 'Safari*' -o -name 'safaridriver*' \) -exec cp {} "$to/crashes/" \;
done
{
	uname -a
	if command -v sw_vers >/dev/null; then sw_vers; fi
	ulimit -a
} >"$to/machine.txt"
