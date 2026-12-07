# ADR 0003: Durable events and provider boundaries

Status: accepted. The outbox, dispatcher and idempotent consumer delivery are implemented (ADR 0004). Webhook ingestion and provider adapters remain scheduled for Phases 4–5.

Business transactions write domain changes and outbox events together. A River job dispatches committed events; consumers deduplicate stable event IDs. Provider adapters take typed requests and return provider identifiers/statuses. Record each external attempt and reconcile unknown outcomes before retrying. Verify and persist webhooks before acknowledging, then process asynchronously. Redact provider payloads and secrets from logs. Propagate context cancellation/deadlines. Provider completion requires sandbox or real-provider testing.
