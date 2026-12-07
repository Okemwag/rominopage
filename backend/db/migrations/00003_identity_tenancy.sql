-- Identity and tenancy (SPEC §3–§5; B§13–§14.3; epics E02–E05).
--
-- RLS context is two transaction-local settings:
--   app.organization_id  the tenant being acted on (database.InTenantTx)
--   app.user_id          the authenticated user (database.WithUser)
-- Global identity tables (users, sessions) are RLS-protected by user. The few
-- lookups that must happen before a user is known run through SECURITY
-- DEFINER functions owned by the migrator, which is exempt from non-forced RLS.

-- +goose Up
CREATE FUNCTION app_organization_id() RETURNS uuid
    LANGUAGE sql STABLE
    AS $$ SELECT NULLIF(current_setting('app.organization_id', true), '')::uuid $$;

CREATE FUNCTION app_user_id() RETURNS uuid
    LANGUAGE sql STABLE
    AS $$ SELECT NULLIF(current_setting('app.user_id', true), '')::uuid $$;

-- Users -----------------------------------------------------------------------
CREATE TABLE users (
    id uuid PRIMARY KEY,
    email text NOT NULL CHECK (email = lower(email) AND email LIKE '%_@_%'),
    full_name text NOT NULL CHECK (length(full_name) BETWEEN 1 AND 200),
    password_hash text,
    email_verified_at timestamptz,
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended', 'deactivated')),
    last_login_at timestamptz,
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX idx_users_email ON users (email);

-- Sessions (opaque tokens; only the SHA-256 hash is stored) -------------------
CREATE TABLE sessions (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id),
    token_hash bytea NOT NULL CHECK (length(token_hash) = 32),
    user_agent text NOT NULL DEFAULT '' CHECK (length(user_agent) <= 512),
    ip_address inet,
    created_at timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz
);
CREATE UNIQUE INDEX idx_sessions_token_hash ON sessions (token_hash);
CREATE INDEX idx_sessions_user_active ON sessions (user_id, expires_at) WHERE revoked_at IS NULL;

-- Organizations ---------------------------------------------------------------
CREATE TABLE organizations (
    id uuid PRIMARY KEY,
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
    slug text NOT NULL CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND length(slug) <= 63),
    legal_name text,
    industry text,
    country_code char(2) NOT NULL DEFAULT 'KE' CHECK (country_code ~ '^[A-Z]{2}$'),
    currency char(3) NOT NULL DEFAULT 'KES' CHECK (currency ~ '^[A-Z]{3}$'),
    timezone text NOT NULL DEFAULT 'Africa/Nairobi',
    language text NOT NULL DEFAULT 'en',
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended', 'closed')),
    settings jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(settings) = 'object'),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX idx_organizations_slug ON organizations (slug);

-- Permission catalogue (global, read-only at runtime) -------------------------
CREATE TABLE permissions (
    code text PRIMARY KEY CHECK (code ~ '^[a-z_]+\.[a-z_]+$'),
    description text NOT NULL
);

-- Roles and grants --------------------------------------------------------------
CREATE TABLE roles (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    key text NOT NULL CHECK (key ~ '^[a-z][a-z0-9_]*$'),
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    is_system boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id),
    UNIQUE (organization_id, key)
);

CREATE TABLE role_permissions (
    organization_id uuid NOT NULL,
    role_id uuid NOT NULL,
    permission_code text NOT NULL REFERENCES permissions (code),
    scope text NOT NULL DEFAULT 'all' CHECK (scope IN ('own', 'team', 'all')),
    PRIMARY KEY (organization_id, role_id, permission_code),
    FOREIGN KEY (organization_id, role_id) REFERENCES roles (organization_id, id)
);

-- Memberships -----------------------------------------------------------------
CREATE TABLE memberships (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    user_id uuid NOT NULL REFERENCES users (id),
    role_id uuid NOT NULL,
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('invited', 'active', 'suspended')),
    invited_by uuid,
    joined_at timestamptz,
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id),
    UNIQUE (organization_id, user_id),
    FOREIGN KEY (organization_id, role_id) REFERENCES roles (organization_id, id),
    FOREIGN KEY (organization_id, invited_by) REFERENCES memberships (organization_id, id)
);
CREATE INDEX idx_memberships_user ON memberships (user_id, status);

-- Audit log (append-only) -------------------------------------------------------
CREATE TABLE audit_logs (
    id uuid PRIMARY KEY,
    -- NULL for user-level events (login, logout) that belong to no tenant.
    organization_id uuid REFERENCES organizations (id),
    actor_type text NOT NULL CHECK (actor_type IN ('user', 'system', 'api_key', 'platform_admin')),
    actor_id uuid,
    action text NOT NULL CHECK (action ~ '^[a-z_]+\.[a-z_.]+$'),
    resource_type text NOT NULL,
    resource_id uuid,
    changes jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(changes) = 'object'),
    request_id text,
    ip_address inet,
    user_agent text,
    occurred_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_audit_logs_org_time ON audit_logs (organization_id, occurred_at DESC, id DESC);
CREATE INDEX idx_audit_logs_actor ON audit_logs (actor_id, occurred_at DESC);

-- Row-level security ------------------------------------------------------------
-- Global identity tables: ENABLE without FORCE so migrator-owned definer
-- functions can perform pre-authentication lookups.
ALTER TABLE users ENABLE ROW LEVEL SECURITY;
CREATE POLICY users_self_or_colleague ON users
    USING (
        id = app_user_id()
        OR EXISTS (
            SELECT 1 FROM memberships m
            WHERE m.user_id = users.id AND m.organization_id = app_organization_id()
        )
    )
    WITH CHECK (id = app_user_id());

ALTER TABLE sessions ENABLE ROW LEVEL SECURITY;
CREATE POLICY sessions_owner ON sessions
    USING (user_id = app_user_id())
    WITH CHECK (user_id = app_user_id());

-- Tenant tables: ENABLE and FORCE.
-- Not FORCEd: the migrator-owned org_slug_taken() must see every slug to keep
-- slugs globally unique. The runtime role does not own the table, so it is
-- bound by RLS either way.
ALTER TABLE organizations ENABLE ROW LEVEL SECURITY;
CREATE POLICY organizations_member ON organizations
    USING (
        id = app_organization_id()
        OR EXISTS (
            SELECT 1 FROM memberships m
            WHERE m.organization_id = organizations.id AND m.user_id = app_user_id() AND m.status = 'active'
        )
    )
    WITH CHECK (id = app_organization_id());

ALTER TABLE memberships ENABLE ROW LEVEL SECURITY;
ALTER TABLE memberships FORCE ROW LEVEL SECURITY;
CREATE POLICY memberships_tenant_or_self ON memberships
    USING (organization_id = app_organization_id() OR user_id = app_user_id())
    WITH CHECK (organization_id = app_organization_id());

ALTER TABLE roles ENABLE ROW LEVEL SECURITY;
ALTER TABLE roles FORCE ROW LEVEL SECURITY;
CREATE POLICY roles_tenant_or_own_role ON roles
    USING (
        organization_id = app_organization_id()
        OR EXISTS (SELECT 1 FROM memberships m WHERE m.role_id = roles.id AND m.user_id = app_user_id())
    )
    WITH CHECK (organization_id = app_organization_id());

ALTER TABLE role_permissions ENABLE ROW LEVEL SECURITY;
ALTER TABLE role_permissions FORCE ROW LEVEL SECURITY;
CREATE POLICY role_permissions_tenant ON role_permissions
    USING (organization_id = app_organization_id())
    WITH CHECK (organization_id = app_organization_id());

ALTER TABLE audit_logs ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit_logs FORCE ROW LEVEL SECURITY;
CREATE POLICY audit_logs_tenant ON audit_logs
    USING (organization_id = app_organization_id())
    WITH CHECK (
        organization_id = app_organization_id()
        OR (organization_id IS NULL AND actor_id = app_user_id())
    );

-- Runtime privileges --------------------------------------------------------------
REVOKE INSERT, UPDATE, DELETE, TRUNCATE ON permissions FROM salesflow_app;
REVOKE DELETE, TRUNCATE ON users, organizations FROM salesflow_app;
REVOKE UPDATE, DELETE, TRUNCATE ON audit_logs FROM salesflow_app;
REVOKE TRUNCATE ON sessions, memberships, roles, role_permissions FROM salesflow_app;

-- Pre-authentication lookups (definer = migrator, bypasses non-forced RLS) -----
CREATE FUNCTION auth_user_by_email(p_email text)
    RETURNS TABLE (id uuid, password_hash text, status text)
    LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public
    AS $$ SELECT u.id, u.password_hash, u.status FROM users u WHERE u.email = lower(p_email) $$;

CREATE FUNCTION auth_email_taken(p_email text)
    RETURNS boolean
    LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public
    AS $$ SELECT EXISTS (SELECT 1 FROM users u WHERE u.email = lower(p_email)) $$;

CREATE FUNCTION auth_session_by_token_hash(p_token_hash bytea)
    RETURNS TABLE (id uuid, user_id uuid, expires_at timestamptz, revoked_at timestamptz, user_status text)
    LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public
    AS $$
        SELECT s.id, s.user_id, s.expires_at, s.revoked_at, u.status
        FROM sessions s JOIN users u ON u.id = s.user_id
        WHERE s.token_hash = p_token_hash
    $$;

-- Organization slugs are globally unique, so availability must be checked
-- across tenants without revealing anything else.
CREATE FUNCTION org_slug_taken(p_slug text)
    RETURNS boolean
    LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public
    AS $$ SELECT EXISTS (SELECT 1 FROM organizations o WHERE o.slug = p_slug) $$;

REVOKE ALL ON FUNCTION auth_user_by_email(text), auth_email_taken(text),
    auth_session_by_token_hash(bytea), org_slug_taken(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION auth_user_by_email(text), auth_email_taken(text),
    auth_session_by_token_hash(bytea), org_slug_taken(text) TO salesflow_app;

-- Permission catalogue (SPEC §3; mirrored in internal/authorization/catalog.go) --
INSERT INTO permissions (code, description) VALUES
    ('organization.manage', 'Edit organization profile and settings'),
    ('billing.manage', 'Manage subscription and billing'),
    ('member.read', 'View employees'),
    ('member.manage', 'Invite, change and remove employees'),
    ('team.manage', 'Create and edit teams'),
    ('role.manage', 'Create and edit roles and permissions'),
    ('audit.read', 'View audit logs'),
    ('integration.manage', 'Connect and configure integrations'),
    ('data.export', 'Export customer data'),
    ('contact.read', 'View contacts and companies'),
    ('contact.create', 'Create contacts and companies'),
    ('contact.update', 'Edit contacts and companies'),
    ('contact.delete', 'Delete and restore contacts'),
    ('contact.merge', 'Merge duplicate contacts'),
    ('lead.read', 'View leads'),
    ('lead.create', 'Create leads'),
    ('lead.update', 'Edit leads'),
    ('lead.assign', 'Assign and reassign leads'),
    ('lead.convert', 'Convert leads into deals'),
    ('pipeline.manage', 'Configure pipelines and stages'),
    ('deal.read', 'View deals'),
    ('deal.create', 'Create deals'),
    ('deal.update', 'Edit and move deals'),
    ('deal.close', 'Mark deals won or lost and reopen them'),
    ('deal.approve_discount', 'Approve discounts'),
    ('task.read', 'View tasks and appointments'),
    ('task.manage', 'Create and update tasks and appointments'),
    ('conversation.read', 'View conversations'),
    ('conversation.reply', 'Send messages'),
    ('conversation.assign', 'Assign conversations'),
    ('quotation.create', 'Create quotations'),
    ('quotation.approve', 'Approve quotations'),
    ('invoice.issue', 'Issue and void invoices'),
    ('payment.reconcile', 'Record and reconcile payments'),
    ('payment.refund', 'Refund payments'),
    ('report.read', 'View sales and activity reports'),
    ('report.financial', 'View financial reports'),
    ('workflow.manage', 'Create and publish workflows'),
    ('campaign.manage', 'Create and send campaigns');

UPDATE schema_contracts SET version = 3, updated_at = now() WHERE name = 'core';

-- +goose Down
UPDATE schema_contracts SET version = 2, updated_at = now() WHERE name = 'core';
DROP FUNCTION org_slug_taken(text);
DROP FUNCTION auth_session_by_token_hash(bytea);
DROP FUNCTION auth_email_taken(text);
DROP FUNCTION auth_user_by_email(text);
-- Policies on users, organizations and roles reference memberships.
DROP POLICY users_self_or_colleague ON users;
DROP POLICY organizations_member ON organizations;
DROP POLICY roles_tenant_or_own_role ON roles;
DROP TABLE audit_logs;
DROP TABLE memberships;
DROP TABLE role_permissions;
DROP TABLE roles;
DROP TABLE permissions;
DROP TABLE organizations;
DROP TABLE sessions;
DROP TABLE users;
DROP FUNCTION app_user_id();
DROP FUNCTION app_organization_id();
