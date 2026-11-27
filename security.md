# Security (Go Stack)

## 1. Principles
Least privilege, defense in depth, tenant isolation by default, privacy by design, audit everything sensitive.

## 2. Trust Boundaries
```mermaid
flowchart LR
  subgraph Untrusted
    B["Browser and SDK"]
    L["Lead-submitted content"]
    W["Public forms, pixels, webhooks in"]
  end
  subgraph Edge
    WAF["CDN and WAF, TLS"]
  end
  subgraph Trusted["Trusted zone: private network"]
    API["Go API"]
    ING["Go ingest"]
    WRK["Go worker"]
    DB[("PostgreSQL with RLS")]
    RD[("Redis")]
  end
  subgraph Third["Third parties"]
    FB["Firebase Auth"]
    LLM["Claude API"]
  end
  B --> WAF --> API
  W --> WAF --> ING
  L --> API
  API --> DB
  WRK --> DB
  API -.-> FB
  WRK -.->|"redacted data only"| LLM
```

## 3. Threats and Controls
| Threat | Control (Go-specific where relevant) |
|---|---|
| Cross-tenant leak | `tenant_id` everywhere, Postgres RLS, `set_config` per tx, automated isolation tests, app DB role without BYPASSRLS |
| Forged or stolen token | `VerifyIDToken` server-side; `VerifyIDTokenAndCheckRevoked` on sensitive routes; short token life |
| Privilege escalation | Central RBAC in services; deny by default; tests per role |
| SQL injection | sqlc parameterized queries only; no string-built SQL |
| XSS / CSRF | Output encoding, CSP, bearer tokens (not cookies) or SameSite cookies |
| Prompt injection via lead text | Treat lead text as data; no tools exposed to the draft model; JSON-schema output validation; human approval |
| PII to LLM | Redaction in `ai.Gateway`; zero-retention settings; tenant opt-out |
| Insider misuse of tracking data | Role scoping; audit every view; alert on bulk export |
| Public endpoint abuse | Rate limits (Redis), captcha, signed tokens, WAF |
| Secrets leakage | Secrets manager; gitleaks in CI; never log tokens |
| Supply chain | `go.sum` pinned, `govulncheck`, Dependabot, SBOM, Trivy |
| DoS | Request size limits, timeouts (`http.Server` Read/Write/Idle), bounded worker pools, per-tenant quotas |
| SSRF (webhooks, link fetch) | Block private IP ranges, allow-list schemes, timeouts |

## 4. Authorization Decision Flow
```mermaid
flowchart TD
  R["Request"] --> T{"Valid Firebase token?"}
  T -->|"no"| U["401"]
  T -->|"yes"| A{"User active in DB?"}
  A -->|"no"| F1["403"]
  A -->|"yes"| P{"Role allows action?"}
  P -->|"no"| F2["403 and audit denied attempt"]
  P -->|"yes"| S{"Resource in scope: own, team, tenant?"}
  S -->|"no"| F3["404 to avoid leaking existence"]
  S -->|"yes"| X["Run in tenant tx with RLS"]
  X --> Y{"Sensitive action?"}
  Y -->|"yes"| Z["Write audit_logs entry"]
  Y -->|"no"| OK["Respond"]
  Z --> OK
```

## 5. Firebase Specifics
- Providers: email/password (verified), Google, Microsoft; SAML/OIDC via Identity Platform for enterprise SSO.
- MFA required for admin and manager roles.
- Custom claims: `tenant_id`, `role` only; set with Admin SDK `SetCustomUserClaims`. Never put PII in claims.
- Offboarding: disable user, `RevokeRefreshTokens`, `users.is_active=false`.
- Restrict API keys by domain/app; enable App Check; use separate projects per environment.
- Never trust client-side checks; all decisions happen in Go.

## 6. Go Hardening Checklist
- [ ] `http.Server` with `ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout`
- [ ] `http.MaxBytesReader` on all bodies
- [ ] `context` deadlines on DB, Redis, LLM, and webhook calls
- [ ] Panic recovery middleware; no stack traces to clients
- [ ] Build with `CGO_ENABLED=0`, run distroless as non-root, read-only filesystem
- [ ] `go vet`, `staticcheck`, `gosec`, `govulncheck` in CI
- [ ] Secure headers: HSTS, CSP, X-Content-Type-Options, Referrer-Policy
- [ ] Constant-time comparison for HMAC (`hmac.Equal`)
- [ ] Use `crypto/rand`, never `math/rand`, for tokens
- [ ] CORS allow-list; no wildcard with credentials

## 7. Data Protection
TLS 1.2+ everywhere. Encryption at rest with KMS keys (DB, backups, object storage); field-level encryption for sensitive fields when tenants require it. Signed, expiring URLs for files and recordings. Hash IPs in event logs. Backups encrypted, restore tested monthly, cross-region copy.

## 8. Tracking and Privacy Compliance
- **Employee tracking:** in-app work activity only; written notice; transparency page; purpose limited to coaching, workload, SLA. No covert monitoring. Check local labor and privacy law (India DPDP Act 2023, GDPR) and consult legal/HR.
- **Lead tracking:** consent before cookies/website tracking where required; honor unsubscribe; disclose email pixels in the privacy policy.
- **Data subject rights:** access, correction, erasure, export (`/privacy/...`).
- **Retention defaults:** raw events 13 months, aggregates 36 months, audit logs 7 years (configurable per tenant).
- DPIA before launch; records of processing; agreements with sub-processors (Google/Firebase, cloud, Anthropic).

## 9. AI Governance
All LLM calls go through `ai.Gateway` (redaction, versioned prompts, budgets, logging). Outbound content needs human approval. Do not use protected attributes in scoring; show reasons for scores; review for bias periodically.

## 10. Monitoring and Incident Response
```mermaid
flowchart LR
  D["Detect: alerts on auth failures, bulk export, RLS denials, token anomalies"] --> C["Contain: disable user or tenant, rotate keys"]
  C --> E["Eradicate: fix root cause"]
  E --> R["Recover: restore, verify"]
  R --> N["Notify: regulators and customers within legal deadlines"]
  N --> P["Postmortem and action items"]
```
Immutable `audit_logs` cover logins, role changes, exports, tracking-data views, and config changes.

## 11. Compliance Roadmap
Months 0-6: baseline controls and DPIA. Months 6-12: SOC 2 Type I. Months 12-18: SOC 2 Type II; ISO 27001 if enterprise customers require it.
