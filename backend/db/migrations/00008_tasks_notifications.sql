-- Tasks, appointments and reminders (E09; B§7.10, A§19) and in-app
-- notifications used for reminders and mentions.

-- +goose Up
CREATE TABLE tasks (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    title text NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    description text,
    task_type text NOT NULL DEFAULT 'general' CHECK (task_type IN (
        'call', 'whatsapp_follow_up', 'email', 'meeting', 'demonstration', 'site_visit', 'quotation',
        'payment_follow_up', 'contract', 'general')),
    priority text NOT NULL DEFAULT 'normal' CHECK (priority IN ('low', 'normal', 'high', 'urgent')),
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'in_progress', 'completed', 'cancelled')),
    owner_membership_id uuid,
    owner_team_id uuid,
    created_by uuid,
    contact_id uuid,
    company_id uuid,
    lead_id uuid,
    deal_id uuid,
    due_at timestamptz,
    reminder_at timestamptz,
    completed_at timestamptz,
    -- {"frequency": "daily|weekly|monthly", "interval": n, "until": "date"}
    recurrence jsonb CHECK (recurrence IS NULL OR jsonb_typeof(recurrence) = 'object'),
    parent_task_id uuid,
    version integer NOT NULL DEFAULT 1,
    deleted_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id),
    FOREIGN KEY (organization_id, owner_membership_id) REFERENCES memberships (organization_id, id),
    FOREIGN KEY (organization_id, owner_team_id) REFERENCES teams (organization_id, id),
    FOREIGN KEY (organization_id, created_by) REFERENCES memberships (organization_id, id),
    FOREIGN KEY (organization_id, contact_id) REFERENCES contacts (organization_id, id),
    FOREIGN KEY (organization_id, company_id) REFERENCES companies (organization_id, id),
    FOREIGN KEY (organization_id, lead_id) REFERENCES leads (organization_id, id),
    FOREIGN KEY (organization_id, deal_id) REFERENCES deals (organization_id, id),
    FOREIGN KEY (organization_id, parent_task_id) REFERENCES tasks (organization_id, id),
    CHECK ((status = 'completed') = (completed_at IS NOT NULL))
);
CREATE INDEX idx_tasks_owner_due ON tasks (organization_id, owner_membership_id, status, due_at) WHERE deleted_at IS NULL;
CREATE INDEX idx_tasks_lead ON tasks (organization_id, lead_id) WHERE lead_id IS NOT NULL;
CREATE INDEX idx_tasks_deal ON tasks (organization_id, deal_id) WHERE deal_id IS NOT NULL;
CREATE INDEX idx_tasks_contact ON tasks (organization_id, contact_id) WHERE contact_id IS NOT NULL;
-- One generated successor per recurring task, so double completion cannot duplicate it.
CREATE UNIQUE INDEX idx_tasks_recurrence_child ON tasks (organization_id, parent_task_id) WHERE parent_task_id IS NOT NULL;

CREATE TABLE appointments (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    title text NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    description text,
    location text,
    starts_at timestamptz NOT NULL,
    ends_at timestamptz NOT NULL,
    timezone text NOT NULL DEFAULT 'Africa/Nairobi',
    status text NOT NULL DEFAULT 'scheduled' CHECK (status IN ('scheduled', 'completed', 'cancelled', 'no_show')),
    owner_membership_id uuid NOT NULL,
    contact_id uuid,
    lead_id uuid,
    deal_id uuid,
    reminder_at timestamptz,
    created_by uuid,
    version integer NOT NULL DEFAULT 1,
    deleted_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id),
    CHECK (ends_at > starts_at),
    FOREIGN KEY (organization_id, owner_membership_id) REFERENCES memberships (organization_id, id),
    FOREIGN KEY (organization_id, created_by) REFERENCES memberships (organization_id, id),
    FOREIGN KEY (organization_id, contact_id) REFERENCES contacts (organization_id, id),
    FOREIGN KEY (organization_id, lead_id) REFERENCES leads (organization_id, id),
    FOREIGN KEY (organization_id, deal_id) REFERENCES deals (organization_id, id)
);
CREATE INDEX idx_appointments_owner_time ON appointments (organization_id, owner_membership_id, starts_at) WHERE deleted_at IS NULL;

CREATE TABLE notifications (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    recipient_membership_id uuid NOT NULL,
    notification_type text NOT NULL CHECK (notification_type ~ '^[a-z]+(\.[a-z_]+)+$'),
    title text NOT NULL,
    body text NOT NULL DEFAULT '',
    entity_type text,
    entity_id uuid,
    dedupe_key text,
    read_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (organization_id, recipient_membership_id) REFERENCES memberships (organization_id, id)
);
CREATE INDEX idx_notifications_recipient ON notifications (organization_id, recipient_membership_id, created_at DESC);
CREATE UNIQUE INDEX idx_notifications_dedupe ON notifications (organization_id, dedupe_key) WHERE dedupe_key IS NOT NULL;

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['tasks', 'appointments', 'notifications'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY %I ON %I USING (organization_id = app_organization_id()) WITH CHECK (organization_id = app_organization_id())',
                       t || '_tenant', t);
        EXECUTE format('REVOKE TRUNCATE, DELETE ON %I FROM salesflow_app', t);
    END LOOP;
END
$$;
-- +goose StatementEnd

UPDATE schema_contracts SET version = 8, updated_at = now() WHERE name = 'core';

-- +goose Down
UPDATE schema_contracts SET version = 7, updated_at = now() WHERE name = 'core';
DROP TABLE notifications;
DROP TABLE appointments;
DROP TABLE tasks;
