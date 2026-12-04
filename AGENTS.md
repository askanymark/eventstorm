# EventStorm development

- Read `brief.md` and the applicable ADRs before extending the architecture. Keep work scoped to the requested milestone.
- Use the root Go module. Keep fleet domain rules inside the fleet app, simulator state inside the simulator app, and external transport details at their boundaries. Share MQTT wire contracts through `contracts`.
- Use context-aware operations and structured `slog` logs. Keep fleet state authoritative in PostgreSQL. Preserve transactional assignment and outbox creation, distinct broker and vehicle outcomes, and idempotent result handling.
- Add zero-padded paired golang-migrate SQL files under `apps/fleet-api/migrations`. Keep named queries in the PostgreSQL adapter. Run `make generate` after SQL changes and commit generated output. Keep generated database types inside the adapter.
- Maintain OpenAPI and versioned MQTT schemas when changing public contracts. Keep executable MQTT commands non-retained and keyed by stable command IDs.
- Run `make test vet generate-check` for code changes. Use `make integration` for changes to persistence, migrations, lifecycle, or MQTT. Use `make images` for image builds and `make up` followed by `make demo` to verify the local workflow.
- Keep credentials out of tracked files. Record material design decisions as ADRs and update the runbook when operational behavior changes.
