# UI/UX Brief

The frontend is **Next.js + TypeScript** (Go serves the API only). API types are generated from `api/openapi.yaml` so UI and backend never drift.

## 1. Principles
1. Speed over decoration: reps use this all day, so minimize clicks.
2. Next action is always obvious: **My Day** tells the rep what to do.
3. AI assists, never surprises: labeled, explainable, dismissible.
4. Trust through transparency: reps see what is tracked about them.
5. Dense but calm: information-rich tables, clean type, light and dark themes.

## 2. Screen Map
```mermaid
flowchart TD
  LOGIN["Sign in"] --> HOME["My Day"]
  HOME --> LEADS["Leads: list and kanban"]
  HOME --> TASKS["Tasks and calendar"]
  HOME --> INBOX["Inbox: email, WhatsApp"]
  LEADS --> DETAIL["Lead detail"]
  DETAIL --> DRAFT["AI draft modal"]
  DETAIL --> TL["Timeline"]
  HOME --> REPORTS["Reports"]
  REPORTS --> MGR["Manager dashboard"]
  MGR --> REP["Rep activity view"]
  HOME --> SETTINGS["Settings - admin"]
  SETTINGS --> USERS["Users and roles"]
  SETTINGS --> PIPE["Pipelines and routing"]
  SETTINGS --> INTEG["Integrations"]
  SETTINGS --> PRIV["Privacy and tracking"]
  HOME --> PROFILE["Profile"]
  PROFILE --> MYDATA["My tracking data"]
```

## 3. Key Screens
| Screen | Must include |
|---|---|
| My Day | Priority queue with score and reason chips, SLA countdown, tasks due, quick actions |
| Lead list | Filters, saved views, bulk actions, inline edit, column chooser, virtualized rows |
| Kanban | Drag between stages, stage-age badges, score dots |
| Lead detail | Header (name, score, owner, stage), AI summary, timeline, field panel, action bar, engagement panel |
| AI draft modal | Draft, tone control, facts used, Approve / Edit / Discard |
| Manager dashboard | Funnel, speed to lead, stuck/idle leads, rep table with sparklines |
| Rep activity view | Active time per lead, touches, follow-up compliance, framed as coaching |
| Admin | Users/roles, pipeline editor, routing rule builder, integrations, privacy settings |
| My tracking data | Plain-language list of what is recorded and how long it is kept |

## 4. Lead Detail Layout
```mermaid
flowchart TB
  subgraph Header
    H1["Name, company, score gauge, owner, stage selector, SLA timer"]
  end
  subgraph Main
    M1["AI summary card"]
    M2["Action bar: Call, Email, WhatsApp, Note, Task"]
    M3["Timeline: activities, messages, stage changes"]
  end
  subgraph Side
    S1["Fields and custom fields"]
    S2["Engagement: opens, clicks, site visits"]
    S3["AI suggestions: Accept, Edit, Dismiss"]
    S4["Related contacts and account"]
  end
  Header --> Main
  Header --> Side
```

## 5. Components
Data table (virtualized), command palette (Ctrl/Cmd+K), toast, side drawer, stepper, chips/badges, timeline item, score gauge, empty states, skeleton loaders, shortcut cheat-sheet.

## 6. Design Tokens (starter)
Font Inter (UI), JetBrains Mono (IDs). Radius 8 px. Spacing 4/8/12/16/24/32. Neutral grays + one brand accent; green/amber/red for score and SLA. Text contrast at least 4.5:1 in both themes.

## 7. Tracking UX
- Footer indicator: "Activity tracking on. See what's recorded."
- Idle: a gentle banner, never a penalty.
- Dashboards show **trends and outcomes first**, raw minutes second.

## 8. AI UX
Show a confidence label and the top 3 reasons for each score. Thumbs up/down on every suggestion (feeds the learning loop). Mark AI text clearly until the rep edits it.

## 9. Accessibility, Responsiveness, Performance
Keyboard-first; screen-reader labels; visible focus; reduced-motion option. Desktop primary; tablet supported; mobile web for My Day, calling, notes. LCP under 2.5 s; interactions under 100 ms; virtualize lists of 10k+ rows.

## 10. Frontend-Backend Contract
Generate the TypeScript client with `openapi-typescript` or `orval` from `api/openapi.yaml`. Use TanStack Query for server state. Send the Firebase ID token as `Authorization: Bearer`. Use SSE for live notifications.
