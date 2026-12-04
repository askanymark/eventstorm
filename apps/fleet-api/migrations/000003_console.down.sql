DROP TRIGGER console_assignment_activity ON assignments;
DROP FUNCTION record_assignment_activity();
DROP TRIGGER console_delivery_created ON deliveries;
DROP FUNCTION record_delivery_created();
DROP INDEX fleet_vehicle_events_vehicle_recency;
DROP INDEX fleet_vehicle_events_recency;
DROP INDEX deliveries_created;
DROP TABLE fleet_console_activity;
ALTER TABLE deliveries DROP COLUMN created_at, DROP COLUMN pickup_latitude, DROP COLUMN pickup_longitude;
