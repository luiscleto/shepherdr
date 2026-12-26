#!/bin/sh
# Prints a line, then draws on the alternate screen and waits.
printf 'before the screen\r\n\033[?1049h\033[2J\033[HOn the alternate screen\033[3;5H\033[1;42mbold on green\033[0m'
while read -r line; do printf '%s\r\n' "$line"; done
