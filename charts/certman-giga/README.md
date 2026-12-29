# certman-giga Helm Chart

A Helm chart for deploying the certman-giga cert-manager webhook for Gigahost DNS validation.

## Prerequisites

- Kubernetes 1.19+
- Helm 3.0+
- cert-manager installed in the cluster

## Installing the Chart

To install the chart with the release name `my-release`:

```bash
helm install my-release oci://ghcr.io/eskaufel/charts/certman-giga
```

Or from the GitHub Pages repository:

```bash
helm repo add eskaufel https://eskaufel.github.io/certman-giga
helm install my-release eskaufel/certman-giga
```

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
| `certManager.namespace` | cert-manager namespace | `cert-manager` |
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
  --set gigahost.apiTokenSecretRef.name=gigahost-api-token
```

### Using Helm to create the secret (not recommended for production)

```bash
helm install certman-giga oci://ghcr.io/eskaufel/charts/certman-giga \
  --set gigahost.apiToken=YOUR_TOKEN
```

### With example ClusterIssuer

```bash
helm install certman-giga oci://ghcr.io/eskaufel/charts/certman-giga \
  --set gigahost.apiTokenSecretRef.name=gigahost-api-token \
  --set createIssuerExample=true \
  --set issuerEmail=your-email@example.com
```

## Uninstalling the Chart

```bash
helm uninstall my-release
```
