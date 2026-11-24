.PHONY: env up down test backend-test frontend-test lint backend-lint frontend-lint fmt migrate-up migrate-down

GOLANGCI_LINT_IMAGE := golangci/golangci-lint:v2.15.0-alpine
NODE_IMAGE          := node:22.23.1-alpine3.24

# Runs a command in the pinned Node image against frontend/. node_modules lives
# in a named volume, so the host's own node_modules is never touched.
FRONTEND_RUN := docker run --rm -v "$(CURDIR)/frontend:/app" -v plantwatch-frontend-node-modules:/app/node_modules -w /app $(NODE_IMAGE) sh -c

## env: create .env files from .env.example, generating REQUIRED secrets (never overwrites)
env:
	@./scripts/make-env.sh

## up: build and start the whole stack
up:
	docker compose up --build

## down: stop the stack
down:
	docker compose down

## test: run every test, backend and frontend
test: backend-test frontend-test

## backend-test: Go tests with the race detector (database tests need Docker)
backend-test:
	cd backend && go test -race ./...

## frontend-test: Vitest in the pinned Node image
frontend-test:
	$(FRONTEND_RUN) "npm ci --no-audit --no-fund --loglevel=error && npm test"

## lint: lint and type-check backend and frontend
lint: backend-lint frontend-lint

## backend-lint: golangci-lint from its pinned Docker image
backend-lint:
	docker run --rm -v "$(CURDIR)/backend:/app" -w /app $(GOLANGCI_LINT_IMAGE) golangci-lint run

## frontend-lint: type-check, ESLint and Prettier in the pinned Node image
frontend-lint:
	$(FRONTEND_RUN) "npm ci --no-audit --no-fund --loglevel=error && npm run lint"

## fmt: format backend Go code
fmt:
	cd backend && gofmt -w .

## migrate-up / migrate-down: apply pending / roll back the last migration
migrate-up:
	docker compose run --rm migrate up

migrate-down:
	docker compose run --rm migrate down
