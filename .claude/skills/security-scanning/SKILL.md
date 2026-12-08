---
name: security-scanning
description: How SalesFlow scans code, dependencies, secrets, containers and infrastructure — Trivy, gitleaks, govulncheck, Semgrep, CodeQL, SonarQube, hadolint, OWASP ZAP — with thresholds, suppressions and how to triage findings. Use when adding or tuning a scanner, triaging a finding, or adding a suppression.
---

# Security scanning

| Layer | Tool | Config | Gate |
| --- | --- | --- | --- |
| Secrets (before commit) | `.githooks/pre-commit` (`make hooks`): gitleaks on the staged diff, env/key files blocked | `.gitleaks.toml` | blocks the commit |
| Secrets | gitleaks (PR: its commits; `main` and nightly: all history) | `.gitleaks.toml` | any finding |
| Licences | Trivy `--scanners license` (Go module cache, `node_modules`) | `.trivyignore.yaml` `licenses:` (by package `purls`, with expiry) | HIGH/CRITICAL class (GPL, AGPL, LGPL, SSPL…) |
| Terraform policy | OPA/conftest (`infrastructure/policies/terraform`, with `conftest verify` unit tests) | Rego | any `deny` |
| Go dependencies | govulncheck | — | any reachable vuln |
| All dependencies, secrets, IaC (Dockerfile, k8s, Terraform, Actions) | Trivy `fs` + `config` | `trivy.yaml`, `.trivyignore.yaml` | CRITICAL/HIGH with fix; misconfig HIGH+ |
| Images | Trivy `image` | same | CRITICAL/HIGH with fix |
| SAST | Semgrep (`p/golang`, `p/typescript`, `p/react`, `p/nextjs`, `p/secrets`, `p/owasp-top-ten`; PRs diff-aware with `--baseline-commit`; nightly adds `p/security-audit`) and CodeQL | `.semgrep.yml` for project rules | ERROR severity (new findings on PRs) |
| Code quality + security hotspots | SonarQube | `sonar-project.properties` | quality gate |
| Dockerfiles | hadolint | `.hadolint.yaml` | warning+ |
| Running app | OWASP ZAP baseline (staging, nightly) | `.zap/rules.tsv` | FAIL rules |
| Runtime admission | Kyverno | `infrastructure/k8s/policies` | Enforce |
| Runtime behaviour | Falco (eBPF) | `infrastructure/argocd/platform/falco.yaml` | alerts (CRITICAL pages) |

**Speed budget:** PR checks should finish in a few minutes. Anything slow (full history, broad rulesets, MEDIUM findings) belongs in the nightly `deep-scan` job of `security.yml`, which reports to code scanning.

**Third-party charts** (Prometheus, Loki, Alloy, Falco) are rendered and scanned in `make k8s-validate`. Fix findings through chart values first; suppress only what the tool inherently needs (Falco's privileges, the Prometheus operator's RBAC), scoped by `paths` to that chart.

## SonarQube
- Server: self-hosted SonarQube Community on a hardened Compute Engine VM (Ansible role `sonarqube`) or SonarQube Cloud — the CI step only needs `SONAR_HOST_URL` (variable) and `SONAR_TOKEN` (secret). Locally: `docker compose -f infrastructure/sonarqube/compose.yaml up -d` then `make sonar`.
- One project `salesflow` with both languages; sources `backend`, `web/src`; Go coverage from `go test -coverprofile`, web coverage from Vitest lcov.
- Exclusions: generated code (`backend/db/generated/**`, `web/src/lib/api/schema.d.ts`), migrations from duplication, tests from coverage.
- Use the "Sonar way" gate on new code; don't lower it to pass a build.

## Triage
1. Reachable and exploitable? Read the advisory and our use of the package.
2. Fix by upgrading (preferred), replacing, or removing the dependency.
3. If not exploitable in our use, suppress **narrowly** with the ID, the reason, who decided and an expiry (`expired_at` in `.trivyignore.yaml`; `[[allowlists]]` with a comment in `.gitleaks.toml`). Expired suppressions fail the build again.
4. A real secret that reached git: rotate first (it's compromised), then remove it from history if needed, then add a test pattern. See `incident-response`.

## Local commands (Docker only, no installs)
```bash
make sec          # gitleaks + trivy fs + trivy config
make images       # build + trivy image
make sonar        # sonar-scanner against SONAR_HOST_URL (default http://localhost:9000)
```
