## Romino

Romino is an autonomous customer-success control plane. It detects friction before customers complain, prioritizes the revenue at risk, and either resolves the issue automatically or routes the best next action to an operator.

The product thesis is simple:

- Support teams react too late.
- Product teams see symptoms but not intent.
- Success teams need a system that protects retention without waiting for a ticket.

Romino uses behavioral signals such as hesitation, repetition, reversals, and delays to infer customer pain in real time. From there, it runs an autonomous recovery loop: detect, prioritize, intervene, and report.

## What This Codebase Now Includes

- A server-backed persistence layer using Node file storage inside the Next.js app. This replaces local-only state and allows shared auth and workspace state across devices when deployed on a persistent server.
- A swappable storage layer that supports file-backed development now and a Postgres adapter path for production.
- Cookie-based authentication with signup, login, logout, and server-side session validation.
- A shared dashboard state provider backed by API routes, so the entire operator console reads from one source of truth.
- A working autonomous agent cycle that evaluates the live signal queue and resolves safe, high-confidence issues.
- A behavior-ingestion API that converts product telemetry into signals and can trigger autonomous intervention.
- Role-based authorization, audit logging, idempotency handling, and serialized command execution for mutating endpoints.
- Persisted integration and connector configuration records, with sanitized configuration state exposed to the workspace UI.
- Encrypted provider secrets at rest, with decrypted values only used inside server-side services during execution.
- Versioned secret encryption with support for legacy keys so provider secrets can be rotated without breaking older records.
- A playbook engine with editable CRUD workflows, step definitions, and approval policies.
- Provider-specific connector adapters that isolate Slack, email, webhook, and CRM delivery logic behind a stable execution boundary.
- A dedicated approval queue for non-autonomous workflows, with assignment, SLA windows, automatic escalation, and admin approval or rejection controls.
- Functional dashboard routes for signals, users, resolutions, analytics, reports, notifications, integrations, playbooks, connectors, and settings.

## Core Product Surfaces

- `Dashboard`: company-level operating summary for customer health and automation performance.
- `Signals`: live behavioral risk queue with triage and resolution controls.
- `Users`: customer health grid and manual retention playbooks.
- `Resolutions`: autonomous execution center for the AI agent.
- `Analytics`: revenue, health, and prioritization intelligence.
- `Reports`: executive-facing narrative summaries.
- `Notifications`: shared operator alert feed.
- `Integrations`: inbound data source management and provider onboarding.
- `Playbooks`: workflow library with approval policy and step editing.
- `Resolutions`: now also includes the approval queue for gated high-risk automations.
- `Connectors`: outbound action execution and provider configuration.
- `Settings`: persisted workspace, AI, and notification preferences.

## Architecture Overview

Romino is evolving toward a modular, multi-language architecture:

- **Frontend (Next.js / TypeScript)**: operator console, dashboards, configuration, and reporting, now located under `client/`.
- **Backend Platform (Go)**: auth, billing, RBAC, event ingestion, workspace APIs, and action execution, under `backend/`.
- **AI / Intelligence Layer (Python)**: signal detection, intent inference, friction scoring, and decisioning, under `agent/`.

For now, the system runs as a pragmatic modular monolith:

- A production-ready Next.js app with a TypeScript backend under `client/`.
- A Go backend skeleton under `backend/` that will gradually absorb platform responsibilities.
- A Python AI skeleton under `agent/` that will host the decision engine and signal pipeline.

### Current Next.js Backend

Today, Romino still ships through the Next.js app inside `client/`:

- Route handlers under `client/src/app/api/*`
- Structured backend services under `client/src/server/*`
- Server facade in `client/src/lib/romino-backend.ts`
- Autonomous reasoning and event-to-signal logic in `client/src/lib/romino-agent.ts`
- Shared product domain types and derived metrics in `client/src/lib/romino-state.ts`
- Shared dashboard state provider in `client/src/hooks/use-romino-workspace.tsx`

Persistence is stored in `/data/romino-db.json` at runtime. That makes the system stateful and centralized without adding external infrastructure. It is a practical step toward a real backend while keeping this repo deployable today.

For production:

- Set `DATABASE_PROVIDER=postgres`
- Set `DATABASE_URL`
- Install the `pg` package before deploying with the Postgres adapter
- If `pg` is not installed, the server now falls back to the file adapter instead of crashing

For AI-backed operator briefs:

- Set `OPENAI_API_KEY`
- Set `OPENAI_MODEL`
- Optionally set `OPENAI_BASE_URL` for compatible providers

## Product Direction

If this becomes the million-dollar company you want, the next architectural steps are not more UI. They are:

1. Replace file storage with Postgres (and wire the Go backend to it).
2. Add event ingestion from product analytics and support systems into Kafka.
3. Introduce a dedicated AI runtime in `agent/` for decisioning and action execution.
4. Gradually move platform concerns (auth, billing, RBAC, event ingestion, connectors) into the Go backend.
5. Add deeper audit logs, role-based access, and integrations with CRM/helpdesk tooling.

The product and business rationale for that roadmap is documented in:

- `docs/product-strategy.md`
- `docs/postgres-schema.sql`
- `docs/backend-architecture.md`

## Local Development

- Install dependencies: `pnpm install`
- Start development: `pnpm dev`
- Type-check: `pnpm exec tsc --noEmit`

Demo login:

- Email: `founder@romino.ai`
- Password: `demo12345`
- Role: `admin`

Behavior ingest:

- Endpoint: `POST /api/events/ingest`
- Purpose: accept product telemetry and turn it into behavioral signals
- Optional auth: set `ROMINO_INGEST_API_KEY` and send it as `x-romino-ingest-key`

Workspace operation APIs:

- `PATCH /api/workspace/integrations/[integrationId]/config`: save inbound provider configuration
- `POST /api/workspace/playbooks`: create a playbook
- `PATCH /api/workspace/playbooks/[playbookId]`: update a playbook
- `DELETE /api/workspace/playbooks/[playbookId]`: remove a playbook
- `PATCH /api/workspace/connectors/[connectorId]/config`: save outbound connector configuration
- `POST /api/workspace/connectors/[connectorId]`: execute a connector through its provider adapter
- `POST /api/workspace/playbooks/[playbookId]/approval`: submit a playbook for approval
- `PATCH /api/workspace/approvals/[approvalId]`: approve or reject a queued request
- `PATCH /api/workspace/approvals/[approvalId]/assignee`: change the current approval owner
- `POST /api/workspace/approvals/[approvalId]/remind`: emit a reminder notification for a pending approval
- `POST /api/workspace/security/rotate-secrets`: re-encrypt provider secrets with the active key version
- `GET /api/workspace/reports/operations`: fetch admin operational reporting data
- `POST /api/workspace/operations/sweep`: run a manual admin-triggered ops sweep
- `POST /api/internal/ops/sweep`: scheduler-safe worker endpoint that claims and runs due jobs
- `POST /api/internal/connectors/[connectorId]/receipt`: authenticated callback for external delivery receipts

Operational durability:

- Background job state is now persisted for the `operations.sweep` scheduler loop
- Operational report snapshots are persisted so leadership can compare prior sweeps over time
- `connector.reconcile` is persisted as a second worker job for stale delivery reconciliation

Secret rotation:

- `ROMINO_SECRET_KEY` sets the active encryption key
- `ROMINO_SECRET_KEY_VERSION` tags newly encrypted secrets
- `ROMINO_SECRET_KEY_LEGACY` accepts comma-separated `version=secret` pairs for decrypting and lazily rotating older records

Operations scheduling:

- Set `ROMINO_OPERATIONS_API_KEY`
- Send it as `x-romino-ops-key` to `POST /api/internal/ops/sweep`
- The worker claims due background jobs using persisted lock state, then runs reminders, escalations, and audit updates
- Or run `pnpm ops:worker` with `ROMINO_APP_URL`, `ROMINO_OPERATIONS_API_KEY`, and optional `ROMINO_WORKER_INTERVAL_MS`

## Validation Notes

- TypeScript validation passes with `pnpm exec tsc --noEmit`.
- `pnpm build` was started in this environment but did not complete before being terminated; the previous remote-font build blocker has already been removed by switching to local fonts.
