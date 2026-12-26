#!/bin/sh
# Prints so many numbered lines, then repeats what is typed.
i=1
while [ "$i" -le "$1" ]; do
	printf 'line %03d \033[3%dmcolour\033[0m\r\n' "$i" $((i % 8))
	i=$((i + 1))
done
while read -r line; do printf '%s\r\n' "$line"; done
