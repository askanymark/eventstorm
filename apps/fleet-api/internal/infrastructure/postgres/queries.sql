-- name: RegisterVehicle :exec
INSERT INTO vehicles (id) VALUES ($1);

-- name: CreateDelivery :exec
INSERT INTO deliveries (id, latitude, longitude, state, pickup_latitude, pickup_longitude)
VALUES ($1, $2, $3, 'PENDING', $4, $5);

-- name: GetDelivery :one
SELECT d.*, a.vehicle_id, a.execution_status, a.failure_reason,
       o.id AS command_id, o.expires_at AS command_expires_at,
       COALESCE(CASE WHEN o.published_at IS NOT NULL THEN 'PUBLISHED'
            WHEN o.expires_at <= now() THEN 'EXPIRED'
            WHEN o.id IS NOT NULL THEN 'PENDING'
       END, '')::text AS publication_status
FROM deliveries d
LEFT JOIN assignments a ON a.id = d.current_assignment_id
LEFT JOIN command_outbox o ON o.assignment_id = a.id
WHERE d.id = $1;

-- name: LockDelivery :one
SELECT * FROM deliveries WHERE id = $1 FOR UPDATE;

-- name: LockVehicle :one
SELECT id FROM vehicles WHERE id = $1 FOR UPDATE;

-- name: CreateAssignment :exec
INSERT INTO assignments (id, delivery_id, vehicle_id) VALUES ($1, $2, $3);

-- name: SetAssigned :exec
UPDATE deliveries SET state = 'ASSIGNED', current_assignment_id = $2 WHERE id = $1;

-- name: EnqueueCommand :exec
INSERT INTO command_outbox (id, assignment_id, vehicle_id, payload, expires_at)
VALUES ($1, $2, $3, $4, $5);

-- name: FindCommandAssignment :one
SELECT a.id, a.delivery_id
FROM command_outbox o JOIN assignments a ON a.id = o.assignment_id
WHERE o.id = $1 AND o.vehicle_id = $2;

-- name: LockAssignment :one
SELECT * FROM assignments WHERE id = $1 FOR UPDATE;

-- name: SetExecutionResult :exec
UPDATE assignments SET execution_status = $2, failure_reason = $3, active = $4 WHERE id = $1;

-- name: SetDeliveryState :exec
UPDATE deliveries SET state = $2 WHERE id = $1;

-- name: ClaimCommand :one
SELECT o.* FROM command_outbox o
WHERE o.published_at IS NULL AND o.next_attempt_at <= now() AND o.expires_at > now()
  AND EXISTS (SELECT 1 FROM assignments a WHERE a.id = o.assignment_id AND a.active AND a.execution_status IS NULL)
ORDER BY o.next_attempt_at, o.id
LIMIT 1 FOR UPDATE SKIP LOCKED;

-- name: RecordPublished :exec
UPDATE command_outbox SET published_at = now(), attempts = attempts + 1 WHERE id = $1;

-- name: ScheduleRetry :exec
UPDATE command_outbox SET next_attempt_at = $2, attempts = attempts + 1 WHERE id = $1;

-- name: RecordVehicleEvent :exec
INSERT INTO fleet_vehicle_events (event_id, vehicle_id, event_type, observed_at, payload)
VALUES ($1, $2, $3, $4, $5) ON CONFLICT (event_id) DO NOTHING;

-- name: ConsoleSnapshot :one
WITH recent_deliveries AS (
    SELECT d.id, d.state, d.created_at,
        jsonb_build_object('latitude', d.latitude, 'longitude', d.longitude) AS destination,
        CASE WHEN d.pickup_latitude IS NOT NULL THEN
            jsonb_build_object('latitude', d.pickup_latitude, 'longitude', d.pickup_longitude)
        END AS pickup,
        CASE WHEN a.id IS NOT NULL THEN jsonb_strip_nulls(jsonb_build_object(
            'id', a.id, 'vehicle_id', a.vehicle_id, 'command_id', o.id, 'command_expires_at', o.expires_at,
            'execution_status', a.execution_status, 'failure_reason', a.failure_reason,
            'publication_status', CASE WHEN o.published_at IS NOT NULL THEN 'PUBLISHED'
                WHEN o.expires_at <= now() THEN 'EXPIRED' ELSE 'PENDING' END
        )) END AS assignment
    FROM deliveries d
    LEFT JOIN assignments a ON a.id = d.current_assignment_id
    LEFT JOIN command_outbox o ON o.assignment_id = a.id
    ORDER BY (d.state <> 'COMPLETED') DESC, d.created_at DESC, d.id DESC
    LIMIT 200
), vehicle_view AS (
    SELECT v.id, a.id AS assignment_id, a.delivery_id,
        a.id IS NULL AS available,
        p.payload AS telemetry,
        CASE WHEN signal.event_type = 'VehicleBatteryLow' THEN signal.event_type END AS anomaly
    FROM vehicles v
    LEFT JOIN assignments a ON a.vehicle_id = v.id AND a.active
    LEFT JOIN telemetry.latest_vehicle_position p ON p.vehicle_id = v.id
    LEFT JOIN LATERAL (
        SELECT e.event_type FROM fleet_vehicle_events e
        WHERE e.vehicle_id = v.id AND e.event_type IN ('VehicleBatteryLow', 'VehicleBatteryRecovered')
        ORDER BY e.observed_at DESC, e.event_id DESC LIMIT 1
    ) signal ON true
), activity AS (
    SELECT id, event_type, observed_at, vehicle_id, delivery_id FROM (
        (SELECT 'fleet-' || id::text AS id, event_type, observed_at, vehicle_id, delivery_id
         FROM fleet_console_activity ORDER BY observed_at DESC, id DESC LIMIT 100)
        UNION ALL
        (SELECT event_id::text, event_type, observed_at, vehicle_id, NULL::uuid
         FROM fleet_vehicle_events ORDER BY observed_at DESC, event_id DESC LIMIT 100)
    ) all_events ORDER BY observed_at DESC, id DESC LIMIT 100
)
SELECT jsonb_build_object(
    'vehicles', COALESCE((SELECT jsonb_agg(jsonb_strip_nulls(to_jsonb(v)) ORDER BY v.id) FROM vehicle_view v), '[]'),
    'deliveries', COALESCE((SELECT jsonb_agg(jsonb_strip_nulls(to_jsonb(d)) ORDER BY d.created_at DESC, d.id DESC) FROM recent_deliveries d), '[]'),
    'delivery_counts', (SELECT jsonb_build_object(
         'active', count(*) FILTER (WHERE state IN ('ASSIGNED', 'IN_PROGRESS')),
         'completed', count(*) FILTER (WHERE state = 'COMPLETED')
     ) FROM deliveries),
    'discovered_vehicle_ids', COALESCE((SELECT jsonb_agg(p.vehicle_id ORDER BY p.vehicle_id)
         FROM telemetry.latest_vehicle_position p
         WHERE (p.payload->>'timestamp')::timestamptz >= now() - interval '60 seconds'
           AND NOT EXISTS (SELECT 1 FROM vehicles v WHERE v.id = p.vehicle_id)), '[]'),
    'events', COALESCE((SELECT jsonb_agg(jsonb_strip_nulls(to_jsonb(e)) ORDER BY e.observed_at DESC, e.id DESC) FROM activity e), '[]')
)::jsonb AS snapshot;
