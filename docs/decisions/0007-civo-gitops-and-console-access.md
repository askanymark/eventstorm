# ADR 0007 — Civo GitOps and console access

**Status** Accepted

Terraform provisions the Civo development network, Kubernetes cluster and API firewall. Cilium enforces Kubernetes NetworkPolicies. The Civo cloud controller provisions the public load balancer from the Traefik Service. The Civo storage class backs PostgreSQL, Mosquitto and Redpanda. GitHub Actions publishes images to private GHCR packages after verification. Each environment promotion records the image digests from one source revision. Argo CD reconciles the environment values and the existing Helm release model from Git.

Traefik exposes the console hostname over TLS. Nginx authenticates browser requests through an OAuth2 Proxy sidecar and passes the verified user and groups to Fleet API. Network policies restrict Fleet API ingress to fleet-web, and Nginx rejects incoming identity headers on REST and SSE routes. Fleet API enforces the three roles and the same-origin rule for writes. The SSE connection cap and snapshot resync model carry over from ADR 0006. Public streams reconnect at least every five minutes to recheck the session.

Bootstrap uses the operator's dedicated kubeconfig and credentials from the deployment secret stores. Git holds environment configuration and image digests. Terraform state, registry pull credentials, database passwords, and OIDC secrets are stored separately.
