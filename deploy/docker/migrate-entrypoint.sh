#!/bin/sh
set -eu
# Init containers run on both database clients so either can start independently.
until nc -z -w 2 postgres.eventstorm-data.svc.cluster.local 5432; do
    sleep 2
done
exec migrate -path /migrations -database "$DATABASE_URL" "$@"
