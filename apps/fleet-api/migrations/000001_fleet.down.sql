DROP TABLE command_outbox;
ALTER TABLE deliveries DROP CONSTRAINT deliveries_current_assignment_id_fkey;
DROP TABLE assignments;
DROP TABLE deliveries;
DROP TABLE vehicles;
