# Delivery backlog

Epics follow B§46; phases follow SPEC §15. Status values:
- **Not started** / **In progress**
- **Implemented, tested locally**: proof passes locally; CI not yet run
- **Done**: CI green and acceptance criteria met
- **Scaffold only**
- **Blocked (external)**: waiting on a provider, legal or commercial action

Acceptance test IDs (T001–T030) refer to B§37.2.

## Phase 0: foundation and feasibility

| Epic | Deliverable | Proof | Status |
| --- | --- | --- | --- |
| E01 | Repository, Compose (all processes), CI with race, govulncheck, sqlc drift and OpenAPI lint gates; database roles; Go 1.27.4 | `make up`, `make test-go test-db`, CI | Implemented, tested locally; CI not yet run |
| E10 | Transactional outbox, dispatcher (`cmd/scheduler`), idempotent delivery, 15 job queues | outbox isolation and delivery tests | Implemented, tested locally |
| F-META | Meta developer app, business verification, lead retrieval permissions (B§20.6) | App review approval | **Blocked (external): owner action** |
| F-WA | WhatsApp Cloud API prototype send/receive with a test number | sandbox message round trip | Not started (needs the Meta app) |
| F-MPESA | Daraja sandbox app and STK Push prototype | sandbox STK round trip | **Blocked (external): owner action** |
| F-ANDROID | Google Play call-log eligibility for an enterprise CRM (B§7.8) | policy review | Not started |
| F-PRIVACY | Initial privacy and security assessment; ODPC registration questions for counsel (B§31) | written assessment | Not started |

## Phase 1: core CRM

Exit condition: a business manually manages its complete lead-to-deal process without any integration (B§7.1 acceptance).

| Epic | Deliverable | Proof | Status |
| --- | --- | --- | --- |
| E02 | Register, login, logout, sessions (list, revoke, revoke others), bearer token mode, Argon2id, login limits, CSRF Origin check; email verification, password reset, email one-time-code MFA with recovery codes (emails via Resend, DEC-06) | T001, auth flow and CSRF tests, `TestIdentityEmailFlows` | **Implemented, tested locally** (emails captured by a recording mailer; a live Resend send needs `RESEND_API_KEY`). Remaining: Google sign-in (AUTH-002) |
| E03 | Organizations with defaults (KES, Africa/Nairobi), slugs, owner membership, settings and business hours with optimistic locking, invitations by email, teams, member role changes and suspension with a last-owner guard | T001, T008 org update, T021, `TestTeamAndMembers` | **Implemented, tested locally** |
| E04 | RBAC: permission catalogue, 7 system roles from the B§5.9 matrix, custom roles (role.manage, no privilege escalation), own/team/all scopes, membership middleware (404 for non-members), forced RLS on every tenant table, composite foreign keys | T002, viewer 403, RLS and FK tests, catalogue-driven two-tenant test over all 35 tenant tables, `TestNoRoleEscalation` | **Implemented, tested locally** |
| E05 | Append-only audit log with request ID, IP and user agent; `GET /audit-logs` (audit.read) with filters; web audit log page | privilege tests | **Implemented, tested locally** |
| E06 | Contacts and companies, E.164 identities, duplicate detection with 409 and match lookup, email verification by one-time code, consent, merge with history, privacy export/delete/erase, tags, custom fields, timeline and notes | T004, T005, concurrent merges, `TestContacts`, `TestDuplicateConflictHidesOutOfScopeContacts` | **Implemented, tested locally** for the tested paths. Not covered by tests: erasure scrubbing of notes and merge snapshots, verification-code attempt cap under concurrency |
| E07 | Leads, sources, saved views, assignment with history, qualification (BANT and industry templates, custom questions), scoring and temperature, idempotent transactional conversion | T007 (five concurrent conversions), `TestLeadsAndDeals`, `TestAgentConvertsAssignedLead` | **Implemented, tested locally**. Not covered by tests: saved views, custom qualification questions |
| E08 | Pipelines from industry templates, stages (reorder, probability, stall days), deals, stage history, `expected_version` moves with optimistic board rollback, won/lost reasons, reopen, weighted forecast | T008, `TestLeadsAndDeals` | **Implemented, tested locally** for moves, won/lost and forecast. Not covered by tests: concurrent stage edits/deletes (pipeline row lock), reopen |
| E09 | Tasks (recurrence, overdue), appointments with overlap warnings and reminders, calendar agenda, in-app notifications | `TestTasksAndImports`, API tests | **Implemented, tested locally**. Not covered by tests: recurrence roll-over, appointment reminders, task list paging |
| E14a | CSV/XLSX contact and lead import (preview, column mapping, duplicate strategy, background processing, row errors) and CSV export with expiring downloads | `TestTasksAndImports`, live smoke import | **Implemented, tested locally** for CSV. Not covered by tests: XLSX import and its unzip limits, export expiry |
| — | Web app: sign-up, sign-in with MFA, verify/reset pages, invitations, onboarding, organization switcher, dashboard, contacts, companies, leads, deals board, tasks, calendar, notifications, settings | Playwright (public pages, sign-in gate), live smoke run against the API at 1440×900 and 390×844 | **Implemented, manually verified**. The Playwright suite covers public pages and the sign-in gate only; signed-in flows were checked by a scripted local smoke run, not by an automated test |

### Phase 1 follow-ups (deferred from the feature review, 2026-12-07)
- Outbox events missing for companies, pipelines, lead/deal delete, and contact delete/consent/erase.
- `expected_version` on every lead write; merge and lifecycle writes don't bump versions.
- Import drops `custom_fields`; export has no row cap; transient matcher failures count as row errors.
- Phone `00` prefix normalization; escape `%`/`_` in ILIKE searches.
- Notification read returns 204 (contract says 200); slug collision retry; runtime response validation in the web client.
- Board column counts aren't updated optimistically.
- RLS allowlist ADR; membership DELETE policy; the users "colleague" policy should check membership status.
- Agent `deal.close` vs the B§5.9 matrix needs a decision.
- Purge of expired export files and idempotency keys (expired keys are reclaimed on reuse, but rows aren't deleted).
- Document `TRUST_PROXY_HEADERS=true` when the API sits behind the web proxy (login limits key on client IP).
- Tests still to write: parallel OTP guesses, concurrent stage delete vs deal create, erasure scrub, XLSX import.

## Phase 2: automated lead acquisition

| Epic | Deliverable | Status |
| --- | --- | --- |
| E11 | Assignment engine: round robin with a locked cursor, capacity, SLA escalation (T006) | Not started |
| E12 | Integration registry, envelope-encrypted credentials, webhook inbox | Not started |
| E13 | Meta Lead Ads: OAuth, pages/forms, verified webhooks, mapping, reconciliation (T003, T011) | Not started (needs F-META) |
| E14b | Website forms (public submissions) | Not started |

## Phase 3: unified inbox

| Epic | Deliverable | Status |
| --- | --- | --- |
| E15 | Conversations and message storage, out-of-order status handling (T012) | Not started |
| E16 | SSE real-time notifications with replay | Not started |
| E17 | WhatsApp Cloud API: onboarding, templates, service window (T009, T010) | Not started (needs F-META/F-WA) |
| E18 | Unified inbox frontend | Not started |

## Phase 4: automation, analytics and paid MVP launch

| Epic | Deliverable | Status |
| --- | --- | --- |
| E19 | Rules-based workflows, durable delays, versioning (T013, T014) | Not started |
| E20 | Sales dashboard and lead-source reporting (cohort and period metrics) | Not started |
| E21 | Plans, entitlements, usage metering (T020) | Not started |
| E22 | M-Pesa subscription payments: STK Push per renewal with customer approval (SPEC §16) | Not started (needs F-MPESA) |
| E23 | Security hardening, load tests (NFR-011–013), backup restore drill | Not started |
| E24 | Pilot onboarding (Rentrow baseline per B§45.3) | Not started |

## Phase 5: competitive expansion
E25 Android companion · E26 smart call capture (needs F-ANDROID) · E27 AI gateway and copilot · E28 knowledge base and RAG · E29 catalog and quotations. All not started.

## Phase 6: full revenue automation
E30 invoicing and merchant payments (T016–T019) · E31 Messenger, Instagram, email and SMS channels · E32 campaigns (T015, T030) · E33 public API and outbound webhooks · E34 advanced analytics · E35 enterprise features. All not started.

## Open decisions (SPEC §17)
| ID | Question |
| --- | --- |
| DEC-02 | KRA eTIMS e-invoicing obligations and design |
| DEC-03 | Annual discount and billing intervals (the site shows the original 15% toggle, marked preliminary) |
| DEC-05 | Production hosting provider and region; cross-border data assessment |
| DEC-06 | Transactional email provider (blocks email verification and password reset) and the SMS provider |
