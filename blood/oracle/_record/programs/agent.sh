#!/bin/sh
PATH=$PATH:/usr/bin:/bin
# A stand-in for an agent. It reports what it is told to on its input:
#   status STATE   title TEXT, with \0NNN for a byte
app=$1
stty -echo
[ -n "$2" ] && printf '\033]7501;state=%s:app=%s\007' "$2" "$app"
[ -n "$3" ] && printf '\033]2;%s\007' "$3"
printf 'ready\r\n'
while read -r what text; do
	case $what in
	status) printf '\033]7501;state=%s:app=%s\007' "$text" "$app" ;;
	title) printf '\033]2;%b\007' "$text" ;;
	esac
done
