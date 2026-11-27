-- name: ListAccounts :many
SELECT a.*,
       COALESCE(count(l.id), 0)::bigint AS lead_count,
       COALESCE(sum(l.deal_value_usd), 0)::bigint AS pipeline_value_usd,
       COALESCE(avg(l.score), 0)::double precision AS avg_lead_score
FROM accounts a
LEFT JOIN leads l ON l.account_id = a.id AND l.deleted_at IS NULL
GROUP BY a.id
ORDER BY pipeline_value_usd DESC, a.arr_usd DESC, a.name ASC;

-- name: GetAccount :one
SELECT * FROM accounts WHERE id = $1;

-- name: FindAccountByNameOrDomain :one
SELECT * FROM accounts
WHERE lower(name) = lower($1)
   OR ($2 <> '' AND lower(domain) = lower($2))
LIMIT 1;

-- name: CreateAccount :one
INSERT INTO accounts (id, tenant_id, name, domain, industry, size_band, arr_usd, tier, territory, owner_id, health_score, notes)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING *;

-- name: UpdateAccount :one
UPDATE accounts
SET name = COALESCE(sqlc.narg('name'), name),
    domain = COALESCE(sqlc.narg('domain'), domain),
    industry = COALESCE(sqlc.narg('industry'), industry),
    size_band = COALESCE(sqlc.narg('size_band'), size_band),
    arr_usd = COALESCE(sqlc.narg('arr_usd'), arr_usd),
    tier = COALESCE(sqlc.narg('tier'), tier),
    territory = COALESCE(sqlc.narg('territory'), territory),
    owner_id = COALESCE(sqlc.narg('owner_id'), owner_id),
    health_score = COALESCE(sqlc.narg('health_score'), health_score),
    notes = COALESCE(sqlc.narg('notes'), notes)
WHERE id = $1
RETURNING *;

-- name: ListAccountLeads :many
SELECT * FROM leads
WHERE account_id = $1 AND deleted_at IS NULL
ORDER BY deal_value_usd DESC, score DESC NULLS LAST, created_at DESC;
