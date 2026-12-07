# Phase 1 plan — engineering foundation

Governing requirements: [PRODUCT.md](../../PRODUCT.md). Status: complete (2026-12-05); see docs/BACKLOG.md FND-01…08.

## Milestone 1: contracts and layout
Dependencies: existing Next.js app, Go toolchain, supplied Salesflow repository tree.
Deliverables: web/ and backend layout (apps/ and the Android scaffold were later removed, ADR 0004); ADRs, OpenAPI, configuration and backlog.
Acceptance: contract lint passes; no CRM business behavior claimed.

## Milestone 2: runnable platform
Dependencies: PostgreSQL, Go modules, Goose, sqlc and River.
Deliverables: API and worker binaries, health/readiness, initial platform migration, generated queries and Docker Compose.
Acceptance: Go tests; migration up/down; PostgreSQL/River integration; API and worker boot.

## Milestone 3: frontend and CI
Dependencies: API contract and existing Next.js app.
Deliverables: CRM frontend shell and typed API client, Android directory scaffold, CI and container image.
Acceptance: TypeScript, production build, live HTTP checks, Compose smoke.

## Deferred
Authentication, RLS, organization data, CRM entities, provider OAuth/webhooks, SSE business streams, outbox dispatch, side effects, billing and analytics. Android app implementation is not part of Phase 1.

## Local verification
Docker requires elevated access in this workspace. PostgreSQL migration and River job integration passed against a disposable local test database. Full container startup is being checked separately.
