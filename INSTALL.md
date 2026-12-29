# Installation Guide

This guide installs the cert-manager Gigahost DNS-01 webhook using the plain Kubernetes manifests in `deploy/`.

## Prerequisites

1. A Kubernetes version supported by the cert-manager release you install.
2. `kubectl` access to the cluster.
3. A Gigahost API key with read/write access to the DNS zones used for certificates.
4. A registry accessible by the cluster, or a local image-loading process for your Kubernetes distribution.

The examples use cert-manager v1.22.0 and the `cert-manager` namespace. If your cert-manager installation uses a different cluster resource namespace, adjust the Secret and RBAC namespaces accordingly.

## Step 1: Install cert-manager

```bash
kubectl apply -f https://github.com/cert-manager/cert-manager/releases/download/v1.22.0/cert-manager.yaml
```

Wait for cert-manager and its CA injector:

```bash
kubectl wait --for=condition=Available --timeout=300s -n cert-manager \
  deployment/cert-manager \
  deployment/cert-manager-webhook \
  deployment/cert-manager-cainjector
```

## Step 2: Build and publish the webhook image

```bash
docker build -t certman-giga-webhook:latest .
docker tag certman-giga-webhook:latest YOUR_REGISTRY/certman-giga-webhook:latest
docker push YOUR_REGISTRY/certman-giga-webhook:latest
```

Replace `image: certman-giga-webhook:latest` in `deploy/deployment.yaml` with the pushed image reference. The manifest value is a placeholder; a cluster cannot pull an image that exists only on your workstation.

For a local cluster, load the image using the mechanism provided by that cluster instead of pushing it.

## Step 3: Create the API token Secret

For the default ClusterIssuer example:

```bash
kubectl create secret generic gigahost-api-token \
  --from-literal=api-token=YOUR_GIGAHOST_API_TOKEN \
  -n cert-manager
```

The equivalent manifest is in `deploy/secret-example.yaml`. Do not commit a real token to the repository.

For a namespaced Issuer, use the Issuer namespace instead; see Step 5.

## Step 4: Deploy the webhook

Apply the resources in this order:

The `domain-solver` ClusterRoleBinding in `deploy/rbac.yaml` targets the
`cert-manager` ServiceAccount in the `cert-manager` namespace. If your
cert-manager controller uses a different ServiceAccount, edit that binding's
subject name and namespace before applying the manifest.

```bash
kubectl apply -f deploy/rbac.yaml
kubectl apply -f deploy/pki.yaml
kubectl apply -f deploy/service.yaml
kubectl apply -f deploy/deployment.yaml
kubectl apply -f deploy/apiservice.yaml
```

The resources provide:

- `rbac.yaml`: Secret access, aggregated API server authentication, and permission for cert-manager to submit challenges.
- `pki.yaml`: a private CA and the webhook serving certificate.
- `service.yaml` and `deployment.yaml`: the HTTPS webhook endpoint on port 443.
- `apiservice.yaml`: registration of `v1alpha1.acme.gigahost.no` and CA-bundle injection.

After editing the image reference, you can also run `make deploy` to apply these five manifests.

Verify the installation:

```bash
kubectl wait --for=condition=Available --timeout=300s \
  -n cert-manager deployment/certman-giga-webhook
kubectl get certificate -n cert-manager
kubectl get apiservice v1alpha1.acme.gigahost.no
kubectl logs -n cert-manager deployment/certman-giga-webhook
```

The serving certificate must be Ready and the APIService must be Available before cert-manager can use the solver.

## Step 5: Configure an Issuer

### ClusterIssuer (default example)

Edit the email address in `deploy/issuer-example.yaml` and apply it:

```bash
kubectl apply -f deploy/issuer-example.yaml
```

The example is a ClusterIssuer. cert-manager reads its referenced Secret from the configured cluster resource namespace, which is `cert-manager` in this guide.

### Namespaced Issuer

For an Issuer in `default`, create the Secret in `default`:

```bash
kubectl create secret generic gigahost-api-token \
  --from-literal=api-token=YOUR_GIGAHOST_API_TOKEN \
  -n default
```

Grant the webhook ServiceAccount read access to that specific Secret in the Issuer namespace:

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: certman-giga-webhook:secret-reader
  namespace: default
rules:
  - apiGroups: [""]
    resources: ["secrets"]
    resourceNames: ["gigahost-api-token"]
    verbs: ["get"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: certman-giga-webhook:secret-reader
  namespace: default
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: certman-giga-webhook:secret-reader
subjects:
  - kind: ServiceAccount
    name: certman-giga-webhook
    namespace: cert-manager
```

Save and apply that RBAC manifest, then create the Issuer:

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

Repeat the Secret, Role, and RoleBinding pattern for each additional Issuer namespace. This avoids granting the webhook cluster-wide access to unrelated Secrets.

## Step 6: Request a certificate

For the default ClusterIssuer, edit and apply `deploy/certificate-example.yaml`:

```bash
kubectl apply -f deploy/certificate-example.yaml
kubectl get certificate wildcard-example-cert -w
```

The example requests both `example.com` and `*.example.com`. Replace these with domains hosted in a Gigahost DNS zone you control.

For a namespaced Issuer, set `spec.issuerRef.kind` to `Issuer` and use the Issuer name and namespace from Step 5.

Check issuance with:

```bash
kubectl describe certificate wildcard-example-cert
kubectl get challenge -A
kubectl logs -n cert-manager deployment/certman-giga-webhook
```

## Configuration Notes

- `apiTokenSecretRef.key` defaults to `api-token` when omitted.
- `ttl` defaults to 300 seconds.
- `apiToken` can contain an inline token, but a Secret reference is strongly recommended.
- `GROUP_NAME` defaults to `acme.gigahost.no`; keep it equal to the Issuer's `groupName`.
- The solver name is `gigahost`.
- There is no webhook `propagationTimeout` option. cert-manager performs its own DNS propagation checks.

## Monitoring

The API server exposes Prometheus metrics at `/metrics` on its HTTPS port, 443. The Gigahost series include:

- `gigahost_dns_records_created_total`
- `gigahost_dns_records_deleted_total`
- `gigahost_api_call_duration_seconds_bucket`
- `gigahost_api_call_duration_seconds_sum`
- `gigahost_api_call_duration_seconds_count`

The endpoint uses the aggregated API server's authentication and authorization. A scrape without suitable credentials can receive 401 or 403; configure Prometheus using your cluster's standard aggregated API server scrape and CA settings.

## Troubleshooting

### cert-manager is forbidden from creating gigahost challenges

The `domain-solver` ClusterRoleBinding must target the ServiceAccount named in
the error, not the webhook's ServiceAccount. For a Helm installation, set
`certManager.serviceAccountNamespace` and `certManager.releaseName` (or
`certManager.serviceAccountName` for a custom name)
as described in the [chart README](charts/certman-giga/README.md#cert-manager-controller-permissions).
For the plain manifests, update the subject in `deploy/rbac.yaml` and reapply it.

For example, verify the account `certman/certman-cert-manager` with:

```bash
kubectl auth can-i create gigahost.acme.gigahost.no \
  --as=system:serviceaccount:certman:certman-cert-manager
```

The result should be `yes`; the caller needs impersonation privileges to run
this check. cert-manager uses `create` for both presenting and cleaning up
challenges.

### APIService is not Available

```bash
kubectl describe apiservice v1alpha1.acme.gigahost.no
kubectl get certificate -n cert-manager
kubectl logs -n cert-manager deployment/certman-giga-webhook
```

Check that the serving certificate is Ready, the Service selects the webhook pod, and the CA injector is running.

### Secret not found

For a ClusterIssuer, verify the Secret is in cert-manager's cluster resource namespace. For a namespaced Issuer, verify it is in the Issuer namespace and that the RoleBinding grants `get` to the `certman-giga-webhook` ServiceAccount.

### Gigahost returns Unauthorized

Verify that the API key is active, has DNS read/write permission, and can access the zone. API keys can be restricted to specific zone IDs; see the [Gigahost API documentation](https://gigahost.no/en/api-dokumentasjon).

### Certificate remains pending during DNS validation

Confirm that the domain is delegated to Gigahost nameservers and that the TXT record is publicly visible:

```bash
dig TXT _acme-challenge.example.com
```

cert-manager performs the propagation check. The webhook does not accept a `propagationTimeout` field; allow for the configured TXT TTL and check the Challenge events for the current failure.

### Enable debug logging

Add cert-manager's verbosity flag to the container args in `deploy/deployment.yaml`:

```yaml
args:
  - --tls-cert-file=/tls/tls.crt
  - --tls-private-key-file=/tls/tls.key
  - --v=4
```

The webhook does not use a `LOG_LEVEL` environment variable.

## Tests

```bash
make test
make vet
make lint
```

The default tests use a mocked Gigahost HTTP API and do not issue real certificates. Before production use, also run the cert-manager DNS-01 provider conformance suite against a disposable Gigahost zone and API key.

## Uninstallation

Delete the webhook resources when they are no longer needed:

```bash
kubectl delete -f deploy/apiservice.yaml
kubectl delete -f deploy/deployment.yaml
kubectl delete -f deploy/service.yaml
kubectl delete -f deploy/pki.yaml
kubectl delete -f deploy/rbac.yaml
```

Remove the API token Secret separately if it is no longer used:

```bash
kubectl delete secret gigahost-api-token -n cert-manager
```

For a namespaced Issuer, also remove its namespace-specific Secret, Role, RoleBinding, Issuer, and Certificate resources.
