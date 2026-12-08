---
name: secrets-management
description: How SalesFlow stores, delivers and rotates secrets — Google Secret Manager, External Secrets Operator with Workload Identity, Ansible Vault for bootstrap, GitHub OIDC, local-only values — and what counts as a secret. Use when adding a credential, configuring an integration key, or touching anything that reads a secret.
---

# Secrets

## Where each secret lives
| Secret | Store | Reaches the app as |
| --- | --- | --- |
| DB passwords (`salesflow_app`, `salesflow_dispatcher`, `salesflow_migrator`, admin) | Secret Manager `salesflow-db-<role>-password` (one project per environment) | `DATABASE_URL` built by the ExternalSecret template |
| `CREDENTIALS_KEY` (encrypts provider tokens at rest) | Secret Manager | env |
| `RESEND_API_KEY`, `META_APP_SECRET`, `META_WEBHOOK_VERIFY_TOKEN` | Secret Manager | env |
| Cloud Storage HMAC key (`AWS_ACCESS_KEY_ID`/`AWS_SECRET_ACCESS_KEY`) | Secret Manager | env (S3-compatible API needs a key; the one exception to keyless access, rotate every 90 days) |
| Argo CD repo deploy key, SonarQube DB password | Ansible Vault (`vault.yml`, committed encrypted; CI fails on a plaintext one) | bootstrap only |
| CI → Google Cloud | none: Workload Identity Federation | short-lived token |
| `SONAR_TOKEN` | GitHub Actions secret | CI only |

Non-secret configuration (`META_APP_ID`, `META_WHATSAPP_CONFIG_ID`, `S3_BUCKET`, `WEB_ORIGINS`, ...) goes in the overlay ConfigMap.

## Rules
1. Never in git, images, Terraform state, Argo CD specs, logs, error messages or URLs. Local values end in `_local_only`/`_ci_only`.
2. Each workload's ExternalSecret pulls only what that workload needs (the scheduler never receives the app password, the web pod gets no secrets at all).
3. `external-secrets` Google service account has `secretAccessor` on the SalesFlow secrets only, bound by Workload Identity to the operator's KSA.
4. Rotation and leaks: `docs/runbooks/secrets.md`.
5. Suspected leak → treat as compromised, rotate immediately, then investigate (`incident-response`).
