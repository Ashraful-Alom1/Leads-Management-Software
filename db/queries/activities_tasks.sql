-- name: CreateActivity :one
INSERT INTO activities (
  id, tenant_id, lead_id, user_id, type, direction,
  subject, body, duration_sec, outcome, occurred_at, metadata
) VALUES (
  $1, $2, $3, $4, $5, $6,
  $7, $8, $9, $10, $11, $12
)
RETURNING *;

-- name: ListActivitiesByLead :many
SELECT * FROM activities
WHERE lead_id = $1
ORDER BY occurred_at DESC
LIMIT $2;

-- name: MarkLeadFirstResponse :exec
UPDATE leads
SET first_response_at = COALESCE(first_response_at, now()),
    updated_at = now()
WHERE id = $1 AND deleted_at IS NULL;

-- name: CreateTask :one
INSERT INTO tasks (
  id, tenant_id, lead_id, assignee_id, title, due_at, created_by
) VALUES (
  $1, $2, $3, $4, $5, $6, $7
)
RETURNING *;

-- name: ListTasks :many
SELECT * FROM tasks
WHERE (sqlc.narg('assignee_id')::uuid IS NULL OR assignee_id = sqlc.narg('assignee_id'))
  AND (sqlc.narg('lead_id')::uuid IS NULL OR lead_id = sqlc.narg('lead_id'))
  AND (sqlc.narg('only_open')::boolean IS NULL OR (sqlc.narg('only_open')::boolean = false) OR completed_at IS NULL)
ORDER BY due_at ASC NULLS LAST, created_at DESC
LIMIT $1;

-- name: CompleteTask :one
UPDATE tasks
SET completed_at = COALESCE(completed_at, now())
WHERE id = $1
RETURNING *;

-- name: ListInboxMessages :many
SELECT a.id, a.lead_id, a.user_id, a.type, a.direction, a.subject, a.body, a.outcome, a.occurred_at,
       l.first_name, l.last_name, l.email AS lead_email, l.phone AS lead_phone, l.company
FROM activities a
JOIN leads l ON l.id = a.lead_id
WHERE l.deleted_at IS NULL AND a.type IN ('email', 'whatsapp')
ORDER BY a.occurred_at DESC
LIMIT $1;
