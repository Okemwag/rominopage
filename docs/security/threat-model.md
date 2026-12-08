# SalesFlow threat model

A living model, reviewed when a feature changes a trust boundary (see "When to update" below) and at least every quarter. Method: STRIDE per boundary, kept short enough to actually be read. Mitigations point at the code or config that implements them, so they can be checked.

## What we protect
| Asset | Why it matters |
|---|---|
| Tenant CRM data (contacts, conversations, deals, invoices) | Customer personal data under the Kenya Data Protection Act; one tenant must never see another's. |
| WhatsApp/Meta credentials and webhook secret | Sending as a business; impersonation; reading customer messages. |
| Sessions, password hashes, MFA secrets | Account takeover. |
| Money amounts and payment records | Fraud, disputes. |
| The release pipeline and signing identity | Whoever controls it ships code to every tenant. |

## Trust boundaries
1. **Internet → Cloud Armor → Gateway → web/api**: browsers, public forms, Meta webhooks.
2. **web → api**: same-origin proxy carrying the session cookie and client IP.
3. **api/worker/scheduler → Cloud SQL**: three roles; RLS is the tenant wall.
4. **Workloads → Google APIs / Meta / Resend**: outbound HTTPS with Workload Identity or stored secrets.
5. **GitHub → Google Cloud**: Workload Identity Federation for release and scan workflows.
6. **Git → cluster**: Argo CD applies what is on `main`; Kyverno admits only signed images.

## STRIDE by boundary
| # | Threat | Example | Mitigation (where) |
|---|---|---|---|
| 1 | **S**poofing a webhook | Forged Meta webhook injects messages | Signature verified, persisted before ack (`internal/integration/webhook.go`); WAF skips only the verified webhook path (`terraform/.../edge.tf`). |
| 1 | **S**poofing client IP | Fake `X-Forwarded-For` to dodge rate limits or poison audit | Only the LB-appended entry is trusted (`platform/http/router.go` `forwardedClient`; `web/src/lib/forwarded-for.ts`). |
| 1 | **D**oS | Request floods, large bodies | Cloud Armor rate limit + adaptive protection; body limits and per-IP limiter in the router. |
| 1 | **T**ampering via injection | SQLi/XSS in form fields | Parameterised sqlc queries; React escaping; CSP headers; Cloud Armor CRS (SQLi/RCE/LFI enforced). |
| 2 | **E**levation via CSRF | Cross-site POST with the user's cookie | Origin check on mutations; SameSite cookies; smoke test asserts 403 cross-origin. |
| 3 | **I**nformation disclosure across tenants | Missing tenant filter in a new query | Forced RLS + composite keys + `database.InTenantTx`; two-tenant test per table (CLAUDE.md non-negotiable). |
| 3 | **E**levation via dispatcher role | BYPASSRLS role misused | Dispatcher granted only outbox/River tables; used only by the scheduler (`external-secrets.yaml`). Open risk on Cloud SQL: BACKLOG E36. |
| 4 | **I**nformation disclosure via SSRF | Media URL fetch reaches internal services | Egress NetworkPolicy blocks private ranges on 443; Falco alerts on unexpected destinations. |
| 4 | **R**epudiation | "I didn't send that message" | Audit log + outbox events in the same transaction; logs in Loki and Cloud Logging. |
| 5 | **E**levation in CI | A branch workflow pushes to `main` or deploys | `GITHUB_TOKEN` read-only; only the release GitHub App bypasses the ruleset; WIF bound per workflow file on `main` (`iam.tf`). |
| 5 | **T**ampering with dependencies | Compromised package or action | Lockfiles, actions pinned to SHAs, tool images pinned to digests, Dependabot, Trivy/govulncheck gates, licence gate. |
| 6 | **T**ampering with images | Unsigned or swapped image deployed | cosign keyless signing in `release.yml`; Kyverno `verify-images` + `require-digest`. |
| 6 | **E**levation in a pod | Exploit spawns a shell | Distroless, non-root, read-only rootfs, no SA token, restricted PSS; Falco "Process spawned in SalesFlow container" (CRITICAL). |
| all | **I**nformation disclosure in logs | Secrets or message bodies logged | Logging rules (observability skill); Alloy promotes only `level`; Semgrep/gitleaks on code. |

## Open risks (accepted or tracked)
- BYPASSRLS may be refused on Cloud SQL — BACKLOG E36.
- SonarQube VM is internet-facing for GitHub-hosted runners (`.trivyignore.yaml` GCP-0031, expires 2027-06-30).
- Falco runs privileged by necessity, isolated in its own namespace.

## When to update (the lightweight session)
Before building a feature that adds or changes any of: a public endpoint, a webhook or integration, a new role/permission, a new table holding personal data, file handling, outbound HTTP, or anything in `.github/` or `infrastructure/`. Fifteen minutes is enough:
1. Draw the data flow: where data enters, which boundary it crosses, where it's stored.
2. Walk STRIDE over each new boundary crossing; add rows above.
3. Turn each mitigation into a test or a policy where possible.
4. Link the updated rows from the PR (the PR template asks).
