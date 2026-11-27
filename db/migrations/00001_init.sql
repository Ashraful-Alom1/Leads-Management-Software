-- +goose Up
CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE EXTENSION IF NOT EXISTS vector;
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS citext;

CREATE TABLE tenants (
  id uuid PRIMARY KEY,
  name text NOT NULL,
  plan text NOT NULL DEFAULT 'starter',
  region text NOT NULL DEFAULT 'us-east-1',
  settings jsonb NOT NULL DEFAULT '{}',
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE users (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  firebase_uid text UNIQUE NOT NULL CHECK (firebase_uid <> ''),
  email citext NOT NULL,
  full_name text NOT NULL DEFAULT '',
  role text NOT NULL CHECK (role IN ('rep', 'manager', 'admin', 'exec')),
  is_active boolean NOT NULL DEFAULT true,
  tracking_acknowledged_at timestamptz,
  last_seen_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, email)
);
CREATE INDEX users_tenant_role ON users (tenant_id, role) WHERE is_active = true;

CREATE TABLE teams (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  name text NOT NULL,
  manager_id uuid REFERENCES users(id),
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE team_members (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  team_id uuid NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  PRIMARY KEY (team_id, user_id)
);
CREATE INDEX team_members_tenant ON team_members (tenant_id, user_id);

CREATE TABLE pipelines (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  name text NOT NULL,
  is_default boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE stages (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  pipeline_id uuid NOT NULL REFERENCES pipelines(id) ON DELETE CASCADE,
  name text NOT NULL,
  position int NOT NULL,
  is_won boolean NOT NULL DEFAULT false,
  is_lost boolean NOT NULL DEFAULT false
);
CREATE INDEX stages_pipeline_pos ON stages (tenant_id, pipeline_id, position);

CREATE TABLE accounts (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  name text NOT NULL,
  domain text NOT NULL DEFAULT '',
  industry text NOT NULL DEFAULT '',
  size_band text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE leads (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  account_id uuid REFERENCES accounts(id),
  owner_id uuid REFERENCES users(id),
  pipeline_id uuid NOT NULL REFERENCES pipelines(id),
  stage_id uuid NOT NULL REFERENCES stages(id),
  first_name text NOT NULL DEFAULT '',
  last_name text NOT NULL DEFAULT '',
  email citext NOT NULL DEFAULT '',
  phone text NOT NULL DEFAULT '',
  company text NOT NULL DEFAULT '',
  source text NOT NULL DEFAULT 'manual',
  campaign text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'open',
  score numeric(4,3),
  score_version text NOT NULL DEFAULT '',
  score_reasons jsonb NOT NULL DEFAULT '[]',
  stage_entered_at timestamptz NOT NULL DEFAULT now(),
  first_response_at timestamptz,
  sla_due_at timestamptz,
  custom jsonb NOT NULL DEFAULT '{}',
  embedding vector(1024),
  version int NOT NULL DEFAULT 1,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz
);
CREATE INDEX leads_owner_stage ON leads (tenant_id, owner_id, stage_id) WHERE deleted_at IS NULL;
CREATE INDEX leads_email ON leads (tenant_id, email) WHERE deleted_at IS NULL;
CREATE INDEX leads_phone ON leads (tenant_id, phone) WHERE deleted_at IS NULL AND phone <> '';
CREATE INDEX leads_name_trgm ON leads USING gin ((coalesce(first_name, '') || ' ' || coalesce(last_name, '')) gin_trgm_ops);
CREATE INDEX leads_embedding ON leads USING hnsw (embedding vector_cosine_ops);

CREATE TABLE activities (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  lead_id uuid NOT NULL REFERENCES leads(id),
  user_id uuid REFERENCES users(id),
  type text NOT NULL CHECK (type IN ('call', 'email', 'note', 'meeting', 'whatsapp', 'stage_change')),
  direction text NOT NULL DEFAULT 'outbound',
  subject text NOT NULL DEFAULT '',
  body text NOT NULL DEFAULT '',
  duration_sec int,
  outcome text NOT NULL DEFAULT '',
  occurred_at timestamptz NOT NULL DEFAULT now(),
  metadata jsonb NOT NULL DEFAULT '{}'
);
CREATE INDEX activities_lead_time ON activities (tenant_id, lead_id, occurred_at DESC);

CREATE TABLE tasks (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  lead_id uuid REFERENCES leads(id),
  assignee_id uuid REFERENCES users(id),
  title text NOT NULL,
  due_at timestamptz,
  completed_at timestamptz,
  created_by uuid REFERENCES users(id),
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX tasks_assignee_due ON tasks (tenant_id, assignee_id, due_at) WHERE completed_at IS NULL;

CREATE TABLE consents (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  subject_type text NOT NULL,
  subject_id uuid NOT NULL,
  purpose text NOT NULL,
  status text NOT NULL,
  source text NOT NULL DEFAULT '',
  recorded_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE audit_logs (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  actor_id uuid,
  action text NOT NULL,
  entity_type text NOT NULL DEFAULT '',
  entity_id uuid,
  ip_hash text NOT NULL DEFAULT '',
  details jsonb NOT NULL DEFAULT '{}',
  at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_logs_tenant_at ON audit_logs (tenant_id, at DESC);

CREATE TABLE idempotency_keys (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  key text NOT NULL,
  response jsonb NOT NULL DEFAULT '{}',
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, key)
);

CREATE TABLE routing_state (
  tenant_id uuid PRIMARY KEY REFERENCES tenants(id),
  last_assigned_user_id uuid REFERENCES users(id),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE ai_decisions (
  decision_id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  lead_id uuid REFERENCES leads(id),
  user_id uuid REFERENCES users(id),
  decision_type text NOT NULL,
  state jsonb NOT NULL,
  candidate_actions jsonb NOT NULL DEFAULT '[]',
  action text NOT NULL,
  propensity numeric(6,5),
  policy_version text NOT NULL DEFAULT '',
  model_version text NOT NULL DEFAULT '',
  shown_at timestamptz NOT NULL DEFAULT now(),
  response text,
  responded_at timestamptz
);

CREATE TABLE ai_outcomes (
  id uuid PRIMARY KEY,
  decision_id uuid NOT NULL REFERENCES ai_decisions(decision_id),
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  reward_type text NOT NULL,
  reward_value numeric NOT NULL DEFAULT 0,
  observed_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE ai_usage (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  day date NOT NULL,
  model text NOT NULL,
  input_tokens bigint NOT NULL DEFAULT 0,
  output_tokens bigint NOT NULL DEFAULT 0,
  cost_usd numeric(10,4) NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, day, model)
);

-- +goose Down
DROP TABLE IF EXISTS ai_usage;
DROP TABLE IF EXISTS ai_outcomes;
DROP TABLE IF EXISTS ai_decisions;
DROP TABLE IF EXISTS routing_state;
DROP TABLE IF EXISTS idempotency_keys;
DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS consents;
DROP TABLE IF EXISTS tasks;
DROP TABLE IF EXISTS activities;
DROP TABLE IF EXISTS leads;
DROP TABLE IF EXISTS accounts;
DROP TABLE IF EXISTS stages;
DROP TABLE IF EXISTS pipelines;
DROP TABLE IF EXISTS team_members;
DROP TABLE IF EXISTS teams;
DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS tenants;
