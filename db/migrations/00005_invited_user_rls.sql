-- +goose Up
DROP POLICY IF EXISTS tenant_isolation ON users;
CREATE POLICY tenant_isolation ON users
  USING (
    tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
    OR firebase_uid = NULLIF(current_setting('app.firebase_uid', true), '')
    OR firebase_uid = NULLIF(current_setting('app.invited_key', true), '')
  )
  WITH CHECK (
    tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
    OR firebase_uid = NULLIF(current_setting('app.firebase_uid', true), '')
  );

-- +goose Down
DROP POLICY IF EXISTS tenant_isolation ON users;
CREATE POLICY tenant_isolation ON users
  USING (
    tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
    OR firebase_uid = NULLIF(current_setting('app.firebase_uid', true), '')
  )
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
