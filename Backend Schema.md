# Backend Schema (Go Services, APIs, Contracts)

This file explains how the Go backend is organized, how modules interact, and what every API and event looks like. Database DDL is in `database.md`.

## 1. Module Map
```mermaid
flowchart TB
  subgraph Edge["HTTP edge: chi router"]
    MW["Middleware: RequestID, Log, Recover, RateLimit, FirebaseAuth, LoadUser, TenantTx, RBAC"]
  end
  subgraph Core["Core modules in internal/"]
    AUTH["auth"]
    TEN["tenant, user, team"]
    LEAD["lead, contact, account"]
    PIPE["pipeline, routing"]
    ACT["activity, task"]
    TRK["tracking"]
    ANA["analytics"]
    AI["ai: gateway, scoring, drafts, decisions"]
    INT["integration"]
    AUD["audit, privacy"]
    NTF["notification"]
  end
  subgraph Platform["internal/platform"]
    DB["pgx pool + sqlc"]
    RDS["redis"]
    Q["River queue"]
    FBS["firebase admin"]
    OTEL["slog, otel, prometheus"]
  end
  MW --> AUTH
  MW --> LEAD
  MW --> ACT
  MW --> ANA
  MW --> AI
  LEAD --> PIPE
  LEAD -->|"domain events"| AI
  LEAD -->|"domain events"| NTF
  ACT --> TRK
  TRK --> ANA
  AI --> TRK
  Core --> Platform
```
**Interaction rules**
- Modules call each other only via exported service interfaces or **domain events** (`lead.created`, `lead.stage_changed`, `activity.logged`).
- A module never reads another module's tables directly.
- Domain events are enqueued as River jobs in the same transaction as the business write (no lost events).

## 2. Request Lifecycle (one API call)
```mermaid
sequenceDiagram
  participant C as Client
  participant M as Middleware chain
  participant H as Handler
  participant S as Service
  participant R as Repo (sqlc)
  participant D as PostgreSQL
  participant Q as River queue
  C->>M: PATCH /v1/leads/123
  M->>M: Verify Firebase token, load user, begin tx, set tenant
  M->>H: Principal in context
  H->>H: Validate body (validator)
  H->>S: UpdateLead(ctx, cmd)
  S->>S: RBAC and business rules
  S->>R: UpdateLead with version check
  R->>D: UPDATE ... WHERE version = $n (RLS active)
  S->>Q: Enqueue score-lead in same tx
  S->>S: Write audit entry if sensitive
  H-->>M: 200 JSON
  M->>D: COMMIT
  M-->>C: Response
```

## 3. Roles and Permissions
| Permission | Rep | Manager | Admin | Exec |
|---|---|---|---|---|
| View own leads | Yes | Yes | Yes | Yes |
| View team leads | No | Yes | Yes | Yes |
| Reassign leads | No | Yes | Yes | No |
| View rep tracking data | Own only | Team | Tenant | Aggregates only |
| Configure pipelines and routing | No | No | Yes | No |
| Export data | No | Limited | Yes | No |
Enforced twice: Go RBAC in the service layer and Postgres RLS for tenant isolation.

## 4. API Endpoints (`/v1`)
```
Auth / profile
POST  /auth/session                  Exchange Firebase token for app profile
GET   /me

Leads
GET   /leads?stage=&owner=&score_gt=&cursor=
POST  /leads                         (Idempotency-Key)
GET   /leads/{id}
PATCH /leads/{id}                    (If-Match: version)
POST  /leads/{id}/assign
POST  /leads/{id}/merge
GET   /leads/{id}/timeline
GET   /leads/{id}/engagement

Work
POST  /activities                    call | email | note | meeting
POST  /tasks            PATCH /tasks/{id}

Tracking (served by cmd/ingest)
POST  /events                        batch, returns 202

Analytics
GET   /analytics/funnel
GET   /analytics/speed-to-lead
GET   /analytics/reps/{id}/activity  scoped and audited

AI
POST  /ai/score/{leadId}
POST  /ai/summary/{leadId}
POST  /ai/draft-email                { leadId, intent, tone }
POST  /ai/suggestions/{id}/feedback  { action, rating }

Public capture
POST  /capture/forms/{key}           rate-limited, captcha
GET   /t/o/{token}.gif               email open pixel
GET   /t/c/{token}                   click redirect

Privacy and admin
GET   /privacy/my-tracking-data
POST  /privacy/leads/{id}/erase
GET   /audit
POST  /webhooks      POST /api-keys
```

## 5. Core Go Types (domain)
```go
type Principal struct { UserID, TenantID uuid.UUID; Role Role; TeamIDs []uuid.UUID }

type Lead struct {
  ID, TenantID uuid.UUID
  OwnerID      *uuid.UUID
  StageID      uuid.UUID
  FirstName, LastName, Email, Phone, Company string
  Source       string
  Score        *float64
  Version      int32
  CreatedAt, UpdatedAt time.Time
}

type Event struct {
  EventID   uuid.UUID        `json:"event_id" validate:"required"`
  Type      string           `json:"type" validate:"required,oneof=lead.view lead.heartbeat lead.field_edit call.end email.sent email.open page.view search suggestion.shown suggestion.accepted"`
  TsClient  time.Time        `json:"ts_client"`
  SessionID uuid.UUID        `json:"session_id"`
  Entity    *EntityRef       `json:"entity,omitempty"`
  Props     map[string]any   `json:"props"`
}
```

## 6. Tracking Event Contract
```json
{
  "event_id": "018f...uuidv7",
  "type": "lead.heartbeat",
  "ts_client": "2027-01-10T09:30:15Z",
  "session_id": "....",
  "entity": { "type": "lead", "id": "...." },
  "props": { "active": true, "interval_ms": 15000, "stage": "qualified", "device": "desktop" }
}
```
Server adds: `ts_server`, `tenant_id`, `user_id`, `ip_hash`, `app_version`.

## 7. Background Jobs (River)
```mermaid
flowchart LR
  EVT["Domain event"] --> J1["score-lead"]
  EVT --> J2["enrich-lead"]
  EVT --> J3["route-lead"]
  EVT --> J4["notify"]
  EVT --> J5["webhook-delivery"]
  CRON["Scheduled"] --> J6["aggregate-events"]
  CRON --> J7["sla-check"]
  CRON --> J8["retention-purge"]
  CRON --> J9["reward-attribution"]
  CRON --> J10["sync-mailbox"]
```
All jobs are idempotent, retry with backoff, and carry `tenant_id` so they run under RLS too.

## 8. AI and RL Data Contract
```json
{
  "decision_id": "uuid",
  "lead_id": "uuid",
  "decision_type": "next_best_action",
  "state": { "score": 0.62, "hours_since_last_touch": 30, "stage": "contacted", "touches": 3, "email_opens": 2, "rep_open_leads": 41 },
  "candidate_actions": ["call_now", "send_followup_email", "wait", "reassign"],
  "action": "send_followup_email",
  "propensity": 0.35,
  "policy_version": "bandit-v1",
  "model_version": "score-v3",
  "shown_at": "2027-01-10T09:31:00Z",
  "response": "accepted"
}
```
Outcome rows: `reward_type` (reply, meeting_booked, stage_advanced, won, lost), `reward_value`, `observed_at`. Logging `propensity` enables offline policy evaluation later.

## 9. Cross-Cutting Standards
- Errors: RFC 7807 JSON (`type`, `title`, `status`, `detail`, `request_id`).
- Pagination: cursor-based; never offset on big tables.
- Idempotency: `Idempotency-Key` stored 24 h for POST.
- Concurrency: optimistic locking with `version`.
- Deletion: soft delete for leads; hard-delete job for privacy erasure.
- Context: every function takes `ctx`; timeouts on all outbound calls.
- Graceful shutdown: handle SIGTERM, drain HTTP and workers.
- Concurrency in ingest: bounded worker pool, batch size 500 or 1 s flush.
