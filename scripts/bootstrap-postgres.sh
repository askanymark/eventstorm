#!/bin/sh
set -eu
umask 077

context=${1:-}
kube() {
    if [ -n "$context" ]; then
        kubectl --context "$context" "$@"
    else
        kubectl "$@"
    fi
}

encoded_password=$(kube -n eventstorm-data get secret eventstorm-postgres \
    --ignore-not-found -o 'jsonpath={.data.POSTGRES_PASSWORD}')
if [ -z "$encoded_password" ]; then
    password=$(od -An -N24 -tx1 /dev/urandom | tr -d ' \n')
    [ "${#password}" -eq 48 ]
    printf '%s' "$password" | kube -n eventstorm-data create secret generic eventstorm-postgres \
        --from-file=POSTGRES_PASSWORD=/dev/stdin
else
    password=$(printf '%s' "$encoded_password" | base64 -d)
fi
case "$password" in
    ''|*[!0123456789abcdef]*)
        printf 'Expected the generated hexadecimal password in eventstorm-data/eventstorm-postgres\n' >&2
        exit 1 ;;
esac

for namespace in eventstorm-fleet eventstorm-processing; do
    if [ -z "$(kube -n "$namespace" get secret eventstorm-postgres --ignore-not-found -o name)" ]; then
        printf '%s' "postgres://eventstorm:$password@postgres.eventstorm-data.svc.cluster.local:5432/eventstorm?sslmode=disable" |
            kube -n "$namespace" create secret generic eventstorm-postgres --from-file=DATABASE_URL=/dev/stdin
    fi
done
unset password encoded_password
