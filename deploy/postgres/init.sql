-- Create non-superuser app role without BYPASSRLS for runtime queries.
-- The migration role (leadpulse_owner) owns tables and runs goose migrations.
DO $$
BEGIN
  IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'leadpulse_app') THEN
    CREATE ROLE leadpulse_app LOGIN PASSWORD 'leadpulse_app_dev' NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
  END IF;
END
$$;

GRANT CONNECT ON DATABASE leadpulse TO leadpulse_app;
GRANT USAGE ON SCHEMA public TO leadpulse_app;
ALTER DEFAULT PRIVILEGES FOR ROLE leadpulse_owner IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO leadpulse_app;
ALTER DEFAULT PRIVILEGES FOR ROLE leadpulse_owner IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO leadpulse_app;
