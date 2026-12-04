# ADR 0002 — PostgreSQL owns fleet state and the transactional outbox

**Status** Accepted

Use PostgreSQL for business state and pending commands. Create both in the same transaction. Keep SQL explicit, generate pgx v5 queries with sqlc from numbered migrations, and apply those same migrations with golang-migrate before startup. Keep generated models inside the PostgreSQL adapter.

For this slice, run the outbox worker in the fleet API. Hold a PostgreSQL row lock for a single bounded publish attempt. This avoids a lease and reaper while allowing concurrent workers to skip claimed rows. If execution scales enough for broker latency to matter to the database, revisit the worker's claim protocol before increasing concurrency.
