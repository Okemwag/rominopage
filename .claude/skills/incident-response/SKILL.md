---
name: incident-response
description: What to do when SalesFlow breaks or is breached — severity levels, first steps, rollback through Argo CD, database recovery (PITR), leaked secret rotation, Kenya DPA breach notification, and postmortems. Use during an incident, when writing or updating docs/runbooks, or after a security finding in production.
---

# Incident response

Runbooks live in `docs/runbooks/` (deploy, rollback, database restore, secret rotation, breach). Keep them current with every platform change.

## Severity
- **SEV1**: data exposure across tenants, credentials leaked, platform down. Page immediately.
- **SEV2**: a core flow broken (inbox, payments, login) for many tenants.
- **SEV3**: degraded or single-tenant issue.

## First steps
1. Declare, name an incident lead, open a channel and a timeline.
2. Stop the bleeding: roll back (revert the promotion commit, sync in Argo CD), scale the bad component to 0, block abusive traffic in Cloud Armor, disable a compromised integration.
3. Preserve evidence: don't delete pods or logs that matter; export relevant Cloud Logging entries.
4. Rotate anything possibly exposed (`secrets-management`).
5. Communicate to affected customers.

## Data
- Cloud SQL PITR restores to a new instance at a timestamp; validate, then switch the Secret Manager connection settings / overlay instance name. Never restore over production in place.
- Tenant data exposure → Kenya Data Protection Act: notify the Data Commissioner within 72 hours of becoming aware, and affected data subjects without undue delay. Record what, whose, when, and actions taken.

## After
Blameless postmortem within 5 working days: timeline, root cause, what detected it, action items with owners in `docs/BACKLOG.md`. Add a test, alert or policy so it can't recur silently.
