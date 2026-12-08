# ADR 0010: Self-hosted observability and runtime security

Status: accepted (2026-12-08). Extends ADR 0009. Skills: `observability`, `security-scanning`, `kubernetes`.

## Context
ADR 0009 sent logs to Cloud Logging and planned Google Managed Prometheus, but the backend exported no metrics, there were no dashboards, and nothing watched running containers. The owner asked for Prometheus, Grafana and Loki, and for the DevSecOps practices in the brief: shift-left guardrails, fast PR feedback with deep nightly scans, policy as code, runtime detection, threat modelling and security champions.

## Decisions
1. **Metrics in the app.** Each backend process serves Prometheus metrics on an internal port (api 9090, worker 9091, scheduler 9092; `METRICS_ADDR` overrides), never through the Gateway. A NetworkPolicy admits only Prometheus. Labels are bounded (route *pattern*, method, status, queue), so no IDs or personal data become series. Metrics: HTTP rate/latency/status, DB pool, River jobs by queue and state, outbox backlog and age.
2. **Self-hosted stack, deployed by Argo CD** in the `monitoring` namespace (Pod Security baseline, warn restricted):
   - kube-prometheus-stack: Prometheus (2 replicas, 15 days), Alertmanager (email through Resend SMTP), Grafana (internal only, port-forward; admin password from Secret Manager; dashboards as code).
   - Loki (single binary) storing logs in a CMEK Cloud Storage bucket through Workload Identity, 31-day retention.
   - Grafana Alloy ships pod logs through the Kubernetes API (no host mounts) and promotes only `level` to a label.
   - Google Managed Prometheus is turned off to avoid two collectors. GKE system metrics, uptime checks and Cloud SQL alerts stay in Cloud Monitoring, and Cloud Logging keeps its copy for forensics if the cluster is lost.
   - App alerts (`PrometheusRule` next to the app): 5xx ratio, p95 latency, outbox stuck, job backlog, pool saturation, target down.
3. **Runtime detection with Falco** (modern eBPF) in its own privileged namespace. SalesFlow rules: any process other than the app binaries in a SalesFlow container (images are distroless, so a shell means compromise) is CRITICAL; outbound connections other than Cloud SQL, HTTPS and DNS are WARNING. Alerts go to Alertmanager and Loki through Falcosidekick.
4. **Shift left.** A git pre-commit hook (`make hooks`) runs gitleaks on the staged diff, blocks env/key files, and runs hadolint, gofmt, `terraform fmt` and actionlint on what changed, all through the same pinned images CI uses.
5. **Fast PRs, deep nightly.** PRs: gitleaks over the PR's commits and diff-aware Semgrep (only new findings gate). `main`: full scans. Nightly (`security.yml` deep-scan): all history, Semgrep `security-audit`, Trivy down to MEDIUM, reported to code scanning.
6. **Licence gate.** Trivy blocks HIGH/CRITICAL licence classes (GPL, AGPL, LGPL, SSPL…) in Go and npm dependencies. The one exception, LGPL libvips behind Next.js image optimisation, is scoped by package and expires.
7. **Policy as code for Terraform.** OPA/Rego rules run by conftest (`infrastructure/policies/terraform`, with unit tests): private, CMEK-encrypted buckets; no `allUsers` IAM; Cloud SQL CMEK, private IP, TLS, PITR; private GKE nodes with Workload Identity and Secret encryption; no service account keys; no SSH from the internet. Kyverno remains the Kubernetes equivalent.
8. **Process.** A STRIDE threat model (`docs/security/threat-model.md`) updated in a 15-minute session for boundary-changing features and asked about in the PR template; `SECURITY.md` for private reporting; `CODEOWNERS` for sensitive paths; a written security-champion role (`docs/security/champions.md`).

## Consequences
- More to run: Prometheus and Loki need storage and upgrades (Dependabot does not track Helm chart versions in Argo CD apps; bump them monthly).
- Logs exist twice (Loki and Cloud Logging). Drop `WORKLOADS` from GKE logging later if cost matters more than off-cluster forensics.
- Falco is a privileged DaemonSet by necessity; its exceptions are scoped in `.trivyignore.yaml` and expire.
- Alertmanager emails need a verified Resend sender domain (`smtp_from`, `REPLACE` placeholders in the platform app).
