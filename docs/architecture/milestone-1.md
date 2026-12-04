# Milestone 1 delivery workflow

The original workflow is shown here. See the [Milestone 2 design](milestone-2.md) for the current QoS 1 telemetry path and dedicated streaming services.

```mermaid
sequenceDiagram
    participant Client
    participant Fleet as Fleet API
    participant DB as PostgreSQL
    participant MQTT as Mosquitto
    participant Vehicle as Vehicle simulator
    Client->>Fleet: Register vehicle, create delivery, assign
    Fleet->>DB: Commit assignment and outbox command
    Fleet-->>Client: Assignment and command IDs
    Fleet->>MQTT: Publish assignment command (QoS 1)
    MQTT-->>Fleet: PUBACK
    Fleet->>DB: Record broker publication
    MQTT->>Vehicle: Assignment command
    Vehicle->>MQTT: ACCEPTED (QoS 1)
    MQTT->>Fleet: ACCEPTED
    Fleet->>DB: Commit IN_PROGRESS
    Vehicle->>MQTT: Position telemetry (QoS 0)
    Vehicle->>MQTT: COMPLETED (QoS 1)
    MQTT->>Fleet: COMPLETED
    Fleet->>DB: Commit COMPLETED and release vehicle
    Client->>Fleet: Read delivery
    Fleet-->>Client: COMPLETED
```

## Ownership and transitions

PostgreSQL owns registered vehicles, deliveries, assignments, and outbox records. An active assignment reserves one vehicle and one delivery. Delivery and vehicle locks serialize assignment requests, and partial unique indexes enforce the invariant at the database. A worker claims an outbox row with `FOR UPDATE SKIP LOCKED`, holds that row lock across one bounded publish attempt, and commits publication or the next retry time. A process crash rolls back the claim. The next process may publish the same command ID again.

The simulator owns its position, route progress, in-memory assignment, and command history. It moves in a straight line approximately measured in kilometres, with a configurable simulation time scale. Telemetry is advisory and has no bearing on the fleet transition logic. The simulator publishes `ACCEPTED` when it reserves the assignment and `COMPLETED` after reaching the destination. It emits `REJECTED` for an expired command or while busy. The result contract also supports `EXECUTING` and `FAILED` for future device behavior.

A matching `ACCEPTED` or `EXECUTING` advances an assigned delivery to `IN_PROGRESS`. A matching terminal result may arrive first. `COMPLETED` closes the assignment and finishes the delivery. `REJECTED` before acceptance or `FAILED` closes the assignment and returns the delivery to `PENDING`. Results for old, closed, or mismatched assignments cannot change delivery state.

## Delivery guarantees and limits

- Command and result topics use non-retained QoS 1. Persistent MQTT sessions use stable client IDs. The development fleet API has one subscriber and each vehicle ID belongs to one simulator process. Mosquitto persistence uses a named volume with periodic snapshots.
- A broker PUBACK records `PUBLISHED`. Vehicle acceptance, execution, and completion are recorded separately. A database failure after PUBACK may prevent the fleet from recording publication, even if a vehicle result arrives later. In that case, the recorded vehicle result is the evidence of execution.
- A simulator replays its latest result for a duplicate command ID without starting movement again. Its cache and unpublished results live in memory. A simulator restart may lose command history, route progress, or queued results. Broker loss between persistence snapshots can also lose queued MQTT messages. The outbox survives a fleet process restart.
- The command expires at the deadline for starting execution. The dispatcher skips expired commands, and the simulator rejects a newly received expired command. If there is no conclusive vehicle result, the fleet leaves the assignment reserved and exposes `command_expires_at`. `EXPIRED` is displayed for an unpublished command past its deadline. `PUBLISHED` keeps its meaning after the deadline. There is no automatic reassignment or cancellation after ambiguous execution.
- Transient fleet-side processing failures leave QoS 1 messages unacknowledged and reconnect for redelivery. Malformed or unmatched results are logged and acknowledged. Position telemetry uses best-effort QoS 0 transport and a process-local sequence. Battery stays at 100% in this slice.
- The development broker is anonymous and the API is unauthenticated. Compose binds host ports to loopback. Per-device credentials, topic ACLs, TLS, durable simulator state, and broker high availability are follow-on work.

The [command](../../contracts/commands/assignment.v1.schema.json), [result](../../contracts/events/command-result.v1.schema.json), and [position](../../contracts/telemetry/position.v1.schema.json) schemas define version 1 messages.
