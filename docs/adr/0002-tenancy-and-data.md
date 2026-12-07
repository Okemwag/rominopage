# ADR 0002: Tenant isolation and database conventions

Status: accepted. Database roles, transaction-local tenant context (`database.InTenantTx`) and the first RLS-protected table (`outbox_events`) are implemented and tested; see ADR 0004.

Tenant-owned tables use organization_id UUID NOT NULL. Primary keys and foreign keys between tenant-owned rows include organization_id. Every tenant repository method takes an organization ID. A transaction sets tenant context with SET LOCAL app.organization_id; RLS policies enforce matching organization_id. Application authorization checks membership and permission before tenant data access. Workers resolve and authorize organization context for domain jobs. The application database role must not own protected tables or have BYPASSRLS.

Global platform and River tables are separate. Integration tests must attempt cross-tenant reads, writes, joins, FK violations and worker access. Use UUID identifiers, UTC timestamptz, integer minor units plus ISO currency for money, and E.164 phone normalization. Use expand/migrate/contract for incompatible schema changes.
