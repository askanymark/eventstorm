# Milestone 2 telemetry streaming

```mermaid
flowchart LR
    Vehicle -->|QoS 1 telemetry| Mosquitto
    Mosquitto --> Ingestor
    Ingestor --> Raw[telemetry.raw.v1]
    Raw --> Processor
    Ingestor --> DLQ[telemetry.dlq.v1]
    Processor --> DLQ
    Processor --> State[(Telemetry PostgreSQL schema)]
    Processor --> Positions[telemetry.processed.v1]
    Processor --> Events[vehicle.events.v1]
    Events --> Fleet
    Fleet --> FleetEvents[(Fleet vehicle events)]
```

Valid MQTT telemetry keeps its original payload and receives the vehicle ID as its Kafka key. The ingestor validates the envelope, measurements, and topic identity. The processor repeats validation at its own Kafka boundary. Dead letters carry the failure reason, original MQTT topic or Kafka coordinates, and up to 16 KiB of original bytes as base64. The [position schema](../../contracts/telemetry/position.v1.schema.json) covers both valid position topics. The [dead-letter schema](../../contracts/telemetry/dead-letter.v1.schema.json) and [vehicle battery event schema](../../contracts/events/vehicle-battery.v1.schema.json) define their respective records.

The processor advances the latest position using the event timestamp, then sequence number when timestamps are equal. A newer timestamp can advance position after a simulator restart resets its sequence. A reading behind that cursor has no output and cannot reverse the latest state. This ordering assumes reasonably synchronized device clocks.

The first reading below 20% battery emits `VehicleBatteryLow`. A transition back to 20% or more emits `VehicleBatteryRecovered`. Both carry a stable derived event ID and the source telemetry ID. Fleet records these business signals in PostgreSQL independently of delivery state. The standard simulator reports 100% battery, and integration tests inject low and recovered readings.

## Failure behavior

- Ingestor memory is bounded by its MQTT inbox. Redpanda errors leave the MQTT message unacknowledged and trigger reconnect. QoS 1 redelivery depends on the persistent broker session and available broker queue capacity. Simulator samples that fail to reach Mosquitto are logged and can be lost. Mosquitto persistence snapshots also leave a crash window.
- The processor commits an offset after PostgreSQL and all required Kafka outputs succeed. A failed partition record causes that consumer session to restart. There is one synchronous processing loop per replica, and Kafka partitions bound group parallelism.
- The deduplication key is the globally unique telemetry event ID. Same-offset retries replay stored outputs, and later duplicates at other offsets are suppressed. Output delivery is at least once. Consumers can use event IDs for deduplication.
- Fleet maintains its own derived-event consumer group and commits after storing the result. Invalid derived events are logged and skipped. Fleet's readiness probe still describes the dependencies of its REST and command workflow.
- A single development Redpanda broker uses replication factor one and a local volume. A highly available deployment needs multiple brokers, replicated topics, broker authentication and TLS, capacity planning, and monitoring. The dev stack uses topic retention of seven days and currently leaves PostgreSQL inbox rows in place.

See the [persistence and offset decision](../decisions/0004-durable-telemetry-streaming.md) and [local runbook](../runbooks/local-development.md).
