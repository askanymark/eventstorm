# ADR 0001 — Single Go module with separate applications

**Status** Accepted

Use one root Go module with independently built binaries and app-local `internal` packages. Use small shared packages for message contracts, MQTT transport, and runtime configuration. Keep fleet business rules independent of MQTT, HTTP, and PostgreSQL adapters.

A single module gives the two binaries one dependency graph and one test and generation workflow. The applications still have separate entry points and images. Revisit module boundaries if independent versioning becomes necessary.
