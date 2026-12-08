-- Identity and organization completion (E02–E05): email verification, password
-- reset and email-OTP two-factor tokens, recovery codes, invitations, teams,
-- member lifecycle and HTTP idempotency keys.

-- +goose Up
ALTER TABLE users ADD COLUMN mfa_enabled_at timestamptz;

ALTER TABLE memberships DROP CONSTRAINT memberships_status_check;
ALTER TABLE memberships ADD CONSTRAINT memberships_status_check
    CHECK (status IN ('invited', 'active', 'suspended', 'removed'));

-- One-time tokens and codes ----------------------------------------------------
-- token_hash: SHA-256 of a link/challenge token. code_hash: SHA-256 of a
-- per-row salt plus a 6-digit code. Codes expire quickly and allow 5 attempts.
CREATE TABLE auth_tokens (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id),
    purpose text NOT NULL CHECK (purpose IN ('email_verification', 'password_reset', 'mfa_login', 'mfa_setup')),
    email text NOT NULL,
    token_hash bytea CHECK (token_hash IS NULL OR length(token_hash) = 32),
    code_salt bytea,
    code_hash bytea,
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (token_hash IS NOT NULL OR code_hash IS NOT NULL)
);
CREATE UNIQUE INDEX idx_auth_tokens_token_hash ON auth_tokens (token_hash) WHERE token_hash IS NOT NULL;
CREATE INDEX idx_auth_tokens_user_purpose ON auth_tokens (user_id, purpose, created_at DESC);

ALTER TABLE auth_tokens ENABLE ROW LEVEL SECURITY;
CREATE POLICY auth_tokens_owner ON auth_tokens
    USING (user_id = app_user_id()) WITH CHECK (user_id = app_user_id());
REVOKE DELETE, TRUNCATE ON auth_tokens FROM salesflow_app;

CREATE TABLE mfa_recovery_codes (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id),
    code_hash bytea NOT NULL CHECK (length(code_hash) = 32),
    used_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_mfa_recovery_codes_user ON mfa_recovery_codes (user_id) WHERE used_at IS NULL;
ALTER TABLE mfa_recovery_codes ENABLE ROW LEVEL SECURITY;
CREATE POLICY mfa_recovery_codes_owner ON mfa_recovery_codes
    USING (user_id = app_user_id()) WITH CHECK (user_id = app_user_id());
REVOKE TRUNCATE ON mfa_recovery_codes FROM salesflow_app;

-- Pre-authentication token lookup (definer bypasses the non-forced policy).
CREATE FUNCTION auth_token_by_hash(p_token_hash bytea)
    RETURNS TABLE (id uuid, user_id uuid, purpose text, email text, expires_at timestamptz, consumed_at timestamptz, attempts integer)
    LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public
    AS $$
        SELECT t.id, t.user_id, t.purpose, t.email, t.expires_at, t.consumed_at, t.attempts
        FROM auth_tokens t WHERE t.token_hash = p_token_hash
    $$;
REVOKE ALL ON FUNCTION auth_token_by_hash(bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION auth_token_by_hash(bytea) TO salesflow_app;

-- Teams -------------------------------------------------------------------------
CREATE TABLE teams (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    description text NOT NULL DEFAULT '',
    manager_membership_id uuid,
    version integer NOT NULL DEFAULT 1,
    deleted_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id),
    FOREIGN KEY (organization_id, manager_membership_id) REFERENCES memberships (organization_id, id)
);
CREATE UNIQUE INDEX idx_teams_org_name ON teams (organization_id, lower(name)) WHERE deleted_at IS NULL;

CREATE TABLE team_members (
    organization_id uuid NOT NULL,
    team_id uuid NOT NULL,
    membership_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (organization_id, team_id, membership_id),
    FOREIGN KEY (organization_id, team_id) REFERENCES teams (organization_id, id),
    FOREIGN KEY (organization_id, membership_id) REFERENCES memberships (organization_id, id)
);
CREATE INDEX idx_team_members_membership ON team_members (organization_id, membership_id);

-- Invitations ---------------------------------------------------------------------
CREATE TABLE invitations (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    email text NOT NULL CHECK (email = lower(email)),
    role_id uuid NOT NULL,
    team_id uuid,
    token_hash bytea NOT NULL CHECK (length(token_hash) = 32),
    invited_by uuid NOT NULL,
    expires_at timestamptz NOT NULL,
    accepted_at timestamptz,
    accepted_membership_id uuid,
    revoked_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id),
    FOREIGN KEY (organization_id, role_id) REFERENCES roles (organization_id, id),
    FOREIGN KEY (organization_id, team_id) REFERENCES teams (organization_id, id),
    FOREIGN KEY (organization_id, invited_by) REFERENCES memberships (organization_id, id)
);
CREATE UNIQUE INDEX idx_invitations_token ON invitations (token_hash);
CREATE UNIQUE INDEX idx_invitations_pending_email ON invitations (organization_id, email)
    WHERE accepted_at IS NULL AND revoked_at IS NULL;

CREATE FUNCTION invitation_by_token_hash(p_token_hash bytea)
    RETURNS TABLE (id uuid, organization_id uuid, organization_name text, email text, role_name text,
                   inviter_name text, expires_at timestamptz, accepted_at timestamptz, revoked_at timestamptz)
    LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public
    AS $$
        SELECT i.id, i.organization_id, o.name, i.email, r.name, u.full_name, i.expires_at, i.accepted_at, i.revoked_at
        FROM invitations i
        JOIN organizations o ON o.id = i.organization_id
        JOIN roles r ON r.organization_id = i.organization_id AND r.id = i.role_id
        JOIN memberships m ON m.organization_id = i.organization_id AND m.id = i.invited_by
        JOIN users u ON u.id = m.user_id
        WHERE i.token_hash = p_token_hash
    $$;
REVOKE ALL ON FUNCTION invitation_by_token_hash(bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION invitation_by_token_hash(bytea) TO salesflow_app;

ALTER TABLE teams ENABLE ROW LEVEL SECURITY;
ALTER TABLE teams FORCE ROW LEVEL SECURITY;
CREATE POLICY teams_tenant ON teams USING (organization_id = app_organization_id()) WITH CHECK (organization_id = app_organization_id());

ALTER TABLE team_members ENABLE ROW LEVEL SECURITY;
ALTER TABLE team_members FORCE ROW LEVEL SECURITY;
CREATE POLICY team_members_tenant ON team_members USING (organization_id = app_organization_id()) WITH CHECK (organization_id = app_organization_id());

-- Not FORCEd: read by the invitation_by_token_hash definer before acceptance.
ALTER TABLE invitations ENABLE ROW LEVEL SECURITY;
CREATE POLICY invitations_tenant ON invitations USING (organization_id = app_organization_id()) WITH CHECK (organization_id = app_organization_id());
REVOKE DELETE, TRUNCATE ON invitations, teams, team_members FROM salesflow_app;
GRANT DELETE ON team_members TO salesflow_app;

-- Idempotency keys (SPEC §6) ------------------------------------------------------
CREATE TABLE idempotency_keys (
    organization_id uuid NOT NULL REFERENCES organizations (id),
    user_id uuid NOT NULL,
    key text NOT NULL CHECK (length(key) BETWEEN 8 AND 255),
    request_hash bytea NOT NULL,
    status text NOT NULL DEFAULT 'in_progress' CHECK (status IN ('in_progress', 'completed')),
    response_status integer,
    response_body bytea,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL DEFAULT now() + interval '24 hours',
    PRIMARY KEY (organization_id, user_id, key)
);
ALTER TABLE idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE idempotency_keys FORCE ROW LEVEL SECURITY;
CREATE POLICY idempotency_keys_tenant ON idempotency_keys
    USING (organization_id = app_organization_id() AND user_id = app_user_id())
    WITH CHECK (organization_id = app_organization_id() AND user_id = app_user_id());

-- The definer functions above read memberships, roles and organizations,
-- which are FORCEd except organizations. Remove FORCE from memberships and
-- roles so the owner-run definer can resolve the inviter and role name; the
-- runtime role does not own them and stays bound by RLS.
ALTER TABLE memberships NO FORCE ROW LEVEL SECURITY;
ALTER TABLE roles NO FORCE ROW LEVEL SECURITY;

UPDATE schema_contracts SET version = 5, updated_at = now() WHERE name = 'core';

-- +goose Down
UPDATE schema_contracts SET version = 4, updated_at = now() WHERE name = 'core';
ALTER TABLE roles FORCE ROW LEVEL SECURITY;
ALTER TABLE memberships FORCE ROW LEVEL SECURITY;
DROP TABLE idempotency_keys;
DROP FUNCTION invitation_by_token_hash(bytea);
DROP TABLE invitations;
DROP TABLE team_members;
DROP TABLE teams;
DROP FUNCTION auth_token_by_hash(bytea);
DROP TABLE mfa_recovery_codes;
DROP TABLE auth_tokens;
ALTER TABLE memberships DROP CONSTRAINT memberships_status_check;
-- Removed members can't satisfy the old check, so it isn't validated
-- against existing rows (updating such a row afterwards fails).
ALTER TABLE memberships ADD CONSTRAINT memberships_status_check CHECK (status IN ('invited', 'active', 'suspended')) NOT VALID;
ALTER TABLE users DROP COLUMN mfa_enabled_at;
