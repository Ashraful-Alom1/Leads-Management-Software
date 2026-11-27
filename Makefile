.PHONY: dev infra-up infra-down generate migrate-up migrate-down test lint vuln e2e build

DB_MIGRATE_URL ?= postgres://leadpulse_owner:leadpulse_owner_dev@localhost:5432/leadpulse?sslmode=disable

infra-up:
	docker compose up -d postgres redis

infra-down:
	docker compose down

dev: infra-up
	air

generate:
	sqlc generate
	oapi-codegen -config api/oapi-codegen.yaml api/openapi.yaml

migrate-up:
	goose -dir db/migrations postgres "$(DB_MIGRATE_URL)" up

migrate-down:
	goose -dir db/migrations postgres "$(DB_MIGRATE_URL)" down

test:
	go test ./... -race -cover

lint:
	golangci-lint run

vuln:
	govulncheck ./...

e2e:
	cd web && npx playwright test

build:
	go build ./cmd/api
	go build ./cmd/ingest
	go build ./cmd/worker
