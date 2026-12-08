---
name: devsecops
description: Map of SalesFlow's delivery and security platform on Google Cloud (Docker, GKE, Terraform, GitHub Actions, Trivy, SonarQube, Argo CD, Ansible, Kyverno, OPA/conftest, cosign, Prometheus, Grafana, Loki, Falco) and the rules every infrastructure, pipeline or deployment change follows. Use first for any change under infrastructure/, .github/, Dockerfiles, compose files or deployment docs, then load the specific skill.
---

# DevSecOps platform

SalesFlow runs on **Google Cloud**: GKE (regional, private nodes), Cloud SQL for PostgreSQL 16 (private IP, pgvector), Cloud Storage through its S3-compatible API (the backend's `S3_ENDPOINT`), Artifact Registry, Secret Manager, Cloud Armor in front of the load balancer. Region defaults to `africa-south1` (Johannesburg) pending the Kenya DPA cross-border assessment (DEC-05). Security is a pipeline stage, not a review at the end. Every change passes the same gates from laptop to production. Decisions are in ADR 0009 (`docs/adr/0009-devsecops-platform.md`) and ADR 0010 (observability and runtime security).

## Where things live
| Concern | Path | Skill |
| --- | --- | --- |
| Google Cloud resources (Terraform) | `infrastructure/terraform` | `terraform-gcp` |
| Images | `backend/Dockerfile`, `web/Dockerfile`, `.dockerignore` | `containers` |
| Local stack | `compose.yaml` | `containers` |
| Kubernetes (Kustomize) | `infrastructure/k8s/base`, `infrastructure/k8s/overlays/{staging,production}` | `kubernetes` |
| Admission policies (Kyverno) | `infrastructure/k8s/policies` | `kubernetes`, `supply-chain` |
| GitOps (Argo CD) | `infrastructure/argocd` | `gitops-argocd` |
| Servers and cluster bootstrap | `infrastructure/ansible` | `ansible` |
| Pipelines | `.github/workflows/{ci,security,release}.yml`, `.github/dependabot.yml` | `ci-cd` |
| Scanners | `trivy.yaml`, `.trivyignore.yaml`, `.gitleaks.toml`, `sonar-project.properties`, `infrastructure/sonarqube` | `security-scanning` |
| Signing, SBOM, provenance | release workflow, Kyverno `verify-images` | `supply-chain` |
| Secrets | Secret Manager → External Secrets Operator (Workload Identity), Ansible Vault for bootstrap-only values | `secrets-management` |
| Metrics, logs, dashboards, alerts | `backend/internal/platform/metrics`, `infrastructure/argocd/platform/{monitoring,loki,alloy}.yaml`, `infrastructure/k8s/monitoring`, `infrastructure/observability/local` | `observability` |
| Runtime detection (Falco) | `infrastructure/argocd/platform/falco.yaml` | `observability`, `incident-response` |
| Terraform policy as code (OPA) | `infrastructure/policies/terraform` | `terraform-gcp`, `security-scanning` |
| Pre-commit hook | `.githooks/pre-commit` (`make hooks`) | `security-scanning` |
| Threat model, security process | `docs/security/`, `SECURITY.md`, `.github/CODEOWNERS`, PR template | `engineering-workflow` |
| Outages, rollbacks, breaches | `docs/runbooks/` | `incident-response` |

## The path to production
0. **Design**: features that change a trust boundary get a 15-minute STRIDE session (`docs/security/threat-model.md`).
1. **Commit**: the pre-commit hook (`make hooks`): gitleaks on the staged diff, env and key files blocked, hadolint, gofmt, `terraform fmt`, actionlint.
2. **CI** (`ci.yml`, every push and PR): tests, lint, govulncheck, sqlc and contract checks, Trivy (dependencies, secrets, IaC misconfiguration, licences), gitleaks, Semgrep, SonarQube quality gate, kubeconform on rendered manifests and charts, Kyverno, OPA policies on Terraform, ansible-lint, hadolint, actionlint, image build + Trivy image scan. PRs scan incrementally (their commits, diff-aware Semgrep). The nightly `security.yml` deep scan covers everything.
3. **Release** (`release.yml`, after CI passes on `main`, through `workflow_run`): authenticate to Google Cloud through Workload Identity Federation (no JSON keys), build once, push to Artifact Registry by digest, SBOM (SPDX) and SLSA provenance, cosign keyless signature, Trivy gate on the pushed digest, then commit the digest into the staging overlay.
4. **Staging**: Argo CD auto-syncs; migrations run as a Sync-phase hook Job (wave 0); smoke checks; OWASP ZAP baseline nightly (`security.yml`).
5. **Production**: promote by a PR that copies the staging digest into the production overlay. A required reviewer approves the `production` environment; Argo CD syncs manually (no auto-sync in production).
6. **Runtime**: Kyverno admits only signed images from our Artifact Registry, by digest, non-root, with limits; NetworkPolicies default-deny; Pod Security `restricted`. Falco watches for unexpected processes and connections; Prometheus, Loki and Grafana show health; Alertmanager emails.

## Gates (fail the build)
- Any CRITICAL vulnerability with a fix available, in dependencies or images. HIGH with a fix: fails on `main`, warns on branches.
- Any detected secret. Any IaC misconfiguration of HIGH or CRITICAL. Any Terraform OPA policy violation.
- A dependency with a HIGH or CRITICAL licence class (GPL, AGPL, LGPL, SSPL…) without a scoped, expiring exception.
- SonarQube quality gate failing (new code: no new bugs or vulnerabilities, reviewed hotspots, coverage not dropping).
- A manifest that doesn't render or validate, or breaks a Kyverno policy (`kyverno apply` in CI).
- Suppressions only in `.trivyignore.yaml` / `.gitleaks.toml` with a reason and an expiry date. No blanket ignores.

## Non-negotiables
- Nothing secret in git, images, build args, logs or Argo CD Application specs. Local-only values end in `_local_only` / `_ci_only` (CLAUDE.md).
- Images are referenced by digest in every deployed overlay; never `latest`.
- Least privilege everywhere: workflow `permissions:` default `contents: read`; cloud access through OIDC, not long-lived keys; pods without service account tokens unless they need the API.
- Each process keeps its own database role (SPEC §34.3): api/worker `salesflow_app`, scheduler `salesflow_dispatcher`, migrate `salesflow_migrator`. Never give the runtime the migrator credentials.
- Provider is Google Cloud; the region is a variable (`region` in Terraform, overlays per environment) because DEC-05's residency assessment can still move it. Don't hard-code project IDs: they come from Terraform outputs and overlay patches.
- Google Cloud access is keyless everywhere: Workload Identity Federation for GitHub Actions, GKE Workload Identity for pods. A service-account JSON key is a blocking finding.
- The env-var list stays as the code reads it (`backend/internal/platform/config`); don't invent new variables for deployment convenience.

## Definition of done for platform changes
```bash
make sec              # gitleaks + Trivy fs/config + licences (Docker images, no local installs needed)
make k8s-validate     # kustomize build | kubeconform -strict, Kyverno policies, monitoring/Falco charts rendered and scanned
make ansible-lint
make tf-validate      # terraform fmt -check, validate, OPA policies (conftest), Trivy config on the Terraform
make lint-actions     # actionlint
make images           # build both images, Trivy image scan
```
Plus the application checks from `engineering-workflow` when app code changed, an ADR for any new tool or trust boundary, a runbook update when operations change, and the `feature-review` skill (it adds `devsecops-reviewer` for these paths).
