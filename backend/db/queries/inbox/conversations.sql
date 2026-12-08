-- name: ListConversations :many
SELECT c.id, c.channel, c.number_id, c.contact_id, c.lead_id, c.status, c.snoozed_until, c.assigned_membership_id,
       c.last_message_at, c.last_message_preview, c.last_message_direction, c.last_inbound_at, c.unread_count, c.version,
       c.external_address, ct.display_name AS contact_name, u.full_name AS assignee_name, n.display_phone_number
FROM conversations c
JOIN contacts ct ON ct.organization_id = c.organization_id AND ct.id = c.contact_id
JOIN whatsapp_numbers n ON n.organization_id = c.organization_id AND n.id = c.number_id
LEFT JOIN memberships m ON m.organization_id = c.organization_id AND m.id = c.assigned_membership_id
LEFT JOIN users u ON u.id = m.user_id
WHERE c.organization_id = @organization_id
  AND (@all_visible::boolean OR c.assigned_membership_id = ANY(@member_ids::uuid[]) OR c.assigned_team_id = ANY(@team_ids::uuid[])
       OR (@include_unassigned::boolean AND c.assigned_membership_id IS NULL AND c.assigned_team_id IS NULL))
  AND (sqlc.narg('status')::text IS NULL OR c.status = sqlc.narg('status')::text)
  -- "open" in the inbox means anything not resolved or snoozed.
  AND (NOT @active_only::boolean OR c.status IN ('open', 'pending_customer', 'pending_internal'))
  AND (sqlc.narg('assignee')::uuid IS NULL OR c.assigned_membership_id = sqlc.narg('assignee')::uuid)
  AND (NOT @unassigned::boolean OR c.assigned_membership_id IS NULL)
  AND (NOT @unread::boolean OR c.unread_count > 0)
  AND (sqlc.narg('contact_id')::uuid IS NULL OR c.contact_id = sqlc.narg('contact_id')::uuid)
  AND (sqlc.narg('q')::text IS NULL OR ct.display_name ILIKE '%' || sqlc.narg('q')::text || '%' OR (c.external_address LIKE '%' || sqlc.narg('q')::text || '%' AND c.external_address NOT LIKE 'erased:%'))
  AND (sqlc.narg('after_at')::timestamptz IS NULL
       OR (c.last_message_at, c.id) < (sqlc.narg('after_at')::timestamptz, sqlc.narg('after_id')::uuid))
ORDER BY c.last_message_at DESC, c.id DESC
LIMIT @row_limit;

-- name: GetConversation :one
SELECT c.*, ct.display_name AS contact_name, u.full_name AS assignee_name, n.display_phone_number, n.phone_number_id, n.integration_id
FROM conversations c
JOIN contacts ct ON ct.organization_id = c.organization_id AND ct.id = c.contact_id
JOIN whatsapp_numbers n ON n.organization_id = c.organization_id AND n.id = c.number_id
LEFT JOIN memberships m ON m.organization_id = c.organization_id AND m.id = c.assigned_membership_id
LEFT JOIN users u ON u.id = m.user_id
WHERE c.organization_id = $1 AND c.id = $2;

-- name: LockConversation :one
SELECT * FROM conversations WHERE organization_id = $1 AND id = $2 FOR UPDATE;

-- name: ConversationByAddress :one
SELECT * FROM conversations WHERE organization_id = $1 AND number_id = $2 AND external_address = $3 FOR UPDATE;

-- name: InsertConversation :one
INSERT INTO conversations (id, organization_id, channel, number_id, contact_id, external_address, lead_id,
    assigned_membership_id, assigned_team_id, last_message_at)
VALUES ($1, $2, 'whatsapp', $3, $4, $5, $6, $7, $8, now())
ON CONFLICT (organization_id, number_id, external_address) DO NOTHING
RETURNING *;

-- name: RecordInbound :one
-- A customer message: reopens the thread, restarts the service window.
-- A late, older message doesn't replace the preview of a newer one.
UPDATE conversations SET status = 'open', snoozed_until = NULL, last_message_at = GREATEST(last_message_at, @at::timestamptz),
    last_message_preview = CASE WHEN last_message_direction IS NULL OR @at::timestamptz >= last_message_at THEN @preview ELSE last_message_preview END,
    last_message_direction = CASE WHEN last_message_direction IS NULL OR @at::timestamptz >= last_message_at THEN 'inbound' ELSE last_message_direction END,
    last_inbound_at = GREATEST(last_inbound_at, @at::timestamptz),
    unread_count = unread_count + 1, version = version + 1, updated_at = now()
WHERE organization_id = @organization_id AND id = @id
RETURNING *;

-- name: RecordOutbound :one
UPDATE conversations SET last_message_at = now(), last_message_preview = @preview, last_message_direction = 'outbound',
    unread_count = 0, status = CASE WHEN status IN ('open', 'pending_internal') THEN 'pending_customer' ELSE status END,
    version = version + 1, updated_at = now()
WHERE organization_id = @organization_id AND id = @id
RETURNING *;

-- name: SetConversationLead :exec
UPDATE conversations SET lead_id = $3 WHERE organization_id = $1 AND id = $2;

-- name: AssignConversation :one
UPDATE conversations SET assigned_membership_id = sqlc.narg('membership_id'), assigned_team_id = sqlc.narg('team_id'),
    version = version + 1, updated_at = now()
WHERE organization_id = @organization_id AND id = @id
RETURNING *;

-- name: SetConversationStatus :one
UPDATE conversations SET status = @status, snoozed_until = sqlc.narg('snoozed_until'), version = version + 1, updated_at = now()
WHERE organization_id = @organization_id AND id = @id
RETURNING *;

-- name: MarkConversationRead :one
UPDATE conversations SET unread_count = 0, version = version + 1, updated_at = now()
WHERE organization_id = $1 AND id = $2 AND unread_count > 0
RETURNING *;

-- name: UnreadCounts :one
SELECT count(*) FILTER (WHERE c.unread_count > 0 AND c.assigned_membership_id = @membership_id::uuid)::int AS mine,
       count(*) FILTER (WHERE c.unread_count > 0 AND c.assigned_membership_id IS NULL AND c.assigned_team_id IS NULL)::int AS unassigned
FROM conversations c
WHERE c.organization_id = @organization_id AND c.status IN ('open', 'pending_customer', 'pending_internal');

-- name: OpenLeadForContact :one
SELECT id, owner_membership_id, owner_team_id, first_response_at FROM leads
WHERE organization_id = $1 AND contact_id = $2 AND deleted_at IS NULL
  AND status IN ('new', 'assigned', 'contacted', 'qualifying', 'qualified')
ORDER BY created_at DESC LIMIT 1;

-- name: ContactAddress :one
-- The number to message a contact on: a WhatsApp identity first, else a phone.
SELECT normalized_value FROM contact_identities
WHERE organization_id = $1 AND contact_id = $2 AND identity_type IN ('whatsapp', 'phone')
ORDER BY (identity_type = 'whatsapp') DESC, is_primary DESC, created_at
LIMIT 1;

-- name: EraseConversations :exec
UPDATE conversations SET external_address = 'erased:' || id::text, last_message_preview = '[erased]',
    version = version + 1, updated_at = now()
WHERE organization_id = @organization_id AND id = ANY(@ids::uuid[]);

-- name: EraseConversationNotifications :exec
-- Notifications quote the customer's number and message.
UPDATE notifications SET title = 'WhatsApp conversation', body = '[erased]'
WHERE organization_id = @organization_id AND entity_type = 'conversation' AND entity_id = ANY(@ids::uuid[]);

-- name: LockContactConversations :many
-- Erasure locks the contact's conversations first, so no inbound message
-- or download lands between collecting and scrubbing. It includes contacts
-- merged into this one before merges moved conversations.
SELECT c.id FROM conversations c
WHERE c.organization_id = @organization_id
  AND (c.contact_id = @contact_id OR c.contact_id IN (
      SELECT h.merged_contact_id FROM contact_merge_history h
      WHERE h.organization_id = @organization_id AND h.surviving_contact_id = @contact_id))
ORDER BY c.id FOR UPDATE;
