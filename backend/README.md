## Romino Backend (Go Modular Monolith)

This directory will contain the Go backend for Romino, structured as a modular monolith that can later be split into separate microservices.

High-level goals:

- Provide a single deployable Go binary that exposes:
  - Public workspace APIs (REST / JSON)
  - Internal platform APIs used by the Next.js frontend
  - Internal APIs used by the AI layer (Python)
- Encapsulate platform domains behind clear packages:
  - Auth, RBAC, Billing
  - Event ingestion and validation
  - Action execution and integrations
  - Shared platform concerns (logging, metrics, telemetry, config)

Planned top-level layout (mirrors the architectural doc):

- `cmd/` – entrypoints (api-gateway, event-ingestion, action-executor, etc.)
- `internal/` – domain modules (auth, billing, rbac, events, actions, integrations, platform)
- `pkg/` – shared infrastructure helpers (database, redis, kafka, config)
- `migrations/` – SQL schema and migrations for Postgres / ClickHouse
- `deployments/` – Docker and Kubernetes manifests

The initial implementation will start as a modular monolith (single process) and evolve toward independent services once traffic and isolation requirements justify the split.

