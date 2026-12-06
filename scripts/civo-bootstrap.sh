#!/bin/sh
set -eu

# The explicit file and context keep bootstrap away from the operator's default cluster.
: "${EVENTSTORM_KUBECONFIG:?Set to the dedicated Civo kubeconfig}"
: "${EVENTSTORM_KUBE_CONTEXT:?Set to its verified Civo context}"
export KUBECONFIG="$EVENTSTORM_KUBECONFIG"
kube() { kubectl --context "$EVENTSTORM_KUBE_CONTEXT" "$@"; }
chart() { helm --kube-context "$EVENTSTORM_KUBE_CONTEXT" "$@"; }

case "${1:-}" in
    platform)
        kube apply -f deploy/kind/namespaces.yaml
        sh scripts/bootstrap-postgres.sh "$EVENTSTORM_KUBE_CONTEXT"
        chart upgrade --install argocd oci://ghcr.io/argoproj/argo-helm/argo-cd \
            --namespace argocd --create-namespace --version 10.17.0 \
            --set server.service.type=ClusterIP --wait
        chart upgrade --install cert-manager oci://quay.io/jetstack/charts/cert-manager \
            --namespace cert-manager --create-namespace --version v1.20.3 \
            --set crds.enabled=true --wait
        chart upgrade --install traefik traefik --repo https://traefik.github.io/charts \
            --namespace traefik --create-namespace --version 43.1.0 \
            -f deploy/gitops/civo-dev/traefik.yaml --wait
        ;;
    application)
        chart template eventstorm deploy/helm/eventstorm \
            -f deploy/gitops/civo-dev/values.yaml -f deploy/gitops/civo-dev/images.yaml >/dev/null
        for namespace in eventstorm-fleet eventstorm-processing eventstorm-streaming eventstorm-devices; do
            kube -n "$namespace" get secret eventstorm-ghcr -o name >/dev/null
        done
        for namespace in eventstorm-data eventstorm-fleet eventstorm-processing; do
            kube -n "$namespace" get secret eventstorm-postgres -o name >/dev/null
        done
        kube -n eventstorm-fleet get secret eventstorm-console-oidc -o name >/dev/null
        kube apply -f deploy/gitops/civo-dev/application.yaml
        ;;
    *)
        echo "Usage: sh scripts/civo-bootstrap.sh platform|application" >&2
        exit 2
        ;;
esac
