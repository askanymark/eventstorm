-- name: BeginEvent :execrows
INSERT INTO telemetry.processed_event (event_id, vehicle_id, source_partition, source_offset)
VALUES ($1, $2, $3, $4) ON CONFLICT (event_id) DO NOTHING;

-- name: RecordedOutputs :one
SELECT position_payload, derived_payload FROM telemetry.processed_event
WHERE event_id = $1 AND vehicle_id = $2 AND source_partition = $3 AND source_offset = $4;

-- name: SaveOutputs :exec
UPDATE telemetry.processed_event SET position_payload = $2, derived_payload = $3 WHERE event_id = $1;

-- name: LockVehicleStream :exec
SELECT pg_advisory_xact_lock(hashtextextended(sqlc.arg(vehicle_id)::text, 0));

-- name: LatestPosition :one
SELECT payload FROM telemetry.latest_vehicle_position WHERE vehicle_id = $1;

-- name: SaveLatestPosition :exec
INSERT INTO telemetry.latest_vehicle_position (vehicle_id, payload) VALUES ($1, $2)
ON CONFLICT (vehicle_id) DO UPDATE SET payload = EXCLUDED.payload;
