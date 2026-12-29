# certman-giga

A cert-manager DNS-01 webhook for Gigahost. It creates and removes TXT records through the Gigahost API so cert-manager can issue and renew certificates, including wildcard certificates.

## Features

- DNS-01 challenge presentation and targeted cleanup
- Idempotent challenge presentation for concurrent certificate requests
- Kubernetes aggregated API service with cert-manager-issued serving certificates
- OpenTelemetry instrumentation exposed through the API server's Prometheus endpoint
- Unit tests with a mocked Gigahost API and real solver helper tests

## Prerequisites

- A Kubernetes version supported by the installed cert-manager release
- cert-manager v1.22.x, including its CA injector
- A Gigahost API key with read/write permission for DNS zones
- Go 1.27.5 or newer for development
- Docker or another OCI image builder for container builds

## Installation

### Option A: Install using Helm (Recommended)

```bash
# Add the Helm repository
helm repo add eskaufel https://eskaufel.github.io/certman-giga
helm repo update

# Create API token secret
kubectl create secret generic gigahost-api-token \
  --from-literal=api-token=YOUR_GIGAHOST_API_TOKEN \
  -n cert-manager

# Install the chart
helm install certman-giga eskaufel/certman-giga \
  --set gigahost.apiTokenSecretRef.name=gigahost-api-token \
  --namespace cert-manager
```

Or install directly from OCI registry:

```bash
helm install certman-giga oci://ghcr.io/eskaufel/charts/certman-giga \
  --set gigahost.apiTokenSecretRef.name=gigahost-api-token \
  --namespace cert-manager
```

The chart uses cert-manager's self-signed issuer to create a private CA and
webhook serving certificate automatically; no existing TLS certificate or DNS
validation is needed. cert-manager and its CA injector must already be running.
To install the webhook in another namespace, change `--namespace`. If cert-manager's cluster resource namespace differs
from the release namespace, set `certManager.namespace` to that namespace and
create the ClusterIssuer API token Secret there. cert-manager's cluster resource
namespace defaults to `cert-manager`. See the [chart README](charts/certman-giga/README.md)
for an example and upgrade considerations.

### Option B: Deploy using kubectl

The manifests use `certman-giga-webhook:latest` as a placeholder. Build and push the image to a registry accessible by the cluster, then replace the image in `deploy/deployment.yaml` before applying it.

#### 1. Install cert-manager

```bash
kubectl apply -f https://github.com/cert-manager/cert-manager/releases/download/v1.22.0/cert-manager.yaml
kubectl wait --for=condition=Available --timeout=300s -n cert-manager \
  deployment/cert-manager \
  deployment/cert-manager-webhook \
  deployment/cert-manager-cainjector
```

#### 2. Create the API token Secret

For the default ClusterIssuer example, create the Secret in cert-manager's cluster resource namespace (`cert-manager` by default):

```bash
kubectl create secret generic gigahost-api-token \
  --from-literal=api-token=YOUR_GIGAHOST_API_TOKEN \
  -n cert-manager
```

Use a Gigahost API key rather than an interactive session token. See the [Gigahost API documentation](https://gigahost.no/en/api-dokumentasjon) for API-key permissions and rotation.

For a namespaced Issuer, create the Secret in the Issuer's namespace and grant the webhook ServiceAccount `get` access to that Secret with a Role and RoleBinding in the same namespace. See [INSTALL.md](INSTALL.md) for the complete example.

#### 3. Deploy the webhook

```bash
kubectl apply -f deploy/rbac.yaml
kubectl apply -f deploy/pki.yaml
kubectl apply -f deploy/service.yaml
kubectl apply -f deploy/deployment.yaml
kubectl apply -f deploy/apiservice.yaml
```

`deploy/pki.yaml` creates a private CA and the serving certificate. `deploy/apiservice.yaml` registers `v1alpha1.acme.gigahost.no` and uses cert-manager's CA injector to populate its CA bundle.

Verify the deployment and API service:

```bash
kubectl wait --for=condition=Available --timeout=300s \
  -n cert-manager deployment/certman-giga-webhook
kubectl get apiservice v1alpha1.acme.gigahost.no
kubectl get certificate -n cert-manager
```

#### 4. Create a ClusterIssuer

Edit `deploy/issuer-example.yaml` with your ACME email address, then apply it:

```bash
kubectl apply -f deploy/issuer-example.yaml
```

The example uses a ClusterIssuer so its `gigahost-api-token` Secret is read from `cert-manager`. If cert-manager is configured with a different cluster resource namespace, place the Secret there and adjust the namespace-scoped RBAC accordingly.

#### 5. Request a certificate

Edit the DNS names in `deploy/certificate-example.yaml`, then apply it:

```bash
kubectl apply -f deploy/certificate-example.yaml
kubectl get certificate -w
```

## Helm Chart

The Helm chart is located in `charts/certman-giga/`. See the [chart README](charts/certman-giga/README.md) for detailed configuration options.

### Key Helm Values

| Parameter | Description | Default |
|-----------|-------------|---------|
| `gigahost.apiTokenSecretRef.name` | Existing secret with API token | `""` |
| `gigahost.apiToken` | API token (creates secret) | `""` |
| `gigahost.groupName` | Webhook group name | `acme.gigahost.no` |
| `gigahost.ttl` | DNS record TTL | `300` |
| `tls.create` | Create a private CA and serving certificate with cert-manager | `true` |
| `tls.secretName` | Serving certificate Secret name | release fullname + `-webhook-tls` |
| `certManager.namespace` | cert-manager cluster resource namespace for ClusterIssuer Secrets and their RBAC | Release namespace |
| `certManager.releaseName` | cert-manager Helm release name, used to derive its controller ServiceAccount | `cert-manager` |
| `certManager.serviceAccountNamespace` | Namespace of the cert-manager controller ServiceAccount | Release namespace |
| `certManager.serviceAccountName` | Override the derived cert-manager controller ServiceAccount name | `""` (derived) |
| `createIssuerExample` | Create example ClusterIssuer | `false` |

## Publishing

This project uses GitHub Actions to automatically publish:

- **Docker images** to GitHub Container Registry (`ghcr.io/eskaufel/certman-giga`)
- **Helm charts** to both GitHub Pages (`https://eskaufel.github.io/certman-giga`) and GHCR as OCI artifacts

Before publishing the Helm repository, a repository administrator must enable GitHub Pages in **Settings → Pages** and select **GitHub Actions** as the build and deployment source. After changing this setting, rerun the failed release workflow or dispatch it manually.

Publishing is triggered on:
- Push to `main` branch
- Git tags matching `v*` (e.g., `v1.0.0`)
- Manual workflow dispatch

## Configuration

The webhook reads its API group from `GROUP_NAME`, defaulting to `acme.gigahost.no`. The Issuer's `groupName` and `solverName` must match the deployment and the solver name `gigahost`.

| Field | Description | Default |
|-------|-------------|---------|
| `apiToken` | Inline Gigahost API token; avoid in shared or production Issuers | - |
| `apiTokenSecretRef.name` | Name of the Secret containing the API token | - |
| `apiTokenSecretRef.key` | Key within the Secret | `api-token` |
| `ttl` | TTL for created TXT records in seconds | `300` |

Either `apiToken` or `apiTokenSecretRef.name` is required. Secret references are resolved in the namespace supplied by cert-manager: the Issuer namespace for a namespaced Issuer, or the configured cluster resource namespace for a ClusterIssuer.

DNS propagation checks are performed by cert-manager. The webhook does not support a `propagationTimeout` configuration field.

## Metrics

The aggregated API server exposes Prometheus metrics over its HTTPS port (`443`) at `/metrics`. Use your cluster's authenticated and authorized scrape configuration for aggregated API servers.

| OpenTelemetry instrument | Prometheus metric |
|--------------------------|-------------------|
| `gigahost.dns.records.created` | `gigahost_dns_records_created_total` |
| `gigahost.dns.records.deleted` | `gigahost_dns_records_deleted_total` |
| `gigahost.api.call.duration` | `gigahost_api_call_duration_seconds` |

The duration metric is a histogram and also produces the usual `_bucket`, `_sum`, and `_count` series.

## Development

```bash
make build
make test
make vet
make lint
make docker-build
```

`make deploy` applies the RBAC, PKI, Service, Deployment, and APIService manifests. It does not build or push the image, create the API token Secret, or create an Issuer.

## Architecture

The solver implements cert-manager's `webhook.Solver` interface:

1. `Present` resolves the challenge's relative TXT record name and creates the record if the same value is not already present.
2. `CleanUp` deletes only records matching both the challenge name and key, preserving concurrent challenges.
3. Kubernetes and Gigahost calls use the context supplied with the cert-manager challenge request.

The deployment registers an aggregated `APIService`, not an admission webhook. cert-manager submits challenge payloads to the `gigahost` resource in the `acme.gigahost.no` API group.

## Gigahost API

The client uses base URL `https://api.gigahost.no/api/v0`, Bearer authentication, and JSON request bodies:

- `GET /dns/zones` - list DNS zones
- `GET /dns/zones/{zone_id}/records` - list records in a zone
- `POST /dns/zones/{zone_id}/records` - create a DNS record
- `DELETE /dns/zones/{zone_id}/records/{record_id}?name={record_name}&type=TXT` - delete a specific record

The `name` and `type` query parameters are required by Gigahost for deletion. Record names are relative to the zone, and TXT values are sent without surrounding quotes.

See the current [Gigahost DNS API reference](https://docs.gigahost.no/api/dns) and [API examples](https://docs.gigahost.no/api/examples).

## License

See the LICENSE file for details.
