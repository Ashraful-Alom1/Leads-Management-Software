-- +goose Up
-- Enforce Row-Level Security on Phase 2 and Phase 4 tenant tables.

ALTER TABLE events ENABLE ROW LEVEL SECURITY;
ALTER TABLE events FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON events
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE rep_activity_daily ENABLE ROW LEVEL SECURITY;
ALTER TABLE rep_activity_daily FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON rep_activity_daily
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE lead_engagement_daily ENABLE ROW LEVEL SECURITY;
ALTER TABLE lead_engagement_daily FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON lead_engagement_daily
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE tracking_tokens ENABLE ROW LEVEL SECURITY;
ALTER TABLE tracking_tokens FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON tracking_tokens
  USING (
    tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
    OR token = NULLIF(current_setting('app.tracking_token', true), '')
  )
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE privacy_requests ENABLE ROW LEVEL SECURITY;
ALTER TABLE privacy_requests FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON privacy_requests
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE webhooks ENABLE ROW LEVEL SECURITY;
ALTER TABLE webhooks FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON webhooks
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE api_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE api_keys FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON api_keys
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'leadpulse_app') THEN
    GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO leadpulse_app;
  END IF;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP POLICY IF EXISTS tenant_isolation ON api_keys;
DROP POLICY IF EXISTS tenant_isolation ON webhooks;
DROP POLICY IF EXISTS tenant_isolation ON privacy_requests;
DROP POLICY IF EXISTS tenant_isolation ON tracking_tokens;
DROP POLICY IF EXISTS tenant_isolation ON lead_engagement_daily;
DROP POLICY IF EXISTS tenant_isolation ON rep_activity_daily;
DROP POLICY IF EXISTS tenant_isolation ON events;
