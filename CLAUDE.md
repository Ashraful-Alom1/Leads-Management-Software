# CLAUDE.md: Instructions for the AI coding agent (place in repo root)

## Project
LeadPulse: multi-tenant AI lead management. Go backend (modular monolith, 3 binaries), Next.js frontend, PostgreSQL, Redis, Firebase Auth. Docs live in `/docs`. **Read `/docs/README.md` first**, then the doc relevant to your task.

## Stack and versions (verify latest stable before pinning)
Go 1.23+, chi v5, pgx v5, sqlc, goose, oapi-codegen, River (jobs) or Asynq, go-redis, firebase.google.com/go/v4, Anthropic Go SDK, OpenTelemetry, slog, testify, testcontainers-go.

## Commands
```
make dev          # docker compose up (postgres, redis) + run api with air
make generate     # sqlc generate + oapi-codegen
make migrate-up   # goose up
make test         # go test ./... -race -cover
make lint         # golangci-lint run
make vuln         # govulncheck ./...
make e2e          # playwright tests
```

## Code conventions
- Layout: `internal/<module>/{handler.go,service.go,repo.go,domain.go,*_test.go}`. Handlers do HTTP only; services hold business rules; repos call sqlc.
- Pass `context.Context` first. Never use global state. Wrap errors with `%w`.
- Use `log/slog` with structured fields (`tenant_id`, `user_id`, `request_id`). Never log PII or tokens.
- No SQL string concatenation. Use sqlc queries only.
- Money in integer minor units. Time in UTC.
- Public API is defined in `api/openapi.yaml` FIRST; generate code from it.

## Hard rules (never violate)
1. Never query a tenant table outside a transaction that has set `app.tenant_id`.
2. Never trust client-provided tenant_id or role. Derive from verified Firebase token + DB.
3. Never call the LLM directly. Use `internal/ai/gateway`.
4. Never send AI-generated outbound messages without an approval record.
5. Never run migrations against production. Never commit secrets.
6. Every new endpoint needs: authz check, validation, audit entry if sensitive, test.
7. Every AI suggestion must write an `ai_decisions` row.

## Workflow for each task
1. Read relevant doc section. 2. Write/adjust OpenAPI + migration. 3. Write failing tests. 4. Implement. 5. `make lint test`. 6. Summarize diff and risks.
