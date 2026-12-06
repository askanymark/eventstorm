#!/bin/sh
set -eu
: "${FLEET_API_ORIGIN:?FLEET_API_ORIGIN is required}"
EVENTSTORM_SECURE_CONSOLE=${EVENTSTORM_SECURE_CONSOLE:-false}
case "$EVENTSTORM_SECURE_CONSOLE" in
    true)
        EVENTSTORM_AUTH_CONFIG=/etc/nginx/eventstorm-auth.conf
        EVENTSTORM_IDENTITY_CONFIG=/etc/nginx/eventstorm-identity.conf
        EVENTSTORM_LOGIN_CONFIG=/etc/nginx/eventstorm-login.conf
        ;;
    false)
        EVENTSTORM_AUTH_CONFIG=/dev/null
        EVENTSTORM_IDENTITY_CONFIG=/dev/null
        EVENTSTORM_LOGIN_CONFIG=/dev/null
        ;;
    *) echo "EVENTSTORM_SECURE_CONSOLE must be true or false" >&2; exit 1 ;;
esac
export FLEET_API_ORIGIN EVENTSTORM_SECURE_CONSOLE EVENTSTORM_AUTH_CONFIG EVENTSTORM_IDENTITY_CONFIG EVENTSTORM_LOGIN_CONFIG
envsubst '${FLEET_API_ORIGIN} ${EVENTSTORM_SECURE_CONSOLE} ${EVENTSTORM_AUTH_CONFIG} ${EVENTSTORM_IDENTITY_CONFIG} ${EVENTSTORM_LOGIN_CONFIG}' < /etc/nginx/eventstorm.conf.template > /tmp/eventstorm.conf
exec nginx -c /tmp/eventstorm.conf -g 'daemon off;'
