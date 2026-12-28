#!/usr/bin/env bash
# Ends what earlier steps left running on this machine of GitHub's, so that the next one finds it as
# good as fresh. Says what it was: a check should have ended it itself.
#
#     scripts/release/leftovers.sh
#
# That is every process that has the job's folders in its command line, and everything below it,
# except this script and what started it. On a person's own machine that could be their editor, so it
# only runs on GitHub's.
set -euo pipefail
if [[ "${GITHUB_ACTIONS:-}" != true ]]; then
	echo "leftovers.sh ends programs, so it only runs on a machine of GitHub's" >&2
	exit 1
fi
work=$(cd "$(dirname "$0")/../.." && pwd)
left() {
	ps -axww -o pid= -o ppid= -o args= | awk -v me=$$ -v temp="${RUNNER_TEMP:?}/" -v work="$work/" -v asan="$HOME/.as/" -v tsan="$HOME/.ts/" '
		{
			pid = $1; parent[pid] = $2
			sub(/^ *[0-9]+ +[0-9]+ /, ""); line[pid] = $0
		}
		END {
			for (pid = parent[me]; pid > 1; pid = parent[pid]) above[pid]
			for (pid in line) {
				found = 0
				for (at = pid; at > 1 && at != me && !(at in above); at = parent[at])
					if (index(line[at], temp) || index(line[at], work) || index(line[at], asan) || index(line[at], tsan)) found = 1
				# What this script itself runs ends at `me`.
				if (found && at != me) print pid, substr(line[pid], 1, 200)
			}
		}'
}
for _ in 1 2 3; do
	found=$(left)
	[[ -n "$found" ]] || exit 0
	echo "still running, so this ends it:"
	echo "$found"
	# The second time to all of them, because without its parent a child may not look like ours any more.
	for signal in TERM KILL; do
		while read -r pid _; do kill "-$signal" "$pid" 2>/dev/null || true; done <<<"$found"
		sleep 1
	done
done
echo "it can't be ended" >&2
exit 1
