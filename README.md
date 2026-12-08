# SalesFlow CRM

A multi-tenant, WhatsApp-first sales CRM and revenue automation platform for Kenyan and African B2B teams. The governing spec is [docs/product/SPEC.md](docs/product/SPEC.md). [docs/BACKLOG.md](docs/BACKLOG.md) tracks delivery by epic, [docs/adr](docs/adr) holds the decisions, and [contracts/openapi.yaml](contracts/openapi.yaml) is the API contract.

## Status

Phases 0 (foundation) and 1 (core CRM) are built, Phase 2 (automated lead acquisition: assignment rules with reply-time SLAs, Facebook and Instagram Lead Ads, website forms) and Phase 3 (unified WhatsApp inbox with live updates) are implemented and tested locally; Meta and WhatsApp are verified only against fake servers so far. See [docs/BACKLOG.md](docs/BACKLOG.md) for exact statuses. The foundation includes:
- Accounts and sessions (cookie or bearer token), organizations, seeded roles and scoped permissions, memberships and an audit log, all under row-level security
- Go API with `/v1` routes, problem-details errors, security headers, body limits, CORS, rate limiting and CSRF Origin checks
- River worker with the 15 spec queues
- Scheduler process that dispatches the transactional outbox
- PostgreSQL with pgvector and pg_trgm, three database roles and row-level security
- Marketing site and a workspace shell in Next.js

## Repository

| Path | Contents |
| --- | --- |
| `backend/cmd/{api,worker,scheduler,migrate}` | Process entry points |
| `backend/internal/<module>` | Domain modules from SPEC §2 (identity, organization, authorization, contact, lead, deal, task, assignment, integration, webform …); modules for later phases are stubs |
| `backend/internal/platform` | Config, database, HTTP, middleware, events (outbox), jobs, validation, telemetry, Prometheus metrics |
| `backend/db/migrations`, `backend/db/queries/<module>` | Goose migrations (embedded in binaries) and sqlc queries |
| `backend/db/generated/<module>db` | sqlc output, committed |
| `backend/tests/integration` | PostgreSQL tests: roles, RLS isolation, outbox delivery |
| `web/` | Next.js site and workspace (`/[organizationSlug]/…`) |
| `infrastructure/database` | Role, extension and grant bootstrap SQL |
| `infrastructure/terraform` | Google Cloud: VPC, GKE, Cloud SQL, Cloud Storage, Artifact Registry, Secret Manager, Workload Identity, Cloud Armor, monitoring |
| `infrastructure/k8s` | Kustomize base, `staging`/`production` overlays, Kyverno admission policies, `monitoring` namespace (dashboards, secrets) |
| `infrastructure/argocd` | Argo CD projects, platform add-ons (External Secrets, Kyverno, Prometheus/Grafana, Loki, Alloy, Falco) and per-cluster apps (GitOps) |
| `infrastructure/policies/terraform` | Policy as code for Terraform (OPA/Rego, run by conftest) |
| `infrastructure/observability/local` | Local Prometheus, Loki, Alloy and Grafana config (`make observability`) |
| `infrastructure/ansible` | Database role bootstrap, Argo CD bootstrap, hardened SonarQube VM |
| `infrastructure/sonarqube` | Local SonarQube for trying analyses |
| `.github/workflows` | `ci.yml` (tests and security gates), `release.yml` (signed images, GitOps deploys), `security.yml` (nightly scans, CodeQL, ZAP, Scorecard) |
| `docs/runbooks` | Bootstrap, release and rollback, secrets, incidents, observability |
| `docs/security`, `SECURITY.md` | Threat model, security champions, vulnerability reporting |
| `.githooks/pre-commit` | Local secret, Dockerfile and formatting checks (`make hooks`) |
| `scripts/smoke.mjs` | End-to-end smoke test through the web proxy |
| `contracts/openapi.yaml` | REST contract |

## Local development

Requirements: Docker Compose, Go (go.mod pins toolchain go1.27.4, fetched automatically with `GOTOOLCHAIN=auto`), Node 22, pnpm 12. All credentials in `compose.yaml` are local-only.

```bash
make up              # postgres, s3mock, migrate, api, worker, scheduler, web (production build)
```

Or run processes from source:

```bash
make infra           # postgres + s3mock (first start bootstraps roles and the salesflow_test database)
make migrate
make dev-api         # http://localhost:8080
make dev-worker
make dev-scheduler
cd web && pnpm dev    # http://localhost:3000 (CRM_API_URL defaults to http://127.0.0.1:8080)
```

All of these reload live: the Go targets use [air](https://github.com/air-verse/air) (`go install github.com/air-verse/air@latest`) to rebuild and restart on `.go` or `.sql` changes, falling back to `go run` when air isn't installed, and `pnpm dev` hot-reloads the web app. After changing SQL queries, run `make sqlc`; after changing handlers, `make openapi`.

Create an account at `/signup`, then set up your organization; the workspace lives at `/<organization-slug>/dashboard`. Without a session cookie, workspace paths redirect to `/login`. The browser talks to the API through the same-origin proxy at `/api/v1/*`, so the session cookie stays first-party. Without `RESEND_API_KEY`, the worker logs emails (verification links, invitations and one-time codes) instead of sending them, so copy them from its output. Set `NEXT_PUBLIC_EARLY_ACCESS_URL` to point the "Get early access" buttons at a form; until then they scroll to pricing.

### Lead sources (Phase 2)

Website forms work out of the box: create one under Settings → Website forms, then open its `/f/<key>` link or paste the iframe into a site. Facebook and Instagram Lead Ads need a Meta app; set `META_APP_ID`, `META_APP_SECRET` and `META_WEBHOOK_VERIFY_TOKEN` (see `backend/.env.example`) and, in the Meta app:
- Valid OAuth redirect URI: `<web origin>/api/v1/integrations/meta/callback`
- Page webhook (field `leadgen`): `<public origin>/api/v1/webhooks/meta`, verified with your `META_WEBHOOK_VERIFY_TOKEN`

Meta must reach the webhook over HTTPS, so locally use a tunnel. Set `CREDENTIALS_KEY` before storing real tokens; development falls back to a public key and logs a warning.

### WhatsApp inbox (Phase 3)

Connect a number under Settings → WhatsApp with a system-user token (WABA ID and phone number ID from the Meta app), or set `META_WHATSAPP_CONFIG_ID` to offer Embedded Signup. In the same Meta app, subscribe the WhatsApp webhook (field `messages`) to `<public origin>/api/v1/webhooks/whatsapp` with `META_WEBHOOK_VERIFY_TOKEN`. Media is stored in S3; `make infra` starts a local S3Mock that development uses by default.

If you ran Compose before the role split, the old `postgres_data` volume is unused; remove it with `docker volume rm rominopage_postgres_data` when you no longer need it.

## Checks

```bash
make lint-go test-go test-db sqlc-check openapi-check
cd web && pnpm typecheck && pnpm lint && pnpm test && pnpm test:e2e
```

`make test-db` runs against `salesflow_test` with all three roles and refuses any database whose name doesn't end in `_test`. CI runs the same checks, plus OpenAPI lint and both container builds.

Security and platform gates (Docker only; see ADR 0009, ADR 0010 and the `devsecops` skill):

```bash
make hooks      # once per clone: pre-commit secrets, env-file, Dockerfile and formatting checks
make sec        # gitleaks over git history; Trivy over dependencies, secrets, IaC and licences
make images     # hadolint, build both images, Trivy image gate
make platform   # Kubernetes (+ monitoring and Falco charts), Argo CD, Terraform (+ OPA policies), Ansible, workflows
make sonar      # SonarQube analysis (local server: infrastructure/sonarqube/compose.yaml)
```

Observability: `make observability` starts Prometheus, Loki, Alloy and Grafana next to `make up` (Grafana http://localhost:3001, admin / `grafana_local_only`). In the clusters, see `docs/runbooks/observability.md`.

Deploying to Google Cloud: `docs/runbooks/bootstrap.md`, then `docs/runbooks/release.md`.
