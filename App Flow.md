# App Flow (with flowcharts)

Each section gives a diagram, then plain-language notes. IDs in diagrams match names used in the code and API.

## 1. Authentication and Onboarding
```mermaid
flowchart TD
  A["Open app"] --> B["Sign in with Firebase"]
  B --> C["Client gets ID token"]
  C --> D["POST /v1/auth/session"]
  D --> E{"Token valid?"}
  E -->|"no"| B
  E -->|"yes"| F{"User exists and active in DB?"}
  F -->|"no"| G["Show: request an invite"]
  F -->|"yes"| H{"Admin or manager?"}
  H -->|"yes"| I["Require MFA"]
  H -->|"no"| J{"First login?"}
  I --> J
  J -->|"yes"| K["Show tracking notice and acknowledge"]
  K --> L["Profile setup"]
  L --> M["My Day dashboard"]
  J -->|"no"| M
```

## 2. Lead Capture to Assignment
```mermaid
flowchart TD
  S1["Web form"] --> V
  S2["Public API or webhook"] --> V
  S3["CSV import"] --> V
  S4["Email or WhatsApp inbound"] --> V
  V["Validate and normalize phone and email"] --> DUP{"Duplicate found?"}
  DUP -->|"yes"| MRG["Create merge suggestion"]
  DUP -->|"no"| SAVE["Insert lead in transaction"]
  MRG --> SAVE
  SAVE --> JOBS["Enqueue jobs in same transaction"]
  JOBS --> ENR["enrich-lead"]
  JOBS --> SCR["score-lead"]
  JOBS --> RTE["route-lead"]
  RTE --> OWN["Assign owner: rules, round robin, capacity"]
  OWN --> NTF["Notify rep: in-app, email, push"]
  NTF --> SLA["Start SLA timer: speed to lead"]
```

## 3. Rep Daily Workflow
```mermaid
flowchart TD
  A["Open My Day"] --> B["Priority queue: AI score, SLA, tasks"]
  B --> C["Open a lead - timer starts"]
  C --> D["Read AI summary and timeline"]
  D --> E{"Choose action"}
  E -->|"Call"| F["Click to call and log outcome"]
  E -->|"Email"| G["AI draft, edit, approve, send"]
  E -->|"WhatsApp"| H["Send message"]
  E -->|"Note or task"| I["Save"]
  F --> J["Update stage"]
  G --> J
  H --> J
  I --> J
  J --> K["Leave lead - active time recorded, idle excluded"]
  K --> B
```

## 4. Tracking Flow (what happens behind every click)
```mermaid
sequenceDiagram
  participant R as Rep Browser SDK
  participant I as cmd/ingest
  participant S as Redis Stream
  participant W as cmd/worker
  participant P as PostgreSQL
  R->>R: Capture event: view, edit, heartbeat
  R->>R: Buffer 5 s or 20 events
  R->>I: POST /v1/events (batch)
  I->>I: Verify token, validate schema, add ts_server and tenant_id
  I->>S: XADD events
  I-->>R: 202 Accepted
  W->>S: XREADGROUP batch
  W->>P: INSERT events ON CONFLICT DO NOTHING
  W->>P: UPSERT rep_activity_daily and lead_engagement_daily
  W->>S: XACK
```
**Active-time rule:** a heartbeat is `active` only if the tab is visible and there was input in the last 60 s. If the browser is offline, events queue in IndexedDB and flush later.

## 5. AI Suggestion and Learning Loop
```mermaid
flowchart TD
  T["Trigger: new lead, stage change, inactivity"] --> F["Build state features"]
  F --> PCY["Policy chooses action and records propensity"]
  PCY --> LOG["Insert ai_decisions"]
  LOG --> SHOW["Show suggestion card"]
  SHOW --> ACT{"Rep response"}
  ACT -->|"accept"| A1["Execute action"]
  ACT -->|"edit"| A2["Rep edits then executes"]
  ACT -->|"dismiss or ignore"| A3["Record response"]
  A1 --> OBS["Observe outcome within 7 days"]
  A2 --> OBS
  A3 --> OBS
  OBS --> RW["Worker writes ai_outcomes reward"]
  RW --> TRAIN["Export dataset for offline training and evaluation"]
  TRAIN --> PCY
```

## 6. Manager Flow
```mermaid
flowchart LR
  A["Team dashboard"] --> B["Funnel, speed to lead, stuck and idle leads"]
  B --> C["Drill into a rep"]
  C --> D["Rep activity: active time, touches, follow-up compliance"]
  C --> E["Audit entry created for viewing tracking data"]
  D --> F["Coach, reassign, bulk action"]
```

## 7. Admin Flow
Settings leads to: Users and teams (invite, roles, deactivate which revokes Firebase tokens); Pipelines and stages; Routing rules; Custom fields; Integrations (email, calendar, WhatsApp, webhooks, API keys); Tracking and privacy (retention, consent text); AI settings (toggle features, tone, monthly budget); Audit log and exports.

## 8. Lead Privacy Request
```mermaid
flowchart TD
  A["Lead requests access, opt-out, or deletion"] --> B["Create privacy_request record"]
  B --> C["Verify identity"]
  C --> D{"Legal hold?"}
  D -->|"yes"| E["Restrict processing only"]
  D -->|"no"| F["Anonymize lead and delete events"]
  F --> G["Pseudonymize AI decision rows"]
  E --> H["Confirmation and audit log"]
  G --> H
```

## 9. Error and Edge States
- Token expired: silent refresh; if it fails, return to sign-in.
- Offline: queue events locally, flush on reconnect.
- Permission lost mid-session: redirect with message.
- Concurrent edits: optimistic locking via `version`; show conflict dialog.
- LLM down or over budget: show non-AI fallback, never block the rep.
