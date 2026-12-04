# ADR 0006 — Static fleet console and realtime fan-out in Fleet API

**Status** Accepted

Serve a static React application and proxy REST and SSE through the same Nginx origin. On kind, use the existing loopback port-forward workflow. The browser communicates only with Fleet API. Gateway extraction, public routing and TLS belong to later milestones.

Fleet API adds a single SQL snapshot read model. It joins fleet registrations, active assignments, the telemetry processor's latest-position projection, and relevant business and anomaly events. Telemetry Processor remains the writer of its schema. The snapshot returns the registered fleet, up to 200 recent deliveries with non-completed deliveries prioritised, and the latest 100 activity records. SQL records delivery and command activity in the same transaction as the underlying state change. Existing delivery creation clients may omit pickup.

A dedicated Kafka consumer group in the singleton Fleet API consumes processed positions. The SSE endpoint registers clients before its initial sync signal. It coalesces position updates by vehicle, sends small position batches, and invalidates the snapshot when business state changes. A reconnect or a slow-client buffer overflow sends a sync signal. Periodic sync handles expiry without a new command message and limits divergence from missed updates. The browser merges positions by event timestamp and sequence while using TanStack Query for authoritative REST snapshots.

SSE is best-effort. Bounded queues discard work for slow readers rather than holding up Kafka, and periodic sync provides a recovery path. A Kafka consumer group partitions work across replicas, so this mechanism assumes a single realtime-serving Fleet API. Before adding replicas, decide how every serving replica receives the complete stream, such as a separate subscription per replica with explicit replay limits or an external fan-out layer.

Pickup is persisted and sent with new assignment commands. The simulator visits it before the destination and publishes the current route target. The web application submits only the implemented assignment command. It exposes no cancellation control or simulation infrastructure access.
