# Database conventions

Goose migration names use five-digit numeric prefixes in lexicographic order. The same files are sqlc's schema source. Migrations are embedded in every binary (db/migrations.go). SQL queries live in db/queries/<module>/ and generate one package per module under db/generated/<module>db (committed; `make sqlc-check`). The migrate binary runs River's migrations first and then Goose, so application migrations can grant privileges on River tables. It connects as salesflow_migrator; runtime processes never run DDL.

Every tenant-owned table needs four controls: organization_id with composite (organization_id, id) keys and foreign keys; ENABLE and FORCE row level security with the app.organization_id policy; explicit REVOKEs for rights the runtime role must not have (default privileges grant DML); and a two-tenant integration test. Access tenant rows only inside database.InTenantTx. outbox_events (00003) is the reference example.

Use timestamptz in UTC, UUID identifiers, explicit constraints and indexes, and integer minor units with currency codes for money. Avoid cascade delete across business aggregates. Never log SQL parameters containing secrets or customer data. Forward migrations are the production path; use expand/migrate/contract for incompatible changes.
