# SalesFlow

WhatsApp-first, multi-tenant sales CRM for African businesses. Go modular monolith (`backend/`), Next.js (`web/`), PostgreSQL with RLS. Runs on Google Cloud (GKE, Cloud SQL, Cloud Storage), deployed by Argo CD from `infrastructure/` (ADR 0009). Governing spec: `docs/product/SPEC.md` (harmonized; cite as SPEC §n, B§n, A§n). Also `docs/BACKLOG.md` (epics E01–E35) and `docs/adr/`. API contract: `contracts/openapi.yaml`.

## Skills (load the matching one before working)
- `engineering-workflow` — every task: plan, dependencies, definition of done.
- `go-backend` — any Go change.
- `database-design` — migrations, tables, queries, grants.
- `nextjs-frontend` — anything in `web/`.
- `ui-ux-design` — any visual, layout or copy change. The marketing site keeps its original design; change wording and individual components only.
- `feature-review` — after finishing a feature: runs the reviewer agents in `.claude/agents/`.
- `devsecops` — any change to Dockerfiles, compose, `infrastructure/`, `.github/` or deployment; it points to `containers`, `kubernetes`, `terraform-gcp`, `ci-cd`, `security-scanning`, `supply-chain`, `gitops-argocd`, `ansible`, `secrets-management`, `observability`, `incident-response`.
- Trust-boundary changes update `docs/security/threat-model.md` (engineering-workflow step 5).

## Non-negotiables
- Tenant data only through `database.InTenantTx`; every tenant table has composite keys, forced RLS, explicit revokes and a two-tenant test.
- Money in integer minor units with a currency; never floats; minor amounts are strings in API JSON.
- Enum values are lowercase snake_case. Errors are problem details (`apperr` → `respond.Error`). Lists put pagination in `meta`.
- Business mutations append outbox events in the same transaction.
- Official provider APIs only; webhooks verified and persisted before acknowledgment.
- Don't claim done without running the checks in `engineering-workflow`.

## Commands
`make hooks` (once per clone) · `make up` (+ `make observability` for Grafana on :3001) · `make infra migrate dev-api dev-worker dev-scheduler` · `make lint-go test-go test-db sqlc-check` · `cd web && pnpm typecheck && pnpm lint && pnpm test && pnpm test:e2e` · `node scripts/smoke.mjs` · platform: `make sec k8s-validate tf-validate ansible-lint lint-actions images`
