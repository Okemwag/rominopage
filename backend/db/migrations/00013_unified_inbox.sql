-- Phase 3: unified inbox and WhatsApp (ADR 0008).

-- +goose Up
ALTER TABLE integrations DROP CONSTRAINT integrations_provider_check,
    ADD CONSTRAINT integrations_provider_check CHECK (provider IN ('meta_lead_ads', 'whatsapp'));
ALTER TABLE integration_routes DROP CONSTRAINT integration_routes_provider_check,
    ADD CONSTRAINT integration_routes_provider_check CHECK (provider IN ('meta_lead_ads', 'web_form', 'whatsapp'));

-- A WhatsApp Business phone number connected to a workspace.
CREATE TABLE whatsapp_numbers (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    integration_id uuid NOT NULL,
    waba_id text NOT NULL CHECK (length(waba_id) BETWEEN 1 AND 64),
    phone_number_id text NOT NULL CHECK (length(phone_number_id) BETWEEN 1 AND 64),
    display_phone_number text NOT NULL DEFAULT '',
    verified_name text NOT NULL DEFAULT '',
    quality_rating text,
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id),
    UNIQUE (organization_id, phone_number_id),
    FOREIGN KEY (organization_id, integration_id) REFERENCES integrations (organization_id, id)
);

-- One thread per contact per number; resolving keeps the row (ADR 0008 §2).
CREATE TABLE conversations (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    channel text NOT NULL CHECK (channel IN ('whatsapp')),
    number_id uuid NOT NULL,
    contact_id uuid NOT NULL,
    -- The customer's address on the channel (WhatsApp wa_id, digits only).
    external_address text NOT NULL CHECK (external_address ~ '^[0-9]{6,20}$'),
    lead_id uuid,
    status text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'pending_customer', 'pending_internal', 'snoozed', 'resolved')),
    snoozed_until timestamptz,
    assigned_membership_id uuid,
    assigned_team_id uuid,
    last_message_at timestamptz NOT NULL DEFAULT now(),
    last_message_preview text NOT NULL DEFAULT '',
    last_message_direction text CHECK (last_message_direction IN ('inbound', 'outbound')),
    -- Start of the 24-hour customer service window (ADR 0008 §7).
    last_inbound_at timestamptz,
    unread_count integer NOT NULL DEFAULT 0 CHECK (unread_count >= 0),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id),
    UNIQUE (organization_id, number_id, external_address),
    CHECK ((status = 'snoozed') = (snoozed_until IS NOT NULL)),
    FOREIGN KEY (organization_id, number_id) REFERENCES whatsapp_numbers (organization_id, id),
    FOREIGN KEY (organization_id, contact_id) REFERENCES contacts (organization_id, id),
    FOREIGN KEY (organization_id, lead_id) REFERENCES leads (organization_id, id),
    FOREIGN KEY (organization_id, assigned_membership_id) REFERENCES memberships (organization_id, id),
    FOREIGN KEY (organization_id, assigned_team_id) REFERENCES teams (organization_id, id)
);
CREATE INDEX idx_conversations_inbox ON conversations (organization_id, last_message_at DESC, id DESC);
-- "Mine" and team views sort like the inbox, so their indexes carry the sort.
CREATE INDEX idx_conversations_assignee ON conversations (organization_id, assigned_membership_id, last_message_at DESC, id DESC);
CREATE INDEX idx_conversations_team ON conversations (organization_id, assigned_team_id, last_message_at DESC, id DESC)
    WHERE assigned_team_id IS NOT NULL;
CREATE INDEX idx_conversations_contact ON conversations (organization_id, contact_id);

CREATE TABLE messages (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    conversation_id uuid NOT NULL,
    direction text NOT NULL CHECK (direction IN ('inbound', 'outbound')),
    message_type text NOT NULL CHECK (message_type IN (
        'text', 'image', 'document', 'audio', 'video', 'sticker', 'location', 'contacts', 'template', 'interactive',
        'reaction', 'unsupported')),
    body text NOT NULL DEFAULT '' CHECK (length(body) <= 4096),
    status text NOT NULL CHECK (status IN ('draft', 'queued', 'sending', 'accepted', 'sent', 'delivered', 'read', 'failed', 'unknown')),
    provider_message_id text,
    -- Sender for outbound messages; NULL for inbound and automated ones.
    sent_by_membership_id uuid,
    client_message_id text CHECK (length(client_message_id) BETWEEN 8 AND 100),
    template_name text,
    template_language text,
    -- {"key": "<org>/media/<id>", "mime_type": ..., "filename": ..., "size": ..., "provider_media_id": ...}
    media jsonb CHECK (media IS NULL OR jsonb_typeof(media) = 'object'),
    media_status text CHECK (media_status IN ('pending', 'available', 'failed')),
    reply_to_message_id uuid,
    error_code text,
    error_detail text,
    provider_timestamp timestamptz,
    sent_at timestamptz,
    delivered_at timestamptz,
    read_at timestamptz,
    failed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id),
    FOREIGN KEY (organization_id, conversation_id) REFERENCES conversations (organization_id, id),
    FOREIGN KEY (organization_id, sent_by_membership_id) REFERENCES memberships (organization_id, id),
    FOREIGN KEY (organization_id, reply_to_message_id) REFERENCES messages (organization_id, id)
);
-- Duplicate webhook deliveries and status updates find the message by its provider ID.
CREATE UNIQUE INDEX idx_messages_provider ON messages (organization_id, provider_message_id) WHERE provider_message_id IS NOT NULL;
CREATE UNIQUE INDEX idx_messages_client ON messages (organization_id, conversation_id, client_message_id) WHERE client_message_id IS NOT NULL;
CREATE INDEX idx_messages_thread ON messages (organization_id, conversation_id, created_at DESC, id DESC);

CREATE TABLE message_templates (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    integration_id uuid NOT NULL,
    provider_template_id text NOT NULL,
    name text NOT NULL,
    language text NOT NULL,
    category text NOT NULL DEFAULT '',
    status text NOT NULL CHECK (status IN ('draft', 'pending', 'approved', 'rejected', 'paused', 'disabled')),
    -- Meta's components (header, body with {{n}} placeholders, footer, buttons).
    components jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(components) = 'array'),
    synced_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id),
    UNIQUE (organization_id, integration_id, name, language),
    FOREIGN KEY (organization_id, integration_id) REFERENCES integrations (organization_id, id)
);

-- Real-time hints for the SSE stream (ADR 0008 §9). Short-lived: purged after a day.
CREATE TABLE stream_events (
    seq bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    event_type text NOT NULL CHECK (event_type ~ '^[a-z][a-z_]*(\.[a-z][a-z_]*)+$'),
    -- What the event concerns, so streams filter by access without loading it.
    resource_type text NOT NULL CHECK (resource_type IN ('conversation', 'message', 'notification')),
    resource_id uuid NOT NULL,
    -- Visibility: the assignee and team at the time; NULL membership with
    -- NULL team means "unassigned"; audience limits it to one member.
    assigned_membership_id uuid,
    assigned_team_id uuid,
    audience_membership_id uuid,
    data jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(data) = 'object'),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, seq)
);
CREATE INDEX idx_stream_events_created ON stream_events (created_at);

-- Row level security --------------------------------------------------------------------
-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['whatsapp_numbers', 'conversations', 'messages', 'message_templates', 'stream_events'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY %I ON %I USING (organization_id = app_organization_id()) WITH CHECK (organization_id = app_organization_id())',
                       t || '_tenant', t);
        EXECUTE format('REVOKE TRUNCATE ON %I FROM salesflow_app', t);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- Conversations and messages are history: never deleted by the app.
REVOKE DELETE ON whatsapp_numbers, conversations, messages FROM salesflow_app;
-- Stream events are written once; only the purge function deletes them.
REVOKE UPDATE, DELETE ON stream_events FROM salesflow_app;

-- Wakes the API processes' stream hubs (payload: organization ID).
-- +goose StatementBegin
CREATE FUNCTION stream_events_notify() RETURNS trigger
    LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp
    AS $$
BEGIN
    PERFORM pg_notify('stream_events', NEW.organization_id::text);
    RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER stream_events_notify AFTER INSERT ON stream_events
    FOR EACH ROW EXECUTE FUNCTION stream_events_notify();

-- The scheduled purge spans tenants, so it runs as the definer (migrator).
-- Forced RLS binds the definer too, so it purges one organization at a time
-- with that organization set (organizations itself is not forced).
-- +goose StatementBegin
CREATE FUNCTION purge_stream_events(p_before timestamptz) RETURNS bigint
    LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp
    AS $$
DECLARE
    total bigint := 0;
    n bigint;
    org uuid;
BEGIN
    FOR org IN SELECT id FROM organizations LOOP
        PERFORM set_config('app.organization_id', org::text, true);
        DELETE FROM stream_events WHERE organization_id = org AND created_at < LEAST(p_before, now() - interval '1 hour');
        GET DIAGNOSTICS n = ROW_COUNT;
        total := total + n;
    END LOOP;
    PERFORM set_config('app.organization_id', '', true);
    RETURN total;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION purge_stream_events(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION purge_stream_events(timestamptz) TO salesflow_app;

UPDATE schema_contracts SET version = 13, updated_at = now() WHERE name = 'core';

-- +goose Down
UPDATE schema_contracts SET version = 12, updated_at = now() WHERE name = 'core';
DROP FUNCTION purge_stream_events(timestamptz);
DROP TABLE stream_events;
DROP FUNCTION stream_events_notify();
DROP TABLE message_templates;
DROP TABLE messages;
DROP TABLE conversations;
DROP TABLE whatsapp_numbers;
-- WhatsApp rows would violate the restored checks. Forced RLS hides rows from
-- the owner without a tenant, so lift it while deleting.
DELETE FROM integration_routes WHERE provider = 'whatsapp';
ALTER TABLE integration_credentials NO FORCE ROW LEVEL SECURITY;
ALTER TABLE integrations NO FORCE ROW LEVEL SECURITY;
DELETE FROM integration_credentials WHERE integration_id IN (SELECT id FROM integrations WHERE provider = 'whatsapp');
DELETE FROM integrations WHERE provider = 'whatsapp';
ALTER TABLE integration_credentials FORCE ROW LEVEL SECURITY;
ALTER TABLE integrations FORCE ROW LEVEL SECURITY;
ALTER TABLE integration_routes DROP CONSTRAINT integration_routes_provider_check,
    ADD CONSTRAINT integration_routes_provider_check CHECK (provider IN ('meta_lead_ads', 'web_form'));
ALTER TABLE integrations DROP CONSTRAINT integrations_provider_check,
    ADD CONSTRAINT integrations_provider_check CHECK (provider IN ('meta_lead_ads'));
