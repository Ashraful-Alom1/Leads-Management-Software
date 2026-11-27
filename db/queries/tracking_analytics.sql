-- name: InsertEvents :exec
INSERT INTO events (
  event_id, tenant_id, ts_server, ts_client, type,
  user_id, session_id, entity_type, entity_id, ip_hash, app_version, props
)
SELECT
  unnest($1::uuid[]),
  unnest($2::uuid[]),
  unnest($3::timestamptz[]),
  unnest($4::timestamptz[]),
  unnest($5::text[]),
  unnest($6::uuid[]),
  unnest($7::uuid[]),
  unnest($8::text[]),
  unnest($9::uuid[]),
  unnest($10::text[]),
  unnest($11::text[]),
  unnest($12::jsonb[])
ON CONFLICT DO NOTHING;

-- name: UpsertRepActivityDaily :exec
INSERT INTO rep_activity_daily (
  tenant_id, user_id, day, active_ms, idle_ms, leads_touched, calls, emails, tasks_done
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (tenant_id, user_id, day) DO UPDATE SET
  active_ms = rep_activity_daily.active_ms + EXCLUDED.active_ms,
  idle_ms = rep_activity_daily.idle_ms + EXCLUDED.idle_ms,
  leads_touched = rep_activity_daily.leads_touched + EXCLUDED.leads_touched,
  calls = rep_activity_daily.calls + EXCLUDED.calls,
  emails = rep_activity_daily.emails + EXCLUDED.emails,
  tasks_done = rep_activity_daily.tasks_done + EXCLUDED.tasks_done;

-- name: UpsertLeadEngagementDaily :exec
INSERT INTO lead_engagement_daily (
  tenant_id, lead_id, day, rep_active_ms, rep_touches, email_opens, link_clicks, site_visits, replies
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (tenant_id, lead_id, day) DO UPDATE SET
  rep_active_ms = lead_engagement_daily.rep_active_ms + EXCLUDED.rep_active_ms,
  rep_touches = lead_engagement_daily.rep_touches + EXCLUDED.rep_touches,
  email_opens = lead_engagement_daily.email_opens + EXCLUDED.email_opens,
  link_clicks = lead_engagement_daily.link_clicks + EXCLUDED.link_clicks,
  site_visits = lead_engagement_daily.site_visits + EXCLUDED.site_visits,
  replies = lead_engagement_daily.replies + EXCLUDED.replies;

-- name: GetLeadEngagement :many
SELECT * FROM lead_engagement_daily
WHERE lead_id = $1
ORDER BY day DESC
LIMIT 30;

-- name: GetRepActivityDaily :many
SELECT * FROM rep_activity_daily
WHERE user_id = $1
ORDER BY day DESC
LIMIT 30;

-- name: ListMyRecentEvents :many
SELECT event_id, ts_server, type, entity_type, entity_id, props
FROM events
WHERE user_id = $1
ORDER BY ts_server DESC
LIMIT 50;

-- name: GetFunnelCounts :many
SELECT s.id AS stage_id, s.name AS stage_name, s.position, s.is_won, s.is_lost,
       count(l.id)::bigint AS lead_count
FROM stages s
LEFT JOIN leads l ON l.stage_id = s.id AND l.deleted_at IS NULL
GROUP BY s.id, s.name, s.position, s.is_won, s.is_lost
ORDER BY s.position ASC;

-- name: GetSpeedToLeadRows :many
SELECT id, created_at, first_response_at, sla_due_at, stage_entered_at
FROM leads
WHERE deleted_at IS NULL
ORDER BY created_at DESC
LIMIT 500;

-- name: CreateTrackingToken :one
INSERT INTO tracking_tokens (token, tenant_id, lead_id, kind, target_url)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetTrackingToken :one
SELECT * FROM tracking_tokens WHERE token = $1;

-- name: CreatePrivacyRequest :one
INSERT INTO privacy_requests (id, tenant_id, lead_id, request_type, status, legal_hold, requested_by, completed_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: AnonymizeLeadForErasure :exec
UPDATE leads
SET first_name = 'Erased',
    last_name = 'Contact',
    email = 'erased-' || id::text || '@redacted.invalid',
    phone = '',
    company = '',
    custom = '{}',
    deleted_at = COALESCE(deleted_at, now()),
    updated_at = now()
WHERE id = $1;

-- name: DeleteEventsForLead :exec
DELETE FROM events WHERE entity_type = 'lead' AND entity_id = $1;

-- name: DeleteLeadEngagement :exec
DELETE FROM lead_engagement_daily WHERE lead_id = $1;

-- name: PseudonymizeAIDecisionsForLead :exec
UPDATE ai_decisions
SET state = jsonb_set(state, '{erased}', 'true'::jsonb)
WHERE lead_id = $1;

-- name: CreateWebhook :one
INSERT INTO webhooks (id, tenant_id, url, secret_hash, events)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: ListWebhooks :many
SELECT * FROM webhooks ORDER BY created_at DESC;

-- name: CreateAPIKey :one
INSERT INTO api_keys (id, tenant_id, name, key_prefix, key_hash, created_by)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ListAPIKeys :many
SELECT id, tenant_id, name, key_prefix, created_by, last_used_at, created_at, revoked_at
FROM api_keys
ORDER BY created_at DESC;

-- name: InsertAIOutcome :one
INSERT INTO ai_outcomes (id, decision_id, tenant_id, reward_type, reward_value)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: ListPendingRewardDecisions :many
SELECT d.decision_id, d.tenant_id, d.lead_id, d.shown_at, d.response
FROM ai_decisions d
LEFT JOIN ai_outcomes o ON o.decision_id = d.decision_id
WHERE o.id IS NULL AND d.lead_id IS NOT NULL AND d.shown_at > now() - interval '7 days'
LIMIT 100;

-- name: UpsertConsent :one
INSERT INTO consents (id, tenant_id, subject_type, subject_id, purpose, status, source)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: ListStuckLeads :many
SELECT id, first_name, last_name, company, email, owner_id, stage_id, stage_entered_at, created_at
FROM leads
WHERE deleted_at IS NULL AND first_response_at IS NULL
ORDER BY created_at ASC
LIMIT 25;

-- name: ListRepActivitySummary :many
SELECT u.id AS user_id, u.full_name, u.email, u.role,
       COALESCE(sum(r.active_ms), 0)::bigint AS active_ms,
       COALESCE(sum(r.idle_ms), 0)::bigint AS idle_ms,
       COALESCE(sum(r.leads_touched), 0)::bigint AS leads_touched,
       COALESCE(sum(r.calls), 0)::bigint AS calls,
       COALESCE(sum(r.emails), 0)::bigint AS emails,
       COALESCE(sum(r.tasks_done), 0)::bigint AS tasks_done
FROM users u
LEFT JOIN rep_activity_daily r ON r.user_id = u.id AND r.day >= current_date - 7
WHERE u.is_active = true
GROUP BY u.id, u.full_name, u.email, u.role
ORDER BY u.created_at ASC;

-- name: CreateNotification :one
INSERT INTO notifications (id, tenant_id, user_id, title, body, entity_type, entity_id)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: ListNotifications :many
SELECT * FROM notifications
WHERE user_id = $1
ORDER BY created_at DESC
LIMIT 30;

-- name: MarkNotificationRead :exec
UPDATE notifications SET read_at = COALESCE(read_at, now()) WHERE id = $1;

-- name: DeleteWebhook :exec
DELETE FROM webhooks WHERE id = $1;

-- name: RevokeAPIKey :exec
UPDATE api_keys SET revoked_at = COALESCE(revoked_at, now()) WHERE id = $1;
