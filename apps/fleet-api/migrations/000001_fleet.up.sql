CREATE TABLE vehicles (
    id text PRIMARY KEY
);

CREATE TABLE deliveries (
    id uuid PRIMARY KEY,
    latitude double precision NOT NULL CHECK (latitude BETWEEN -90 AND 90),
    longitude double precision NOT NULL CHECK (longitude BETWEEN -180 AND 180),
    state text NOT NULL CHECK (state IN ('PENDING', 'ASSIGNED', 'IN_PROGRESS', 'COMPLETED')),
    current_assignment_id uuid
);

CREATE TABLE assignments (
    id uuid PRIMARY KEY,
    delivery_id uuid NOT NULL REFERENCES deliveries(id),
    vehicle_id text NOT NULL REFERENCES vehicles(id),
    active boolean NOT NULL DEFAULT true,
    execution_status text CHECK (execution_status IN ('ACCEPTED', 'EXECUTING', 'COMPLETED', 'REJECTED', 'FAILED')),
    failure_reason text
);

CREATE UNIQUE INDEX assignments_active_vehicle ON assignments(vehicle_id) WHERE active;
CREATE UNIQUE INDEX assignments_active_delivery ON assignments(delivery_id) WHERE active;
ALTER TABLE deliveries ADD FOREIGN KEY (current_assignment_id) REFERENCES assignments(id);

CREATE TABLE command_outbox (
    id uuid PRIMARY KEY,
    assignment_id uuid NOT NULL UNIQUE REFERENCES assignments(id),
    vehicle_id text NOT NULL REFERENCES vehicles(id),
    payload jsonb NOT NULL,
    expires_at timestamptz NOT NULL,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    attempts integer NOT NULL DEFAULT 0,
    published_at timestamptz
);

CREATE INDEX command_outbox_due ON command_outbox(next_attempt_at) WHERE published_at IS NULL;
