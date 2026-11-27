# TRD: Technical Requirements (Go Stack)

## 1. Architecture Style
**Modular monolith, 3 deployable binaries from one repo.** One codebase keeps development fast; separate binaries let ingest, API, and workers scale independently. Split into microservices only if a module needs independent scaling or ownership.

| Binary | Responsibility | Scales on |
|---|---|---|
| `cmd/api` | REST API for the web app, public capture endpoints | CPU / requests |
| `cmd/ingest` | High-throughput tracking event intake | Events per second |
| `cmd/worker` | Background jobs: scoring, AI, email, aggregation, retention | Queue depth |

## 2. Tech Stack
| Layer | Choice | Notes |
|---|---|---|
| Language | Go 1.23+ | Verify latest stable |
| HTTP router | `chi` v5 | Small, idiomatic, `net/http` compatible |
| API contract | OpenAPI 3 + `oapi-codegen` | Spec-first, generates server stubs + types |
| DB driver | `pgx` v5 + `pgxpool` | Fast, supports COPY, batching |
| Queries | `sqlc` | Write SQL, get type-safe Go code |
| Migrations | `goose` | SQL migrations |
| Jobs | `River` (Postgres-backed) | Transactional enqueue; alternative: `Asynq` (Redis) |
| Cache / rate limit / streams | Redis + `go-redis` | Event stream buffer, rate limits |
| Auth | Firebase Auth + `firebase.google.com/go/v4` | Identity only |
| Validation | `go-playground/validator` | Struct tags |
| Config | `envconfig` or `viper` | 12-factor env vars |
| Logging | `log/slog` | Structured JSON |
| Observability | OpenTelemetry, Prometheus, Sentry | Traces, metrics, errors |
| AI | Anthropic Go SDK behind `internal/ai/gateway` | Redaction, budget, logging |
| Realtime | SSE (or `coder/websocket`) | Live notifications |
| Frontend | Next.js + TypeScript + Tailwind + shadcn/ui | Types generated from OpenAPI |
| Infra | Docker (distroless), Terraform, GitHub Actions, ECS/Cloud Run/K8s | |
| Testing | `testing`, `testify`, `testcontainers-go`, Playwright, k6 | |
| Quality | `golangci-lint`, `govulncheck`, `gosec`, `go test -race` | |

## 3. Repository Layout
```
leadpulse/
|- api/openapi.yaml
|- cmd/
|  |- api/main.go
|  |- ingest/main.go
|  `- worker/main.go
|- internal/
|  |- platform/        # config, db, redis, logger, otel, firebase, httpx, queue
|  |- auth/            # token verify middleware, session, RBAC
|  |- tenant/  user/  team/
|  |- lead/  contact/  account/  pipeline/
|  |- activity/  task/  routing/
|  |- tracking/        # event validation, ingest, aggregation
|  |- analytics/
|  |- ai/              # gateway, scoring, summary, drafts, decisions
|  |- integration/     # email, calendar, whatsapp, webhooks
|  |- audit/  privacy/  notification/
|- db/
|  |- migrations/      # goose *.sql
|  `- queries/         # sqlc *.sql
|- web/                # Next.js app
|- deploy/             # Dockerfiles, terraform, k8s
|- docs/  CLAUDE.md  Makefile  sqlc.yaml  docker-compose.yml
```
**Layering rule:** `handler -> service -> repo`. Handlers parse HTTP; services contain business rules and call repos; repos wrap sqlc. Modules talk to each other through exported service interfaces or domain events, never through each other's tables.

## 4. Authentication and Authorization
```mermaid
sequenceDiagram
  participant U as User Browser
  participant F as Firebase Auth
  participant A as Go API
  participant D as PostgreSQL
  U->>F: Sign in (email, Google, Microsoft, SSO)
  F-->>U: ID token (JWT)
  U->>A: Request + Authorization Bearer ID token
  A->>F: VerifyIDTokenAndCheckRevoked (Admin SDK, keys cached)
  F-->>A: Token valid, uid, claims
  A->>D: Load user by firebase_uid (tenant, role, teams)
  D-->>A: User profile
  A->>D: BEGIN, set_config app.tenant_id (local)
  A->>D: Query with RLS active
  D-->>A: Only tenant rows
  A-->>U: Response
```
**Rules**
1. Firebase answers "who is this?". Our DB answers "what may they do?".
2. Custom claims hold only `tenant_id` and `role` (small). Permissions stay in DB.
3. Go middleware order: `RequestID -> Logger -> Recover -> RateLimit -> FirebaseAuth -> LoadUser -> TenantTx -> RBAC -> Handler`.
4. Use `VerifyIDTokenAndCheckRevoked` for admin/sensitive routes; `VerifyIDToken` elsewhere for speed.
5. Offboarding: disable Firebase user, call `RevokeRefreshTokens(uid)`, set `users.is_active=false`.

Go middleware shape:
```go
func (m *Auth) Middleware(next http.Handler) http.Handler {
  return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
    idToken := bearer(r)
    tok, err := m.fb.VerifyIDToken(r.Context(), idToken)
    if err != nil { httpx.Unauthorized(w); return }
    user, err := m.users.ByFirebaseUID(r.Context(), tok.UID)
    if err != nil || !user.IsActive { httpx.Forbidden(w); return }
    ctx := WithPrincipal(r.Context(), Principal{UserID: user.ID, TenantID: user.TenantID, Role: user.Role})
    next.ServeHTTP(w, r.WithContext(ctx))
  })
}
```

## 5. Multi-Tenancy (RLS in Go)
Each request opens a transaction and sets the tenant for that transaction only:
```go
tx, _ := pool.Begin(ctx)
defer tx.Rollback(ctx)
_, _ = tx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true)", principal.TenantID.String())
q := db.New(tx) // sqlc queries bound to this tx
// ... run service logic ...
tx.Commit(ctx)
```
The DB role used by the app has **no** `BYPASSRLS` and is not a superuser. Isolation tests must prove tenant A cannot read tenant B.

## 6. Tracking Event Pipeline
```mermaid
flowchart LR
  A["Browser SDK: batch every 5s or 20 events"] -->|"POST /v1/events"| B["cmd/ingest: validate, stamp time, auth"]
  B -->|"XADD"| C[("Redis Stream: events")]
  B -->|"202 Accepted"| A
  C -->|"consumer group"| D["cmd/worker: batch consumer"]
  D -->|"INSERT unnest ON CONFLICT DO NOTHING"| E[("PostgreSQL events - monthly partitions")]
  D --> F["Aggregators"]
  F --> G[("rep_activity_daily")]
  F --> H[("lead_engagement_daily")]
  D -.->|"failed batches"| I[("Dead letter stream")]
```
- Heartbeat every 15 s only while the tab is visible AND input occurred in the last 60 s.
- Server computes active time from heartbeats (each heartbeat counts at most 20 s).
- Idempotency: client `event_id` (UUIDv7) plus `ON CONFLICT DO NOTHING`.
- Why Go fits: goroutines and a worker pool batch-write thousands of events per second cheaply.
- Scale path: Redis Streams, then NATS JetStream or Kafka, then ClickHouse for analytics.

## 7. AI Gateway and RL Data
```mermaid
flowchart TD
  S["Service needs AI: score, summary, draft, next action"] --> G["ai.Gateway"]
  G --> R["PII redaction and minimization"]
  R --> B{"Tenant budget and AI enabled?"}
  B -->|"no"| X["Return fallback or error"]
  B -->|"yes"| P["Prompt registry: versioned prompts"]
  P --> L["Claude API call with timeout and retries"]
  L --> V["Validate output: JSON schema, safety filters"]
  V --> LOG["Write ai_decisions: state, action, propensity, versions"]
  LOG --> UI["Show to user as suggestion"]
  UI --> FB["User accepts, edits, or dismisses"]
  FB --> OUT["Later: ai_outcomes reward written by worker"]
```
Interface the rest of the app uses:
```go
type Gateway interface {
  ScoreLead(ctx context.Context, in ScoreInput) (ScoreResult, error)
  Summarize(ctx context.Context, leadID uuid.UUID) (Summary, error)
  DraftEmail(ctx context.Context, in DraftInput) (Draft, error)
  RecommendAction(ctx context.Context, in StateFeatures) (Decision, error)
}
```
RL roadmap: (1) log everything now; (2) supervised scoring; (3) contextual bandit with logged propensities; (4) offline policy evaluation; (5) limited online rollout. ML training can run in a Python job reading exported data; Go serves the resulting policy.

## 8. Non-Functional Requirements
| Area | Target |
|---|---|
| Availability | 99.9% |
| Latency | API p95 under 200 ms; ingest p95 under 50 ms |
| Scale | 50k users, 100M leads, 2B events/year |
| RPO / RTO | 5 min / 1 h |
| Security | OWASP ASVS L2, SOC 2 path |
| Accessibility | WCAG 2.1 AA |

## 9. API Conventions
REST + OpenAPI 3, `/v1` versioning, cursor pagination, RFC 7807 problem responses, `Idempotency-Key` on POST, per-tenant and per-user rate limits, HMAC-signed webhooks.

## 10. Environments and CI/CD
```mermaid
flowchart LR
  A["Push or PR"] --> B["lint: golangci-lint, gofmt"]
  B --> C["generate check: sqlc and oapi-codegen are clean"]
  C --> D["unit tests: go test -race"]
  D --> E["integration: testcontainers Postgres and Redis"]
  E --> F["security: govulncheck, gosec, trivy"]
  F --> G["build distroless images"]
  G --> H["deploy staging"]
  H --> I["e2e Playwright and smoke"]
  I --> J{"Manual approval"}
  J --> K["canary 5 then 25 then 100 percent"]
  K --> L{"Alarms OK?"}
  L -->|"no"| M["auto rollback"]
  L -->|"yes"| N["done"]
```
Separate Firebase projects and databases for dev, staging, and prod.

## 11. Architecture Decisions (ADRs)
1. Go modular monolith with three binaries, not microservices.
2. `sqlc` + `pgx` over a heavy ORM: explicit SQL, type safety, speed.
3. Spec-first API (OpenAPI), generating Go server and TypeScript client.
4. Firebase for identity only; authorization in Postgres + RLS.
5. River for jobs (transactional enqueue with business writes).
6. Postgres for events first, ClickHouse later.
7. All LLM access through one gateway; human approval for outbound AI content.
