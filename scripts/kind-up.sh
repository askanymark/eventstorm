#!/bin/sh
set -eu
umask 077

cluster=${EVENTSTORM_KIND_CLUSTER:-eventstorm}
export KUBECONFIG="${EVENTSTORM_KIND_KUBECONFIG:-$PWD/.kind/kubeconfig}"
mkdir -p "$(dirname "$KUBECONFIG")"

if kind get clusters | grep -Fxq "$cluster"; then
    kind export kubeconfig --name "$cluster" --kubeconfig "$KUBECONFIG"
else
    kind create cluster --name "$cluster" --config deploy/kind/cluster.yaml --kubeconfig "$KUBECONFIG" --wait 180s
fi

kubectl apply -f deploy/kind/namespaces.yaml
sh scripts/bootstrap-postgres.sh

tag="kind-$(date +%s)-$$"
for app in fleet-api vehicle-simulator mqtt-ingestor telemetry-processor migrate fleet-web; do
    image="eventstorm-$app:$tag"
    dockerfile="deploy/docker/$app.Dockerfile"
    if [ "$app" = fleet-web ]; then dockerfile=apps/fleet-web/Dockerfile; fi
    docker build --provenance=false --sbom=false -t "$image" -f "$dockerfile" .
    kind load docker-image "$image" --name "$cluster"
done

helm upgrade --install eventstorm deploy/helm/eventstorm     --namespace eventstorm-fleet --set-string "appImageTag=$tag" "$@"     --wait --wait-for-jobs --timeout 8m
