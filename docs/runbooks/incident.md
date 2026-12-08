# Incidents and personal-data breaches

See the `incident-response` skill for severities and roles.

## First 30 minutes
1. Declare it (SEV1–3), name an incident lead and open a channel with a timeline.
2. Contain it:
   - Roll back (`release.md`).
   - Scale the faulty component to zero through git.
   - Block traffic with a Cloud Armor rule.
   - Disconnect a compromised integration.
   - Rotate any exposed secret (`secrets.md`).
3. Preserve evidence: export the relevant Cloud Logging entries, Cloud Armor logs, Argo CD history and Cloud SQL audit logs before they age out.

## Database recovery
Point-in-time restore goes to a **new** instance:
```bash
gcloud sql instances clone salesflow salesflow-restore-$(date +%Y%m%d%H%M) --point-in-time '2026-12-08T09:00:00Z' --project salesflow-production
```
Validate the restored data, then switch the overlay's `CSQL_PROXY_INSTANCE_CONNECTION_NAME`, release and sync. Never restore over the live instance.

## Personal-data breach (Kenya Data Protection Act)
- Notify the Office of the Data Protection Commissioner within **72 hours** of becoming aware. Notify affected data subjects without undue delay unless the data was unintelligible to the attacker (for example, encrypted with a key that wasn't exposed).
- Record what data, whose (which tenants and how many people), when, how, what was done and what is planned. Tenants are data controllers for their customers' data: tell affected tenants promptly so they can meet their own duties.
- Cross-tenant exposure is always SEV1.

## After
Hold a blameless postmortem within 5 working days. Add an action item for each cause to `docs/BACKLOG.md`, and add a test, alert or policy so it can't recur silently.
