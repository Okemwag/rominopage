# SalesFlow: harmonized product and technical specification

Status: **governing** (adopted 2026-12-05). This document merges the two source specifications and resolves every conflict between them. When code, an ADR or a skill disagrees with this document, this document wins, unless a later ADR in `docs/adr/` explicitly supersedes a section.

## 0. Sources and precedence

| Ref | Document |
| --- | --- |
| **B** | *Sales CRM & Revenue Automation Platform: Comprehensive PRD & TSD*, v1.0, §1–§50. This is the primary source. |
| **A** | *SalesFlow PRD & Technical Specification*, v1.0, §1–§58.5 (the copy received was truncated in §58.5). This is the secondary source. |

Where they conflict, these rules apply, highest first:
1. The owner's explicit decisions, recorded in ADRs (for example: no `apps/` folder; keep the original website design).
2. This document, including the resolutions in §16.
3. **B**.
4. **A**, for detail that B lacks (A's field lists, endpoint lists and the full workflow trigger catalogue stay valid unless they contradict B).

Section references in code, tests and backlog use `B§n` or `A§n`. A bare `§n` means a section of this document.

## 1. Product

A multi-tenant, WhatsApp-first sales CRM and revenue automation platform. Kenya first, then the rest of Africa. B§1–§4 hold the vision, problem statement, target market and goals.

**North-star metric:** qualified leads converted into paying customers, per active business, per month (B§4).

**MVP promise (B§44):** capture every inquiry, respond faster, manage every sales opportunity, and stop losing customers to poor follow-up.

**First pilot:** Rentrow. Landlord acquisition runs through the Rentrow pipeline in B§45.2, measured against a pre-adoption baseline (B§45.3).

## 2. Modules, priority and code ownership

P0 = commercial MVP; P1 = full competitive product; P2 = expansion. Package names are relative to `backend/internal/`.

| ID | Module | Priority | Package(s) |
| --- | --- | --- | --- |
| M01 | Authentication and onboarding | P0 | `identity` |
| M02 | Organizations, teams and roles | P0 | `organization`, `authorization` |
| M03 | Contacts and companies | P0 | `contact`, `company` |
| M04 | Lead capture and qualification | P0 | `lead` |
| M05 | Pipelines and deals | P0 | `pipeline`, `deal` |
| M06 | Unified inbox | P0 | `conversation`, `messaging` |
| M07 | WhatsApp | P0 | `integration/whatsapp` |
| M08 | Facebook and Instagram lead ads | P0 | `integration/meta` |
| M09 | Tasks, appointments, reminders | P0 | `task` |
| M10 | Lead assignment engine | P0 | `assignment` |
| M11 | Workflow automation | P0 basic / P1 advanced | `automation` |
| M12 | Analytics and reporting | P0 | `analytics` |
| M13 | SaaS subscription billing | P0 | `subscription` |
| M14 | Administration and audit logs | P0 | `audit`, `admin` |
| M15 | Android smart call capture | P1 | `telephony`, `android/` |
| M16 | AI assistant and knowledge base | P1 | `ai` |
| M17 | Product catalog and quotations | P1 | `catalog`, `quotation` |
| M18 | Invoicing and merchant payments | P1 | `invoice`, `payment`, `integration/mpesa` |
| M19 | Messenger and Instagram DMs | P1 | `integration/messenger`, `integration/instagram` |
| M20 | Campaigns and segmentation | P1 | `campaign` |
| M21 | Email and SMS | P1 | `integration/email`, `integration/sms` |
| M22 | Public API and outbound webhooks | P1 | `integration` (webhooks), API keys in `identity` |
| M23 | Advanced revenue intelligence | P2 | `analytics` |
| M24 | Custom objects and industry templates | P2 | TBD |
| M25 | Integration marketplace | P2 | `integration` |
| M26 | Enterprise SSO and security controls | P2 | `identity` |

Cross-cutting: activity timeline and notes (`activity`), notifications (`notification`), files (`platform/storage`), search (`platform/search`, when built).

**Package layout per module (B§12.1):** `entity.go`, `service.go`, `repository.go`, `postgres.go`, `handler.go`, `validation.go`, `authorization.go`, `events.go`, `errors.go`, plus tests. Handlers contain no SQL and no business logic. Providers are reached only through interfaces.

## 3. Roles and permissions

**System roles (B§5):** `owner`, `admin`, `manager`, `agent`, `marketing`, `finance`, `viewer`. The platform super-admin is separate from tenant roles. Support access to tenant data needs time-limited, audited authorization (A§5.8).

**Permission codes:** `resource.action` (B§30.3), for example `contact.read`, `lead.assign`, `deal.close`, `payment.refund`, `billing.manage`, `audit.read`.

**Scope:** each role grant carries a record scope, one of `own | team | all`. This is A's scope dimension, kept as a separate attribute rather than embedded in the code string. A grant with no scope applies organization-wide.

The B§5.9 matrix is the default seeding for system roles. Organizations may create custom roles (custom roles are a Business-plan entitlement). Every check happens in the backend service (B§30.3); frontend checks are cosmetic.

## 4. Data conventions

| Concern | Rule |
| --- | --- |
| IDs | UUIDv7, generated by the application |
| Tenant key | `organization_id uuid NOT NULL` on every tenant-owned row |
| Time | `timestamptz` in UTC; display in the organization or user timezone (default `Africa/Nairobi`) |
| Money | `bigint` `*_minor` plus `char(3)` ISO 4217 currency. **API JSON carries minor amounts as strings** (B§14.1); never floats |
| Rates | probability as integer percent `0–100` (B§14.4); fractions in basis points where finer precision is needed |
| Phones | E.164 (`0712345678` becomes `+254712345678`) |
| Countries | ISO 3166-1 alpha-2 |
| Enum values | **lowercase snake_case** in the database and the API (`new`, `pending_customer`, `closed_won`) |
| Concurrency | `version integer` on mutable records; writes send `expected_version`; a mismatch returns 409 |
| Soft delete | `deleted_at` (restorable through `/restore`); hard deletion only via privacy and retention workflows |
| Flexible data | JSONB with object checks; custom-field values validated against definitions server-side |
| Financial history | immutable confirmed records; corrections by reversal or adjustment rows |

## 5. Multi-tenancy (B§13, A§34)

Every tenant-owned table has all four controls:
1. Composite `(organization_id, id)` unique keys and foreign keys.
2. `ENABLE` and `FORCE ROW LEVEL SECURITY` with the `app.organization_id` policy.
3. Explicit revokes for rights the runtime role must not hold.
4. A two-tenant integration test.

Tenant context is set with transaction-local `set_config` (`database.InTenantTx`).

Database roles (ADR 0002, ADR 0004):
- `salesflow_migrator` owns the schema.
- `salesflow_app` runs the API and worker; it is bound by RLS.
- `salesflow_dispatcher` reads the outbox only, with BYPASSRLS.

Isolation also covers cache keys, storage prefixes, job arguments, SSE streams, search, AI retrieval and exports. The organization comes from verified membership or verified integration ownership, never from a request body. A tenant-routing seam (B§13.5) is kept in `platform/database`.

## 6. HTTP API (B§15, A§38–§39)

- **Base path:** `/v1`. Tenant routes live under `/v1/organizations/{organization_id}/…`. Provider webhooks and public token links use separate non-tenant paths.
- **Authentication:** web clients use an HttpOnly, Secure, SameSite=Lax session cookie plus CSRF protection on state-changing requests. Mobile and API clients use `Authorization: Bearer`. Clients may send `X-Request-ID`; the server validates it or replaces it. Creates and payments accept `Idempotency-Key`.
- **Success:** `{"data": …, "meta": {"request_id": …}}`.
- **Lists:** `{"data": [...], "meta": {"request_id", "next_cursor", "has_more", "limit"}}`. Cursors are opaque, validated and bound to the query. Default `limit` is 50, maximum 100. Bulk work runs as asynchronous export jobs.
- **Errors (B§15.1 shape, A§38.5 codes), sent as `application/problem+json`:**
  ```json
  {"type": "/errors/validation-error", "title": "Validation failed", "status": 422,
   "code": "VALIDATION_ERROR", "detail": "One or more fields are invalid.",
   "errors": [{"field": "phone", "message": "…"}], "request_id": "…"}
  ```
- **Error codes:** `VALIDATION_ERROR`, `UNAUTHENTICATED`, `FORBIDDEN`, `RESOURCE_NOT_FOUND`, `TENANT_ACCESS_DENIED`, `CONFLICT`, `VERSION_CONFLICT`, `RATE_LIMIT_EXCEEDED`, `SUBSCRIPTION_REQUIRED`, `ENTITLEMENT_EXCEEDED`, `INTEGRATION_DISCONNECTED`, `PROVIDER_UNAVAILABLE`, `MESSAGE_POLICY_VIOLATION`, `PAYMENT_PENDING`, `INTERNAL_ERROR`, plus the transport codes `METHOD_NOT_ALLOWED` and `PAYLOAD_TOO_LARGE`.
- **Status codes** follow B§15.2. A 202 means accepted for asynchronous work, never delivered or paid. Unauthorized records return 404 so their existence isn't revealed.
- **Endpoint inventory:** B§15.3–§15.14, extended by A§39 where B is silent (for example `/contacts/{id}/consents`, the public quotation and invoice links in A§39.16, and file upload URLs).
- **Contract:** `contracts/openapi.yaml` (OpenAPI 3.1) is the source of truth. Server types are generated with `oapi-codegen` from Phase 1 endpoints onward.

## 7. Events and outbox (B§16, A§43)

**Envelope (B§16.2):** `event_id, event_type, event_version, organization_id, aggregate_type, aggregate_id, aggregate_version, occurred_at, correlation_id, causation_id, data`.

**Outbox:** each event is written in the same transaction as the business change. The scheduler's dispatcher enqueues delivery jobs and marks events published in a single transaction. Delivery is at-least-once; consumers deduplicate on `(consumer_name, event_id)` in the same transaction as their writes. Attempt counts live on the River job, not on the outbox row.

**Catalogue:** B§16.1 is the core list. A§20.3's trigger list extends it for automation (for example `contact.tag_added`, `invoice.overdue`, `schedule.triggered`).

Events carry the minimum customer data needed. Global ordering is never assumed; aggregate-ordered consumers check `aggregate_version`.

## 8. Background jobs (B§17, A§44)

| Queue | Use | Priority |
| --- | --- | --- |
| `webhooks` | persisted provider events | high |
| `messages_inbound` | inbound message processing (kept separate per B§17.3 so it can't be starved) | highest |
| `messages_outbound` | provider sends | high |
| `lead_ingestion` | external lead retrieval | high |
| `events` | outbox delivery to consumers | high |
| `automation` | workflow steps | normal |
| `scheduled` | delays, reminders, SLA timers | normal |
| `notifications` | email, push, in-app | normal |
| `media` | media download, scanning, documents | normal |
| `billing` | subscriptions and payments | normal |
| `reconciliation` | provider sync and lead and payment recovery | normal |
| `campaigns` | campaign sends, isolated so they can't flood other queues (B§17.3) | low |
| `analytics` | aggregation | low |
| `ai` | summaries, extraction, embeddings | low |
| `exports` | exports and document generation | low |

- **Retries:** 30 s, 2 m, 10 m, 30 m, 2 h, 6 h, with jitter, then dead-letter.
- **Error classes:** `transient`, `permanent`, `rate_limited`, `authorization_required`, `invalid_request`, `unknown_outcome`. An `unknown_outcome` must be reconciled before any non-idempotent retry.
- **Fairness:** per-tenant concurrency limits and per-provider rate limits.

## 9. Real time (B§18, A§51)

SSE at `GET /v1/organizations/{organization_id}/events`. Each event carries an ID for replay; heartbeats keep the stream alive. Authorization is checked at connect and again when a membership is revoked. PostgreSQL `LISTEN/NOTIFY` wakes the stream, backed by durable notification rows; Redis is optional later (ADR 0004). Clients treat events as cache-invalidation hints.

## 10. Integrations (B§19–§21, B§26, A§45–§47, A§53)

- **Adapters:** one capability interface per domain (messaging, payments, AI). Provider JSON never leaks into domain types.
- **Lifecycle:** `disconnected, connecting, connected, degraded, reauthorization_required, suspended`. Health is tracked per capability as well as per account.
- **Credentials:** envelope encryption, decrypted only inside integration workers, never sent to the browser.
- **Webhooks:** stored in the `webhook_inbox` table. The handler checks the body size limit, verifies the signature against the raw body with a constant-time compare, persists, deduplicates, enqueues and then acknowledges. No slow work happens before acknowledgement.
- **Reconciliation** is first-class: missed leads, unknown message outcomes, missing payment callbacks.
- **Meta:** OAuth state must be single-use, short-lived and bound to the user and organization; use PKCE where the provider supports it. Meta business verification and app review start in Phase 0, not at the end.
- **WhatsApp:** official Cloud API only. The composer enforces the customer service window and template rules. Messaging price is tracked separately from send eligibility.
- **M-Pesa:** Daraja or a licensed PSP. An STK initiation response is not payment. Funds settle to the merchant. Subscription and merchant ledgers are separate.

## 11. State enumerations

| Entity | Values |
| --- | --- |
| Contact lifecycle | `prospect, engaged, qualified, customer, repeat_customer, inactive` |
| Lead status | `new, assigned, contacted, qualifying, qualified, unqualified, converted, archived` |
| Lead temperature | `hot, warm, cold, unclassified` |
| Lead priority | `low, normal, high, urgent` |
| Pipeline stage type | `open, won, lost` |
| Deal status | `open, won, lost` (archive via `deleted_at`) |
| Conversation | `open, pending_customer, pending_internal, snoozed, resolved` |
| Message | `draft, queued, sending, accepted, sent, delivered, read, failed, unknown` |
| Message direction | `inbound, outbound` |
| Template | `draft, pending, approved, rejected, paused, disabled` |
| Task | `pending, in_progress, completed, cancelled` (overdue is computed) |
| Quotation | `draft, pending_approval, approved, sent, accepted, rejected, expired, cancelled` |
| Invoice | `draft, issued, partially_paid, paid, void` (overdue is computed) |
| Payment | `created, pending, succeeded, failed, cancelled, expired, unknown, reversed` |
| Subscription | `trialing, active, past_due, suspended, cancelled, expired` |
| Membership | `invited, active, suspended` |
| Organization | `active, suspended, closed` |
| Workflow run | `pending, running, waiting, waiting_approval, completed, failed, cancelled, timed_out` |
| File upload | `initiated, uploading, quarantined, scanning, available, rejected, deleted` |
| Call disposition | `interested, not_interested, no_answer, callback_requested, meeting_scheduled, qualified, wrong_number, existing_customer, other` |
| Campaign | `draft, pending_approval, scheduled, running, paused, completed, cancelled, failed` |

## 12. Security and privacy

B§30–§31 and A§41, A§58 apply in full:
- Argon2id password hashing.
- Revocable server sessions.
- MFA required for platform operators.
- CSRF protection.
- SSRF guard on outbound webhooks.
- Audit logging with redaction.
- Consent and lawful-basis records.
- Kenya Data Protection Act readiness: DPA, subprocessors, retention and data subject requests.

Commercial invoices must not be described as fiscal or tax-compliant until KRA eTIMS requirements are validated.

## 13. Non-functional targets

B§33, NFR-001 to NFR-017, and A§4.3. These are acceptance targets, not guarantees. CI gates (B§36):
- `gofmt`, `go vet`, `go test`, `go test -race`, `govulncheck`
- sqlc drift check and OpenAPI lint
- web: lint, typecheck, unit tests, build, Playwright

## 14. Acceptance test matrix

B§37.2, T001–T030, is mandatory. Each test ID is referenced from the test that proves it (`// T006`). B§37.4 lists the concurrency tests that must exist before their domain is marked done.

## 15. Delivery plan (B§39, renumbered epics B§46)

| Phase | Scope | Exit condition |
| --- | --- | --- |
| 0 Foundation and feasibility | E01, E10; external: Meta app and business verification, WhatsApp prototype, M-Pesa sandbox app, Android CRM call-log eligibility, privacy assessment | Foundation runs; external integrations shown feasible |
| 1 Core CRM | E02–E09, E14 (CSV), basic dashboard | A business manually manages its full lead-to-deal process (B§7.1 acceptance) |
| 2 Lead acquisition | E11, E12, E13, E14 (web forms), reminders, reconciliation | A Meta form submission becomes a correctly attributed and assigned lead |
| 3 Unified inbox | E15–E18 | A team handles WhatsApp entirely in SalesFlow |
| 4 Automation, analytics, launch | E19–E24, including M-Pesa subscription payments | Controlled paid MVP launch |
| 5 Competitive expansion | E25–E29 | n/a |
| 6 Revenue automation | E30–E33, then E34–E35 | n/a |

## 16. Conflict resolutions (A vs B)

| Topic | A | B | Decision |
| --- | --- | --- | --- |
| Error body | nested `{"error": {...}}` | flat problem details | **B**, keeping A's code list |
| Pagination | top-level `pagination` | inside `meta` | **B** |
| Enum casing | UPPERCASE | lowercase | **B** (lowercase snake_case) |
| Permission format | `resource:action:scope` | `resource.action` | **B** codes, plus A's scope as a grant attribute |
| Money in JSON | integer | string | **B** |
| Probability | basis points | percent 0–100 | **B** for stage and deal probability |
| Soft delete | `archived_at` | `deleted_at` | **B** |
| Membership table | `organization_memberships` | `memberships` | **B** |
| Webhook table | `webhook_events` | `webhook_inbox` | **B** |
| Workflow runs | `workflow_executions` | `workflow_runs` / `workflow_steps` | **B** |
| Event envelope | `schema_version`, `payload` | `event_version`, `aggregate_version`, `data` | **B** |
| Queues | 15 names | 12 names | **B**, plus A's separate inbound and campaign queues and the outbox `events` queue (§8) |
| Module names | plural, `products`, `billing` | singular, `catalog`, `subscription`, `telephony`, `integration/<provider>` | **B**, plus `authorization`, `activity`, `notification`, `admin` |
| Repo layout | `apps/web`, `packages/` | `apps/web`, `apps/android`, `contracts/`, `docs/adr` | `web/` at root (owner decision), future `android/` at root, `contracts/`, `docs/adr`; `packages/` deferred (ADR 0004) |
| Scheduler process | `cmd/scheduler` | API + worker + migrate | Keep `cmd/scheduler` (outbox dispatcher, delays), ADR 0004 |
| Redis | in the initial system | not required | **B**; deferred, ADR 0004 |
| Roadmap | 12 phases | Phases 0–6 | **B** |
| M-Pesa subscription renewals | must not advertise automatic recurring collection | MVP includes M-Pesa subscription payments | Both: MVP charges each renewal via STK Push with customer approval; no auto-debit claim until the provider supports it |
| Annual pricing | not specified | not specified | Open (DEC-03); the site keeps the original 15% annual toggle, marked preliminary |
| Spec gap after A§58.5 | truncated | B§32–§50 | B covers it |

## 17. Open decisions

| ID | Question |
| --- | --- |
| DEC-02 | KRA eTIMS e-invoicing obligations and design (B§31.4, A§24.5) |
| DEC-03 | Annual discount and billing intervals |
| DEC-05 | Hosting region (data residency and cross-border assessment). Provider decided: Google Cloud, default region `africa-south1` (ADR 0009) |
| DEC-06 | Transactional email provider (Resend or SES) and the SMS provider contract |
