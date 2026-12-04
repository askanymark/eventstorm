#!/bin/sh
set -eu
if [ -f .env ]; then
    exit 0
fi
password=$(od -An -N24 -tx1 /dev/urandom | tr -d ' \n')
[ "${#password}" -eq 48 ]
umask 077
set -C
printf 'POSTGRES_PASSWORD=%s\n' "$password" > .env
