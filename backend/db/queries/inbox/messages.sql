-- name: ListMessages :many
SELECT m.*, u.full_name AS sender_name
FROM messages m
LEFT JOIN memberships ms ON ms.organization_id = m.organization_id AND ms.id = m.sent_by_membership_id
LEFT JOIN users u ON u.id = ms.user_id
WHERE m.organization_id = @organization_id AND m.conversation_id = @conversation_id
  AND (sqlc.narg('before_at')::timestamptz IS NULL
       OR (m.created_at, m.id) < (sqlc.narg('before_at')::timestamptz, sqlc.narg('before_id')::uuid))
ORDER BY m.created_at DESC, m.id DESC
LIMIT @row_limit;

-- name: GetMessage :one
SELECT * FROM messages WHERE organization_id = $1 AND id = $2;

-- name: LockMessage :one
SELECT * FROM messages WHERE organization_id = $1 AND id = $2 FOR UPDATE;

-- name: InsertInboundMessage :one
-- Duplicate webhook deliveries hit the provider ID index and return no row.
INSERT INTO messages (id, organization_id, conversation_id, direction, message_type, body, status, provider_message_id,
    media, media_status, provider_timestamp, created_at)
VALUES ($1, $2, $3, 'inbound', $4, $5, 'delivered', $6, $7, $8, $9, $9)
ON CONFLICT (organization_id, provider_message_id) WHERE provider_message_id IS NOT NULL DO NOTHING
RETURNING *;

-- name: InsertOutboundMessage :one
INSERT INTO messages (id, organization_id, conversation_id, direction, message_type, body, status, sent_by_membership_id,
    client_message_id, template_name, template_language, media, media_status, reply_to_message_id)
VALUES ($1, $2, $3, 'outbound', $4, $5, 'queued', $6, $7, $8, $9, $10, $11, $12)
ON CONFLICT (organization_id, conversation_id, client_message_id) WHERE client_message_id IS NOT NULL DO NOTHING
RETURNING *;

-- name: MessageByClientID :one
SELECT * FROM messages WHERE organization_id = $1 AND conversation_id = $2 AND client_message_id = $3;

-- name: MessageByProviderID :one
SELECT * FROM messages WHERE organization_id = $1 AND provider_message_id = $2 FOR UPDATE;

-- name: SetMessageStatus :one
UPDATE messages SET status = @status,
    provider_message_id = COALESCE(sqlc.narg('provider_message_id'), provider_message_id),
    error_code = sqlc.narg('error_code'), error_detail = sqlc.narg('error_detail'),
    sent_at = CASE WHEN @status IN ('sent', 'delivered', 'read') THEN COALESCE(sent_at, @at::timestamptz) ELSE sent_at END,
    delivered_at = CASE WHEN @status IN ('delivered', 'read') THEN COALESCE(delivered_at, @at::timestamptz) ELSE delivered_at END,
    read_at = CASE WHEN @status = 'read' THEN COALESCE(read_at, @at::timestamptz) ELSE read_at END,
    failed_at = CASE WHEN @status = 'failed' THEN @at::timestamptz ELSE failed_at END,
    updated_at = now()
WHERE organization_id = @organization_id AND id = @id
RETURNING *;

-- name: SetMessageMedia :exec
UPDATE messages SET media = $3, media_status = $4, updated_at = now() WHERE organization_id = $1 AND id = $2;
