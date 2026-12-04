-- name: RegisterVehicle :exec
INSERT INTO vehicles (id) VALUES ($1);

-- name: CreateDelivery :exec
INSERT INTO deliveries (id, latitude, longitude, state) VALUES ($1, $2, $3, 'PENDING');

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
