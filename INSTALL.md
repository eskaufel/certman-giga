# Installation Guide

This guide walks you through installing and configuring the cert-manager Gigahost DNS webhook.

## Prerequisites

1. **Kubernetes cluster** - Version 1.21 or later
2. **cert-manager** - Version 1.13.0 or later must be installed
3. **Gigahost API token** - Obtain from your Gigahost account

## Step 1: Install cert-manager

If cert-manager is not already installed:

```bash
kubectl apply -f https://github.com/cert-manager/cert-manager/releases/download/v1.13.3/cert-manager.yaml
```

Wait for cert-manager to be ready:

```bash
kubectl wait --for=condition=Available --timeout=300s \
  -n cert-manager deployment/cert-manager-webhook
```

## Step 2: Build and Deploy the Webhook

### Build the Docker image

```bash
# Build the image
docker build -t certman-giga-webhook:latest .

# Tag and push to your registry
docker tag certman-giga-webhook:latest your-registry/certman-giga-webhook:latest
docker push your-registry/certman-giga-webhook:latest
```

### Deploy to Kubernetes

```bash
# Create namespace if not exists (cert-manager usually creates this)
kubectl create namespace cert-manager --dry-run=client -o yaml | kubectl apply -f -

# Deploy RBAC resources
kubectl apply -f deploy/rbac.yaml

# Deploy the service
kubectl apply -f deploy/service.yaml

# Update deployment image if needed, then deploy
kubectl apply -f deploy/deployment.yaml
```

## Step 3: Create API Token Secret

Create a secret containing your Gigahost API token:

```bash
kubectl create secret generic gigahost-api-token \
  --from-literal=api-token=YOUR_GIGAHOST_API_TOKEN \
  -n cert-manager
```

Or using a YAML file:

```yaml
# deploy/secret.yaml
apiVersion: v1
kind: Secret
metadata:
  name: gigahost-api-token
  namespace: cert-manager
type: Opaque
stringData:
  api-token: "YOUR_GIGAHOST_API_TOKEN"
```

```bash
kubectl apply -f deploy/secret.yaml
```

## Step 4: Create an Issuer

Create a cert-manager Issuer or ClusterIssuer:

### For namespace-scoped Issuer:

```yaml
# issuer.yaml
apiVersion: cert-manager.io/v1
kind: Issuer
metadata:
  name: gigahost-issuer
  namespace: default
spec:
  acme:
    # Use Let's Encrypt production server
    server: https://acme-v02.api.letsencrypt.org/directory
    
    # Your email address for ACME account
    email: your-email@example.com
    
    # Secret to store ACME account private key
    privateKeySecretRef:
      name: gigahost-issuer-account-key
    
    solvers:
      - dns01:
          webhook:
            # Must match the GROUP_NAME in deployment
            groupName: acme.gigahost.no
            solverName: gigahost
            config:
              # Reference to the API token secret
              apiTokenSecretRef:
                name: gigahost-api-token
                key: api-token
              # TTL for DNS records (optional, default: 300)
              ttl: 300
              # Propagation timeout (optional, default: 120)
              propagationTimeout: 120
```

### For cluster-wide ClusterIssuer:

```yaml
# cluster-issuer.yaml
apiVersion: cert-manager.io/v1
kind: ClusterIssuer
metadata:
  name: gigahost-cluster-issuer
spec:
  acme:
    server: https://acme-v02.api.letsencrypt.org/directory
    email: your-email@example.com
    privateKeySecretRef:
      name: gigahost-cluster-issuer-account-key
    solvers:
      - dns01:
          webhook:
            groupName: acme.gigahost.no
            solverName: gigahost
            config:
              apiTokenSecretRef:
                # For ClusterIssuer, secret must be in cert-manager namespace
                name: gigahost-api-token
                key: api-token
              ttl: 300
```

**Important for ClusterIssuer**: The secret referenced must be in the `cert-manager` namespace.

Apply the Issuer:

```bash
kubectl apply -f issuer.yaml
```

## Step 5: Request a Certificate

Create a Certificate resource:

```yaml
# certificate.yaml
apiVersion: cert-manager.io/v1
kind: Certificate
metadata:
  name: example-cert
  namespace: default
spec:
  # Name of the secret where certificate will be stored
  secretName: example-cert-tls
  
  # Reference to the issuer
  issuerRef:
    name: gigahost-issuer
    kind: Issuer
  
  # Domains to include in the certificate
  dnsNames:
    - "example.com"
    - "*.example.com"  # Wildcard domain
  
  # Certificate validity period
  duration: 2160h # 90 days
  renewBefore: 360h # 15 days before expiry
```

Apply the certificate:

```bash
kubectl apply -f certificate.yaml
```

## Step 6: Verify Installation

Check certificate status:

```bash
kubectl describe certificate example-cert
```

Check for successful issuance:

```bash
kubectl get certificate example-cert
```

Expected output:
```
NAME           READY   SECRET             AGE
example-cert   True    example-cert-tls   5m
```

View webhook logs:

```bash
kubectl logs -n cert-manager deployment/certman-giga-webhook
```

## Using the Certificate

Once issued, the certificate is stored in the specified secret and can be used in your applications:

### With an Ingress:

```yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: example-ingress
spec:
  tls:
    - hosts:
        - example.com
        - "*.example.com"
      secretName: example-cert-tls
  rules:
    - host: example.com
      http:
        paths:
          - path: /
            pathType: Prefix
            backend:
              service:
                name: my-service
                port:
                  number: 80
```

### With a Service (LoadBalancer):

```yaml
apiVersion: v1
kind: Service
metadata:
  name: my-service
  annotations:
    service.beta.kubernetes.io/aws-load-balancer-ssl-cert: example-cert-tls
spec:
  type: LoadBalancer
  ports:
    - port: 443
      targetPort: 8080
      protocol: TCP
```

## Troubleshooting

### Certificate not issuing

1. Check cert-manager logs:
   ```bash
   kubectl logs -n cert-manager deployment/cert-manager
   ```

2. Check webhook logs:
   ```bash
   kubectl logs -n cert-manager deployment/certman-giga-webhook
   ```

3. Check the CertificateRequest:
   ```bash
   kubectl get certificaterequest
   kubectl describe certificaterequest <request-name>
   ```

4. Check the Challenge:
   ```bash
   kubectl get challenge
   kubectl describe challenge <challenge-name>
   ```

### Common Issues

- **"Secret not found"**: Ensure the API token secret exists in the correct namespace
- **"Unauthorized"**: Verify your Gigahost API token is valid
- **"DNS propagation timeout"**: Increase `propagationTimeout` in the solver config
- **"Webhook not reachable"**: Check webhook service and deployment are running

### Enable Debug Logging

Update the webhook deployment to enable debug logging:

```yaml
env:
  - name: GROUP_NAME
    value: "acme.gigahost.no"
  - name: LOG_LEVEL
    value: "debug"
```

## Monitoring

The webhook exposes OpenTelemetry metrics that can be scraped by Prometheus:

- `gigahost_dns_records_created_total` - Number of DNS records created
- `gigahost_dns_records_deleted_total` - Number of DNS records deleted
- `gigahost_api_call_duration_seconds` - API call duration histogram

Add a ServiceMonitor for Prometheus Operator:

```yaml
apiVersion: monitoring.coreos.com/v1
kind: ServiceMonitor
metadata:
  name: certman-giga-webhook
  namespace: cert-manager
spec:
  selector:
    matchLabels:
      app: certman-giga-webhook
  endpoints:
    - port: https
      scheme: https
      tlsConfig:
        insecureSkipVerify: true
```

## Uninstallation

To remove the webhook:

```bash
kubectl delete -f deploy/deployment.yaml
kubectl delete -f deploy/service.yaml
kubectl delete -f deploy/rbac.yaml
kubectl delete secret gigahost-api-token -n cert-manager
```
