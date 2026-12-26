#!/bin/sh
PATH=$PATH:/usr/bin:/bin
# Takes every byte, control characters too, and shows nothing back.
stty raw -echo
printf 'ready\r\n'
exec cat >/dev/null
