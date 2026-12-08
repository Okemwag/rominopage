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

| Epic | Deliverable | Proof | Status |
| --- | --- | --- | --- |
| E11 | Assignment engine: round robin with a locked cursor (stored as a member position), load-balanced and first-available, capacity re-checked under a per-member lock, conditions by source and priority, first-response SLA with notify or reassign (T006); rules UI | `TestAssignmentRoundRobin` (10 concurrent leads split 5/5, capacity, nobody free → unassigned + alert), `TestAssignmentSLA` (stale timer, breach → reassign with a `lead.assigned` event and a system audit entry, answered lead untouched) | **Implemented, tested locally** |
| E12 | Integration registry, envelope-encrypted credentials (AES-256-GCM, per-secret data key, AAD-bound), verified webhook inbox (verify → persist → enqueue → 200), reauthorization alerts; two-tenant isolation for all 11 new tables | `vault_test.go`; `TestMetaLeadAds` (bad signature 401 and not stored; redelivery stored once: 2 inbox rows for 2 distinct payloads, both processed); `TestTenantIsolation` fills every Phase 2 table for both tenants | **Implemented, tested locally** |
| E13 | Meta Lead Ads: OAuth with single-use user-bound state, pages and forms, page subscription, webhook leads, question mapping, attribution, reconciliation every 15 min (T003, T011), revoked-token handling; a page belongs to one workspace | `TestMetaLeadAds` against a **fake Graph server** (connect, webhook → attributed + assigned lead, duplicates → one lead, missed webhook recovered, revoked token → `reauthorization_required`); `TestIngestConcurrent` (4 parallel ingests of one submission → 1 lead, 1 ref, 1 `lead.created`, 1 contact) | **Implemented, tested against a fake Graph only.** Not Done until a real Meta sandbox flow passes (needs F-META: app review for `leads_retrieval`, `pages_manage_metadata`) |
| E14b | Website forms: builder, hosted page `/f/<key>`, iframe embed that passes the parent page and UTMs, per-form CORS allowlist (no credentials), honeypot + minimum fill time, per-form limit plus per-visitor limit when `TRUST_PROXY_HEADERS` is on, idempotent retries, UTM/page attribution, consent stored as a consent record, keyed IP hash, thank-you page limited to the form's websites, no fields asking for PINs or card details | `TestWebForms` (validation, origins, spam, retry, attribution, consent record, phishing guards); `TestSubmissionLimits`; live smoke | **Implemented, tested locally.** Direct API posts without `fill_ms` skip the fill-time check (honeypot and limits still apply) |
| UI | Onboarding wizard (business → team → lead sources and reply time; resumes from the URL, idempotent finish), dashboard setup checklist and larger stat tiles with error and permission states, grouped sidebar, Integrations hub, source/SLA badges that update live, attribution panel, auto-assign on create | `pnpm test` (badges, embed snippet, routing), Playwright e2e suite; screenshots at 1440×900 and 390×844 | **Implemented.** No Playwright flows yet for onboarding, rules or forms (follow-up) |

Phase 2 follow-ups (deferred from the Phase 2 review):
- Real Meta sandbox run (F-META), then flip E13 to Done.
- Rotating `CREDENTIALS_KEY` (re-wrap data keys) is not built; the key ID is stored for it.
- Web form spam: no CAPTCHA yet. The rate limiter is in process memory, so limits are per API replica.
- Retention: form submissions past a retention policy (not yet decided). Expired `oauth_states` and old `webhook_inbox` rows are purged since migration 00014, and erasure blanks a contact's form answers.
- Integration health: `degraded` and per-capability health are not set yet; transient Graph failures only retry.
- Move OAuth callback work (page subscription, form listing) into a job; it currently runs in the request.
- SLA history: `sla_breached_at` means "currently breached"; add `sla_first_breached_at` for reply-time reporting (E20).
- `custom:<key>` mappings land as notes; write them to custom fields after validation.
- `meta_forms.form_status` stores Meta's raw value (`ACTIVE`); normalize when forms get filters.
- Error codes: use `INTEGRATION_DISCONNECTED` / `PROVIDER_UNAVAILABLE` (SPEC §6) for Meta failures instead of `CONFLICT` / 500.
- Pin `pg_temp` last in the older definer functions (00003, 00005), as 00012 now does.
- Playwright flows for onboarding, assignment rules, web forms and the dashboard checklist (desktop and Pixel 7).

## Phase 3: unified inbox

Design: [ADR 0008](adr/0008-unified-inbox.md); plan: [phase-3.md](plans/phase-3.md).

| Epic | Deliverable | Proof | Status |
| --- | --- | --- | --- |
| E15 | Conversations and messages (5 tenant tables, forced RLS, composite keys). Inbound: verified webhook persisted before ack, then a job per message, advisory lock per sender; an unknown number creates a contact and a `whatsapp` lead (auto-assigned), and the conversation follows the lead owner. Outbound: idempotent `client_message_id`, send job with outcome classes (transient, rate limited, invalid, authorization, unknown: never resent automatically), status ranks so late `sent` never overwrites `read` (T012), first reply moves the lead to `contacted`. Assign with version check, snooze with wake job, resolve/reopen, mark read, counts. Media through S3 (sniffed types, 5 MB uploads, sandboxed downloads) | `TestWhatsAppInbox` (new number → contact + lead + assignment, duplicates, out-of-order statuses, window, idempotent send, failure classes, revoked token, media, snooze); `TestWhatsAppStart`; two-tenant fixture in `TestTenantIsolation`; unit tests for templates, sniffing, previews | **Implemented, tested locally** |
| E16 | Server-sent events: `stream_events` written in the business transaction, one LISTEN connection per API process, replay with `Last-Event-ID`, per-member visibility, membership re-checked on each heartbeat, hourly purge (24 h) | `TestInboxStream` (non-member 404, visibility, replay); `TestStreamEventPurge`; live smoke through the web proxy | **Implemented, tested locally.** Single region; replay covers the last hour (events purged after a day) |
| E17 | WhatsApp Cloud API: connect with a system-user token or Embedded Signup, number ownership per workspace, app subscription, template sync, 24-hour window (free text only inside it, templates outside, `{{n}}` count checked), webhook routed by `phone_number_id` | `TestWhatsAppInbox`/`TestWhatsAppStart` against a **fake Cloud API server**; classify/translate/media-host unit tests | **Implemented, tested against a fake Cloud API only.** Embedded Signup unverified without a Meta sandbox. Not Done until a real flow passes (F-META/F-WA) |
| E18 | Inbox UI: list with views (open, mine, unassigned, unread, snoozed, resolved) and search, thread with day lines, delivery ticks, failure reasons and safe resend, composer (Enter to send, attach/paste, template dialog with preview, window countdown), assign/snooze/resolve, live updates, sidebar badge, dashboard tile, Settings → WhatsApp, contact "WhatsApp" action (open or start with a template), phone layout | `pnpm test` (window, countdown, template rendering); live Playwright smoke at 1440×900 and 390×844 (seeded data, SSE, mark read, closed window, settings, contact action, no overflow) | **Implemented.** No committed Playwright flow yet (the e2e suite has no backend) |

Phase 3 follow-ups:
- Real Meta/WhatsApp sandbox run (F-META/F-WA), including Embedded Signup and the template status webhook; then flip E17 to Done.
- Committed e2e flows for the inbox against a seeded backend (the Playwright suite runs without an API today).
- Message search across bodies (only names and numbers today), saved inbox views, keyboard shortcuts in the list.
- Audio/video uploads and stickers outbound; template headers with media; interactive messages.
- SSE across regions or many API replicas (each process holds one LISTEN connection; the 10-stream cap is per process).
- T009/T010 aren't defined in this repo (they come from the source spec, which isn't checked in); reference them from the proving tests once the definitions are added.
- The stream_events NOTIFY fires per row (collapsed per transaction); consider a statement-level trigger if inbound bursts slow commits.
- Deploy note for migration 00014: drain the `inbound` and `outbound` River queues first. Jobs queued in the old format are cancelled (inbound) or sent without template values (outbound).
- Erasure leftovers: stored webhooks keep an erased person's number and text for up to 7 days (30 if never processed), and an inbound retry running after erasure recreates the contact. Fix: remember erased numbers per workspace (hashed) and skip older messages.
- Workspaces connected before 00014 have no `waba:` route, so their template webhooks are dropped until they reconnect (the hourly sync still covers them). Backfill the route, and decide how two workspaces sharing one WhatsApp Business Account are handled (the route is unique).
- Template sync treats a transient token-read error as "not connected" and skips that run.
- An ambiguous commit failure on send (committed, connection dropped) deletes the staged attachment the message points to.
- Live updates fall back to polling only on a stream error. A stream that stays open but silent (sleeping laptop, buffering proxy) needs a named heartbeat event and a client watchdog.

Done in the hardening pass (migration 00014):
- Erasure locks the person's conversations first (no message or download slips in mid-erasure), follows contact merges (merges now move conversations), fails unsent messages, scrubs notifications and WhatsApp lead titles, and deletes files in batches of 100; a download finishing after erasure deletes its copy.
- Retention: inbound jobs carry a reference to the stored webhook instead of message text and numbers, template values live on the message instead of the send job, and stored webhooks are deleted after 7 days (expired OAuth states a day after expiry) by the hourly retention job. `TestInboxRetentionAndErasure`.
- Erasure also scrubs the contact's WhatsApp messages (text, template values, attachments, deleted from storage), the conversation's number and preview, and raw website form answers. Sending to an erased conversation is refused.
- Attachments are uploaded before the transaction and deleted if no message is created.
- Templates refresh hourly and when Meta sends a template status webhook (routed by the account ID). `TestTemplateStatusWebhook`.
- Failed receipts are labelled with their real class (`rate_limited`, `authorization_required`, ...).
- Streams end when the session is signed out or revoked, and a member can hold 10 per API process (429 beyond). `TestInboxStreamLifecycle`.
- Scope tests: team visibility, a read-all/assign-own role can't take a colleague's conversation, unassigned threads are visible to assigners only, a send that stays rate limited ends `failed`. `TestInboxScopes`.
- Search escapes `%`/`_`, accepts formatted and local numbers ("+254 711 ...", "(0711) ...") and skips erased conversations. Template syncs from webhooks are grouped in 30 s windows, so a status change during a running sync is never lost. The purge deletes in batches and keeps unprocessed webhooks for 30 days.
- Inbox UI: "New messages" button when scrolled up, a note that an unsent draft is kept when the window closes, polling every 30 s while live updates are down, fresh snooze times each time the menu opens, delivery status as a tooltip, the attachment response validated, and the web proxy counts body bytes instead of trusting Content-Length.

## Platform: DevSecOps on Google Cloud (ADR 0009)

| Epic | Deliverable | Proof | Status |
| --- | --- | --- | --- |
| E36 | Hardened images (distroless backend, digest-pinned bases), GKE manifests (Kustomize, restricted PSS, default-deny NetworkPolicies, Cloud SQL proxy sidecars, Gateway + Cloud Armor), Kyverno admission (registry, digest, signature, read-only FS, limits), Argo CD per cluster, Terraform (VPC, GKE, Cloud SQL, GCS, Artifact Registry, Secret Manager, WIF, KMS, Cloud Armor, monitoring), Ansible (DB bootstrap Job, Argo CD bootstrap, hardened SonarQube VM), CI gates (gitleaks, Trivy fs/IaC/image, Semgrep, CodeQL, hadolint, actionlint, kubeconform, ansible-lint, SonarQube), signed releases with SBOM and provenance, GitOps promotion, runbooks; skills `devsecops` and family | `make sec images platform` locally (Docker only); dependencies upgraded to a clean Trivy report | Implemented, validated locally; not yet applied to a Google Cloud project, CI not yet run |
| E37 | Observability and runtime security (ADR 0010): Prometheus metrics in api/worker/scheduler (internal ports), kube-prometheus-stack (Prometheus, Alertmanager email, Grafana), Loki on GCS, Alloy, app alert rules and dashboard as code, local stack (`make observability`); Falco with SalesFlow rules; pre-commit hook; licence gate; Terraform policy as code (OPA/conftest); diff-aware PR scans + nightly deep scan; threat model, `SECURITY.md`, CODEOWNERS, PR template, security champions | `go test ./internal/platform/metrics`; local stack: all three targets up in Prometheus, labelled logs in Loki, dashboard rendered with live data; `conftest verify` 7/7 and negative test; Falco rules validated by Falco 0.45.2; charts rendered, kubeconform 129/129, Trivy config clean | Implemented, validated locally; not yet running in a cluster |

E36 follow-ups:
- First apply in real projects (runbook `docs/runbooks/bootstrap.md`); until then nothing has run against GKE, Cloud SQL or Argo CD.
- **Dispatcher role on Cloud SQL:** verify `CREATE ROLE ... BYPASSRLS` works for `cloudsqlsuperuser`. If it doesn't, write the migration giving `salesflow_dispatcher` explicit RLS policies instead (ADR 0009, Consequences).
- Domains: replace the `example.com` placeholders in the overlays and `terraform.tfvars`.
- Cloud Armor: SQLi, LFI, RFI, RCE and method enforcement already block; tune XSS, scanner, protocol and session rules on staging traffic, then set `waf_enforce = true`.
- GitHub setup the code now expects: the `salesflow-release` GitHub App as the ruleset's only bypass actor (`RELEASE_APP_ID`, `RELEASE_APP_PRIVATE_KEY` in `staging`), and a `production-scan` environment (`docs/runbooks/bootstrap.md`).
- Missing app settings in the manifests: `META_APP_ID`, `META_WHATSAPP_CONFIG_ID`, `EMAIL_FROM` (Meta calls fail and email sends from Resend's sandbox until set).
- Argo CD SSO groups: Dex's Google connector sends no groups without a Workspace service account, so `salesflow-deployers` never matches; map users by email or configure groups.
- SonarQube VM: set the admin password from Ansible Vault, `sonar.forceAuthentication=true`, and move it to its own subnet with egress blocked.
- Immutable registry tags vs cosign signature tags: re-running a release's `build` fails at re-signing; document or exclude signature tags.

E37 follow-ups:
- Alertmanager: replace `alerts@example.invalid` (sender and recipient) with a verified Resend domain address.
- Bump the Helm chart versions in `infrastructure/argocd/platform` monthly (Dependabot doesn't track them).
- Decide whether to drop `WORKLOADS` from GKE logging once Loki is trusted (logs are stored twice).
- Grafana SSO (Google) instead of the break-glass admin, once Argo CD SSO is settled.
- Web unit-test coverage is about 4%, so the SonarQube new-code coverage condition will block untested UI changes. Raise coverage or set the threshold deliberately.
- Live-updates streams go browser → web → api; the web route's 3600 s backend timeout bounds an SSE connection, and the client reconnects.
- Optional: Binary Authorization or GKE Security Posture "enterprise", VPC Service Controls around Secret Manager/Cloud SQL, a self-hosted runner in the VPC so SonarQube can be private.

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
| DEC-05 | Hosting region and cross-border data assessment (provider decided: Google Cloud, default `africa-south1`, ADR 0009) |
| DEC-06 | Transactional email provider (blocks email verification and password reset) and the SMS provider |
