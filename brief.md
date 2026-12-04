# EventStorm — Project Brief

## Role

Act as a senior software architect and platform engineer. Bootstrap a new project called **EventStorm**, a Kubernetes-first, distributed fleet management and vehicle telemetry platform.

This is a portfolio project for an experienced Platform Engineer. It should demonstrate credible production engineering practices, distributed systems design, event-driven architecture and cloud-native infrastructure.

Prioritise maintainability, correctness, operational resilience and architectural clarity over feature count.

## Project overview

EventStorm simulates a logistics company operating a fleet of connected vehicles.

Each simulated vehicle runs independently inside a Kubernetes pod, maintains its own internal state, receives commands from a central fleet management application, executes assigned deliveries and continuously publishes telemetry.

The fleet management application contains a substantial business domain and operates independently of the vehicle simulation and telemetry infrastructure.

The system will ultimately be deployed to Civo Kubernetes.

There is no requirement for a frontend or custom dashboard. The system should be operable through APIs, CLI tools, Kubernetes resources and standard observability tooling.

## Architectural principles

- Kubernetes-first, but applications must not be unnecessarily coupled to Kubernetes APIs.
- Event-driven communication between independently deployable components.
- Clear separation between business logic, device simulation and infrastructure.
- Domain-driven design where it provides meaningful value.
- Explicit ownership of data and application state.
- At-least-once message delivery with idempotent processing.
- Infrastructure as Code and GitOps.
- Security and observability by design.
- Avoid premature abstraction and unnecessary microservices.
- No custom Kubernetes operators or CRDs.

## Target technology stack

| Area | Technology |
|---|---|
| Application language | Go |
| Device communication | MQTT |
| MQTT broker | Eclipse Mosquitto initially |
| Event streaming | Redpanda, using Kafka-compatible APIs |
| Persistence | PostgreSQL |
| HTTP API | REST with OpenAPI |
| Containerisation | Docker |
| Local Kubernetes | kind |
| Cloud infrastructure | Civo |
| Infrastructure provisioning | Terraform |
| Kubernetes packaging | Helm |
| GitOps | Argo CD |
| Autoscaling | KEDA |
| Metrics | Prometheus |
| Tracing | OpenTelemetry |
| Logging | Structured JSON using Go slog |
| CI/CD | GitHub Actions |
| Container registry | GHCR |
| Integration testing | Testcontainers |

Use maintained dependencies and pin infrastructure and application dependency versions. Verify compatibility rather than assuming it.

## Target system architecture

The system consists of five independently deployable application components.

### 1. Fleet Management Application

The central business application, implemented initially as a modular monolith.

It owns the authoritative business state and exposes a REST API.

Core business concepts:

- Fleet
- Vehicle
- Driver
- Delivery
- Route
- Assignment

Responsibilities:

- Register and manage vehicles.
- Manage vehicle availability and capabilities.
- Create and manage deliveries.
- Assign deliveries to suitable vehicles.
- Dispatch commands to vehicles.
- Track command acknowledgements and execution results.
- Track delivery progress.
- Enforce business invariants and valid state transitions.
- React to processed telemetry and domain events.
- Handle unavailable vehicles and failed assignments.

Use pragmatic domain-driven design with clear boundaries between domain logic, application use cases, infrastructure adapters and transport.

Business logic must not depend directly on PostgreSQL, MQTT, Kafka or HTTP implementations.

Use a transactional outbox for reliable publication of commands and business events.

### 2. Vehicle Simulator

A standalone Go application representing an individual connected vehicle.

Each vehicle runs in its own Kubernetes pod initially, using a StatefulSet to provide stable identities.

Each vehicle maintains:

- Unique vehicle identity.
- Current geographic position.
- Speed and heading.
- Battery or fuel level.
- Current operational state.
- Active delivery assignment.
- Route and waypoint progress.
- Connectivity status.
- Processed command history.

Implement a vehicle state machine supporting states such as:

- IDLE
- ASSIGNED
- EN_ROUTE
- DELIVERING
- RETURNING
- OFFLINE
- FAULTED

Vehicles receive commands through MQTT and publish telemetry and application-level acknowledgements.

Supported commands should eventually include:

- ASSIGN_DELIVERY
- CANCEL_DELIVERY
- UPDATE_ROUTE
- RETURN_TO_DEPOT
- REQUEST_STATUS
- PAUSE
- RESUME

Vehicles should move along simulated geographic routes rather than publishing entirely random coordinates.

Support configurable simulation speed, telemetry frequency and deterministic random seeds.

Design for future simulation of connectivity failures, delayed messages, mechanical faults and battery depletion.

Do not implement multi-vehicle-per-pod simulation initially, but avoid architectural decisions that would prevent it later.

### 3. MQTT Ingestion Service

A lightweight service responsible for bridging device messages from MQTT into Redpanda.

Responsibilities:

- Subscribe to relevant vehicle topics.
- Validate message envelopes.
- Preserve vehicle identity and event metadata.
- Publish events to appropriate Redpanda topics.
- Partition events by vehicle identity.
- Handle broker connectivity failures.
- Implement backpressure and retry behaviour.
- Expose operational metrics.

Do not put fleet business logic in this service.

MQTT acknowledgement and buffering behaviour must be explicitly designed to avoid silently losing messages during downstream failures.

### 4. Telemetry Processor

An independently scalable event-processing service consuming telemetry from Redpanda.

Responsibilities:

- Validate incoming telemetry.
- Deduplicate events.
- Detect stale and out-of-order events.
- Maintain latest known vehicle telemetry state.
- Detect meaningful anomalies.
- Publish derived events for the fleet management application.
- Handle malformed events through a dead-letter topic.

Example derived events:

- VehicleArrivedAtDestination
- VehicleDeviatedFromRoute
- VehicleBatteryLow
- VehicleExceededSpeedLimit
- VehicleWentOffline

The processor should eventually scale horizontally using KEDA based on Kafka consumer lag.

Use at-least-once processing with idempotent database effects. Do not claim end-to-end exactly-once processing.

### 5. Command Dispatcher

A background application responsible for publishing pending commands from the fleet management application's transactional outbox to MQTT.

Responsibilities:

- Retrieve pending commands safely.
- Publish commands to the appropriate vehicle topic.
- Handle retries and transient broker failures.
- Respect command expiration.
- Support multiple dispatcher instances safely.
- Record publication outcomes.

Distinguish broker acknowledgement from vehicle acknowledgement and successful command execution.

The dispatcher may initially run as a background worker within the fleet management application before being extracted into a separate deployment.

## Communication architecture

The command path is:

Fleet Management → Transactional Outbox → Command Dispatcher → MQTT Broker → Vehicle

The telemetry path is:

Vehicle → MQTT Broker → MQTT Ingestion Service → Redpanda → Telemetry Processor

The business event path is:

Telemetry Processor → Redpanda Domain Events → Fleet Management

The fleet application must not depend on processing every raw GPS update.

Redpanda provides durable event retention, replay, independent consumer groups and partition-based processing. MQTT provides bidirectional device communication.

Keep Redpanda out of the direct vehicle command path initially.

## MQTT topic conventions

Use the following initial topic structure:

```text
fleet/vehicles/{vehicleId}/commands
fleet/vehicles/{vehicleId}/acks
fleet/vehicles/{vehicleId}/telemetry
fleet/vehicles/{vehicleId}/status
```

Use MQTT QoS 1 where appropriate.

Design for duplicate delivery, reconnects, persistent sessions and application-level command acknowledgements.

Do not use retained messages for executable commands.

Plan for per-device authentication and topic-level access control.

## Redpanda topic conventions

```text
telemetry.raw.v1
telemetry.processed.v1
telemetry.dlq.v1
vehicle.events.v1
vehicle.command-results.v1
fleet.events.v1
```

Use vehicle ID as the partition key for vehicle-related events.

Topic partition counts, replication factors and retention policies must be configurable.

Start with a single broker for development. Document the distinction between development and highly available deployment configurations.

## Message contracts

Define versioned JSON message contracts in a shared contracts directory.

Telemetry messages should contain:

- Event ID
- Schema version
- Vehicle ID
- Sequence number
- Event timestamp
- Latitude and longitude
- Speed
- Heading
- Battery or fuel level
- Operational state
- Active assignment ID, where applicable

Commands should contain:

- Command ID
- Schema version
- Vehicle ID
- Command type
- Command payload
- Issued timestamp
- Expiration timestamp
- Correlation ID

Command acknowledgements should contain:

- Command ID
- Vehicle ID
- Execution status
- Timestamp
- Failure reason, where applicable

Define clear semantics for accepted, rejected, executing, completed and failed commands.

Use JSON Schema initially. Avoid introducing a schema registry until there is a demonstrated requirement.

## Repository structure

Bootstrap a monorepo following this general structure:

```text
eventstorm/
├── apps/
│   ├── fleet-api/
│   │   ├── cmd/
│   │   ├── internal/
│   │   │   ├── domain/
│   │   │   ├── application/
│   │   │   ├── infrastructure/
│   │   │   └── transport/
│   │   └── migrations/
│   ├── vehicle-simulator/
│   │   ├── cmd/
│   │   └── internal/
│   │       ├── engine/
│   │       ├── navigation/
│   │       ├── commands/
│   │       └── telemetry/
│   ├── mqtt-ingestor/
│   ├── telemetry-processor/
│   └── command-dispatcher/
├── contracts/
│   ├── commands/
│   ├── telemetry/
│   └── events/
├── deploy/
│   ├── docker/
│   ├── compose/
│   ├── helm/
│   ├── argocd/
│   └── kind/
├── infra/
│   └── terraform/
│       ├── modules/
│       └── environments/
│           └── civo-dev/
├── tests/
│   ├── integration/
│   ├── e2e/
│   ├── resilience/
│   └── benchmarks/
├── scripts/
├── docs/
│   ├── architecture/
│   ├── decisions/
│   └── runbooks/
├── .github/
│   └── workflows/
├── Makefile
├── README.md
├── AGENTS.md
└── .gitignore
```

Evaluate whether a single Go module or multiple modules coordinated through go.work is most appropriate. Prefer the simplest viable approach and document the decision.

Do not generate empty packages or excessive boilerplate solely to match the proposed structure.

## Kubernetes deployment architecture

Plan for the following namespaces:

- eventstorm-fleet
- eventstorm-devices
- eventstorm-streaming
- eventstorm-processing
- eventstorm-data
- eventstorm-observability

Vehicle simulators should initially run as a StatefulSet with one vehicle per pod.

Other stateless application components should run as Deployments.

Include appropriate:

- Resource requests and limits.
- Startup, readiness and liveness probes.
- Graceful shutdown.
- Dedicated service accounts.
- Non-root containers.
- Security contexts.
- NetworkPolicies, where supported by the cluster networking implementation.
- ConfigMaps and secret references.
- Persistent storage where required.

Do not commit credentials or secrets.

The initial Civo deployment should target approximately 10–30 simulated vehicle pods, subject to measured resource requirements.

## Observability requirements

All applications should eventually expose:

- Structured JSON logs.
- Prometheus metrics.
- Health endpoints.
- OpenTelemetry instrumentation.
- Correlation IDs across asynchronous workflows.

Important metrics include:

- Connected vehicles.
- Telemetry ingestion rate.
- Telemetry processing rate.
- Kafka consumer lag.
- Command acknowledgement latency.
- Command execution failures.
- Delivery completion time.
- Duplicate message count.
- Processing error rate.
- MQTT reconnection count.

Do not use vehicle IDs or event IDs as Prometheus metric labels.

Do not build a custom dashboard.

## Development roadmap

### Milestone 1 — Project foundation and working vertical slice

Bootstrap the repository and implement the smallest meaningful end-to-end business workflow:

1. Start PostgreSQL and Mosquitto locally.
2. Start the fleet management application.
3. Start one simulated vehicle.
4. Register the vehicle.
5. Create a delivery through the REST API.
6. Assign the delivery to the vehicle.
7. Publish the assignment command through MQTT.
8. Receive the vehicle's acknowledgement.
9. Simulate movement towards the destination.
10. Receive a delivery completion message.
11. Update the authoritative delivery state.

The fleet application may consume relevant MQTT messages directly during this milestone.

Implement transactional outbox publication, basic command deduplication and valid business state transitions.

### Milestone 2 — Durable event streaming

Introduce Redpanda, the MQTT ingestion service and the telemetry processor.

Move raw telemetry processing out of the fleet management application.

Implement event deduplication, offset management, dead-letter handling and derived business events.

### Milestone 3 — Kubernetes deployment

Deploy the applications to kind using Helm.

Introduce multiple vehicle pods, stable identities, configuration management, health probes and graceful termination.

### Milestone 4 — Civo and GitOps

Provision Civo infrastructure with Terraform.

Configure Argo CD, GitHub Actions, container image publication and environment-specific deployment configuration.

### Milestone 5 — Scaling and resilience

Introduce KEDA autoscaling, telemetry load tests and controlled failure experiments.

Test:

- Vehicle pod termination during delivery.
- MQTT broker outages.
- Duplicate commands.
- Expired commands.
- Out-of-order telemetry.
- PostgreSQL connectivity failures.
- Consumer restarts.
- Kafka backlog recovery.
- Kubernetes node disruption.

Document measured results and architectural trade-offs.

## Immediate implementation instructions

For this initial task, implement **Milestone 1 only**.

Do not attempt to build the entire target architecture in one pass.

Begin by inspecting the repository and existing files. Preserve any existing user work.

Then:

1. Produce a concise implementation plan.
2. Record significant architectural decisions as ADRs.
3. Bootstrap the repository and Go application structure.
4. Define the initial domain model and message contracts.
5. Configure Docker Compose for PostgreSQL and Mosquitto.
6. Implement database migrations.
7. Implement the minimal fleet management REST API.
8. Implement the vehicle simulator and its command-handling state machine.
9. Implement reliable command publication through the transactional outbox.
10. Implement the end-to-end delivery workflow.
11. Add unit and integration tests.
12. Add Dockerfiles, a Makefile and basic CI.
13. Document how to run and test the system locally.
14. Create AGENTS.md containing architectural boundaries, coding conventions and development instructions for future coding agents.

Do not provision paid cloud infrastructure, deploy to Civo or publish container images during this task.

Do not introduce Redpanda, KEDA, Argo CD or complex Kubernetes infrastructure until the first vertical slice is working.

## Acceptance criteria

The initial implementation is complete when:

- The local environment starts using a documented command.
- A simulated vehicle connects to MQTT with a stable identity.
- A delivery can be created and assigned through the REST API.
- The vehicle receives and acknowledges its assignment.
- The vehicle simulates movement and completes the delivery.
- The fleet application persists the correct final delivery state.
- Duplicate commands do not cause duplicate execution.
- Invalid business state transitions are rejected.
- Pending commands survive a fleet application restart.
- Automated tests cover the core business workflow.
- Application images build successfully.
- The README explains the architecture, local development workflow and planned milestones.

## Engineering expectations

- Prefer simple, idiomatic Go.
- Keep domain logic independent of infrastructure.
- Use explicit error handling and context cancellation.
- Avoid unnecessary frameworks and abstraction layers.
- Make configuration external and environment-driven.
- Write meaningful tests rather than targeting arbitrary coverage percentages.
- Document failure modes and delivery guarantees.
- Do not fabricate benchmark results or claim unverified functionality.
- Do not leave placeholder implementations in the critical execution path.
- Make reasonable implementation decisions independently, but document significant assumptions and trade-offs.

At the end of the task, provide a summary of:

- What was implemented.
- How to run the project.
- How to execute the tests.
- Architectural decisions made.
- Known limitations.
- Tests actually executed and their results.
- Recommended next implementation milestone.

The long-term objective is a credible, production-style Kubernetes portfolio project, not a tutorial application or a collection of loosely connected technologies.
