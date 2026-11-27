-- +goose Up
-- Phase 2 & Phase 4 tables: partitioned events, daily aggregates, email/click tracking tokens,
-- privacy erasure requests, webhooks, and public API keys.

CREATE TABLE events (
  event_id uuid NOT NULL,
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  ts_server timestamptz NOT NULL,
  ts_client timestamptz,
  type text NOT NULL,
  user_id uuid,
  session_id uuid,
  entity_type text,
  entity_id uuid,
  ip_hash text NOT NULL DEFAULT '',
  app_version text NOT NULL DEFAULT '',
  props jsonb NOT NULL DEFAULT '{}',
  PRIMARY KEY (event_id, ts_server)
) PARTITION BY RANGE (ts_server);

CREATE TABLE events_2026_11 PARTITION OF events FOR VALUES FROM ('2026-11-01') TO ('2026-12-01');
CREATE TABLE events_2026_12 PARTITION OF events FOR VALUES FROM ('2026-12-01') TO ('2027-01-01');
CREATE TABLE events_2027_01 PARTITION OF events FOR VALUES FROM ('2027-01-01') TO ('2027-02-01');
CREATE TABLE events_2027_02 PARTITION OF events FOR VALUES FROM ('2027-02-01') TO ('2027-03-01');
CREATE TABLE events_default PARTITION OF events DEFAULT;

CREATE INDEX events_entity ON events (tenant_id, entity_type, entity_id, ts_server DESC);
CREATE INDEX events_user ON events (tenant_id, user_id, ts_server DESC);

CREATE TABLE rep_activity_daily (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  user_id uuid NOT NULL REFERENCES users(id),
  day date NOT NULL,
  active_ms bigint NOT NULL DEFAULT 0,
  idle_ms bigint NOT NULL DEFAULT 0,
  leads_touched int NOT NULL DEFAULT 0,
  calls int NOT NULL DEFAULT 0,
  emails int NOT NULL DEFAULT 0,
  tasks_done int NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, user_id, day)
);

CREATE TABLE lead_engagement_daily (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  lead_id uuid NOT NULL REFERENCES leads(id),
  day date NOT NULL,
  rep_active_ms bigint NOT NULL DEFAULT 0,
  rep_touches int NOT NULL DEFAULT 0,
  email_opens int NOT NULL DEFAULT 0,
  link_clicks int NOT NULL DEFAULT 0,
  site_visits int NOT NULL DEFAULT 0,
  replies int NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, lead_id, day)
);

CREATE TABLE tracking_tokens (
  token text PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  lead_id uuid NOT NULL REFERENCES leads(id),
  kind text NOT NULL CHECK (kind IN ('open', 'click')),
  target_url text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE privacy_requests (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  lead_id uuid REFERENCES leads(id),
  request_type text NOT NULL CHECK (request_type IN ('access', 'opt_out', 'erasure')),
  status text NOT NULL DEFAULT 'completed',
  legal_hold boolean NOT NULL DEFAULT false,
  requested_by uuid REFERENCES users(id),
  created_at timestamptz NOT NULL DEFAULT now(),
  completed_at timestamptz
);

CREATE TABLE webhooks (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  url text NOT NULL,
  secret_hash text NOT NULL,
  events jsonb NOT NULL DEFAULT '["lead.created","lead.stage_changed"]',
  is_active boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE api_keys (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  name text NOT NULL,
  key_prefix text NOT NULL,
  key_hash text NOT NULL UNIQUE,
  created_by uuid REFERENCES users(id),
  last_used_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  revoked_at timestamptz
);

-- +goose Down
DROP TABLE IF EXISTS api_keys;
DROP TABLE IF EXISTS webhooks;
DROP TABLE IF EXISTS privacy_requests;
DROP TABLE IF EXISTS tracking_tokens;
DROP TABLE IF EXISTS lead_engagement_daily;
DROP TABLE IF EXISTS rep_activity_daily;
DROP TABLE IF EXISTS events;
