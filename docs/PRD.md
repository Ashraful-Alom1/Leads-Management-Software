# PRD: LeadPulse (Go Edition)

## 1. Vision
A multi-tenant, AI-powered lead management platform for large sales organizations. It captures every lead, tells each rep who to contact next and how, tracks how work gets done, and learns from outcomes.

## 2. Problem
- Leads come from many channels and get lost or answered late.
- Managers cannot see how reps actually work leads (time, attention, follow-up).
- Prioritization is manual.
- No feedback loop exists, so the system never gets smarter.

## 3. Goals and Metrics
| Goal | Metric | 12-month target |
|---|---|---|
| Faster response | Median first-response time | under 5 min |
| Better conversion | Lead to opportunity rate | +20% |
| Less admin work | Admin hours per rep per week | -30% |
| Visibility | Tracked interactions | above 95% |
| AI value | AI suggestions accepted | above 40% |

## 4. Users and Roles
| Role | Does |
|---|---|
| Sales Rep | Works assigned leads, logs activity, uses AI drafts |
| Manager | Monitors team, reassigns, coaches |
| Admin / Sales Ops | Configures pipelines, routing, integrations, users |
| Executive | Reads dashboards only |
| Platform Super Admin | Manages tenants and billing |

## 5. Lead Lifecycle
```mermaid
stateDiagram-v2
  [*] --> New
  New --> Contacted: first touch
  Contacted --> Qualified: criteria met
  Contacted --> Lost: no response or disqualified
  Qualified --> Proposal: proposal sent
  Proposal --> Won: deal closed
  Proposal --> Lost: rejected
  Qualified --> Lost: fell through
  Lost --> New: re-engaged
  Won --> [*]
```

## 6. Feature Scope
```mermaid
flowchart TB
  P["LeadPulse"] --> A["Lead Management"]
  P --> B["Tracking and Analytics"]
  P --> C["AI Layer"]
  P --> D["Integrations"]
  P --> E["Admin and Compliance"]
  A --> A1["Capture: forms, API, CSV"]
  A --> A2["Pipeline: kanban and list"]
  A --> A3["Assignment: manual, round robin, rules"]
  A --> A4["Timeline: calls, emails, notes, tasks"]
  B --> B1["Rep activity and active time"]
  B --> B2["Lead engagement: opens, clicks, visits"]
  B --> B3["Dashboards and funnel"]
  C --> C1["Lead scoring"]
  C --> C2["Summaries"]
  C --> C3["Email drafting with approval"]
  C --> C4["Next best action, bandit then RL"]
  D --> D1["Email and calendar sync"]
  D --> D2["WhatsApp"]
  D --> D3["Webhooks and public API"]
  E --> E1["Roles, SSO, MFA"]
  E --> E2["Audit log"]
  E --> E3["Consent and retention"]
```

### Must have (MVP)
Firebase sign-in with roles/teams/tenants; lead CRUD, CSV import, web-form and API capture; custom pipelines; assignment; activity timeline; **activity and time tracking**; AI score, summary, email draft; dashboards; audit log; consent management.

### Should have (v1.1)
Email/calendar sync, WhatsApp, call transcription, duplicate detection, enrichment, SLA alerts.

### Could have (v2)
Next-best-action using contextual bandits then RL, forecasting, mobile app, custom report builder.

## 7. Tracking Requirements ("track everything", responsibly)
**Rep activity (in-app only):** active vs idle time per lead, views, field edits, calls (duration/outcome), emails (sent, reply time), task times, stage changes, time in stage, searches, session length, login/logout, device.

**Lead behavior:** email opens and clicks, link clicks, website visits (script with consent), form submissions, document views, reply latency, WhatsApp read/reply.

**Derived metrics:** speed-to-lead, touches per lead, contact rate, time-in-stage, idle time, follow-up compliance, engagement score.

**Non-negotiable guardrails:**
- Reps can see a "what is tracked about me" page.
- No keystroke logging, screenshots, or tracking outside the app.
- Consent/notice for lead tracking per region.
- Tracking data visibility is role-limited, and every access is audited.
- Retention is configurable per tenant.

## 8. AI Features
| Feature | What it does | Human control |
|---|---|---|
| Lead scoring | Probability to convert + top reasons | Advisory only |
| Summary | Condenses timeline for handover | Editable |
| Email draft | Draft in tenant tone | Rep must approve before send |
| Routing suggestion | Best rep for a lead | Manager can override |
| Next best action | Recommends action + timing | Accept/dismiss is logged as feedback |

## 9. Non-Goals (MVP)
Marketing automation, ticketing, invoicing, desktop activity monitoring.

## 10. Release Plan
Alpha (internal) then Beta (1-2 teams) then GA (integrations, SSO, audit) then v2 (RL recommendations).

## 11. Risks
| Risk | Mitigation |
|---|---|
| Rep backlash to tracking | Transparency page, coaching-focused dashboards |
| Privacy law (DPDP, GDPR) | Consent, retention, DPIA, legal review |
| AI hallucination | Approval step, grounded prompts |
| Event volume cost | Batching, partitioning, tiering |
| Go team skill gap | Strong conventions, sqlc/oapi-codegen, AI agent rules in CLAUDE.md |

## 12. Open Questions
Target regions and industries? Users and tenants at launch? WhatsApp Business needed? First email providers? Self-serve or sales-led onboarding?
