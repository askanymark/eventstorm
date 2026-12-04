# ADR 0005 — Single-node kind and one Helm release

**Status** Accepted

Use a pinned single-node kind cluster and a Helm release that spans the fleet, devices, streaming, processing, and data namespaces. Reserve the observability namespace for later work. Keep namespace and Secret bootstrap outside Helm so Helm upgrades can reuse credentials and so uninstalling the release does not delete namespaces.

Run the simulator as a StatefulSet, with the pod name injected as `VEHICLE_ID` through the Downward API. A replacement pod inherits the ordinal and MQTT client identity. Simulator route progress and deduplication remain in process memory. Run the fleet API and MQTT ingestor as singleton Deployments with `Recreate` updates to avoid competing MQTT clients. The telemetry processor can use multiple replicas in the existing Kafka consumer group.

Use separate persistent claims for PostgreSQL, Mosquitto, and Redpanda. Run the same golang-migrate SQL from a dedicated init image in the two database clients. PostgreSQL serializes migration execution, and each client starts after its migrations complete. A Kubernetes Job creates streaming topics idempotently.

Load the local application images into kind. Use dedicated service accounts, disable their token mounts, and enforce the Restricted Pod Security profile for the application namespaces. Organize network isolation around service-to-service connections so the same allow rules can be used with a policy-capable CNI.
