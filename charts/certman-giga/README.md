# certman-giga Helm Chart

A Helm chart for deploying the certman-giga cert-manager webhook for Gigahost DNS validation.

## Prerequisites

- Kubernetes 1.19+
- Helm 3.0+
- cert-manager installed in the cluster

## Installing the Chart

To install the chart with the release name `my-release`:

```bash
helm install my-release oci://ghcr.io/eskaufel/charts/certman-giga \
  --namespace cert-manager
```

Or from the GitHub Pages repository:

```bash
helm repo add eskaufel https://eskaufel.github.io/certman-giga
helm install my-release eskaufel/certman-giga --namespace cert-manager
```

The webhook runs in the Helm release namespace (`--namespace`), which must
already exist. The TLS secret must also be in that namespace. Set
`certManager.namespace` to cert-manager's configured **cluster resource
namespace** (the `--cluster-resource-namespace` setting, `cert-manager` by
default). The chart creates its API token Secret, Role and RoleBinding there
for ClusterIssuers, even when the webhook runs in another namespace. Existing
token Secrets used by ClusterIssuers must be created there as well.

For example, to run the webhook in `webhooks` while cert-manager uses `pki`
as its cluster resource namespace:

```bash
helm install my-release oci://ghcr.io/eskaufel/charts/certman-giga \
  --namespace webhooks --create-namespace \
  --set certManager.namespace=pki \
  --set gigahost.apiTokenSecretRef.name=gigahost-api-token
```

For namespaced Issuers, the token Secret belongs in the Issuer's namespace;
grant the webhook ServiceAccount access there separately as described in
[INSTALL.md](../../INSTALL.md).

On upgrades from earlier chart versions, workloads move to the release
namespace if it differs from `certManager.namespace`. Ensure the TLS Secret
exists in the release namespace before upgrading; moving the workload may
interrupt service.

## Configuration

The following table lists the configurable parameters of the certman-giga chart and their default values.

| Parameter | Description | Default |
|-----------|-------------|---------|
| `replicaCount` | Number of webhook replicas | `1` |
| `image.repository` | Image repository | `ghcr.io/eskaufel/certman-giga` |
| `image.tag` | Image tag | `latest` |
| `image.pullPolicy` | Image pull policy | `IfNotPresent` |
| `serviceAccount.create` | Create service account | `true` |
| `serviceAccount.name` | Service account name | `""` (generated) |
| `gigahost.groupName` | Webhook group name | `acme.gigahost.no` |
| `gigahost.apiTokenSecretRef.name` | Existing secret name for API token | `""` |
| `gigahost.apiTokenSecretRef.key` | Key in secret for API token | `api-token` |
| `gigahost.apiToken` | API token (creates secret, not recommended) | `""` |
| `gigahost.ttl` | DNS record TTL in seconds | `300` |
| `gigahost.propagationTimeout` | DNS propagation timeout | `120` |
| `tls.secretName` | TLS secret name | `""` (generated) |
| `certManager.namespace` | cert-manager cluster resource namespace for ClusterIssuer Secrets and their RBAC | `cert-manager` |
| `createIssuerExample` | Create example ClusterIssuer | `false` |
| `issuerEmail` | Email for ACME account | `""` |

## Example Usage

### Using an existing secret (recommended)

```bash
# Create the API token secret first
kubectl create secret generic gigahost-api-token \
  --from-literal=api-token=YOUR_TOKEN \
  -n cert-manager

# Install the chart
helm install certman-giga oci://ghcr.io/eskaufel/charts/certman-giga \
  --namespace cert-manager \
  --set gigahost.apiTokenSecretRef.name=gigahost-api-token
```

### Using Helm to create the secret (not recommended for production)

```bash
helm install certman-giga oci://ghcr.io/eskaufel/charts/certman-giga \
  --namespace cert-manager \
  --set gigahost.apiToken=YOUR_TOKEN
```

### With example ClusterIssuer

```bash
helm install certman-giga oci://ghcr.io/eskaufel/charts/certman-giga \
  --namespace cert-manager \
  --set gigahost.apiTokenSecretRef.name=gigahost-api-token \
  --set createIssuerExample=true \
  --set issuerEmail=your-email@example.com
```

## Uninstalling the Chart

```bash
helm uninstall my-release --namespace cert-manager
```
