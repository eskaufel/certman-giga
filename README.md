# certman-giga

A cert-manager DNS-Validation webhook for Gigahost API that enables automatic SSL certificate issuance using DNS-01 ACME challenges.

## Features

- 🔐 DNS-01 challenge validation for wildcard certificates
- 📊 OpenTelemetry instrumentation with metrics
- 🚀 Kubernetes-native deployment
- ✅ Comprehensive integration tests
- 🔄 Automatic DNS record cleanup

## Metrics

The webhook exposes the following OpenTelemetry metrics:

- `gigahost.dns.records.created` - Counter for DNS records created
- `gigahost.dns.records.deleted` - Counter for DNS records deleted
- `gigahost.api.call.duration` - Histogram of API call durations

## Prerequisites

- Kubernetes cluster with cert-manager installed
- Gigahost API token
- Go 1.21+ (for development)

## Installation

### 1. Deploy the webhook

```bash
kubectl apply -f deploy/rbac.yaml
kubectl apply -f deploy/service.yaml
kubectl apply -f deploy/deployment.yaml
```

### 2. Create API token secret

```bash
kubectl create secret generic gigahost-api-token \
  --from-literal=api-token=YOUR_GIGAHOST_API_TOKEN \
  -n cert-manager
```

### 3. Create an Issuer or ClusterIssuer

```yaml
apiVersion: cert-manager.io/v1
kind: Issuer
metadata:
  name: gigahost-issuer
  namespace: default
spec:
  acme:
    server: https://acme-v02.api.letsencrypt.org/directory
    email: your-email@example.com
    privateKeySecretRef:
      name: gigahost-issuer-account-key
    solvers:
      - dns01:
          webhook:
            groupName: acme.gigahost.no
            solverName: gigahost
            config:
              apiTokenSecretRef:
                name: gigahost-api-token
                key: api-token
              ttl: 300
```

### 4. Request a certificate

```yaml
apiVersion: cert-manager.io/v1
kind: Certificate
metadata:
  name: example-cert
  namespace: default
spec:
  secretName: example-cert-tls
  issuerRef:
    name: gigahost-issuer
  dnsNames:
    - "example.com"
    - "*.example.com"
```

## Configuration Options

| Field | Description | Default |
|-------|-------------|---------|
| `apiToken` | Gigahost API token (not recommended, use secret) | - |
| `apiTokenSecretRef` | Reference to Kubernetes secret containing API token | - |
| `apiTokenSecretRef.name` | Name of the secret | - |
| `apiTokenSecretRef.key` | Key in the secret | `api-token` |
| `ttl` | TTL for DNS records in seconds | 300 |
| `propagationTimeout` | Maximum time to wait for DNS propagation | 120 |

## Development

### Build

```bash
make build
```

### Run tests

```bash
make test
```

### Build Docker image

```bash
make docker-build
```

### Run linter

```bash
make lint
```

## Architecture

The webhook implements the cert-manager DNS provider interface with two main operations:

1. **Present**: Creates a TXT record for ACME challenge validation
2. **CleanUp**: Removes the TXT record after validation

The implementation includes:
- Gigahost API client with retry logic
- OpenTelemetry instrumentation for observability
- Kubernetes RBAC for secure secret access
- Integration tests with mocked API

## API Documentation

The webhook uses the Gigahost API (base URL: `https://api.gigahost.no/api/v0`):
- `GET /dns/zones` - List DNS zones
- `GET /dns/zones/{zone_id}/records` - List DNS records for a zone
- `PUT /dns/zones/{zone_id}/records` - Create DNS record
- `DELETE /dns/zones/{zone_id}/records/{record_id}` - Delete DNS record

See the [official Gigahost API documentation](https://gigahost.no/api-dokumentasjon) for more details.

## License

See LICENSE file for details.
