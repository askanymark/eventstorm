# Local development

## Run binaries on the host

From the repository root, start the dependencies and apply the schema.

```sh
make dev-env
docker compose --project-directory . --env-file .env -f deploy/compose/compose.yaml up -d postgres mosquitto
make migrate-up
```

Then run the fleet API in one terminal.

```sh
. ./.env
DATABASE_URL="postgres://eventstorm:${POSTGRES_PASSWORD}@127.0.0.1:${POSTGRES_PORT:-15432}/eventstorm?sslmode=disable" \
MQTT_URL="tcp://127.0.0.1:${MQTT_PORT:-11883}" HTTP_ADDR=127.0.0.1:18080 \
go run ./apps/fleet-api/cmd
```

In a second terminal, run the simulator.

```sh
MQTT_URL="tcp://127.0.0.1:${MQTT_PORT:-11883}" HTTP_ADDR=127.0.0.1:18081 \
go run ./apps/vehicle-simulator/cmd
```

Use `make demo` from a third terminal. Reuse the same exported host port overrides for dependency commands and clients.

## Diagnose a stalled delivery

1. Check both `/readyz` endpoints. Fleet readiness requires a PostgreSQL connection and an MQTT subscription. Simulator readiness requires its MQTT command subscription.
2. Read `GET /deliveries/{deliveryId}`. Use `assignment.command_id` to correlate the API state with simulator logs. `publication_status` records broker acknowledgement. `execution_status` records vehicle execution.
3. If publication remains pending, check the fleet logs for outbox retry errors. After the broker recovers, commands still within their deadline are eligible for publication.
4. If a command is published but its execution remains unconfirmed past the deadline, inspect simulator logs and broker session health. Keep the outstanding assignment reserved until the outcome can be determined. Milestone 1 has no operator endpoint to cancel or resolve an ambiguous assignment.

For a dirty or failed migration, inspect the migration service output before starting the API. Run individual rollback steps only on a disposable database. The initial down migration drops fleet tables. Local test migrations run against a dedicated Testcontainers database.
