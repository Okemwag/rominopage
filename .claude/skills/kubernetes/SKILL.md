---
name: kubernetes
description: Conventions for SalesFlow's Kubernetes manifests on GKE — Kustomize base and overlays, Gateway API with Cloud Armor, Cloud SQL Auth Proxy sidecars, Workload Identity, restricted Pod Security, NetworkPolicies, probes, resources, HPA/PDB, Kyverno policies and validation. Use when changing infrastructure/k8s.
---

# Kubernetes (GKE)

## Layout
```
infrastructure/k8s/
  base/            namespace, service accounts, api, worker, scheduler, web, migrate job, network policies,
                   gateway + routes, HPA, PDB, external secrets; ConfigMaps are generated in kustomization.yaml
                   (hash suffix, so a config change rolls the pods)
  overlays/
    staging/       project/region patches, image digests, replicas, hostnames
    production/
  policies/        Kyverno 1.20 CEL policies (ValidatingPolicy, ImageValidatingPolicy), synced by Argo CD's platform app
```
`kustomize build infrastructure/k8s/overlays/<env>` must render with no errors. Overlays change only what differs by environment: images (`images:` with `digest:`), hostnames, Google project/region, replica counts, `APP_ENV`, resource sizes.

## Workloads
| Workload | Binary | DB role (SPEC §34.3) | Notes |
| --- | --- | --- | --- |
| `api` | `/app/api` | `salesflow_app` | Service :8080, public through the Gateway for `/v1/*` (webhooks, API) |
| `worker` | `/app/worker` | `salesflow_app` | no Service |
| `scheduler` | `/app/scheduler` | `salesflow_dispatcher` | outbox uses SKIP LOCKED, 2 replicas are safe |
| `web` | `node server.js` | none | public; `CRM_API_URL=http://api:8080` |
| `migrate` | `/app/migrate up` | `salesflow_migrator` | Argo CD Sync hook Job (wave 0) |

Database access goes through the **Cloud SQL Auth Proxy** as a native sidecar (`initContainers` with `restartPolicy: Always`) using IAM via Workload Identity; the app connects to `127.0.0.1:5432` with `sslmode=disable` (the proxy encrypts with mTLS). Passwords still apply (roles are built-in users).

## Every pod
- `automountServiceAccountToken: false` (none of our pods call the Kubernetes API); a dedicated KSA annotated with its Google service account.
- `securityContext`: `runAsNonRoot`, numeric `runAsUser`, `seccompProfile: RuntimeDefault`; containers `allowPrivilegeEscalation: false`, `readOnlyRootFilesystem: true`, `capabilities.drop: [ALL]`. `emptyDir` for `/tmp` (and `.next/cache` on web).
- Requests and limits on every container (memory limit = request; CPU limit omitted on purpose for latency, Kyverno requires memory limits).
- Probes: API liveness `/healthz`, readiness `/readyz`; web `/` readiness; workers have no HTTP and rely on restart on exit. `startupProbe` where boot is slow.
- `topologySpreadConstraints` across zones; PDB `minAvailable: 1` for api, web, worker.
- Labels: `app.kubernetes.io/{name,part-of,component}`; images by digest only.
- Graceful shutdown: `terminationGracePeriodSeconds` ≥ HTTP drain + 5 s; the binaries handle SIGTERM.

## Network
- Namespace `salesflow` labelled `pod-security.kubernetes.io/enforce: restricted`.
- `default-deny` for ingress and egress, then explicit allows: DNS to kube-dns; GKE metadata server (169.254.169.254:80, 169.254.169.252:988) for Workload Identity; egress 443 to public addresses only (RFC 1918, CGNAT and link-local excluded, against SSRF) and 3307 to Cloud SQL's private range `10.40.0.0/20` (pinned in Terraform `network.tf`); web → api:8080; Gateway → web:3000 and api:8080 from Google front-end ranges (`35.191.0.0/16`, `130.211.0.0/22`) and the proxy-only subnet; Prometheus (namespace `monitoring`) → metrics ports 9090–9092.
- Metrics: api, worker and scheduler expose a `metrics` container port (9090/9091/9092), scraped by the `PodMonitor` in `base/monitoring.yaml` (alert rules there too). Never add the metrics port to a Service behind the Gateway.
- The `monitoring` namespace (`infrastructure/k8s/monitoring`, base + per-environment overlay) holds Grafana's admin secret, Alertmanager's SMTP secret, dashboards and its NetworkPolicy; the charts themselves are platform Argo CD apps.
- Gateway API (`gke-l7-global-external-managed`), Google-managed certificates, HTTPS redirect, `GCPBackendPolicy` attaching Cloud Armor, `HealthCheckPolicy` to `/readyz`.

## Config and secrets
- Non-secret env in the generated `backend-config` (overlays merge their values); only variables the code reads (`backend/internal/platform/config`). `TRUST_PROXY_HEADERS=true` relies on Google's load balancer format (ADR 0009 §4).
- Secrets only through `ExternalSecret` → Secret Manager (see `secrets-management`). Never a plain `Secret` manifest in git.

## Validate
```bash
make k8s-validate   # kustomize build each overlay | kubeconform -strict (CRDs from the datree catalog) ; kyverno apply policies on the renders ; trivy config
```
