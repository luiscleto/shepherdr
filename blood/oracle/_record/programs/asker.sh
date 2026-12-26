#!/bin/sh
PATH=$PATH:/usr/bin:/bin
# Writes each of its arguments (with \0NNN for a byte) after a key, and shows as
# hex all the bytes that come back within a moment.
stty raw -echo
printf 'ready\r\n'
number=0
for question; do
	stty raw -echo min 1 time 0
	head -c 1 >/dev/null
	stty raw -echo min 0 time 4
	printf '\033[H\033[2J%b' "$question"
	number=$((number + 1))
	answer=$(od -An -v -tx1 -w200)
	printf '\033\\\033[m\r\ngot %s:%s.\r\n' "$number" "$answer"
done
stty raw -echo min 1 time 0
exec cat >/dev/null
