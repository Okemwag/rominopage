# ADR 0007: Lead acquisition (Phase 2)

Status: accepted (2026-12-07). Implements SPEC §10 and §15 Phase 2 (E11–E14b).

## Decisions

1. **System actor.** Leads created by integrations and public forms are made by `authorization.SystemPrincipal(org)`: every permission at `all` scope, no membership. Writes that record an actor store NULL (activities, status history, assignments) and audit entries use `actor_type = system`.

2. **Assignment runs in the creating transaction.** Rules are matched in priority order. The matched rule's row is locked `FOR UPDATE` and holds the round-robin cursor, so concurrent leads never pick the same position (T006). Capacity counts open leads per member at assignment time. With no available member, the lead stays `new` and managers are notified.

3. **SLA timers are River jobs pinned to `sla_due_at`.** A changed or cleared due time makes older jobs stale. A first outreach (status `contacted` or later, or a completed outreach task) sets `first_response_at` and stops escalation.

4. **Webhook inbox is not tenant data.** Provider webhooks arrive before the tenant is known, so `webhook_inbox` has no `organization_id` and no RLS. The API role may insert, read and update rows but never delete them. Verification (signature against the raw body, constant-time compare) happens before persisting. Acknowledgement happens after persisting. Processing is a `webhooks` job.

5. **Routing to tenants goes through `integration_routes`.** This is a small table mapping (provider, external account such as a Facebook page) to organizations. It has RLS enabled but not forced, like `invitations`, and is read across tenants only through the `SECURITY DEFINER` functions `integration_route_orgs` and `integration_routes_for`. Everything else (integrations, credentials, Meta pages and forms, external lead references) is ordinary tenant data with forced RLS.

6. **Credentials use envelope encryption.** Each secret gets its own AES-256-GCM data key. The data key is wrapped with the key-encryption key from `CREDENTIALS_KEY` (32 bytes, base64), and rows record a `key_id` for rotation. In development a fixed, clearly labelled key is used when the variable is unset. Production refuses to start without it. Secrets are decrypted only in workers and in the OAuth callback, and are never returned by the API.

7. **External routes bypass the browser CSRF and CORS middleware.** `/v1/webhooks/*` and `/v1/public/*` are mounted in their own group. They keep body limits and rate limits but never read cookies. Public form endpoints answer CORS only for the form's allowed origins, without credentials.

8. **Meta.** Graph API v26.0. Requests send `appsecret_proof`. OAuth state is random, single-use, expires in 10 minutes and is bound to the user and organization. Only its hash is stored. Meta's Facebook Login code flow is used with the app secret on the server; PKCE is not used because the server-side flow already keeps the secret off the client. Duplicate webhooks and reconciliation are made idempotent by `(organization_id, provider, external_id)` on `lead_external_refs` (T003). Reconciliation polls each enabled form's leads since its last sync with a one-hour overlap (T011).

9. **Website forms** are hosted by the web app at `/f/<key>` (embeddable as an iframe) and accept direct JSON posts. Spam controls: a honeypot field, a minimum fill time, per-IP-and-form rate limits and an allowed-origins list. Submissions can carry a client `submission_id` for idempotent retries.

## Consequences

- New environment variables (only when the feature is used): `CREDENTIALS_KEY`, `META_APP_ID`, `META_APP_SECRET`, `META_WEBHOOK_VERIFY_TOKEN`.
- Meta can only be tested against a fake Graph server until the Meta app passes review (F-META). The backlog says so.
