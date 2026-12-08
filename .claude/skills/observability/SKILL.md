---
name: observability
description: Logs, metrics, traces and alerts for SalesFlow on Google Cloud — structured slog JSON to Cloud Logging, OpenTelemetry traces via OTEL_EXPORTER_OTLP_ENDPOINT, GKE Managed Prometheus, uptime checks, SLOs and alert policies, and what must never be logged. Use when adding telemetry, dashboards or alerts, or changing logging.
---

# Observability

- **Logs**: the Go services log JSON with `slog`; GKE ships stdout to Cloud Logging. Include `request_id`, `organization_id` where known; never message bodies, phone numbers, tokens, passwords or full webhook payloads (Kenya DPA). Retention 30 days default; audit logs (Admin Activity, Data Access for Secret Manager and Cloud SQL) on.
- **Traces**: `OTEL_EXPORTER_OTLP_ENDPOINT` points at an OpenTelemetry Collector (or Google's OTLP endpoint) that exports to Cloud Trace. Sampling ~10% in production.
- **Metrics**: Google Cloud Managed Service for Prometheus; GKE system metrics; Cloud SQL insights; load balancer latency and 5xx.
- **Uptime checks**: `https://api.<domain>/readyz` and the web home page from three regions.
- **SLOs** (starting points): API availability 99.5% monthly (non-5xx on `/v1`), p95 latency < 500 ms, webhook ack < 2 s, outbox lag < 60 s, River job failure rate.
- **Alerts** (to on-call): SLO burn rate (fast and slow), Cloud SQL CPU > 80% / storage > 85% / failover, pod crash loops, Argo CD sync failed or app degraded, certificate expiry, Cloud Armor rule spikes, Secret Manager access by an unexpected principal.
- Dashboards and alert policies are Terraform (`google_monitoring_*`), not click-ops.
