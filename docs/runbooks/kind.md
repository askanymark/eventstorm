# Run EventStorm on kind

Use Docker with BuildKit, Make, curl, jq, kind v0.31.0, Helm v4.2.3, and a kubectl client compatible with Kubernetes 1.35. The local cluster uses the Kubernetes 1.35.0 kind image pinned by digest. [kind v0.31.0 release](https://github.com/kubernetes-sigs/kind/releases/tag/v0.31.0) · [Helm installation](https://helm.sh/docs/intro/install/)

```sh
make kind-up
make kind-smoke
```

`make kind-up` creates or reuses the local `eventstorm` cluster. It writes the kubeconfig to `.kind/kubeconfig` without changing the default kubeconfig, creates the namespaces, generates a PostgreSQL password on first use, builds and loads the application and migration images, and waits for the Helm release. PostgreSQL, Mosquitto, and Redpanda each have a local persistent volume claim.

`make kind-smoke` uses loopback port-forwards, completes one delivery for each of two simulator pods, and checks their latest telemetry in PostgreSQL. It replaces the first simulator pod, verifies fresh telemetry under the same vehicle identity, and checks the PostgreSQL network policy. Run it against a development cluster with at least two simulators and with those two vehicles idle. The default ports are 28080 and 28081. Override them with `KIND_FLEET_PORT` and `KIND_SIMULATOR_PORT` if needed.

## Inspect the cluster

```sh
export KUBECONFIG="$PWD/.kind/kubeconfig"
kubectl get deploy,statefulset,pods,svc,pvc -A
kubectl get jobs -n eventstorm-streaming
kubectl -n eventstorm-fleet logs deploy/fleet-api -c migrate-db
kubectl -n eventstorm-streaming logs deploy/mqtt-ingestor
kubectl -n eventstorm-streaming exec redpanda-0 -- rpk topic list -X brokers=127.0.0.1:9092
kubectl -n eventstorm-fleet port-forward svc/fleet-api 28080:8080
```

For the Fleet Operations Console, see the [web port-forward and browser workflow](fleet-console.md#kind). The fleet API is reachable at `http://127.0.0.1:28080` while that port-forward runs. Use a second terminal for REST requests. The telemetry processor and ingestor also expose health and readiness endpoints through their internal Services. The ingestor exposes `/metrics`.

| Namespace | Workloads |
| --- | --- |
| `eventstorm-fleet` | Fleet API, Fleet Operations Console, and Helm release metadata |
| `eventstorm-devices` | Simulator StatefulSet with three pods by default |
| `eventstorm-streaming` | MQTT ingestor, Mosquitto, Redpanda, and topic bootstrap Job |
| `eventstorm-processing` | Telemetry processor deployment |
| `eventstorm-data` | PostgreSQL StatefulSet |
| `eventstorm-observability` | Reserved for later observability workloads |

All application pods have separate service accounts without API token mounts. Workloads run as non-root under the Restricted Pod Security profile. The application liveness probes check the process, and readiness probes check the dependencies used by each service. The kubelet gives the Go applications time to handle SIGTERM.

## Configure and scale

```sh
make kind-up HELM_ARGS='--set vehicleSimulator.replicas=5'
```

The chart values also configure simulator speed and telemetry interval, fleet command expiry, processor replicas, volume sizes at first install, and Kafka topic defaults at creation. A settings change in the simulator ConfigMap rolls the simulator pods. Increasing the replica count preserves existing pod ordinals. The API registration for a simulator still uses its pod name, for example `vehicle-simulator-0`.

Kafka topics use replication factor one on the local broker. Existing Kafka topics and PVCs retain their configuration on Helm upgrade. Treat Redpanda, Mosquitto, and PostgreSQL as local single instances. A replacement simulator pod preserves its identity while starting with a new in-memory command history and position. Replace idle simulator pods when testing identity.

Ingress and egress NetworkPolicies are enabled by default and permit DNS and the service paths in the chart. The pinned kind cluster enforces them. For a local environment with a different CNI, the chart can render without them via `networkPolicies.enabled=false`. The cluster exposes the unauthenticated local services through explicit loopback port-forwards.

Use `make kind-lint` to render and check the chart, with the policies enabled and disabled. `make kind-down` deletes the local cluster and its Kubernetes data. The Docker Compose stack uses separate containers and volumes.
