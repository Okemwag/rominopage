-- Integrations -------------------------------------------------------------------

-- name: ListIntegrations :many
SELECT i.*, u.full_name AS connected_by_name
FROM integrations i
LEFT JOIN memberships m ON m.organization_id = i.organization_id AND m.id = i.connected_by
LEFT JOIN users u ON u.id = m.user_id
WHERE i.organization_id = $1 ORDER BY i.created_at;

-- name: GetIntegration :one
SELECT * FROM integrations WHERE organization_id = $1 AND id = $2;

-- name: IntegrationByAccount :one
SELECT * FROM integrations WHERE organization_id = $1 AND provider = $2 AND external_account_id = $3;

-- name: InsertIntegration :one
INSERT INTO integrations (id, organization_id, provider, status, display_name, external_account_id, connected_by)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: SetIntegrationStatus :one
UPDATE integrations SET status = $3, last_error = $4, version = version + 1, updated_at = now()
WHERE organization_id = $1 AND id = $2
RETURNING *;

-- name: ReconnectIntegration :one
UPDATE integrations SET status = 'connected', display_name = $3, connected_by = $4, last_error = NULL,
    version = version + 1, updated_at = now()
WHERE organization_id = $1 AND id = $2
RETURNING *;

-- name: TouchIntegrationSynced :exec
UPDATE integrations SET last_synced_at = now(),
    status = CASE WHEN status = 'degraded' THEN 'connected' ELSE status END, updated_at = now()
WHERE organization_id = $1 AND id = $2;

-- name: UpsertCredential :exec
INSERT INTO integration_credentials (organization_id, integration_id, name, key_id, wrapped_key, ciphertext, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (organization_id, integration_id, name) DO UPDATE
SET key_id = EXCLUDED.key_id, wrapped_key = EXCLUDED.wrapped_key, ciphertext = EXCLUDED.ciphertext,
    expires_at = EXCLUDED.expires_at, updated_at = now();

-- name: GetCredential :one
SELECT * FROM integration_credentials WHERE organization_id = $1 AND integration_id = $2 AND name = $3;

-- name: DeleteCredentials :exec
DELETE FROM integration_credentials WHERE organization_id = $1 AND integration_id = $2;

-- name: UpsertRoute :exec
INSERT INTO integration_routes (organization_id, provider, external_id, target_id)
VALUES ($1, $2, $3, $4)
ON CONFLICT (organization_id, provider, external_id) DO UPDATE SET target_id = EXCLUDED.target_id;

-- name: DeleteRoutesFor :exec
DELETE FROM integration_routes WHERE organization_id = $1 AND provider = $2 AND target_id = $3;

-- OAuth state ---------------------------------------------------------------------

-- name: InsertOAuthState :exec
INSERT INTO oauth_states (id, organization_id, user_id, provider, state_hash, expires_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ConsumeOAuthState :one
-- Single use, short-lived and bound to the user who started it (ADR 0007 §8).
UPDATE oauth_states SET consumed_at = now()
WHERE organization_id = $1 AND state_hash = $2 AND user_id = $3 AND provider = $4
  AND consumed_at IS NULL AND expires_at > now()
RETURNING *;

-- Webhook inbox (not tenant data) ----------------------------------------------------

-- name: InsertWebhook :one
INSERT INTO webhook_inbox (id, provider, dedupe_key, payload)
VALUES ($1, $2, $3, $4)
ON CONFLICT (provider, dedupe_key) DO NOTHING
RETURNING id;

-- name: GetWebhook :one
-- Locked so a rescued duplicate job waits and then sees "processed".
SELECT * FROM webhook_inbox WHERE id = $1 FOR UPDATE;

-- name: FinishWebhook :exec
UPDATE webhook_inbox SET status = $2, last_error = $3, attempts = attempts + 1,
    processed_at = CASE WHEN $2 = 'received' THEN NULL ELSE now() END
WHERE id = $1;

-- Lead references ------------------------------------------------------------------

-- name: ExternalRef :one
SELECT lead_id FROM lead_external_refs WHERE organization_id = $1 AND provider = $2 AND external_id = $3;

-- name: InsertExternalRef :execrows
INSERT INTO lead_external_refs (organization_id, provider, external_id, lead_id)
VALUES ($1, $2, $3, $4)
ON CONFLICT DO NOTHING;

-- name: WebhookPayload :one
-- Read by tenant jobs that refer to a stored webhook instead of copying it.
SELECT payload FROM webhook_inbox WHERE id = $1 AND provider = $2;
