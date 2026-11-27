-- name: InsertAuditLog :exec
INSERT INTO audit_logs (id, tenant_id, actor_id, action, entity_type, entity_id, ip_hash, details)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: ListAuditLogs :many
SELECT * FROM audit_logs
ORDER BY at DESC
LIMIT $1;

-- name: GetIdempotencyKey :one
SELECT * FROM idempotency_keys
WHERE key = $1 AND created_at > now() - interval '24 hours';

-- name: InsertIdempotencyKey :exec
INSERT INTO idempotency_keys (tenant_id, key, response)
VALUES ($1, $2, $3)
ON CONFLICT (tenant_id, key) DO NOTHING;

-- name: InsertAIDecision :one
INSERT INTO ai_decisions (
  decision_id, tenant_id, lead_id, user_id, decision_type,
  state, candidate_actions, action, propensity, policy_version, model_version
) VALUES (
  $1, $2, $3, $4, $5,
  $6, $7, $8, $9, $10, $11
)
RETURNING *;

-- name: UpdateAIDecisionResponse :one
UPDATE ai_decisions
SET response = $2,
    responded_at = now()
WHERE decision_id = $1
RETURNING *;

-- name: ListAIDecisionsByLead :many
SELECT * FROM ai_decisions
WHERE lead_id = $1
ORDER BY shown_at DESC
LIMIT 20;
