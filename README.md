# SalesFlow CRM

A multi-tenant, WhatsApp-first sales CRM and revenue automation platform for Kenyan and African B2B teams. The governing spec is [docs/product/SPEC.md](docs/product/SPEC.md). [docs/BACKLOG.md](docs/BACKLOG.md) tracks delivery by epic, [docs/adr](docs/adr) holds the decisions, and [contracts/openapi.yaml](contracts/openapi.yaml) is the API contract.

## Status

Phase 0 (foundation) is complete, and Phase 1 (core CRM) is in progress. Built so far:
- Accounts and sessions (cookie or bearer token), organizations, seeded roles and scoped permissions, memberships and an audit log, all under row-level security
- Go API with `/v1` routes, problem-details errors, security headers, body limits, CORS, rate limiting and CSRF Origin checks
- River worker with the 15 spec queues
- Scheduler process that dispatches the transactional outbox
- PostgreSQL with pgvector and pg_trgm, three database roles and row-level security
- Marketing site and a workspace shell in Next.js

Contacts, leads, pipelines and deals come next (Phase 1, epics E06–E09).

## Repository

| Path | Contents |
| --- | --- |
| `backend/cmd/{api,worker,scheduler,migrate}` | Process entry points |
| `backend/internal/<module>` | Domain modules from SPEC §2: `identity`, `organization`, `authorization` and `audit` are built; the rest are stubs |
| `backend/internal/platform` | Config, database, HTTP, middleware, events (outbox), jobs, validation, telemetry |
| `backend/db/migrations`, `backend/db/queries/<module>` | Goose migrations (embedded in binaries) and sqlc queries |
| `backend/db/generated/<module>db` | sqlc output, committed |
| `backend/tests/integration` | PostgreSQL tests: roles, RLS isolation, outbox delivery |
| `web/` | Next.js site and workspace (`/[organizationSlug]/…`) |
| `infrastructure/database` | Role, extension and grant bootstrap SQL |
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

If you ran Compose before the role split, the old `postgres_data` volume is unused; remove it with `docker volume rm rominopage_postgres_data` when you no longer need it.

## Checks

```bash
make lint-go test-go test-db sqlc-check openapi-check
cd web && pnpm typecheck && pnpm lint && pnpm test && pnpm test:e2e
```

`make test-db` runs against `salesflow_test` with all three roles and refuses any database whose name doesn't end in `_test`. CI runs the same checks, plus OpenAPI lint and both container builds.
