---
name: go-backend
description: Conventions for writing Go in backend/ — domain modules, HTTP handlers, services, transactions, tenant context, outbox events, River jobs, errors and tests. Use whenever creating or changing Go code.
---

# Go backend conventions

Go toolchain go1.27.4 (pinned in go.mod; keep it on a supported release so govulncheck stays clean). Modular monolith: `cmd/{api,worker,scheduler,migrate}` plus `internal/<module>` named as in SPEC §2 (singular, B§12).

## Module shape (B§12.1)
```
internal/lead/
  lead.go          entity, statuses, invariants, sentinel apperr errors (no SQL, no HTTP)
  service.go       use cases; authorization via principal.Require; tenant tx; audit; outbox events
  handler.go       HTTP: decode → call service → respond (PublicRoutes/UserRoutes/TenantRoutes)
  *_test.go
db/queries/lead/*.sql  →  db/generated/leaddb (add a sqlc.yaml entry; run `make sqlc`)
```
Reference modules: `identity`, `organization`, `authorization`. Register handlers in `cmd/api/main.go`. The router mounts each module at the right access level.
- Modules talk through services, commands or events — never by importing another module's sqlc package.
- Domain types never embed provider JSON. Provider adapters live in `internal/integrations/<provider>` behind interfaces.

## HTTP
- Routes under `/v1`. Tenant routes are under `/v1/organizations/{organization_id}`, where the membership middleware puts an `authorization.Principal` in the context. Services call `p.Require(code)` and apply `p.ScopeOf(code)` (own/team/all) to queries.
- Decode with `validation.DecodeJSON` (rejects unknown fields). Return domain failures as `*apperr.Error`. `apperr.Writer` maps them, plus validation and body-size errors, to problem details; anything else becomes a logged 500.
- Respond only with `respond.Data` or `respond.List` (keyset cursors from `platform/pagination`, pagination in `meta`). Errors go through the module's `writeErr`. Enum values are lowercase; money is minor units, sent as strings in JSON. Unauthorized records return 404.
- 202 for work that completes asynchronously. Optimistic-lock conflicts → 409 `VERSION_CONFLICT`.
- Streaming routes (SSE) go outside the timeout group and must not hold a DB transaction.

## Data access
- Tenant data only inside `database.InTenantTx(ctx, pool, orgID, fn)`; it also sets `app.user_id` from `database.WithUser`. A user's own data uses `database.InUserTx`. Never trust a client-supplied organization ID without membership verification.
- One transaction per business operation: mutation, `audit.Record` and `events.Append` (B§16.2 envelope) commit together.
- Lock or version-check before read-modify-write. Never hold a transaction or lock while calling an external provider.
- IDs: `ids.New()` (UUIDv7). Money: `int64` minor units + ISO 4217 currency; never `float64`.

## Jobs and events
- Background work is a River job on a named queue from `jobs` (SPEC §8: `QueueMessagesOutbound`, `QueueLeadIngestion`, …), never a goroutine launched from a handler.
- Job args carry organization ID, entity IDs, correlation ID — no secrets, files or unnecessary personal data.
- Consumers implement `events.Consumer`; side effects outside the DB are enqueued as their own idempotent jobs with deterministic idempotency keys.
- Classify provider errors (`transient`, `permanent`, `rate_limited`, `authorization_required`, `invalid_request`, `unknown_outcome`). Unknown outcomes are reconciled before retry.

## Go style
- `context.Context` first parameter, propagated everywhere; set deadlines on external calls.
- Wrap errors with `%w` and an action ("load lead: %w"); compare with `errors.Is/As`; define sentinel errors in the domain package.
- Structured logs with `slog`; never log tokens, passwords, message bodies or full phone numbers.
- Small interfaces defined by the consumer. No package-level mutable state.
- Table-driven tests; `t.Parallel()` where safe; database tests in `tests/integration` using the three role URLs.
- `gofmt` and `go vet` clean.
