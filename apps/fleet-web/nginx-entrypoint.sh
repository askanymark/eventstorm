#!/bin/sh
set -eu
: "${FLEET_API_ORIGIN:?FLEET_API_ORIGIN is required}"
export FLEET_API_ORIGIN
envsubst '${FLEET_API_ORIGIN}' < /etc/nginx/eventstorm.conf.template > /tmp/eventstorm.conf
exec nginx -c /tmp/eventstorm.conf -g 'daemon off;'
