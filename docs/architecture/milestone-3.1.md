# Milestone 3.1 Fleet Operations Console

The console combines a map, vehicle selection and details, delivery creation and assignment, and a bounded operational activity feed.

```mermaid
flowchart LR
    Browser -->|REST commands and snapshot| Web[Nginx]
    Web --> Fleet[Fleet API]
    Kafka[Processed telemetry and vehicle events] --> Fleet
    Fleet -->|Read model| DB[(PostgreSQL)]
    Fleet -->|Assignment outbox| MQTT
    Web -->|SSE position batches and sync| Browser
```

`GET /api/console` returns the authoritative read model. The Nginx proxy removes the `/api` prefix. `GET /api/events` sends `positions` batches of version 1 processed telemetry, `invalidate` when business state should be refetched, and `sync` on subscription, heartbeat, or a dropped batch. The browser orders positions by timestamp and sequence so a snapshot response that started before a newer stream event cannot move a marker backwards. After reconnect, the snapshot restores current fleet and delivery state. Arbitrary historical SSE frames are unavailable.

The Fleet API limits concurrent streams and bounds one queued batch per client. Position coalescing keeps only the newest reading for each vehicle in a broadcast interval. The snapshot refresh and query polling recover after missed notifications. SSE connection and batch counters are available on the Fleet API's internal `/metrics` endpoint.

The browser renders directions and coordinates from processed telemetry. It marks readings as stale after 15 seconds and disconnected after 60 seconds. Registered vehicles without telemetry appear in the list. Simulator IDs observed in recent telemetry are suggested for registration. The map displays the selected assignment’s remaining route using the simulator’s reported target. The simulator travels in straight-line legs through the pickup (when provided) and then to the destination.

PostgreSQL remains authoritative for availability, command publication, and execution. The UI displays broker and vehicle outcomes independently. Failed and rejected outcomes are available through the delivery filter and activity feed. The console bounds the listed activity to 100 persisted records. The documented local profile uses unauthenticated loopback access. Public operator access, authentication, TLS, and dedicated ingress follow in Milestone 4.

See the [realtime decision](../decisions/0006-fleet-console-realtime.md) and [console runbook](../runbooks/fleet-console.md).
