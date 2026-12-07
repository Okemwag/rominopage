-- name: InsertPipeline :one
INSERT INTO pipelines (id, organization_id, name, description, is_default, position, configuration)
VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING *;

-- name: GetPipeline :one
SELECT * FROM pipelines WHERE organization_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: DefaultPipeline :one
SELECT * FROM pipelines WHERE organization_id = $1 AND is_default AND deleted_at IS NULL;

-- name: ListPipelines :many
SELECT * FROM pipelines WHERE organization_id = $1 AND deleted_at IS NULL ORDER BY is_default DESC, position, name;

-- name: UpdatePipeline :one
UPDATE pipelines SET name = $3, description = $4, is_active = $5, configuration = $6, version = version + 1, updated_at = now()
WHERE organization_id = $1 AND id = $2 AND version = @expected_version AND deleted_at IS NULL RETURNING *;

-- name: ClearDefaultPipeline :exec
UPDATE pipelines SET is_default = false WHERE organization_id = $1 AND is_default;

-- name: SetDefaultPipeline :exec
UPDATE pipelines SET is_default = true, updated_at = now() WHERE organization_id = $1 AND id = $2;

-- name: DeletePipeline :exec
UPDATE pipelines SET deleted_at = now(), is_default = false, updated_at = now() WHERE organization_id = $1 AND id = $2;

-- name: CountOpenDealsInPipeline :one
SELECT count(*) FROM deals WHERE organization_id = $1 AND pipeline_id = $2 AND status = 'open' AND deleted_at IS NULL;

-- name: InsertStage :one
INSERT INTO pipeline_stages (id, organization_id, pipeline_id, name, position, probability, stage_type, color, rotting_days, required_fields)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING *;

-- name: ListStages :many
SELECT * FROM pipeline_stages WHERE organization_id = $1 AND pipeline_id = $2 AND deleted_at IS NULL ORDER BY position;

-- name: GetStage :one
SELECT * FROM pipeline_stages WHERE organization_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: UpdateStage :one
UPDATE pipeline_stages SET name = $3, probability = $4, stage_type = $5, color = $6, rotting_days = $7, required_fields = $8, updated_at = now()
WHERE organization_id = $1 AND id = $2 AND deleted_at IS NULL RETURNING *;

-- name: SetStagePosition :exec
UPDATE pipeline_stages SET position = $3, updated_at = now() WHERE organization_id = $1 AND id = $2;

-- name: DeleteStage :exec
UPDATE pipeline_stages SET deleted_at = now(), position = -1 - position WHERE organization_id = $1 AND id = $2;

-- name: CountDealsInStage :one
SELECT count(*) FROM deals WHERE organization_id = $1 AND stage_id = $2 AND deleted_at IS NULL;

-- name: GetStageForShare :one
-- Used by deal writes: blocks a concurrent stage delete until the deal is saved.
SELECT * FROM pipeline_stages WHERE organization_id = $1 AND id = $2 AND deleted_at IS NULL FOR SHARE;

-- name: LockPipeline :one
-- Serializes structural pipeline changes (stage add/edit/delete/reorder, default/active).
SELECT id FROM pipelines WHERE organization_id = $1 AND id = $2 AND deleted_at IS NULL FOR UPDATE;
