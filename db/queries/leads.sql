-- name: GetLead :one
SELECT * FROM leads WHERE id = $1 AND deleted_at IS NULL;

-- name: ListLeads :many
SELECT * FROM leads
WHERE deleted_at IS NULL
  AND (sqlc.narg('owner_id')::uuid IS NULL OR owner_id = sqlc.narg('owner_id'))
  AND (sqlc.narg('stage_id')::uuid IS NULL OR stage_id = sqlc.narg('stage_id'))
  AND (sqlc.narg('score_gt')::numeric IS NULL OR score >= sqlc.narg('score_gt'))
  AND (
    sqlc.narg('search')::text IS NULL
    OR (coalesce(first_name, '') || ' ' || coalesce(last_name, '') || ' ' || coalesce(company, '') || ' ' || coalesce(email::text, '')) ILIKE '%' || sqlc.narg('search') || '%'
  )
  AND (
    sqlc.narg('cursor_created_at')::timestamptz IS NULL
    OR (created_at, id) < (sqlc.narg('cursor_created_at')::timestamptz, sqlc.narg('cursor_id')::uuid)
  )
ORDER BY created_at DESC, id DESC
LIMIT $1;

-- name: CreateLead :one
INSERT INTO leads (
  id, tenant_id, account_id, owner_id, pipeline_id, stage_id,
  first_name, last_name, email, phone, company, source, campaign,
  status, score, score_version, score_reasons, sla_due_at, custom,
  deal_value_usd, priority, territory, job_title
) VALUES (
  $1, $2, $3, $4, $5, $6,
  $7, $8, $9, $10, $11, $12, $13,
  $14, $15, $16, $17, $18, $19,
  $20, $21, $22, $23
)
RETURNING *;

-- name: UpdateLead :one
UPDATE leads
SET first_name = COALESCE(sqlc.narg('first_name'), first_name),
    last_name = COALESCE(sqlc.narg('last_name'), last_name),
    email = COALESCE(sqlc.narg('email'), email),
    phone = COALESCE(sqlc.narg('phone'), phone),
    company = COALESCE(sqlc.narg('company'), company),
    status = COALESCE(sqlc.narg('status'), status),
    deal_value_usd = COALESCE(sqlc.narg('deal_value_usd'), deal_value_usd),
    priority = COALESCE(sqlc.narg('priority'), priority),
    territory = COALESCE(sqlc.narg('territory'), territory),
    job_title = COALESCE(sqlc.narg('job_title'), job_title),
    custom = COALESCE(sqlc.narg('custom'), custom),
    version = version + 1,
    updated_at = now()
WHERE id = $1 AND version = $2 AND deleted_at IS NULL
RETURNING *;

-- name: UpdateLeadStage :one
UPDATE leads
SET stage_id = $2,
    stage_entered_at = now(),
    version = version + 1,
    updated_at = now()
WHERE id = $1 AND version = $3 AND deleted_at IS NULL
RETURNING *;

-- name: AssignLead :one
UPDATE leads
SET owner_id = $2,
    version = version + 1,
    updated_at = now()
WHERE id = $1 AND deleted_at IS NULL
RETURNING *;

-- name: UpdateLeadScore :one
UPDATE leads
SET score = $2,
    score_version = $3,
    score_reasons = $4,
    updated_at = now()
WHERE id = $1 AND deleted_at IS NULL
RETURNING *;

-- name: SoftDeleteLead :one
UPDATE leads
SET deleted_at = now(), updated_at = now()
WHERE id = $1 AND deleted_at IS NULL
RETURNING *;

-- name: FindDuplicateLeads :many
SELECT * FROM leads
WHERE deleted_at IS NULL
  AND (
    (sqlc.arg('email')::text <> '' AND email = sqlc.arg('email')::citext)
    OR (sqlc.arg('phone')::text <> '' AND phone = sqlc.arg('phone')::text)
  )
LIMIT 10;

-- name: GetRoutingStateForUpdate :one
SELECT * FROM routing_state WHERE tenant_id = $1 FOR UPDATE;

-- name: UpsertRoutingState :exec
INSERT INTO routing_state (tenant_id, last_assigned_user_id, updated_at)
VALUES ($1, $2, now())
ON CONFLICT (tenant_id) DO UPDATE
SET last_assigned_user_id = EXCLUDED.last_assigned_user_id,
    updated_at = now();

-- name: MergeActivitiesToLead :exec
UPDATE activities SET lead_id = $2 WHERE lead_id = $1;

-- name: MergeTasksToLead :exec
UPDATE tasks SET lead_id = $2 WHERE lead_id = $1;

-- name: LookupAPIKeyByHash :one
SELECT id, tenant_id, name, revoked_at
FROM api_keys
WHERE key_hash = $1 AND revoked_at IS NULL;
