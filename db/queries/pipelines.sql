-- name: ListPipelines :many
SELECT * FROM pipelines ORDER BY is_default DESC, created_at ASC;

-- name: GetDefaultPipeline :one
SELECT * FROM pipelines WHERE is_default = true ORDER BY created_at ASC LIMIT 1;

-- name: CreatePipeline :one
INSERT INTO pipelines (id, tenant_id, name, is_default)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: ListStagesByPipeline :many
SELECT * FROM stages WHERE pipeline_id = $1 ORDER BY position ASC;

-- name: GetStageByID :one
SELECT * FROM stages WHERE id = $1;

-- name: CreateStage :one
INSERT INTO stages (id, tenant_id, pipeline_id, name, position, is_won, is_lost)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: DeleteStage :exec
DELETE FROM stages WHERE id = $1;
