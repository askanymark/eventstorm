# ADR 0004 — Kafka telemetry with a PostgreSQL processing inbox

**Status** Accepted

Forward vehicle telemetry to Redpanda via a dedicated MQTT ingestor. Use QoS 1, a stable ingestor session, and manual MQTT acknowledgement after Redpanda confirms receipt. Invalid messages go to a durable dead-letter topic before acknowledgement. Keep assignment commands and results on MQTT so that the dispatch workflow can operate during a Redpanda outage.

Partition telemetry and derived events by vehicle ID. The processor stores the observed event ID, source partition and offset, latest position, and resulting Kafka payloads in one PostgreSQL transaction. Its dedicated schema is hosted on the local PostgreSQL instance. Fleet consumes the derived vehicle events with its own group and stores them idempotently by event ID.

Commit Kafka offsets after downstream effects succeed. If processing or an offset commit fails, reopen the consumer session and resume from committed offsets. If PostgreSQL already committed a record's effects, reuse stored outputs on replay of that offset. New offsets carrying an already observed event ID produce no new effects. A crash between an output acknowledgement and offset commit can still repeat that output, so downstream consumers must deduplicate by ID.

The processing inbox adds a write per unique valid reading and retains those rows in this milestone. This provides durable deduplication and replay inputs without introducing a second dispatcher. Add a retention policy coordinated with the replay window before scaling the workload.
