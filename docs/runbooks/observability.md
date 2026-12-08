# Observability: dashboards, logs, alerts

## Open Grafana
```bash
kubectl -n monitoring port-forward svc/grafana 3000:80
# http://localhost:3000, user admin, password:
gcloud secrets versions access latest --secret salesflow-grafana-admin-password --project salesflow-<env>
```
Dashboards → **SalesFlow overview**: traffic by status, 5xx ratio, p95 latency by route, DB pool, outbox, job queues, and recent errors from Loki. It is provisioned from `infrastructure/k8s/monitoring/base/salesflow-overview.json`; edits in the UI are not saved. Change the JSON and commit.

Locally: `make up observability`, then http://localhost:3001 (admin / `grafana_local_only`). Prometheus is at http://localhost:9095.

## Find logs (Explore → Loki)
| Want | Query |
|---|---|
| API errors | `{namespace="salesflow", component="api", level="ERROR"}` |
| One request | `{namespace="salesflow"} \|= "<request_id>"` |
| Worker job failures | `{namespace="salesflow", component="worker"} \| json \| level="ERROR"` |
| Falco alerts | `{namespace="falco"}` or the Falcosidekick stream |

Cloud Logging has the same lines (and the control plane's). Use it if the cluster is down.

## Alerts
They're defined in `infrastructure/k8s/base/monitoring.yaml` and sent by email via Alertmanager.
| Alert | First steps |
|---|---|
| SalesflowApiHighErrorRate | Dashboard: which route? Loki for that route's errors; recent deploy → roll back (release runbook). |
| SalesflowApiSlow | Pool saturation panel; Cloud SQL insights for slow queries. |
| SalesflowOutboxStuck | Is the scheduler running and connected? Logs `{component="scheduler"}`; then River queues. |
| SalesflowJobsBacklog | Worker replicas and errors; a provider outage (Meta, Resend) shows as retryable jobs. |
| SalesflowDbPoolSaturated | Long transactions or traffic spike; scale the deployment or raise `DB_MAX_CONNS` within Cloud SQL's limit. |
| SalesflowTargetDown | Pod crash-looping or the metrics NetworkPolicy changed. |
| Falco CRITICAL "Process spawned in SalesFlow container" | Treat as a security incident (`incident.md`): isolate the pod, preserve logs, rotate the secrets it could read. |

## Silence during maintenance
`kubectl -n monitoring port-forward svc/monitoring-alertmanager 9093` → http://localhost:9093 → New silence, with a reason and an end time.
