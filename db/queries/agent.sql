-- name: CreateAgentRun :one
INSERT INTO agent_runs (id, tenant_id, triggered_by, playbook, prompt, status, summary, actions_taken, findings)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: ListAgentRuns :many
SELECT * FROM agent_runs
ORDER BY created_at DESC
LIMIT 30;

-- name: ListUnscoredLeads :many
SELECT * FROM leads
WHERE deleted_at IS NULL AND score IS NULL
ORDER BY deal_value_usd DESC, created_at DESC
LIMIT 25;

-- name: ListSLABreachedLeads :many
SELECT * FROM leads
WHERE deleted_at IS NULL
  AND first_response_at IS NULL
  AND (sla_due_at IS NULL OR sla_due_at < now() + interval '15 minutes')
ORDER BY deal_value_usd DESC, created_at ASC
LIMIT 30;

-- name: ListAllActiveLeadsMinimal :many
SELECT id, first_name, last_name, email, phone, company, owner_id, stage_id, deal_value_usd, priority, score, first_response_at, sla_due_at, created_at
FROM leads
WHERE deleted_at IS NULL
ORDER BY created_at DESC
LIMIT 500;

-- name: CountOpenLeadsPerRep :many
SELECT u.id AS user_id, u.full_name, u.email, u.role,
       count(l.id)::bigint AS open_leads,
       COALESCE(sum(l.deal_value_usd), 0)::bigint AS pipeline_usd
FROM users u
LEFT JOIN leads l ON l.owner_id = u.id AND l.deleted_at IS NULL
WHERE u.is_active = true AND u.role IN ('rep', 'manager')
GROUP BY u.id, u.full_name, u.email, u.role
ORDER BY open_leads DESC;

-- name: ListRoutingRules :many
SELECT * FROM routing_rules
ORDER BY priority ASC, created_at ASC;

-- name: CreateRoutingRule :one
INSERT INTO routing_rules (id, tenant_id, name, condition_field, condition_op, condition_value, target_strategy, target_user_id, sla_minutes, priority, is_active)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, true)
RETURNING *;

-- name: ToggleRoutingRule :one
UPDATE routing_rules SET is_active = $2 WHERE id = $1 RETURNING *;

-- name: DeleteRoutingRule :exec
DELETE FROM routing_rules WHERE id = $1;

-- name: GetTenantAIUsageSummary :one
SELECT COALESCE(sum(input_tokens), 0)::bigint AS total_input_tokens,
       COALESCE(sum(output_tokens), 0)::bigint AS total_output_tokens,
       COALESCE(sum(cost_usd), 0)::double precision AS total_cost_usd
FROM ai_usage
WHERE day >= date_trunc('month', current_date)::date;
