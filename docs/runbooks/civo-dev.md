# Civo development deployment

## Provision the cluster

1. Confirm the Civo project, region, and monthly spending ceiling.
2. Select an available K3s version in that region. Run `civo size ls --filter kubernetes --region <CIVO_REGION>`. Copy a selectable x86-64 Kubernetes SKU from the output into `node_size`.
3. Estimate the cost of the node pool, one load balancer, and three persistent volumes. The environment starts with 10 simulator pods.
4. Set `CIVO_TOKEN` from the deployment secret store.
5. Set `region`, `kubernetes_version`, `node_size`, `node_count`, and `admin_cidrs` in an untracked Terraform variables file. Use the approved operator source CIDRs for `admin_cidrs`.
6. Run `terraform -chdir=deploy/terraform/civo-dev init`.
7. Run `terraform -chdir=deploy/terraform/civo-dev plan -out=eventstorm.tfplan`.
8. Review the estimated cost and planned changes. After approval, apply the saved plan with `terraform -chdir=deploy/terraform/civo-dev apply eventstorm.tfplan`.
9. Export the Civo kubeconfig to a file with mode `0600`. Set `EVENTSTORM_KUBECONFIG` to that file. Set `EVENTSTORM_KUBE_CONTEXT` to the verified Civo context.
10. Run `sh scripts/civo-bootstrap.sh platform`. This command installs Argo CD, cert-manager, and Traefik. It also creates the application namespaces and initial PostgreSQL Secrets.
11. Verify that Cilium runs on the cluster. Verify that the `civo-volume` StorageClass exists. Verify that the Traefik Service has a public load balancer.

Use an operator port-forward to access Argo CD. For local Terraform state, assign one operator to apply changes. After each successful Terraform change, save an encrypted copy of the state in access-controlled storage. If you must recover local state, restore the latest backup in the Terraform directory. Review a refresh-only plan before you apply more changes.

## Configure sign-in and promote a release

1. Register a confidential OIDC client with the callback URI `https://<console-host>/oauth2/callback`. Enable PKCE S256. Configure the provider to return the user's email and role groups in the configured claim. Use group names or IDs that contain no commas.
2. Set `host`, `issuerURL`, `groupsClaim`, and the three distinct role group names in [the environment values](../../deploy/gitops/civo-dev/values.yaml). If the provider requires a custom set of scopes, set `consoleAccess.scope` to a space-separated list.
3. In `eventstorm-fleet`, create the `eventstorm-console-oidc` Secret with keys `OAUTH2_PROXY_CLIENT_ID`, `OAUTH2_PROXY_CLIENT_SECRET`, and `OAUTH2_PROXY_COOKIE_SECRET`. Generate 32 random bytes for the cookie secret. Encode them with URL-safe base64.
4. Create the `eventstorm-ghcr` Secret in `eventstorm-fleet`, `eventstorm-processing`, `eventstorm-streaming`, and `eventstorm-devices`. Use type `kubernetes.io/dockerconfigjson`. Load the `.dockerconfigjson` key from a protected file with a read-only credential for all six GHCR packages.
5. If the Git repository is private, add its read-only repository credential to Argo CD.
6. Download the `civo-dev-images` artifact from a successful `master` CI run. Verify that all six GHCR packages are private. Replace [the environment image values](../../deploy/gitops/civo-dev/images.yaml) with the artifact in a PR.
7. After review, merge the environment values and image promotion. Run `sh scripts/civo-bootstrap.sh application`.
8. Verify that Argo CD reports the application as synced and healthy. Verify that the pods pull the expected image digests.

## Publish and verify the console

1. Point the approved hostname to the Traefik load balancer.
2. From an unrelated pod, verify that Fleet API, PostgreSQL, MQTT, and Redpanda reject direct connections. Verify that fleet-web can reach Fleet API.
3. Set `consoleIngress.enabled=true` and `consoleIngress.acmeEmail` in a reviewed Git change. After Argo CD syncs, wait for the `fleet-console-tls` Certificate in `eventstorm-fleet` to become Ready. HTTP port 80 serves ACME challenges. The console uses HTTPS on port 443.
4. Verify that anonymous REST and SSE requests return 401. Verify that requests with a client-supplied `X-EventStorm-User` or `X-EventStorm-Groups` header return 403.
5. With a demo account, verify that reads and streams work and writes return 403. With a fleet operator account, verify that you can create and assign deliveries and that vehicle registration returns 403. With a simulation operator account, verify that you can also register vehicles. With a valid session, verify that a POST from a different origin returns 403.
6. Run the browser delivery workflow as a simulation operator. Verify live vehicle positions, broker publication, vehicle acknowledgement, and delivery completion.
7. Interrupt and restore browser networking. Verify that the console resynchronises. Redeploy `fleet-api`. Verify that the completed delivery is still present.

For a secured kind test, use a test OIDC issuer that Chromium and the cluster can reach. If the issuer uses a private CA, set `consoleAccess.providerCASecret` to the Secret that contains `ca.crt`. For a locally issued console certificate, create the TLS Secret and set `consoleIngress.issueCertificate=false`. If you forward HTTPS on a non-standard port, include the port in `consoleAccess.publicOrigin`.

## Rotate credentials

1. Update `eventstorm-ghcr` in all four namespaces. Verify a new image pull. Revoke the old GHCR credential.
2. Update `eventstorm-console-oidc`. Restart `fleet-web` so it loads the new Secret. If you change the cookie secret, users must sign in again.

## Roll back an application release

1. If the release changed the database schema, check compatibility with the prior images.
2. Revert the image promotion commit.
3. Verify that Argo CD syncs the prior digest set.

## Remove the deployment

1. Disable public ingress. Remove the DNS record.
2. Back up PostgreSQL and the persistent volumes. Verify the backups.
3. Remove the Argo CD Application without cascading deletion.
4. Uninstall Traefik. Verify that Civo releases the load balancer.
5. Review the Terraform destroy plan. Confirm approval to dispose of persistent data before you destroy the cluster.
