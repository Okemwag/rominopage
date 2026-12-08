---
name: gitops-argocd
description: How SalesFlow deploys with Argo CD — app-of-apps, AppProjects, sync policies per environment, migrations as a wave-0 Sync hook, promotion by digest PRs, rollback, and Argo CD hardening (SSO, RBAC, no secrets in specs). Use when changing infrastructure/argocd, an overlay's images, or the deployment flow.
---

# GitOps with Argo CD

Git is the only way to change what runs. Nobody `kubectl apply`s to staging or production.

## Layout
```
infrastructure/argocd/
  bootstrap/root.yaml          app-of-apps: points at infrastructure/argocd/apps (installed once by Ansible)
  projects/salesflow.yaml      AppProject: allowed repo, destinations (namespace salesflow only), no cluster-scoped kinds
  projects/platform.yaml       AppProject for add-ons (cluster-scoped allowed, platform namespaces only)
  apps/
    platform-*.yaml            Kyverno, External Secrets, Kyverno policies (Helm charts pinned by version)
    salesflow-staging.yaml     overlays/staging, automated sync, prune, selfHeal
    salesflow-production.yaml  overlays/production, manual sync, no auto-prune
```

## Sync rules
- Staging: `automated: {prune: true, selfHeal: true}`, retries with backoff.
- Production: manual sync by an approver after the promotion PR merges; `syncOptions: [PruneLast=true, ApplyOutOfSyncOnly=true]`.
- Sync waves: `-2` ServiceAccounts and SecretStore, `-1` ExternalSecrets and generated ConfigMaps, `0` migrate (Sync-phase hook, `hook-delete-policy: BeforeHookCreation`; not PreSync, which runs before any wave exists), `1` scheduler and worker, `2` api, `3` web.
- Migrations are forward-only and backward compatible with the running version (expand → migrate → contract, `database-design`), so a failed rollout can roll back the app without touching the schema.

## Promotion
1. `release.yml` writes the new digests into `overlays/staging/kustomization.yaml` (commit on `main` by the release bot).
2. Staging syncs; smoke and ZAP run.
3. `release.yml` `promote` job (manual dispatch, `production` environment) copies the staging digests into `overlays/production` and opens a PR. Merge → sync production.

## Rollback
Revert the promotion commit (or set the previous digest) and sync. Argo CD's "rollback" button is for emergencies only and is followed by the git revert, otherwise selfHeal/next sync reapplies git.

## Hardening Argo CD
- SSO (Google Workspace OIDC via Dex), local admin disabled after bootstrap; RBAC: `role:readonly` default, `salesflow-deployers` may sync production.
- No secrets in Application specs or Helm values; repo access through a read-only deploy key or GitHub App.
- Argo CD server not exposed publicly: reach it with `kubectl port-forward` or IAP.
- Notifications to the team channel on sync failure and degraded health.
