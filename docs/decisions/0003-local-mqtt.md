# ADR 0003 — Direct MQTT for the first vertical slice

**Status** Accepted

Use Mosquitto for commands, results, and advisory telemetry. The fleet API consumes command results directly, commits the delivery transition, and then acknowledges MQTT delivery. Use stable session identifiers, non-retained QoS 1 commands and results, and process-local simulator deduplication.

This design exercises the command and execution lifecycle with two applications. Keep the result channel distinct from raw telemetry so the durable streaming milestone can introduce a telemetry ingestion and processing pipeline without rewiring vehicle commands.
