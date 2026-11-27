# Database (PostgreSQL 16 + pgvector), Go Tooling

## 1. How Go talks to the database
```mermaid
flowchart LR
  M["db/migrations/*.sql - goose"] -->|"goose up"| PG[("PostgreSQL")]
  Q["db/queries/*.sql - hand-written SQL"] -->|"sqlc generate"| GO["Typed Go code in internal/*/db"]
  GO -->|"pgx v5 pool"| PG
  PG --> RLS["Row-Level Security by app.tenant_id"]
```
- **goose** applies SQL migrations (`db/migrations/00001_init.sql` with `-- +goose Up` / `-- +goose Down`).
- **sqlc** reads your SQL queries and generates type-safe Go functions, so no ORM and no runtime SQL building.
- **pgx** is the driver (`pgxpool`), also used for `COPY` and batches.
- Never run migrations against prod from a laptop; CI job only, with expand/contract changes.

Example sqlc config:
```yaml
version: "2"
sql:
  - engine: "postgresql"
    queries: "db/queries"
    schema: "db/migrations"
    gen:
      go:
        package: "db"
        out: "internal/platform/db"
        sql_package: "pgx/v5"
        emit_json_tags: true
```
Example query file (`db/queries/leads.sql`):
```sql
-- name: GetLead :one
SELECT * FROM leads WHERE id = $1 AND deleted_at IS NULL;

-- name: UpdateLeadStage :one
UPDATE leads SET stage_id = $2, stage_entered_at = now(), version = version + 1, updated_at = now()
WHERE id = $1 AND version = $3
RETURNING *;
```
(RLS adds the tenant filter automatically; the `version` check implements optimistic locking.)

## 2. Entity Relationship Diagram
```mermaid
erDiagram
  TENANT ||--o{ USER : has
  TENANT ||--o{ TEAM : has
  TENANT ||--o{ PIPELINE : has
  TEAM ||--o{ TEAM_MEMBER : includes
  USER ||--o{ TEAM_MEMBER : joins
  PIPELINE ||--o{ STAGE : contains
  ACCOUNT ||--o{ LEAD : groups
  USER ||--o{ LEAD : owns
  STAGE ||--o{ LEAD : current
  LEAD ||--o{ ACTIVITY : has
  LEAD ||--o{ TASK : has
  LEAD ||--o{ EVENT : tracked_by
  USER ||--o{ EVENT : performs
  LEAD ||--o{ AI_DECISION : receives
  AI_DECISION ||--o{ AI_OUTCOME : yields
  LEAD ||--o{ CONSENT : covers
  USER ||--o{ AUDIT_LOG : acts

  TENANT {
    uuid id PK
    string name
    string region
  }
  USER {
    uuid id PK
    uuid tenant_id FK
    string firebase_uid
    string email
    string role
  }
  LEAD {
    uuid id PK
    uuid tenant_id FK
    uuid owner_id FK
    uuid stage_id FK
    string email
    numeric score
    int version
  }
  ACTIVITY {
    uuid id PK
    uuid lead_id FK
    string type
    int duration_sec
  }
  EVENT {
    uuid event_id PK
    uuid tenant_id
    timestamptz ts_server
    string type
    jsonb props
  }
  AI_DECISION {
    uuid decision_id PK
    uuid lead_id FK
    jsonb state
    string action
    numeric propensity
  }
  AI_OUTCOME {
    uuid id PK
    uuid decision_id FK
    string reward_type
    numeric reward_value
  }
```

## 3. Conventions
UUIDv7 primary keys; `tenant_id` on every tenant-owned table; `created_at`, `updated_at`, `deleted_at`; `version` for optimistic locking; `timestamptz` in UTC; money as integer minor units.

## 4. Core DDL
```sql
-- +goose Up
CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE EXTENSION IF NOT EXISTS vector;
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS citext;

CREATE TABLE tenants (
  id uuid PRIMARY KEY, name text NOT NULL, plan text, region text,
  settings jsonb NOT NULL DEFAULT '{}', created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE users (
  id uuid PRIMARY KEY, tenant_id uuid NOT NULL REFERENCES tenants,
  firebase_uid text UNIQUE NOT NULL, email citext NOT NULL, full_name text,
  role text NOT NULL CHECK (role IN ('rep','manager','admin','exec')),
  is_active boolean NOT NULL DEFAULT true, last_seen_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(), UNIQUE (tenant_id, email)
);

CREATE TABLE teams (id uuid PRIMARY KEY, tenant_id uuid NOT NULL REFERENCES tenants, name text NOT NULL, manager_id uuid REFERENCES users);
CREATE TABLE team_members (team_id uuid REFERENCES teams, user_id uuid REFERENCES users, PRIMARY KEY (team_id, user_id));

CREATE TABLE pipelines (id uuid PRIMARY KEY, tenant_id uuid NOT NULL REFERENCES tenants, name text NOT NULL);
CREATE TABLE stages (
  id uuid PRIMARY KEY, tenant_id uuid NOT NULL, pipeline_id uuid NOT NULL REFERENCES pipelines,
  name text NOT NULL, position int NOT NULL, is_won boolean DEFAULT false, is_lost boolean DEFAULT false
);

CREATE TABLE accounts (id uuid PRIMARY KEY, tenant_id uuid NOT NULL, name text, domain text, industry text, size_band text);

CREATE TABLE leads (
  id uuid PRIMARY KEY, tenant_id uuid NOT NULL REFERENCES tenants,
  account_id uuid REFERENCES accounts, owner_id uuid REFERENCES users,
  pipeline_id uuid REFERENCES pipelines, stage_id uuid REFERENCES stages,
  first_name text, last_name text, email citext, phone text, company text,
  source text, campaign text, status text,
  score numeric(4,3), score_version text,
  stage_entered_at timestamptz, first_response_at timestamptz,
  custom jsonb NOT NULL DEFAULT '{}', embedding vector(1024),
  version int NOT NULL DEFAULT 1,
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(), deleted_at timestamptz
);
CREATE INDEX leads_owner_stage ON leads (tenant_id, owner_id, stage_id) WHERE deleted_at IS NULL;
CREATE INDEX leads_email ON leads (tenant_id, email);
CREATE INDEX leads_name_trgm ON leads USING gin ((coalesce(first_name,'') || ' ' || coalesce(last_name,'')) gin_trgm_ops);
CREATE INDEX leads_embedding ON leads USING hnsw (embedding vector_cosine_ops);

CREATE TABLE activities (
  id uuid PRIMARY KEY, tenant_id uuid NOT NULL, lead_id uuid NOT NULL REFERENCES leads,
  user_id uuid REFERENCES users, type text NOT NULL, direction text,
  subject text, body text, duration_sec int, outcome text,
  occurred_at timestamptz NOT NULL, metadata jsonb NOT NULL DEFAULT '{}'
);
CREATE INDEX activities_lead_time ON activities (tenant_id, lead_id, occurred_at DESC);

CREATE TABLE tasks (
  id uuid PRIMARY KEY, tenant_id uuid NOT NULL, lead_id uuid REFERENCES leads,
  assignee_id uuid REFERENCES users, title text NOT NULL,
  due_at timestamptz, completed_at timestamptz, created_by uuid REFERENCES users
);

CREATE TABLE consents (
  id uuid PRIMARY KEY, tenant_id uuid NOT NULL, subject_type text NOT NULL, subject_id uuid NOT NULL,
  purpose text NOT NULL, status text NOT NULL, source text, recorded_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE audit_logs (
  id uuid PRIMARY KEY, tenant_id uuid NOT NULL, actor_id uuid, action text NOT NULL,
  entity_type text, entity_id uuid, ip_hash text, details jsonb, at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE idempotency_keys (
  tenant_id uuid NOT NULL, key text NOT NULL, response jsonb, created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, key)
);
```

## 5. Tracking Tables (partitioned)
```sql
CREATE TABLE events (
  event_id uuid NOT NULL, tenant_id uuid NOT NULL, ts_server timestamptz NOT NULL,
  ts_client timestamptz, type text NOT NULL, user_id uuid, session_id uuid,
  entity_type text, entity_id uuid, props jsonb NOT NULL DEFAULT '{}',
  PRIMARY KEY (event_id, ts_server)
) PARTITION BY RANGE (ts_server);
-- Create monthly partitions with pg_partman or a scheduled River job.
CREATE INDEX events_entity ON events (tenant_id, entity_type, entity_id, ts_server DESC);
CREATE INDEX events_user   ON events (tenant_id, user_id, ts_server DESC);

CREATE TABLE rep_activity_daily (
  tenant_id uuid NOT NULL, user_id uuid NOT NULL, day date NOT NULL,
  active_ms bigint NOT NULL DEFAULT 0, idle_ms bigint NOT NULL DEFAULT 0,
  leads_touched int NOT NULL DEFAULT 0, calls int NOT NULL DEFAULT 0,
  emails int NOT NULL DEFAULT 0, tasks_done int NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, user_id, day)
);

CREATE TABLE lead_engagement_daily (
  tenant_id uuid NOT NULL, lead_id uuid NOT NULL, day date NOT NULL,
  rep_active_ms bigint NOT NULL DEFAULT 0, rep_touches int NOT NULL DEFAULT 0,
  email_opens int NOT NULL DEFAULT 0, link_clicks int NOT NULL DEFAULT 0,
  site_visits int NOT NULL DEFAULT 0, replies int NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, lead_id, day)
);
```
**Active time** = sum of heartbeat intervals where `active=true`, capped at 20 s per heartbeat.

**Idempotent batch insert from Go** (a plain COPY would fail on duplicates):
```sql
-- name: InsertEvents :exec
INSERT INTO events (event_id, tenant_id, ts_server, ts_client, type, user_id, session_id, entity_type, entity_id, props)
SELECT * FROM unnest($1::uuid[], $2::uuid[], $3::timestamptz[], $4::timestamptz[], $5::text[],
                     $6::uuid[], $7::uuid[], $8::text[], $9::uuid[], $10::jsonb[])
ON CONFLICT DO NOTHING;
```

## 6. AI and RL Tables
```sql
CREATE TABLE ai_decisions (
  decision_id uuid PRIMARY KEY, tenant_id uuid NOT NULL, lead_id uuid REFERENCES leads, user_id uuid REFERENCES users,
  decision_type text NOT NULL, state jsonb NOT NULL, candidate_actions jsonb,
  action text NOT NULL, propensity numeric(6,5), policy_version text, model_version text,
  shown_at timestamptz, response text, responded_at timestamptz
);

CREATE TABLE ai_outcomes (
  id uuid PRIMARY KEY, decision_id uuid NOT NULL REFERENCES ai_decisions, tenant_id uuid NOT NULL,
  reward_type text NOT NULL, reward_value numeric, observed_at timestamptz NOT NULL
);

CREATE TABLE ai_usage (
  tenant_id uuid NOT NULL, day date NOT NULL, model text NOT NULL,
  input_tokens bigint NOT NULL DEFAULT 0, output_tokens bigint NOT NULL DEFAULT 0,
  cost_usd numeric(10,4) NOT NULL DEFAULT 0, PRIMARY KEY (tenant_id, day, model)
);
```
`state`, `action`, `propensity`, and `reward` together form the (state, action, reward) history needed for later bandit/RL training and offline evaluation.

## 7. Row-Level Security
```sql
ALTER TABLE leads ENABLE ROW LEVEL SECURITY;
ALTER TABLE leads FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON leads
  USING (tenant_id = current_setting('app.tenant_id', true)::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id', true)::uuid);
-- Repeat for EVERY table that has tenant_id.
-- App role: NOT superuser, NOT BYPASSRLS. A separate migration role owns the tables.
```
Go sets the tenant per transaction: `SELECT set_config('app.tenant_id', $1, true)`.

## 8. Retention and Lifecycle
| Data | Hot | Archive | Delete |
|---|---|---|---|
| events | 13 months | Parquet in object storage (optional) | after retention |
| aggregates | 36 months | none | after retention |
| audit_logs | 12 months | 7 years cold | after 7 years |
| ai_decisions and outcomes | keep (training data) | none | pseudonymize on erasure |

```mermaid
flowchart LR
  E["events current month"] --> P["Older monthly partitions"]
  P --> A["Archive to Parquet in object storage"]
  A --> D["Drop partition after retention"]
  E --> AG["Daily aggregates kept 36 months"]
```

## 9. Scaling Path
```mermaid
flowchart TD
  A["Step 1: good indexes, EXPLAIN ANALYZE"] --> B["Step 2: PgBouncer and read replica for dashboards"]
  B --> C["Step 3: time partitions for events and activities"]
  C --> D["Step 4: move event analytics to ClickHouse"]
  D --> E["Step 5: dedicated database for very large tenants"]
```

## 10. Operations
Daily backups plus point-in-time recovery (WAL), monthly restore drills, weekly `pg_stat_statements` review, autovacuum tuning for hot tables, migration linting in CI, connection pool sizing per binary (`pgxpool` max conns tuned so total stays under Postgres limits).
