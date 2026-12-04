CREATE SCHEMA telemetry;

CREATE TABLE telemetry.latest_vehicle_position (
    vehicle_id text PRIMARY KEY,
    payload jsonb NOT NULL
);

CREATE TABLE telemetry.processed_event (
    event_id uuid PRIMARY KEY,
    vehicle_id text NOT NULL,
    source_partition integer NOT NULL,
    source_offset bigint NOT NULL,
    position_payload jsonb,
    derived_payload jsonb
);

CREATE TABLE fleet_vehicle_events (
    event_id uuid PRIMARY KEY,
    vehicle_id text NOT NULL,
    event_type text NOT NULL,
    observed_at timestamptz NOT NULL,
    payload jsonb NOT NULL
);
