# Phase 2 plan: lead acquisition

Exit condition (SPEC §15): a Meta form submission becomes a correctly attributed and assigned lead. Decisions are in ADR 0007.

## E11 Assignment engine (T006)
- Tables: `assignment_rules` (conditions, strategy, cursor, SLA) and `assignment_rule_members` (position, capacity). New lead columns: `assignment_rule_id`, `sla_due_at`, `sla_breached_at`, `attribution`.
- Strategies: `round_robin`, `load_balanced`, `specific_member`. Conditions: source types, priorities.
- API: CRUD under `/assignment-rules`, plus `auto_assign` on lead create.
- SLA job: on breach, notify the owner and managers, then optionally reassign.
- Tests: concurrent round robin, capacity skip, SLA breach and stale timer.

## E12 Integration registry and webhook inbox
- Tables: `integrations` (lifecycle status), `integration_credentials` (envelope-encrypted), `integration_routes` and `webhook_inbox`.
- `/v1/webhooks/{provider}`: verify, persist, enqueue, acknowledge.
- Tests: bad signature rejected and not stored, duplicate delivery stored once, two-tenant isolation.

## E13 Meta Lead Ads (T003, T011)
- OAuth connect and callback: pages are stored and subscribed to `leadgen`.
- Forms: list, enable, map fields.
- Webhook: a `leadgen` change becomes a lead with attribution (form, ad, campaign) and is assigned.
- Reconciliation: periodic job.
- Tests run against a fake Graph server: OAuth, webhook to lead, duplicate webhook, reconciliation recovering a missed lead, token revoked moving the integration to `reauthorization_required`.

## E14b Website forms
- Tables: `web_forms` and `form_submissions`.
- Endpoints: public `GET /v1/public/forms/{key}` and `POST /v1/public/forms/{key}/submissions`.
- Web: hosted page `/f/<key>`, settings builder, embed snippet, submissions list.
- Tests: submission creates lead, honeypot, idempotent retry, inactive form, origin allowlist.

## UI
- Onboarding wizard: organization, industry and pipeline, team invites, lead sources, done.
- Getting-started checklist on the dashboard.
- Larger dashboard icons and more generous dashboard and sidebar spacing.
- Settings pages: assignment rules, integrations (Meta), web forms.
- Leads: source and SLA badges, attribution on the lead page.
