# Secrets: add, rotate, revoke

Values live in Secret Manager in each environment's project. External Secrets refreshes them every hour. See the `secrets-management` skill for who reads what.

## Add or rotate a value
```bash
printf '%s' "$NEW_VALUE" | gcloud secrets versions add salesflow-<name> --project salesflow-<env> --data-file=-
# pick it up now instead of within the hour:
kubectl -n salesflow annotate externalsecret app-env force-sync="$(date +%s)" --overwrite
kubectl -n salesflow rollout restart deployment/api deployment/worker
gcloud secrets versions disable <old-version> --secret salesflow-<name> --project salesflow-<env>
```

## Database passwords
Cloud SQL roles have one password each, so a rotation briefly breaks the old one:
1. Add the new Secret Manager version.
2. In a quiet window, run `ALTER ROLE salesflow_app PASSWORD '...'` through the bootstrap Job pattern (playbooks/database.yml rerun with the new secret).
3. Force-sync and restart api and worker straight away.
4. The scheduler (`salesflow_dispatcher`) and migrate (`salesflow_migrator`) follow the same steps with their own ExternalSecrets.

## Cloud Storage HMAC key (every 90 days)
```bash
gcloud storage hmac create salesflow-storage@salesflow-<env>.iam.gserviceaccount.com --format=json > /tmp/hmac.json
# add accessId and secret as new versions (bootstrap.md step 3), force-sync, restart api and worker, then:
gcloud storage hmac update <old-access-id> --deactivate && gcloud storage hmac delete <old-access-id>
shred -u /tmp/hmac.json
```

## A secret leaked
Treat it as compromised: rotate it now as above, then follow `incident.md`. If it reached git, rotating comes first. Rewriting history is optional and doesn't make the old value safe.
