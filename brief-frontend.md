# EventStorm — Project Brief Amendment: Fleet Operations Console

## Existing project context

EventStorm is a Kubernetes-first, distributed fleet management and vehicle telemetry platform.

The original project brief remains authoritative, except where explicitly amended by this document.

Milestone 3 (Kubernetes deployment) is currently being implemented. Complete that milestone before beginning the frontend work.

Inspect the existing repository, architecture decisions, documentation and implementation before making changes. Preserve existing functionality and architectural boundaries.

Update the project README, architecture documentation, roadmap and AGENTS.md to reflect this amendment.

## Objective

Extend EventStorm with a web-based Fleet Operations Console that allows users to interact with the distributed fleet management system in real time.

The frontend is intended to provide a demonstration surface for the underlying platform and business domain, rather than becoming the primary focus of the project.

A user should be able to create a delivery, assign it to a simulated vehicle and watch that vehicle execute the assignment on a live geographic map.

Each simulated vehicle continues to represent an independently running Kubernetes workload.

The frontend must not become an infrastructure monitoring dashboard. Kubernetes infrastructure and application observability remain the responsibility of existing operational tooling.

## Frontend technology stack

Use the following technologies:

- React
- TypeScript with strict mode enabled
- Vite
- MapLibre GL JS
- Tailwind CSS
- shadcn/ui
- TanStack Query
- Server-Sent Events (SSE)
- Vitest
- React Testing Library
- Playwright for end-to-end testing
- Nginx or an equivalent lightweight static web server

Prefer a static single-page application. Server-side rendering is not required.

Use maintained dependencies and pin versions appropriately.

## Application design

Build a professional fleet operations application with a map-first layout.

The visual design should resemble a modern logistics dispatch application rather than a generic administration template.

Prioritise:

- A large interactive geographic map.
- A compact vehicle list.
- Delivery management controls.
- Contextual vehicle details.
- A live operational event feed.
- Clear operational states and command feedback.
- Responsive layouts suitable for desktop and tablet use.
- Accessible controls and keyboard navigation.

Use Dublin, Ireland, as the default simulation geography, unless the existing simulator already uses another geographic region.

Keep the geographic region configurable.

Do not hardcode the application to a specific fleet size or set of vehicles.

## Functional requirements

### 1. Live fleet map

Display the current position of all registered vehicles on an interactive map.

Each vehicle marker should represent:

- Vehicle identity.
- Current operational state.
- Direction of travel.
- Connectivity status.
- Active delivery assignment, where applicable.

Vehicle positions should update automatically as processed telemetry arrives.

Selecting a vehicle should display its current details and assigned route.

Support:

- Map zooming and panning.
- Automatic fitting to fleet bounds.
- Vehicle selection.
- Route visualisation.
- Pickup and delivery destination markers.
- Filtering by operational state.
- Indication of stale telemetry or disconnected vehicles.

Smooth marker interpolation may be introduced to improve visual movement, but the displayed state must remain consistent with actual telemetry.

Do not fabricate vehicle movement in the frontend.

Use a configurable map tile provider with appropriate attribution. Do not assume public OpenStreetMap tile infrastructure is suitable for unrestricted production usage.

### 2. Fleet management

Provide a vehicle list with search and filtering.

Display:

- Vehicle ID.
- Operational state.
- Current speed.
- Battery or fuel level.
- Last reported position.
- Last telemetry timestamp.
- Connectivity status.
- Current assignment.
- Relevant anomalies.

Selecting a vehicle should open a contextual details panel.

Vehicle information must come from the existing backend APIs and processed telemetry.

### 3. Delivery management

Allow users to:

- Create a delivery.
- Specify pickup and destination locations.
- Select locations using the map.
- View available vehicles.
- Assign a delivery to a vehicle.
- Inspect delivery progress.
- Cancel a delivery where permitted.
- View completed and failed deliveries.

The Fleet Management application remains responsible for all business rules and state transitions.

The frontend must not independently determine whether an assignment or delivery transition is valid.

Display meaningful validation and conflict errors returned by the backend.

### 4. Vehicle commands

Expose supported vehicle commands through contextual controls.

Potential commands include:

- ASSIGN_DELIVERY
- CANCEL_DELIVERY
- UPDATE_ROUTE
- RETURN_TO_DEPOT
- REQUEST_STATUS
- PAUSE
- RESUME

Only expose commands that are implemented by the existing backend and simulator.

Commands must be submitted through the Fleet Management API.

The browser must never publish commands directly to MQTT or Redpanda.

Display the actual asynchronous command lifecycle:

- Pending publication.
- Published.
- Accepted or rejected.
- Executing.
- Completed.
- Failed.
- Expired.

An HTTP success response must not be interpreted as confirmation that the vehicle executed the command.

### 5. Operational event feed

Provide a chronological feed of meaningful operational events.

Examples include:

- Vehicle connected.
- Vehicle disconnected.
- Delivery created.
- Delivery assigned.
- Command accepted.
- Command rejected.
- Vehicle arrived at destination.
- Delivery completed.
- Battery low.
- Route deviation detected.
- Delivery failed.

Support filtering by event type and vehicle.

Bound the number of events retained in browser memory.

The event feed should expose business and operational activity, not raw application logs or Kubernetes infrastructure metrics.

### 6. Simulation controls

Introduce simulation controls in a later frontend iteration.

Potential scenarios include:

- Vehicle breakdown.
- Battery depletion.
- GPS signal loss.
- Traffic congestion.
- Route deviation.
- Temporary MQTT disconnection.
- Sudden increase in delivery demand.

Simulation controls should use an explicitly defined simulation API or command interface.

Keep simulation-specific behaviour separate from the core fleet management business domain.

Do not grant the frontend Kubernetes API access or permissions to delete pods, restart brokers or modify infrastructure.

Infrastructure failure experiments must remain accessible through dedicated operational tooling.

## Updated communication architecture

The frontend introduces two communication patterns:

### REST API

Used for:

- Initial fleet state.
- Vehicle registration and queries.
- Delivery creation and management.
- Vehicle assignment.
- Command submission.
- Historical business data.

### Server-Sent Events

Used for:

- Live vehicle position updates.
- Vehicle state changes.
- Command acknowledgements and execution results.
- Delivery progress.
- Operational events.
- Detected anomalies.

Use REST for client-to-server operations and SSE for server-to-client updates.

WebSockets are not required unless a demonstrated bidirectional streaming requirement emerges.

## Realtime Gateway

The target architecture includes a Realtime Gateway responsible for delivering processed telemetry and relevant business events to connected browsers.

Initially, implement this functionality within the Fleet Management application if that is compatible with the existing architecture.

Do not introduce a separate service prematurely.

The realtime functionality should:

- Consume processed telemetry and relevant domain events.
- Broadcast updates to connected browser sessions.
- Maintain bounded per-client buffers.
- Handle slow clients without blocking event processing.
- Support connection cancellation and graceful shutdown.
- Provide periodic heartbeat messages.
- Support automatic client reconnection.
- Expose connection and event-delivery metrics.

The browser should obtain an authoritative state snapshot through REST and then receive incremental updates through SSE.

Explicitly handle the race between initial snapshot retrieval and stream subscription. Use event versions, sequence numbers or a resynchronisation mechanism to prevent missed updates from leaving the browser in an inconsistent state.

After reconnecting, the frontend must be able to recover current state even if historical SSE events cannot be replayed.

Do not assume that an SSE connection guarantees reliable delivery of every individual telemetry event.

For high-frequency telemetry, coalesce or throttle updates where appropriate. The browser does not need to render every raw GPS event.

## Horizontal scaling considerations

Design the realtime functionality with future horizontal scaling in mind.

A standard Kafka consumer group distributes partitions across consumers. It does not automatically broadcast every event to every Realtime Gateway replica.

If multiple gateway replicas are introduced, explicitly design the fan-out mechanism so that connected clients receive all relevant updates regardless of which replica serves their connection.

Document the chosen approach before implementing multiple replicas.

A single realtime-serving replica is acceptable for the initial frontend milestone.

Do not introduce Redis, NATS or another messaging system solely to solve a scaling problem that has not yet been demonstrated.

## Business and data ownership

The Fleet Management application remains the authoritative owner of:

- Vehicle registrations.
- Fleet membership.
- Deliveries.
- Assignments.
- Command lifecycle.
- Business state transitions.

The telemetry processing application owns:

- Processed telemetry.
- Latest observed vehicle positions.
- Telemetry-derived anomalies.

The vehicle simulator owns its local simulated execution state.

The frontend is a presentation and interaction layer. It must not become an additional authoritative source of business state.

Where the frontend requires combined business and telemetry information, expose a suitable backend read model rather than coupling the browser to internal databases or message brokers.

## Repository additions

Extend the existing repository structure rather than reorganising completed services unnecessarily.

```text
eventstorm/
├── apps/
│   ├── fleet-api/
│   ├── vehicle-simulator/
│   ├── mqtt-ingestor/
│   ├── telemetry-processor/
│   ├── command-dispatcher/
│   ├── fleet-web/
│   │   ├── src/
│   │   │   ├── app/
│   │   │   ├── api/
│   │   │   ├── components/
│   │   │   ├── features/
│   │   │   │   ├── map/
│   │   │   │   ├── fleet/
│   │   │   │   ├── vehicles/
│   │   │   │   ├── deliveries/
│   │   │   │   ├── commands/
│   │   │   │   ├── events/
│   │   │   │   └── simulation/
│   │   │   ├── hooks/
│   │   │   ├── lib/
│   │   │   └── types/
│   │   ├── tests/
│   │   ├── public/
│   │   ├── Dockerfile
│   │   ├── nginx.conf
│   │   ├── package.json
│   │   ├── tsconfig.json
│   │   └── vite.config.ts
│   └── realtime-gateway/  # Future, if justified
├── contracts/
│   └── realtime/
├── deploy/
│   └── helm/
├── tests/
│   └── e2e/
└── docs/
    ├── architecture/
    └── decisions/
```

Adapt this structure to existing repository conventions.

Do not create empty feature directories or placeholder services unnecessarily.

Generate TypeScript API types from the existing OpenAPI specification where practical.

Avoid maintaining duplicate hand-written API contracts.

## Kubernetes deployment

Package the frontend as a small, production-ready container serving static assets.

Deploy it as a Kubernetes Deployment and Service.

Integrate the frontend with the existing Helm charts and local kind deployment.

Use a shared ingress or Gateway API configuration, following the existing project's networking decisions.

Prefer same-origin routing:

```text
/              → Fleet web application
/api/*         → Fleet Management API
/api/events    → SSE endpoint
```

Ensure the ingress or reverse proxy supports long-lived SSE connections without inappropriate buffering or short idle timeouts.

Include:

- Resource requests and limits.
- Readiness and liveness probes.
- Non-root container execution.
- Appropriate security contexts.
- Runtime configuration where required.
- NetworkPolicies.
- Graceful shutdown.
- Reproducible container builds.

Do not expose MQTT, Redpanda or PostgreSQL publicly.

Do not introduce a Node.js production runtime solely to serve static frontend assets.

## Security

Before exposing the application publicly on Civo, implement appropriate authentication and authorisation.

At minimum, distinguish between:

- Read-only demonstration users.
- Authorised fleet operators.
- Privileged simulation operators.

Do not allow anonymous public users to issue unrestricted vehicle commands or generate unbounded workloads.

Apply server-side validation, request limits and appropriate access controls.

Do not rely on frontend controls as a security boundary.

Use TLS for public deployments.

Never expose credentials or infrastructure secrets through frontend configuration.

## Routing and navigation

Initially, use the existing simulator's route model.

If the simulator currently uses straight-line movement or predefined waypoints, visualise those accurately.

Do not introduce a road-routing engine as a prerequisite for the frontend.

Later, evaluate OSRM or another suitable routing engine to support realistic road-based movement.

Route calculation should remain a backend or simulation capability, not a responsibility of the frontend.

## Testing requirements

Add frontend unit and component tests covering:

- Vehicle state rendering.
- Delivery form validation.
- Command lifecycle rendering.
- API error handling.
- SSE event handling.
- Stale telemetry indicators.
- Reconnection and state resynchronisation.

Add Playwright end-to-end tests covering the primary workflow:

1. Open the Fleet Operations Console.
2. Select an available vehicle.
3. Create a delivery.
4. Assign the delivery.
5. Observe command acknowledgement.
6. Observe vehicle movement.
7. Observe delivery completion.

The end-to-end workflow should exercise real backend services in the integration environment rather than relying exclusively on mocked responses.

## Revised development roadmap

### Milestone 1 — Project foundation

Existing milestone. Unchanged.

### Milestone 2 — Durable event streaming

Existing milestone. Unchanged.

### Milestone 3 — Kubernetes deployment

Currently in progress.

Complete the existing scope before starting frontend implementation.

### Milestone 3.1 — Fleet Operations Console

Implement the initial frontend and required realtime backend functionality.

Scope:

- React and TypeScript application foundation.
- Live fleet map.
- Vehicle list and details.
- Delivery creation and assignment.
- Basic command lifecycle display.
- SSE-based telemetry updates.
- Operational event feed.
- Containerisation.
- Helm integration.
- Local kind deployment.
- Automated frontend and end-to-end tests.

Do not implement advanced simulation controls, separate realtime infrastructure or road-routing services during this milestone.

### Milestone 4 — Civo and GitOps

Continue the original infrastructure milestone.

Extend its scope to include:

- Frontend deployment.
- Public ingress.
- TLS.
- Authentication and authorisation.
- Secure API and SSE routing.
- Frontend container publication.
- GitOps-managed frontend configuration.

### Milestone 5 — Scaling and resilience

Continue the original scaling and resilience milestone.

Additionally test:

- Browser reconnection during backend restarts.
- SSE behaviour during pod termination.
- Slow or disconnected clients.
- Telemetry update rates under load.
- Consistency between displayed and authoritative vehicle state.

### Milestone 6 — Advanced simulation and operations

Optional extension after the core platform is stable.

Potential features:

- Interactive simulation scenarios.
- Realistic road routing.
- Historical route playback.
- Fleet optimisation and automatic dispatch.
- Realtime Gateway extraction and horizontal scaling.
- Larger fleet simulations.

## Milestone 3.1 acceptance criteria

The frontend milestone is complete when:

- The application runs locally and on the existing kind cluster.
- Registered simulated vehicles appear on an interactive map.
- Vehicle positions update from actual processed telemetry.
- A user can create and assign a delivery through the frontend.
- The selected vehicle receives and executes the command through the existing messaging infrastructure.
- Command acknowledgements and execution results are displayed accurately.
- Delivery progress and completion are visible.
- Browser reconnection restores consistent application state.
- Existing backend tests continue to pass.
- Frontend tests and the primary end-to-end workflow pass.
- The frontend is containerised and integrated into the existing Helm deployment.
- Documentation accurately describes the updated architecture and known limitations.

## Immediate instructions

For the current task:

1. Continue and complete Milestone 3 from the original project brief.
2. Record this amendment in the project documentation.
3. Update the roadmap and AGENTS.md.
4. Identify any existing architectural decisions that affect the frontend implementation.
5. Identify missing backend APIs or telemetry read models required by Milestone 3.1.
6. Document the proposed frontend implementation plan.

Do not begin Milestone 3.1 until Milestone 3 is complete and its acceptance criteria have been verified.

Do not provision additional paid infrastructure or deploy publicly without explicit approval.

Preserve the existing architecture wherever practical. If changes are necessary, document the reasons and trade-offs.

The frontend should make EventStorm easier to demonstrate and interact with while preserving its primary identity as a distributed, Kubernetes-first fleet management platform.
