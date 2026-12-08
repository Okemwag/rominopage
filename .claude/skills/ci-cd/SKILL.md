---
name: ci-cd
description: Rules for SalesFlow's GitHub Actions pipelines — ci.yml (tests and security gates), security.yml (scheduled scans and DAST), release.yml (build, sign, push to Artifact Registry, promote through GitOps), dependabot, permissions, pinning and environments. Use when changing .github/.
---

# CI/CD (GitHub Actions)

## Workflows
| File | Trigger | Does |
| --- | --- | --- |
| `ci.yml` | push, PR | backend (fmt, vet, tests with Postgres + coverage, govulncheck, sqlc, licences), web (licences, typecheck, lint, unit + coverage, e2e), contracts, **security** (gitleaks over the PR's commits or all history on `main`, encrypted-vault check, Trivy fs + IaC, diff-aware Semgrep on PRs, hadolint, actionlint), **platform** (`infrastructure/scripts/validate-*.sh`: k8s, Argo CD, Terraform, Ansible), **sonarqube** (quality gate; runs once `SONAR_HOST_URL` is set), **images** (build + Trivy image) |
| `security.yml` | nightly + manual | Trivy against the deployed digests (per-environment identity: `staging`, `production-scan`), **deep-scan** (all history, Semgrep `security-audit`, Trivy to MEDIUM), ZAP baseline against staging, OpenSSF Scorecard, CodeQL (Go, JS/TS) |
| `release.yml` | `workflow_run` after **CI** succeeds on a push to `main` (same repository, not a deploy commit), manual | builds the commit CI tested (`SOURCE_SHA`) once → staging Artifact Registry by digest → Trivy gate → SBOM + provenance → cosign sign/attest → commit digests into `overlays/staging`; manual `promote: true` (production approval) verifies, copies signed images to production's registry and opens the overlay PR |

Terraform is validated in `ci.yml` (no cloud credentials); applies are run by an operator (`docs/runbooks/bootstrap.md`), so CI holds no identity that can read or change infrastructure.

## Rules
1. Top-level `permissions: contents: read`; add per job only what it needs (`id-token: write` for OIDC, `security-events: write` for SARIF, `packages`/`pull-requests: write` where used).
2. Third-party actions pinned to a full commit SHA with the version in a comment (`uses: owner/action@<sha> # v4.2.2`). Dependabot keeps them current.
3. Google Cloud via `google-github-actions/auth` with Workload Identity Federation (`workload_identity_provider`, `service_account` from environment **variables**, not secrets). No JSON keys. Each service account trusts exactly one workflow file on `main` (`attribute.workflow` in `iam.tf`); a new workflow needing Google Cloud needs its own binding.
3a. `GITHUB_TOKEN` never writes to `main`. The staging deploy commit is pushed with the `salesflow-release` GitHub App's token (`actions/create-github-app-token`), the ruleset's only bypass actor; its key is a `staging` environment secret.
3b. Docker images used by steps (scanners, linters) are pinned by digest like actions (`image:tag@sha256:…`).
4. `concurrency` groups cancel superseded runs on branches; never on `main` release jobs.
5. Untrusted input (`github.event.*.title`, branch names) never interpolated into `run:`; pass through `env:`. No `pull_request_target` with checkout of PR code.
6. Security results upload as SARIF to code scanning so findings show on the PR.
7. Gates must fail the job (`exit-code: 1`); "continue-on-error" only for informational scans and marked as such.
8. Environments: `staging` (no approval) and `production` (required reviewers, `main` only). Production deploys are GitOps PRs, not `kubectl`.
9. Cache Go modules, pnpm store, Trivy DB; set `timeout-minutes` on every job.

## Repository settings to keep (documented in the runbook)
Branch protection on `main` (required checks: backend, web, contracts, security, platform, sonarqube, images; linear history; signed commits recommended), secret scanning + push protection, Dependabot alerts, private vulnerability reporting.

## Validate
`make lint-actions` (actionlint in Docker) before pushing workflow changes.
