-- +goose Up
ALTER TABLE accounts
  ADD COLUMN IF NOT EXISTS arr_usd bigint NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS tier text NOT NULL DEFAULT 'enterprise',
  ADD COLUMN IF NOT EXISTS territory text NOT NULL DEFAULT 'global',
  ADD COLUMN IF NOT EXISTS owner_id uuid REFERENCES users(id),
  ADD COLUMN IF NOT EXISTS health_score int NOT NULL DEFAULT 80,
  ADD COLUMN IF NOT EXISTS notes text NOT NULL DEFAULT '';

ALTER TABLE leads
  ADD COLUMN IF NOT EXISTS deal_value_usd bigint NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS priority text NOT NULL DEFAULT 'medium' CHECK (priority IN ('critical', 'high', 'medium', 'low')),
  ADD COLUMN IF NOT EXISTS territory text NOT NULL DEFAULT 'global',
  ADD COLUMN IF NOT EXISTS job_title text NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS leads_account_idx ON leads (tenant_id, account_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS leads_priority_idx ON leads (tenant_id, priority, deal_value_usd DESC) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS agent_runs (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  triggered_by uuid REFERENCES users(id),
  playbook text NOT NULL,
  prompt text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'completed',
  summary text NOT NULL DEFAULT '',
  actions_taken jsonb NOT NULL DEFAULT '[]',
  findings jsonb NOT NULL DEFAULT '[]',
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS agent_runs_tenant_at ON agent_runs (tenant_id, created_at DESC);

ALTER TABLE agent_runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE agent_runs FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON agent_runs;
CREATE POLICY tenant_isolation ON agent_runs
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

CREATE TABLE IF NOT EXISTS routing_rules (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  name text NOT NULL,
  condition_field text NOT NULL,
  condition_op text NOT NULL,
  condition_value text NOT NULL,
  target_strategy text NOT NULL DEFAULT 'round_robin',
  target_user_id uuid REFERENCES users(id),
  sla_minutes int NOT NULL DEFAULT 15,
  priority int NOT NULL DEFAULT 10,
  is_active boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS routing_rules_tenant_prio ON routing_rules (tenant_id, is_active, priority ASC);

ALTER TABLE routing_rules ENABLE ROW LEVEL SECURITY;
ALTER TABLE routing_rules FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON routing_rules;
CREATE POLICY tenant_isolation ON routing_rules
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'leadpulse_app') THEN
    GRANT SELECT, INSERT, UPDATE, DELETE ON agent_runs, routing_rules TO leadpulse_app;
  END IF;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE IF EXISTS routing_rules;
DROP TABLE IF EXISTS agent_runs;
ALTER TABLE leads
  DROP COLUMN IF EXISTS job_title,
  DROP COLUMN IF EXISTS territory,
  DROP COLUMN IF EXISTS priority,
  DROP COLUMN IF EXISTS deal_value_usd;
ALTER TABLE accounts
  DROP COLUMN IF EXISTS notes,
  DROP COLUMN IF EXISTS health_score,
  DROP COLUMN IF EXISTS owner_id,
  DROP COLUMN IF EXISTS territory,
  DROP COLUMN IF EXISTS tier,
  DROP COLUMN IF EXISTS arr_usd;
