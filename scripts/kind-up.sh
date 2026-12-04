#!/bin/sh
set -eu
umask 077

cluster=eventstorm
export KUBECONFIG="$PWD/.kind/kubeconfig"
mkdir -p .kind

if kind get clusters | grep -Fxq "$cluster"; then
    kind export kubeconfig --name "$cluster" --kubeconfig "$KUBECONFIG"
else
    kind create cluster --name "$cluster" --config deploy/kind/cluster.yaml --kubeconfig "$KUBECONFIG" --wait 180s
fi

kubectl apply -f deploy/kind/namespaces.yaml
encoded_password=$(kubectl -n eventstorm-data get secret eventstorm-postgres     --ignore-not-found -o 'jsonpath={.data.POSTGRES_PASSWORD}')
if [ -z "$encoded_password" ]; then
    password=$(od -An -N24 -tx1 /dev/urandom | tr -d ' \n')
    [ "${#password}" -eq 48 ]
    printf '%s' "$password" | kubectl -n eventstorm-data create secret generic eventstorm-postgres         --from-file=POSTGRES_PASSWORD=/dev/stdin
else
    password=$(printf '%s' "$encoded_password" | base64 -d)
fi
case "$password" in
    ''|*[!0123456789abcdef]*)
        printf 'Expected the generated hexadecimal password in eventstorm-data/eventstorm-postgres\n' >&2
        exit 1 ;;
esac

for namespace in eventstorm-fleet eventstorm-processing; do
    if [ -z "$(kubectl -n "$namespace" get secret eventstorm-postgres --ignore-not-found -o name)" ]; then
        printf '%s' "postgres://eventstorm:$password@postgres.eventstorm-data.svc.cluster.local:5432/eventstorm?sslmode=disable" |
            kubectl -n "$namespace" create secret generic eventstorm-postgres --from-file=DATABASE_URL=/dev/stdin
    fi
done
unset password encoded_password

tag="kind-$(date +%s)-$$"
for app in fleet-api vehicle-simulator mqtt-ingestor telemetry-processor migrate fleet-web; do
    image="eventstorm-$app:$tag"
    dockerfile="deploy/docker/$app.Dockerfile"
    if [ "$app" = fleet-web ]; then dockerfile=apps/fleet-web/Dockerfile; fi
    docker build --provenance=false --sbom=false -t "$image" -f "$dockerfile" .
    kind load docker-image "$image" --name "$cluster"
done

helm upgrade --install eventstorm deploy/helm/eventstorm     --namespace eventstorm-fleet --set-string "appImageTag=$tag" "$@"     --wait --wait-for-jobs --timeout 8m
