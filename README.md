# EventStorm

EventStorm is a fleet management and vehicle telemetry platform. The local stack runs the fleet API, vehicle simulator, MQTT ingestor, telemetry processor, and Fleet Operations Console. PostgreSQL owns fleet state and the latest telemetry, Mosquitto handles device communication, and Redpanda retains telemetry and derived events.

## Run locally

Use Docker with Compose v2 or later, Make, curl, and jq. The first run pulls pinned public images and builds the application images.

```sh
make up
make demo
```

Once the applications are ready, the demo registers `vehicle-01`, creates a delivery near its starting point, and assigns it. It prints the state changes and final persisted record. Rerunning the demo creates another delivery.

| Service | Default host address |
| --- | --- |
| Fleet HTTP API | `http://127.0.0.1:18080` |
| Simulator health endpoints | `http://127.0.0.1:18081` |
| Mosquitto | `tcp://127.0.0.1:11883` |
| PostgreSQL | `127.0.0.1:15432` |
| Redpanda Kafka API | `127.0.0.1:19092` |
| MQTT ingestor probes and metrics | `http://127.0.0.1:18082` |
| Telemetry processor probes | `http://127.0.0.1:18083` |
| Fleet Operations Console | `http://127.0.0.1:18084` |

Use `make logs` to follow the application logs and `make down` to stop the stack while retaining its named volumes. Compose applies migrations with a one-shot golang-migrate service before starting the API. `make migrate-up` reapplies any outstanding migrations. The dev password is generated in a local, gitignored `.env`. Keep that file with the PostgreSQL volume it was initialized with.

Export `FLEET_PORT`, `SIMULATOR_PORT`, `MQTT_PORT`, or `POSTGRES_PORT` before running Make to override a host port. Set `VEHICLE_ID`, `START_LATITUDE`, `START_LONGITUDE`, `SPEED_KPH`, `SIMULATION_TIME_SCALE`, or `TELEMETRY_INTERVAL` to configure the simulation. Set `DESTINATION_JSON` for the demo when using a different starting location. `COMMAND_TTL` defaults to 10 minutes.

Open the Fleet Operations Console to register a simulator, create and assign a delivery, and follow its position and command status. The [console runbook](docs/runbooks/fleet-console.md) covers local access, kind, and browser testing.

## Run on Kubernetes

```sh
make kind-up
make kind-smoke
```

The Helm release starts three vehicle pods with stable IDs such as `vehicle-simulator-0`. The smoke test completes deliveries on two vehicles and checks identity after pod replacement. See the [kind runbook](docs/runbooks/kind.md) for tool versions, configuration, and port-forward commands.

## Use the API

| Request | Body or response |
| --- | --- |
| `POST /vehicles` | `{"id":"vehicle-01"}` |
| `POST /deliveries` | `{"destination":{"latitude":51.5089,"longitude":-0.1278}}` |
| `POST /deliveries/{deliveryId}/assignments` | `{"vehicle_id":"vehicle-01"}` |
| `GET /deliveries/{deliveryId}` | Current delivery, latest assignment, broker publication state, and vehicle execution result |
| `GET /healthz`, `GET /readyz` | HTTP process health and dependency readiness |

See the [OpenAPI contract](contracts/openapi.yaml). The simulator publishes position updates to `fleet/vehicles/vehicle-01/telemetry`.

## Architecture

The fleet API creates the assignment and its outbox command in one PostgreSQL transaction. Its worker publishes to MQTT and records broker acknowledgement. The simulator caches each command result by ID, moves toward the delivery coordinates, and sends acceptance and completion. The fleet subscriber commits the result to PostgreSQL before acknowledging the inbound MQTT message. A replay therefore cannot reverse or repeat the corresponding state transition.

The MQTT ingestor forwards telemetry to Redpanda, and the telemetry processor maintains the latest position and emits low and recovered battery events for the fleet API. Malformed telemetry goes to a dead-letter topic. See the [streaming design](docs/architecture/milestone-2.md) for topics, replay semantics, and failure limits.

See the [vertical slice design](docs/architecture/milestone-1.md) and [local runbook](docs/runbooks/local-development.md) for publication status, failure modes, and recovery limits.

## Build and test

Use Go 1.27 and put `$(go env GOPATH)/bin` on your `PATH` for the development tools.

```sh
make tools                 # Installs pinned sqlc and golang-migrate
make test vet generate-check
make integration           # Uses Docker through Testcontainers
make build
make images
```

After changing PostgreSQL migrations or named SQL queries, run `make generate` and commit the generated code. To run the applications directly with Go, see the [local runbook](docs/runbooks/local-development.md).

## Roadmap

1. **Foundation** — REST assignment, PostgreSQL outbox, and an MQTT delivery workflow.
2. **Durable event streaming** — Redpanda, MQTT ingestion, and a telemetry processor with deduplication, offset management, and a dead-letter topic.
3. **Kubernetes** — a working kind and Helm deployment with multiple simulator pods and stable identities.
   - **3.1 Fleet Operations Console** — live map, delivery dispatch, and Server-Sent Events on Compose and kind.
4. **Civo and GitOps** — Terraform, Argo CD, container image publishing, and authenticated frontend ingress with TLS.
5. **Scaling and resilience** — consumer lag autoscaling, browser reconnect and SSE load testing, and measured failure experiments.
6. **Advanced simulation and operations** — optional scenario controls, route playback, and fleet optimisation.

See [the Civo development runbook](docs/runbooks/civo-dev.md) for cloud provisioning, release promotion and console access.
