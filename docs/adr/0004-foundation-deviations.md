# ADR 0004: Foundation choices that differ from the specification

Status: accepted (2026-12-05).

The specification (§29–§33) describes the target system. These are the places where the foundation deliberately differs, and the condition that would change each decision.

## Redis is deferred
Spec §29–§30.5 lists Redis in the initial production system. We run without it until a measured need appears.
- **Rate limiting** is an in-process token bucket per client IP (`internal/platform/middleware`). With N API instances the effective limit is N times the configured one. That is acceptable while we run a single instance.
- **SSE fan-out** (Phase 5) needs cross-instance pub/sub. Before scaling the API past one instance, choose either Redis or PostgreSQL `LISTEN/NOTIFY`, and record the choice as an ADR.
- A `platform/cache` package will be added when this decision is revisited.

Revisit when we run a second API instance, need per-tenant API rate limits (§41.5), or build presence.

## Database roles
Spec §34.3 calls for a non-superuser application role and a separate migration role. We use three login roles, bootstrapped by `infrastructure/database/*.sql`:

| Role | Used by | Rights |
| --- | --- | --- |
| `salesflow_migrator` | `migrate` | Owns the `public` schema and every table |
| `salesflow_app` | `api`, `worker` | DML through default privileges; subject to RLS; no BYPASSRLS |
| `salesflow_dispatcher` | `scheduler` | BYPASSRLS, but granted only `outbox_events` (read, mark published) and River job insertion |

The dispatcher is the "narrowly scoped service credential" of §34.5. Migrations refer to these role names, so production must provision the same names.

## Repository layout
- `apps/` is removed at the owner's request. The web app lives at `web/`. The Android app gets `android/` at the root when development starts.
- `packages/` (api-client, shared-types, design-system) is not created yet. Typed API access lives in `web/src/lib/crm-api.ts`, and the OpenAPI document is the shared contract. Extract a package when a second consumer (Android or the public API SDK) exists.
- `infrastructure/` holds the database bootstrap and Docker init only. Terraform and monitoring arrive with production readiness (Phase 8).
- Domain packages follow the harmonized SPEC §2 names (singular, as in B§12). This supersedes the earlier plural naming.
- sqlc generates one package per module into `backend/db/generated/<module>db`, so each module owns its SQL.

## Outbox ahead of schedule
ADR 0003 scheduled the outbox for Phases 4–6, but lead creation in Phase 3 must already emit events (§43.1). The outbox table, dispatcher (`cmd/scheduler`), delivery worker and consumer deduplication are therefore in place now. `outbox_events.organization_id` gets its foreign key when the `organizations` table is created (Phase 2).
