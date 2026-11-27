-- name: GetTenantByID :one
SELECT * FROM tenants WHERE id = $1;

-- name: CreateTenant :one
INSERT INTO tenants (id, name, plan, region, settings)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetUserByFirebaseUID :one
SELECT * FROM users WHERE firebase_uid = $1;

-- name: BindInvitedUser :one
UPDATE users
SET firebase_uid = $2,
    last_seen_at = now()
WHERE firebase_uid = 'invited:' || lower($1) AND is_active = true
RETURNING *;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = $1;

-- name: ListUsers :many
SELECT * FROM users ORDER BY created_at ASC;

-- name: ListActiveRepsForRouting :many
SELECT * FROM users
WHERE is_active = true AND role IN ('rep', 'manager')
ORDER BY created_at ASC, id ASC;

-- name: CreateUser :one
INSERT INTO users (id, tenant_id, firebase_uid, email, full_name, role, is_active)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: UpdateUserProfile :one
UPDATE users
SET full_name = $2, last_seen_at = now()
WHERE id = $1
RETURNING *;

-- name: AcknowledgeTracking :one
UPDATE users
SET tracking_acknowledged_at = COALESCE(tracking_acknowledged_at, now()),
    last_seen_at = now()
WHERE id = $1
RETURNING *;

-- name: TouchUserLastSeen :exec
UPDATE users SET last_seen_at = now() WHERE id = $1;

-- name: ListUserTeamIDs :many
SELECT team_id FROM team_members WHERE user_id = $1;

-- name: ListTeamMemberIDs :many
SELECT DISTINCT tm2.user_id
FROM team_members tm1
JOIN team_members tm2 ON tm1.team_id = tm2.team_id
WHERE tm1.user_id = $1;

-- name: UpdateUserAdmin :one
UPDATE users
SET role = $2,
    is_active = $3
WHERE id = $1
RETURNING *;

-- name: UpdateTenantSettings :one
UPDATE tenants
SET settings = $2
WHERE id = $1
RETURNING *;

-- name: ListTeams :many
SELECT * FROM teams ORDER BY created_at ASC;

-- name: CreateTeam :one
INSERT INTO teams (id, tenant_id, name, manager_id)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: AddTeamMember :exec
INSERT INTO team_members (tenant_id, team_id, user_id)
VALUES ($1, $2, $3)
ON CONFLICT (team_id, user_id) DO NOTHING;

-- name: ListAllTeamMembers :many
SELECT * FROM team_members;
