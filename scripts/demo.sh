#!/bin/sh
set -eu
fleet_url=${FLEET_URL:-http://127.0.0.1:${FLEET_PORT:-18080}}
simulator_url=${SIMULATOR_URL:-http://127.0.0.1:${SIMULATOR_PORT:-18081}}
vehicle=${VEHICLE_ID:-vehicle-01}
destination=${DESTINATION_JSON:-'{"latitude":51.5089,"longitude":-0.1278}'}

curl -fsS --max-time 5 "$fleet_url/readyz" >/dev/null
curl -fsS --max-time 5 "$simulator_url/readyz" >/dev/null
registration=$(curl -sS --max-time 5 -o /dev/null -w '%{http_code}' -H 'Content-Type: application/json' \
    -d "$(jq -cn --arg id "$vehicle" '{id:$id}')" "$fleet_url/vehicles")
case "$registration" in
    201|409) ;;
    *) printf 'Vehicle registration returned HTTP %s\n' "$registration" >&2; exit 1 ;;
esac
delivery=$(curl -fsS --max-time 5 -H 'Content-Type: application/json' \
    -d "$(jq -cn --argjson destination "$destination" '{destination:$destination}')" "$fleet_url/deliveries")
id=$(printf '%s\n' "$delivery" | jq -er .id)
printf 'Delivery %s\n' "$id"
curl -fsS --max-time 5 -H 'Content-Type: application/json' \
    -d "$(jq -cn --arg vehicle "$vehicle" '{vehicle_id:$vehicle}')" "$fleet_url/deliveries/$id/assignments"

previous=
for attempt in $(seq 1 60); do
    delivery=$(curl -fsS --max-time 5 "$fleet_url/deliveries/$id")
    state=$(printf '%s\n' "$delivery" | jq -er .state)
    if [ "$state" != "$previous" ]; then printf '%s\n' "$state"; fi
    if [ "$state" = COMPLETED ]; then printf '%s\n' "$delivery" | jq .; exit 0; fi
    if [ "$state" = PENDING ]; then printf '%s\n' "$delivery" | jq . >&2; exit 1; fi
    previous=$state
    sleep 1
done
printf 'Timed out waiting for delivery %s\n' "$id" >&2
exit 1
