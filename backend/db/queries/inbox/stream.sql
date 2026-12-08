-- name: InsertStreamEvent :exec
INSERT INTO stream_events (organization_id, event_type, resource_type, resource_id, assigned_membership_id, assigned_team_id,
    audience_membership_id, data)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: StreamEventsAfter :many
SELECT seq, event_type, resource_type, resource_id, assigned_membership_id, assigned_team_id, audience_membership_id, data, created_at
FROM stream_events
WHERE organization_id = @organization_id AND seq > @after_seq AND created_at > now() - interval '1 hour'
ORDER BY seq
LIMIT 500;

-- name: LatestStreamSeq :one
SELECT COALESCE(max(seq), 0)::bigint FROM stream_events WHERE organization_id = $1;

-- name: PurgeStreamEvents :one
SELECT purge_stream_events($1)::bigint;

-- name: PurgeProviderData :one
SELECT purge_provider_data()::bigint;
