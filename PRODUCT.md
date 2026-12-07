# SalesFlow

SalesFlow is a multi-tenant, WhatsApp-first sales CRM and revenue automation platform. It launches in Kenya and then expands across Africa.

**The governing specification is [docs/product/SPEC.md](docs/product/SPEC.md).** It harmonizes the two source PRD/TSDs. Delivery status lives in [docs/BACKLOG.md](docs/BACKLOG.md), and decisions in [docs/adr](docs/adr).

## In one paragraph
Capture every inquiry from Meta lead ads, WhatsApp, calls, websites and walk-ins. Route each one to the right salesperson within seconds. Work it in one inbox and pipeline with automatic follow-ups. Close it with a quotation, an invoice and M-Pesa payment, and measure which channels produce collected revenue.

The first pilot is Rentrow's landlord acquisition.

## Stack (SPEC §2, B§11)
- **Backend:** Go modular monolith (Chi, pgx, sqlc, Goose, River).
- **Processes:** API, worker and scheduler.
- **Database:** PostgreSQL with row-level security, pgvector and pg_trgm.
- **Events:** transactional outbox.
- **Realtime:** SSE.
- **Storage:** S3-compatible.
- **Web:** Next.js, TypeScript, Tailwind and shadcn/ui.
- **Mobile:** native Kotlin Android (later).
- **Tooling:** Docker Compose, GitHub Actions, OpenTelemetry.

## Delivery rules
- Plan each milestone against SPEC and its backlog epics before coding, and record deviations as ADRs.
- A feature is done only when it meets the Definition of Done in B§47 and the checks in `.claude/skills/engineering-workflow` pass.
- External integrations are done only after a real provider sandbox flow.
- Never present a mock or placeholder as implemented.
