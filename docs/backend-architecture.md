# Romino Backend Architecture

## Goal

Romino should operate like a real product backend, not a collection of route handlers.

The architecture in this repo now follows a layered structure:

- `core`
  Contracts, error types, and the server container
- `infrastructure`
  Database adapters and repositories
- `services`
  Auth, workspace operations, event ingestion, audit, and AI orchestration
- `app/api`
  Thin HTTP transport adapters

This is the right direction for a startup because it keeps business logic portable. The transport layer can change, the storage layer can change, and the product logic remains stable.

## Current Structure

- `src/server/core/container.ts`
  Composition root for backend services
- `src/server/core/contracts.ts`
  Repository and service interfaces
- `src/server/core/errors.ts`
  Shared application error types
- `src/server/infrastructure/storage/file-database-adapter.ts`
  Current persistence adapter
- `src/server/infrastructure/storage/postgres-database-adapter.ts`
  Production database adapter for Postgres-backed deployments
- `src/server/infrastructure/repositories/*`
  Access to accounts, workspace state, and audit logs
- `src/server/services/auth-service.ts`
  Authentication and session lifecycle
- `src/server/services/workspace-service.ts`
  Core business operations for the operator console
- `src/server/services/event-ingestion-service.ts`
  Product telemetry ingestion and normalization
- `src/server/services/idempotency-service.ts`
  Replay protection for write endpoints
- `src/server/services/ai/*`
  AI provider abstraction and orchestration

## Why This Is More Production-Grade

The main improvements over the earlier implementation are:

- Business logic is no longer embedded directly in route handlers.
- Auth, workspace, AI, and event ingestion are separated into services with explicit responsibilities.
- Persistence goes through repositories and a storage adapter, which makes swapping to Postgres straightforward.
- Audit logging is now a first-class concern.
- AI is no longer treated as a UI gimmick; it has a defined orchestration layer and provider contract.
- Mutating endpoints can enforce RBAC, idempotency, and serialized writes.

## AI Layer

Right now the AI layer supports two providers:

- `HeuristicAIProvider`
- `OpenAICompatibleProvider`

The heuristic provider is a fallback. The OpenAI-compatible provider is the production path when credentials are configured.

The production upgrade path is:

1. Replace `HeuristicAIProvider` with an OpenAI-backed provider.
2. Keep `AIOrchestrator` as the policy and prompt boundary.
3. Let the provider generate structured outputs only within explicit guardrails.

That pattern matters because startups fail when they couple raw model calls directly to business actions. The orchestration layer should remain the trust boundary.

## Storage Layer

The current default adapter is file-backed for local execution:

- `FileDatabaseAdapter`

The production adapter path is:

- `PostgresDatabaseAdapter`

The Postgres adapter uses transactional row locking for serialized writes. It currently persists the application state in a JSONB singleton row so the service layer can stay stable while the relational rollout is completed.

That is the key production benefit of this structure: moving to real infrastructure becomes an implementation swap, not a product rewrite.

## Command Safety

State-changing endpoints now have three protection layers:

1. Role-based authorization
   Admins can manage high-sensitivity settings and team access. Operators can work the queue.
2. Idempotency keys
   Retries from clients, workers, or webhooks can be replay-safe.
3. Serialized mutations
   The storage layer supports transaction boundaries so command handlers mutate state under a single write lock.

This is the minimum baseline for a backend you expect real teams to depend on.

## Next Backend Upgrades

1. Replace the JSONB singleton in Postgres with fully relational repositories backed by `docs/postgres-schema.sql`.
2. Add database-level migration tooling and connection pooling.
3. Introduce role-scoped policies for more granular permissions than admin/operator/viewer.
4. Store idempotency responses in dedicated infrastructure with TTL cleanup.
5. Add integration connectors for upstream event producers and downstream action executors.
6. Add background workers for asynchronous agent actions and long-running workflows.
