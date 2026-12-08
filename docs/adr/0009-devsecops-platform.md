# ADR 0009: Delivery and security platform on Google Cloud

Status: accepted (2026-12-08). Resolves the provider half of DEC-05 (SPEC §17); the region stays open pending the Kenya DPA cross-border assessment. Skills: `devsecops` and the skills it lists.

## Decisions

1. **Google Cloud, one project per environment.** `salesflow-staging` and `salesflow-production`, each with its own GKE cluster, Cloud SQL instance, bucket, registry and secrets, so a staging credential can't touch production. Region `africa-south1` (Johannesburg), the only Google Cloud region in Africa; it is a Terraform variable because DEC-05 may still move it.

2. **Runtime.** Regional GKE Standard with private nodes, Dataplane V2 (NetworkPolicy) and Workload Identity. Cloud SQL for PostgreSQL 16 (pgvector, pg_trgm) with private IP, TLS-only, HA and PITR in production, CMEK. Pods reach it through the Cloud SQL Auth Proxy as a native sidecar. Attachments live in Cloud Storage through its S3-compatible API, so the storage code needs no Google SDK: only checksum behaviour changed (`storage.go`).

3. **Edge.** A global external Application Load Balancer from the GKE Gateway API: Google-managed certificates (Certificate Manager), Cloud Armor (OWASP CRS: SQLi, LFI, RFI, RCE and method enforcement always block; XSS, scanner, protocol and session rules in preview until tuned; per-IP rate limit; adaptive DDoS protection). The web app is `app.<domain>`. The API is `api.<domain>`, exposing only `/v1/*` and `/readyz`, because Meta webhooks, website forms and OAuth callbacks must reach it directly. Meta webhooks skip the WAF rules, since their message text trips SQLi/XSS signatures. The API verifies their signatures.

4. **Client IPs.** Google's load balancer appends `<client>, <load balancer>` to `X-Forwarded-For`. The API (`clientIP`, with `TRUST_PROXY_HEADERS=true`) and the web proxy both take the second entry from the right. Entries further left are client-controlled. Previously the API took the left-most entry and the web proxy the right-most, which behind Google's load balancer would have been spoofable and the balancer's own address respectively.

5. **Identity without keys.** GitHub Actions use Workload Identity Federation. Only this repository may authenticate, and only `main` may impersonate the release account. Each pod uses its own Google service account (api, worker, scheduler, migrate) bound to its Kubernetes service account. The one exception is the Cloud Storage HMAC key, which the S3 API needs: it is created out of band, kept in Secret Manager and rotated every 90 days.

6. **Secrets.** Secret Manager holds the values, and External Secrets Operator delivers them. Each workload receives only its own: the scheduler gets the dispatcher password and nothing else, and web gets no secrets. Terraform creates the secret containers only, so no value enters state. Database roles are created by SQL (`roles.sql`), not `google_sql_user`: API-created users get `cloudsqlsuperuser`, and their passwords would land in state.

7. **Delivery is GitOps.** Images are built once on `main` and pushed by digest. Each gets an SBOM and SLSA provenance, a cosign keyless signature (GitHub OIDC) and a Trivy gate. The release workflow writes the digests into the staging overlay; Argo CD auto-syncs staging. Production is a reviewed PR that copies the same signed digests into production's registry, followed by a manual Argo CD sync. Migrations run as a Sync-phase hook Job (wave 0, after its prerequisites) with the migrator role. Each cluster runs its own Argo CD.

8. **Admission.** Kyverno enforces the following in `salesflow`: our registry or the Cloud SQL proxy only, digests only, a valid signature from the release workflow on `main`, read-only root filesystems, memory limits and no service account tokens. Pod Security `restricted` is enforced on the namespace.

9. **Scanning in CI.**
   - **Tools:** gitleaks over the git history; Trivy for dependencies, secrets and IaC, then the images; Semgrep (registry rulesets plus project rules); CodeQL; hadolint; actionlint; kubeconform; ansible-lint; Terraform validate; OWASP ZAP nightly against staging; OpenSSF Scorecard.
   - **Gates:** CRITICAL always fails, and HIGH with a fix fails `main`.
   - **Suppressions:** each lives in `.trivyignore.yaml` with a reason and an expiry date.

10. **SonarQube.** Self-hosted Community Edition on a hardened Compute Engine VM, configured by Ansible: Caddy TLS, SSH only through IAP, OS Login. CI waits for the quality gate.

11. **Ansible's scope.** Terraform owns cloud resources and Argo CD owns everything in the cluster after bootstrap. Ansible does the steps in between: installing Argo CD and the root app, creating the database roles through a one-off in-cluster Job, and running the SonarQube VM.

## Consequences

- **Dispatcher role on Cloud SQL.** `salesflow_dispatcher` needs `BYPASSRLS` (SPEC §34.3). Cloud SQL's admin role (`cloudsqlsuperuser`) has CREATEROLE but no SUPERUSER, and Postgres 16 lets a role grant only attributes it holds. Creating a `BYPASSRLS` role will therefore probably fail. The bootstrap stops with a clear message if it does. The fallback is a migration giving `salesflow_dispatcher` explicit policies (`TO salesflow_dispatcher USING (true)`) on the outbox and the few tables it reads, instead of BYPASSRLS. This must be verified on a real instance before go-live (BACKLOG E36).
- **Two registries.** Promotion copies images and their signatures. Digests stay identical, so what was tested is what runs.
- **A release app pushes to `main`.** Staging deploy commits are pushed by the `salesflow-release` GitHub App, the only bypass actor in `main`'s ruleset. Its key is a `staging` environment secret, limited to `main` (docs/runbooks/release.md).
- **SonarQube coverage gate.** The quality gate applies to new code. Web unit-test coverage is low (about 4%), so the default coverage condition will block UI changes that lack tests until coverage grows or the team sets a lower threshold deliberately.
- **No cluster to check against yet.** The manifests are validated against schemas and policies, not a live cluster. The first apply in a real project is the end-to-end test (runbook order: Terraform, secrets, database, Argo CD, first release).
