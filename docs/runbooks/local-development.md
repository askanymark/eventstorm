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

## Inspect telemetry streaming

With `make up` running, use the bundled Redpanda CLI to inspect the topics, processed telemetry, and consumer lag.

```sh
docker compose --project-directory . --env-file .env -f deploy/compose/compose.yaml exec redpanda \
  rpk topic list -X brokers=127.0.0.1:9092
docker compose --project-directory . --env-file .env -f deploy/compose/compose.yaml exec redpanda \
  rpk topic consume telemetry.processed.v1 --offset start --num 1 -X brokers=127.0.0.1:9092
docker compose --project-directory . --env-file .env -f deploy/compose/compose.yaml exec redpanda \
  rpk group describe eventstorm-telemetry-processor-v1 eventstorm-fleet-vehicle-events-v1 -X brokers=127.0.0.1:9092
curl -fsS http://127.0.0.1:18082/metrics
```

Inspect `telemetry.dlq.v1` for rejected telemetry and compare the processor's committed offsets with the raw topic when troubleshooting a backlog. If PostgreSQL saved the latest position but downstream publication failed, the processor replays the stored outputs from the source offset on restart. Account for possible repeated output records when inspecting a recovery.

Set `KAFKA_PORT`, `INGESTOR_PORT`, and `PROCESSOR_PORT` before running Make to override their host ports. `KAFKA_TOPIC_PARTITIONS`, `KAFKA_TOPIC_REPLICAS`, and `KAFKA_TOPIC_RETENTION_MS` control topic creation. Defaults are six partitions, one replica, and seven days. Bootstrap leaves already-created topics in place. Use Redpanda administration commands for deliberate changes to existing topics. Keep replication at one on the single-broker dev stack.

For binaries run on the host, start Redpanda and bootstrap the topics with Compose.

```sh
make dev-env
docker compose --project-directory . --env-file .env -f deploy/compose/compose.yaml up -d redpanda
docker compose --project-directory . --env-file .env -f deploy/compose/compose.yaml run --rm streaming-topics
```

Run the ingestor with `MQTT_URL=tcp://127.0.0.1:11883` and `KAFKA_BROKERS=127.0.0.1:19092` via `go run ./apps/mqtt-ingestor/cmd`. Run the processor via `go run ./apps/telemetry-processor/cmd` with the same `KAFKA_BROKERS` and the fleet API's `DATABASE_URL`. Supply `KAFKA_BROKERS` to the host fleet API to enable derived-event consumption. Start the ingestor before the host simulator so the persistent MQTT subscription is established.
