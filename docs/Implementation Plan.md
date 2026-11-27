# Implementation Plan (Idea to Testing to Production), Go Stack

Assumes 2-3 developers plus an AI coding agent (Claude Code), about 24 weeks to GA. Adjust dates to your team. Check items off as you go.

## 1. Timeline
```mermaid
gantt
  title LeadPulse Go delivery plan
  dateFormat  YYYY-MM-DD
  axisFormat  %b %d
  section Phase 0 Foundations
  Docs, repo, CI, Firebase, Docker     :p0, 2026-12-01, 14d
  section Phase 1 Core platform
  Schema, auth, RLS, lead CRUD, UI shell :p1, after p0, 28d
  section Phase 2 Tracking
  SDK, ingest, workers, dashboards     :p2, after p1, 28d
  section Phase 3 AI v1
  Gateway, scoring, summary, drafts, RL logging :p3, after p2, 28d
  section Phase 4 Integrations and scale
  Email, WhatsApp, SSO, load tests     :p4, after p3, 35d
  section Phase 5 Hardening
  Security review, UAT, DR drill       :p5, after p4, 21d
  section Phase 6 Launch
  Canary rollout and hypercare         :p6, after p5, 14d
```

## 2. Build Order and Dependencies
```mermaid
flowchart TD
  A["Docs approved"] --> B["Repo, CI, Makefile, CLAUDE.md"]
  B --> C["DB migrations + RLS"]
  C --> D["Firebase auth middleware + RBAC"]
  D --> E["Lead, pipeline, activity modules"]
  E --> F["Next.js shell + lead UI"]
  E --> G["Tracking: SDK + ingest + workers"]
  G --> H["Dashboards"]
  E --> I["AI gateway"]
  I --> J["Scoring, summary, drafts"]
  J --> K["ai_decisions and outcomes logging"]
  H --> L["Integrations: email, WhatsApp, webhooks"]
  K --> L
  L --> M["SSO, audit UI, exports"]
  M --> N["Load, security, UAT"]
  N --> O["Production launch"]
  K --> P["v2: bandit then RL"]
```

## 3. Phase Checklists

### Phase 0: Foundations (weeks 1-2)
- [ ] Approve PRD/TRD; legal review of tracking
- [ ] `go mod init`, folder layout from TRD section 3
- [ ] `Makefile`, `docker-compose.yml` (Postgres, Redis), `air` hot reload
- [ ] `golangci-lint`, `gofmt`, pre-commit hooks, Conventional Commits
- [ ] GitHub Actions: lint, generate-check, test
- [ ] Firebase projects: dev, staging, prod; service account in secrets manager
- [ ] `CLAUDE.md` copied to repo root; docs copied to `/docs`

### Phase 1: Core Platform (weeks 3-6)
- [ ] goose migrations for tenants, users, teams, pipelines, stages, leads, accounts, activities, tasks, audit_logs
- [ ] RLS policies on every tenant table; non-superuser app role
- [ ] sqlc queries + generated code
- [ ] `api/openapi.yaml` + oapi-codegen
- [ ] Firebase middleware, `/auth/session`, RBAC guard, tenant tx middleware
- [ ] Lead CRUD, CSV import, assignment (manual + round robin)
- [ ] Next.js shell: sign-in, My Day, lead list, kanban, lead detail
- **Exit:** a rep signs in, sees only their tenant's assigned leads, and logs an activity. Cross-tenant test fails as expected (isolation holds).

### Phase 2: Tracking and Analytics (weeks 7-10)
- [ ] Browser SDK: batching, heartbeat, idle detection, IndexedDB offline queue
- [ ] `cmd/ingest` + Redis Stream + `cmd/worker` consumer
- [ ] Partitioned `events` table, aggregates, retention job
- [ ] Email pixel and click redirect; consent module for lead tracking
- [ ] "My tracking data" page
- [ ] Dashboards: funnel, speed to lead, rep activity (audited)
- **Exit:** scripted sessions match recorded active time within 5%; ingest handles 5k events/s in k6.

### Phase 3: AI v1 (weeks 11-14)
- [ ] `ai.Gateway`: redaction, prompt registry, budget caps, retries, logging
- [ ] Summary, email draft (approval required), scoring v1 with reasons
- [ ] `ai_decisions` and `ai_outcomes` tables + reward-attribution job
- [ ] Feedback UI (accept, edit, dismiss, thumbs)
- **Exit:** 100% of AI suggestions produce a logged decision row; prompt-injection tests pass.

### Phase 4: Integrations and Scale (weeks 15-19)
- [ ] Gmail/Microsoft sync, calendar, WhatsApp Business API
- [ ] Webhooks (HMAC), public API keys, rate limits
- [ ] Enterprise SSO via Identity Platform (SAML/OIDC), MFA enforcement
- [ ] Read replica, PgBouncer, caching, query tuning with `EXPLAIN ANALYZE`
- [ ] Audit log UI, data exports

### Phase 5: Hardening and UAT (weeks 20-22)
- [ ] Pen test, `gosec`, `govulncheck`, Trivy clean
- [ ] Accessibility audit; usability sessions (5 reps, 2 managers)
- [ ] Backup restore drill; disaster recovery test
- [ ] UAT with pilot team; defect burn-down

### Phase 6: Launch (weeks 23-24)
- [ ] 1-week staging soak; runbooks; on-call rota; status page
- [ ] Canary 5, 25, 100 percent with auto-rollback
- [ ] Feature flags for AI and tracking per tenant
- [ ] 2-week hypercare

### Phase 7: After launch
- Contextual bandit once about 50k decisions are logged; offline policy evaluation before any live rollout
- ClickHouse for analytics when events pass roughly 500M

## 4. Per-Task Workflow for the AI Agent
```mermaid
flowchart LR
  A["Read doc section"] --> B["Update openapi.yaml and migration"]
  B --> C["Write failing tests"]
  C --> D["Implement handler, service, repo"]
  D --> E["make generate lint test"]
  E --> F{"Green?"}
  F -->|"no"| D
  F -->|"yes"| G["Self-review: authz, tenant, audit, AI logging"]
  G --> H["Open PR with summary and risks"]
  H --> I["Human review and merge"]
```

## 5. Testing Strategy
```mermaid
flowchart TB
  U["Unit: go test -race, testify"] --> I["Integration: testcontainers Postgres and Redis, RLS tests"]
  I --> C["API contract: OpenAPI validation, Schemathesis"]
  C --> E["E2E: Playwright top 10 flows"]
  E --> L["Load: k6 at 2x peak, ingest 5k events/s"]
  L --> S["Security: gosec, govulncheck, ZAP, pen test"]
  S --> A["AI eval: golden set, injection tests, cost checks"]
```
| Layer | Tool | Target |
|---|---|---|
| Unit | `go test -race -cover` | 80% on services |
| Integration | testcontainers-go | All modules, including cross-tenant denial |
| Contract | OpenAPI + Schemathesis | No breaking changes |
| E2E | Playwright | Top 10 user flows |
| Load | k6 | API p95 under 200 ms; ingest p95 under 50 ms |
| Security | gosec, govulncheck, Trivy, ZAP | No high/critical |
| Tracking accuracy | Scripted sessions | within 5% |
| AI quality | Golden set plus human review | Tracked per prompt version |

## 6. Deployment Steps
1. CI builds distroless Docker images (`CGO_ENABLED=0`), scans, and signs them.
2. Terraform applies infrastructure.
3. Migrations run as a separate gated job using expand/contract (never destructive in one step).
4. Deploy to staging, then run smoke and e2e tests.
5. Manual approval, then canary to prod with alarms: error rate, p95 latency, queue lag, event lag, AI cost.
6. Rollback automatically on alarm; keep the previous image ready.

## 7. Environment Matrix
| Env | Firebase project | DB | Purpose |
|---|---|---|---|
| local | emulator | docker | development |
| dev | leadpulse-dev | small | integration |
| staging | leadpulse-stg | prod-like | UAT and soak |
| prod | leadpulse-prod | HA + replica | live |

## 8. Team (large-company target)
Tech lead, 2-3 Go backend, 2 frontend, 1 DevOps/SRE, 1 data/ML, 1 QA, 1 security reviewer (part-time), 1 PM/designer.

## 9. Claude Code / Antigravity Setup
- Install the Claude Code CLI and the IDE extension (VS Code or JetBrains). In Antigravity, install the extension from its marketplace if available; check current docs.
- Useful extensions: official **Go** extension (gopls), golangci-lint, Docker, GitHub Pull Requests, Thunder Client, Playwright Test, SQLTools, OpenAPI (Swagger) viewer, Mermaid preview.
- MCP servers: GitHub, Postgres (read-only on dev), Figma.
- Keep tasks small, require tests, review every diff. Humans own migrations to production and secrets.
