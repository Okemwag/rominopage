-- +goose Up
-- Retention and erasure for the inbox (Kenya DPA; SPEC §7 erasure). Personal
-- data stays out of job arguments, provider payloads are kept only as long
-- as the provider may redeliver them, and an erased contact's conversations
-- lose their messages and number.

-- Template values live on the message, not in the send job's arguments.
ALTER TABLE messages ADD COLUMN template_params jsonb
    CHECK (template_params IS NULL OR jsonb_typeof(template_params) = 'array');

-- An erased conversation keeps its row (history, reporting) without the
-- customer's number. A later message from that number starts a new one.
-- The new check only widens the old one, so existing rows already satisfy it:
-- added NOT VALID (no scan under the exclusive lock), then validated.
ALTER TABLE conversations DROP CONSTRAINT conversations_external_address_check;
ALTER TABLE conversations ADD CONSTRAINT conversations_external_address_check
    CHECK (external_address ~ '^[0-9]{6,20}$' OR external_address = 'erased:' || id::text) NOT VALID;
ALTER TABLE conversations VALIDATE CONSTRAINT conversations_external_address_check;

-- The hourly purge finds old webhooks by age.
CREATE INDEX idx_webhook_inbox_received ON webhook_inbox (received_at);

-- Scheduled purge of provider data past its use:
--   webhook_inbox: whole provider payloads (message text, phone numbers).
--     Meta redelivers for up to 7 days, so processed rows go after 7 days.
--     Rows still being retried go after 30 days, past any job's retries.
--     Not tenant data, no RLS. Deleted in batches to keep locks short.
--   oauth_states: single-use sign-in states, a day after they expire.
--     Forced RLS binds the definer too, so this runs per organization.
-- +goose StatementBegin
CREATE FUNCTION purge_provider_data() RETURNS bigint
    LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp
    AS $$
DECLARE
    total bigint := 0;
    n bigint;
    org uuid;
BEGIN
    LOOP
        DELETE FROM webhook_inbox WHERE id IN (
            SELECT id FROM webhook_inbox
            WHERE received_at < now() - interval '7 days'
              AND (status IN ('processed', 'ignored') OR received_at < now() - interval '30 days')
            LIMIT 5000);
        GET DIAGNOSTICS n = ROW_COUNT;
        total := total + n;
        EXIT WHEN n < 5000;
    END LOOP;
    FOR org IN SELECT id FROM organizations LOOP
        PERFORM set_config('app.organization_id', org::text, true);
        DELETE FROM oauth_states WHERE organization_id = org AND expires_at < now() - interval '1 day';
        GET DIAGNOSTICS n = ROW_COUNT;
        total := total + n;
    END LOOP;
    PERFORM set_config('app.organization_id', '', true);
    RETURN total;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION purge_provider_data() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION purge_provider_data() TO salesflow_app;

UPDATE schema_contracts SET version = 14, updated_at = now() WHERE name = 'core';

-- +goose Down
UPDATE schema_contracts SET version = 13, updated_at = now() WHERE name = 'core';
DROP FUNCTION purge_provider_data();
DROP INDEX idx_webhook_inbox_received;
-- Erased conversations can't satisfy the old check (their numbers are gone),
-- so it comes back NOT VALID; updating an erased row afterwards fails until
-- it is cleaned up. Queued template sends lose their values: roll back only
-- with the outbound queue drained.
ALTER TABLE conversations DROP CONSTRAINT conversations_external_address_check;
ALTER TABLE conversations ADD CONSTRAINT conversations_external_address_check
    CHECK (external_address ~ '^[0-9]{6,20}$') NOT VALID;
ALTER TABLE messages DROP COLUMN template_params;
