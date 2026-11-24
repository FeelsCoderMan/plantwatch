.PHONY: env up down test lint fmt migrate-up migrate-down

GOLANGCI_LINT_IMAGE := golangci/golangci-lint:v2.15.0-alpine

## env: create .env files from .env.example, generating REQUIRED secrets (never overwrites)
env:
	@./scripts/make-env.sh

## up: build and start the whole stack
up:
	docker compose up --build

## down: stop the stack
down:
	docker compose down

## test: run backend tests with the race detector
test:
	cd backend && go test -race ./...

## lint: run golangci-lint from its pinned Docker image
lint:
	docker run --rm -v "$(CURDIR)/backend:/app" -w /app $(GOLANGCI_LINT_IMAGE) golangci-lint run

## fmt: format backend Go code
fmt:
	cd backend && gofmt -w .

## migrate-up / migrate-down: apply pending / roll back the last migration
migrate-up:
	docker compose run --rm migrate up

migrate-down:
	docker compose run --rm migrate down
