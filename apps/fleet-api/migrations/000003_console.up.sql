ALTER TABLE deliveries
    ADD COLUMN pickup_latitude double precision CHECK (pickup_latitude BETWEEN -90 AND 90),
    ADD COLUMN pickup_longitude double precision CHECK (pickup_longitude BETWEEN -180 AND 180),
    ADD COLUMN created_at timestamptz NOT NULL DEFAULT now(),
    ADD CHECK ((pickup_latitude IS NULL) = (pickup_longitude IS NULL));

CREATE TABLE fleet_console_activity (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    event_type text NOT NULL,
    observed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    vehicle_id text,
    delivery_id uuid NOT NULL
);
CREATE INDEX fleet_console_activity_recency ON fleet_console_activity(observed_at DESC, id DESC);
CREATE INDEX deliveries_created ON deliveries(created_at DESC, id DESC);
CREATE INDEX fleet_vehicle_events_recency ON fleet_vehicle_events(observed_at DESC, event_id DESC);
CREATE INDEX fleet_vehicle_events_vehicle_recency ON fleet_vehicle_events(vehicle_id, observed_at DESC, event_id DESC);

CREATE FUNCTION record_delivery_created() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO fleet_console_activity (event_type, delivery_id) VALUES ('DeliveryCreated', NEW.id);
    RETURN NEW;
END;
$$;
CREATE TRIGGER console_delivery_created AFTER INSERT ON deliveries
    FOR EACH ROW EXECUTE FUNCTION record_delivery_created();

CREATE FUNCTION record_assignment_activity() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE event text;
BEGIN
    IF TG_OP = 'INSERT' THEN
        event := 'DeliveryAssigned';
    ELSIF NEW.execution_status IS DISTINCT FROM OLD.execution_status THEN
        event := CASE NEW.execution_status
            WHEN 'ACCEPTED' THEN 'CommandAccepted'
            WHEN 'EXECUTING' THEN 'CommandExecuting'
            WHEN 'REJECTED' THEN 'CommandRejected'
            WHEN 'FAILED' THEN 'DeliveryFailed'
            WHEN 'COMPLETED' THEN 'DeliveryCompleted'
        END;
    END IF;
    IF event IS NOT NULL THEN
        INSERT INTO fleet_console_activity (event_type, vehicle_id, delivery_id)
        VALUES (event, NEW.vehicle_id, NEW.delivery_id);
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER console_assignment_activity AFTER INSERT OR UPDATE OF execution_status ON assignments
    FOR EACH ROW EXECUTE FUNCTION record_assignment_activity();
