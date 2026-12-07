-- name: InsertOutboxEvent :exec
INSERT INTO outbox_events (
    id, organization_id, event_type, event_version, aggregate_type, aggregate_id,
    aggregate_version, data, correlation_id, causation_id
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- name: GetOutboxEvent :one
SELECT * FROM outbox_events WHERE id = $1;

-- name: ClaimUnpublishedOutboxEvents :many
SELECT id, organization_id, event_type
FROM outbox_events
WHERE published_at IS NULL
ORDER BY occurred_at, id
LIMIT $1
FOR UPDATE SKIP LOCKED;

-- name: MarkOutboxEventsPublished :exec
UPDATE outbox_events SET published_at = now()
WHERE id = ANY(@ids::uuid[]) AND published_at IS NULL;

-- name: RecordProcessedEvent :execrows
INSERT INTO processed_events (consumer_name, event_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;
