---
name: observability
description: Logs, metrics, traces and alerts for SalesFlow — Prometheus metrics from the Go services (internal /metrics ports), self-hosted Prometheus, Grafana, Loki and Alloy on GKE (Argo CD), Alertmanager email, Falco runtime alerts, Cloud Logging/Monitoring for system signals, OpenTelemetry traces, and what must never be logged. Use when adding telemetry, dashboards or alerts, or changing logging.
---

# Observability

Decisions: ADR 0010. Operating it: `docs/runbooks/observability.md`.

## Metrics (Prometheus)
- Each process serves `/metrics` on an internal port: api `:9090`, worker `:9091`, scheduler `:9092` (`METRICS_ADDR` overrides). Never route it through the Gateway; the `metrics-ingress` NetworkPolicy admits only Prometheus.
- Code: `backend/internal/platform/metrics`. Name new metrics `salesflow_<area>_<thing>_<unit>` with a `_total` suffix on counters.
- **Labels must be bounded**: route *patterns* (`chi` `RoutePattern()`), methods, status codes, queue names, component. Never IDs, emails, phone numbers, organization names or raw paths. A new label needs a reason in review.
- DB-backed gauges run one cheap, indexed query per scrape with a 3 s timeout and count failures in `salesflow_metrics_query_errors_total`.
- Scraped by the `PodMonitor` in `infrastructure/k8s/base/monitoring.yaml`; alert rules live in the same file (`PrometheusRule`).

## Logs (Loki and Cloud Logging)
- The Go services log JSON with `slog` to stdout. Include `request_id` and `organization_id` where known. Never log message bodies, phone numbers, tokens, passwords or full webhook payloads (Kenya DPA).
- Alloy ships pod logs to Loki (31 days, CMEK bucket) and promotes only `level`, plus Kubernetes labels (`namespace`, `component`, `pod`, `container`). Don't add high-cardinality labels; filter with `| json` in the query instead.
- GKE also sends logs to Cloud Logging (control plane, audit, off-cluster copy). Audit logs (Admin Activity, Data Access for Secret Manager and Cloud SQL) stay on.

## Dashboards (Grafana)
- Dashboards are JSON in `infrastructure/k8s/monitoring/base/` (ConfigMap with label `grafana_dashboard: "1"`). UI edits aren't saved. Export the JSON and commit.
- The same JSON is loaded by the local stack (`make observability`, http://localhost:3001). Check a dashboard there before committing.
- Show zero, not "No data", for healthy states (`or vector(0)`). Bound ratio panels to 0–1.

## Alerts
- App alerts: Prometheus rules → Alertmanager → email (Resend SMTP; password from Secret Manager). Every alert has a severity (`page` or `ticket`), a summary and a runbook entry in `docs/runbooks/observability.md`.
- Falco runtime alerts reach Alertmanager (WARNING and above) and Loki through Falcosidekick. SalesFlow rules are in `infrastructure/argocd/platform/falco.yaml`.
- System alerts stay in Cloud Monitoring (Terraform `google_monitoring_*`): uptime checks on `/readyz` and the web home page, Cloud SQL CPU and disk.

## Traces
`OTEL_EXPORTER_OTLP_ENDPOINT` points at an OpenTelemetry Collector that exports to Cloud Trace. Sample about 10% in production.

## SLOs (starting points)
API availability 99.5% monthly (non-5xx on `/v1`), p95 latency < 500 ms, webhook ack < 2 s, outbox lag < 60 s, and the River job failure rate.
