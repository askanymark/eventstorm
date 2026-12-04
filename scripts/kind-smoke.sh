#!/bin/sh
set -eu
export KUBECONFIG="$PWD/.kind/kubeconfig"

fleet_port=${KIND_FLEET_PORT:-28080}
vehicle_port=${KIND_SIMULATOR_PORT:-28081}
fleet_url="http://127.0.0.1:$fleet_port"
vehicle_url="http://127.0.0.1:$vehicle_port"
work=$(mktemp -d)
fleet_forward=
vehicle_forward=
cleanup() {
    for pid in "$vehicle_forward" "$fleet_forward"; do
        if [ -n "$pid" ]; then
            kill "$pid" 2>/dev/null || :
            wait "$pid" 2>/dev/null || :
        fi
    done
    rm -rf "$work"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

wait_ready() {
    endpoint=$1
    port_log=$2
    forward_pid=$3
    for _ in $(seq 1 30); do
        kill -0 "$forward_pid" 2>/dev/null || break
        if grep -q "Forwarding from 127.0.0.1:" "$port_log" &&
            curl -fsS --max-time 2 "$endpoint/readyz" >/dev/null 2>&1; then return 0; fi
        sleep 1
    done
    cat "$port_log" >&2
    return 1
}

query() {
    kubectl --request-timeout=5s -n eventstorm-data exec postgres-0 -- psql -U eventstorm -d eventstorm -XAt -c "$1"
}

latest_event() {
    query "SELECT payload->>'event_id' FROM telemetry.latest_vehicle_position
           WHERE vehicle_id='$1' AND (payload->>'timestamp')::timestamptz >= '$2'::timestamptz"
}

kubectl -n eventstorm-fleet port-forward --address 127.0.0.1 svc/fleet-api "$fleet_port:8080" >"$work/fleet" 2>&1 &
fleet_forward=$!
wait_ready "$fleet_url" "$work/fleet" "$fleet_forward"

for vehicle in vehicle-simulator-0 vehicle-simulator-1; do
    kubectl -n eventstorm-devices wait --for=condition=Ready --timeout=90s "pod/$vehicle"
    kubectl -n eventstorm-devices port-forward --address 127.0.0.1 "pod/$vehicle" "$vehicle_port:8081" >"$work/vehicle" 2>&1 &
    vehicle_forward=$!
    wait_ready "$vehicle_url" "$work/vehicle" "$vehicle_forward"
    FLEET_URL="$fleet_url" SIMULATOR_URL="$vehicle_url" VEHICLE_ID="$vehicle" sh scripts/demo.sh
    kill "$vehicle_forward"
    wait "$vehicle_forward" 2>/dev/null || :
    vehicle_forward=
    [ -n "$(latest_event "$vehicle" "-infinity")" ]
done

vehicle=vehicle-simulator-0
previous_uid=$(kubectl -n eventstorm-devices get pod "$vehicle" -o 'jsonpath={.metadata.uid}')
kubectl -n eventstorm-devices delete pod "$vehicle" --wait=false
for _ in $(seq 1 90); do
    uid=$(kubectl -n eventstorm-devices get pod "$vehicle" --ignore-not-found -o 'jsonpath={.metadata.uid}')
    if [ -n "$uid" ] && [ "$uid" != "$previous_uid" ]; then break; fi
    sleep 1
done
[ -n "$uid" ] && [ "$uid" != "$previous_uid" ]
kubectl -n eventstorm-devices wait --for=condition=Ready --timeout=90s "pod/$vehicle"
replacement_ready_at=$(query "SELECT clock_timestamp()")
for _ in $(seq 1 30); do
    event=$(latest_event "$vehicle" "$replacement_ready_at")
    if [ -n "$event" ]; then break; fi
    sleep 1
done
if [ -z "$event" ]; then
    printf 'Replacement %s did not publish new telemetry.\n' "$vehicle" >&2
    exit 1
fi
printf 'Verified two deliveries, streaming telemetry, and stable identity after replacing %s.\n' "$vehicle"

if [ -n "$(kubectl -n eventstorm-devices get networkpolicy eventstorm-isolate --ignore-not-found -o name)" ]; then
    postgres_ip=$(kubectl -n eventstorm-data get pod postgres-0 -o 'jsonpath={.status.podIP}')
    kubectl -n eventstorm-fleet exec deploy/fleet-api -c fleet-api -- nc -z -w 3 "$postgres_ip" 5432
    kubectl -n eventstorm-devices exec "$vehicle" -c vehicle-simulator -- sh -ec '
        command -v nc >/dev/null
        if nc -z -w 3 "$1" 5432; then
            printf "Simulator reached PostgreSQL despite the network policy.\n" >&2
            exit 1
        fi
    ' sh "$postgres_ip"
    printf 'Verified PostgreSQL access for fleet and isolation from simulator pods.\n'
fi
