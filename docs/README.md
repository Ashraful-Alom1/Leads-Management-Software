# LeadPulse (Go Edition): Documentation Index

> **Read this first.** This folder is the single source of truth for building an AI-powered, multi-tenant lead management platform with a **Go backend**.

## 1. Can Go be used? Yes. Where and why
| Part of system | Language | Why |
|---|---|---|
| API, workers, event ingest | **Go** | Great concurrency (goroutines) for high-volume tracking events, low memory, single static binary, simple deploys, strong typing |
| Web frontend | **TypeScript (Next.js)** | The browser needs JS/TS; Go does not replace React for rich UIs |
| ML/RL model *training* (later, v2) | **Python** (optional sidecar) | ML ecosystem is Python; Go only *serves* and *logs* |
| Database | PostgreSQL | Relational core + pgvector |

**Trade-offs of Go:** less "magic" than NestJS/Django (more explicit code), smaller ML ecosystem, more boilerplate for CRUD. We reduce boilerplate with `sqlc` (generated typed queries) and `oapi-codegen` (generated server from OpenAPI).

## 2. Reading order (for humans and AI)
| # | File | Purpose |
|---|---|---|
| 1 | `PRD.md` | WHAT we build and WHY |
| 2 | `TRD.md` | HOW it is built technically (Go stack, architecture) |
| 3 | `App Flow.md` | User journeys and system flows (diagrams) |
| 4 | `UI-UX Brief.md` | Screens and design rules |
| 5 | `Backend Schema.md` | Go modules, APIs, event contracts (diagrams) |
| 6 | `database.md` | PostgreSQL DDL, ER diagram, RLS |
| 7 | `security.md` | Threats, controls, compliance |
| 8 | `Implementation Plan.md` | Step-by-step build, test, deploy (Gantt + flowcharts) |
| 9 | `CLAUDE.md` | Rules for the AI coding agent (copy to repo root) |

## 3. System Map
```mermaid
flowchart LR
  subgraph Client
    WEB["Next.js Web App"]
    SDK["Tracking SDK in browser"]
  end
  FB["Firebase Authentication"]
  subgraph GoServices["Go services - one repo, 3 binaries"]
    API["cmd/api - REST API"]
    ING["cmd/ingest - event ingest"]
    WRK["cmd/worker - background jobs"]
  end
  PG[("PostgreSQL + pgvector")]
  RD[("Redis: cache, rate limit, streams")]
  OBJ[("Object storage S3/GCS")]
  LLM["Claude API"]
  WEB -->|"sign in"| FB
  WEB -->|"Bearer ID token"| API
  SDK -->|"batched events"| ING
  API --> PG
  API --> RD
  API --> OBJ
  ING --> RD
  RD -->|"stream consumers"| WRK
  WRK --> PG
  WRK --> LLM
  API -.->|"verify token"| FB
```

## 4. Glossary
- **Tenant:** one customer company. All data is isolated per tenant.
- **Lead:** a potential customer record moving through a pipeline.
- **Event:** an immutable tracking record (e.g. `lead.view`).
- **Active time:** time the user is really working (tab visible AND recent input).
- **Decision (AI):** a logged AI recommendation with state, action, and probability.
- **Reward:** the observed outcome after a decision (reply, meeting, won).
- **RLS:** PostgreSQL Row-Level Security, which enforces tenant isolation inside the database.

## 5. Golden Rules (summary; full list in CLAUDE.md)
1. Every table has `tenant_id`; every query runs inside a tenant-scoped transaction.
2. Firebase proves identity only; roles and permissions live in our DB.
3. AI never sends anything to a lead without human approval.
4. Every AI decision and its outcome is logged (the RL history).
5. Tracking is in-app only, transparent, and consent-aware.
