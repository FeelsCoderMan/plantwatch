.PHONY: env up down fault temp sweep test backend-test frontend-test identity-test lint backend-lint frontend-lint identity-lint fmt migrate-up migrate-down

GOLANGCI_LINT_IMAGE := golangci/golangci-lint:v2.15.0-alpine
NODE_IMAGE          := node:22.23.1-alpine3.24

# Runs a command in the pinned Node image against frontend/. node_modules lives
# in a named volume, so the host's own node_modules is never touched.
FRONTEND_RUN := docker run --rm -v "$(CURDIR)/frontend:/app" -v plantwatch-frontend-node-modules:/app/node_modules -w /app $(NODE_IMAGE) sh -c

## env: create .env from .env.example, generating every dev-only secret (never overwrites)
env:
	@./scripts/make-env.sh

## up: build and start the whole stack
up:
	docker compose up --build

## down: stop the stack
down:
	docker compose down

# The Simulator's admin API on the host: SIM_ADMIN_HOST_PORT from .env, else 8081.
SIM_ADMIN_HOST_PORT ?= $(or $(shell sed -n 's/^SIM_ADMIN_HOST_PORT=//p' .env 2>/dev/null),8081)
DEVICE ?= sensor
comma := ,

## fault: inject a Fault into a simulated Device: make fault MODE=drop|delay|corrupt|none [DEVICE=sensor] [DELAY_MS=2000]
fault:
	@test -n "$(MODE)" || { echo "usage: make fault MODE=drop|delay|corrupt|none [DEVICE=sensor] [DELAY_MS=2000]"; exit 2; }
	@curl -sS -X PUT -H 'Content-Type: application/json' \
		-d '{"mode":"$(MODE)"$(if $(DELAY_MS),$(comma)"delay_ms":$(DELAY_MS))}' \
		-w ' (HTTP %{http_code})\n' \
		http://127.0.0.1:$(SIM_ADMIN_HOST_PORT)/devices/$(DEVICE)/fault

SIM_TEMPERATURE := http://127.0.0.1:$(SIM_ADMIN_HOST_PORT)/devices/sensor/temperature

## temp: drive the simulated temperature: make temp HOLD=31 | RAMP=25 [RATE=0.5] | WALK=1
temp:
	@test -n "$(HOLD)$(RAMP)$(WALK)" || { echo "usage: make temp HOLD=31 | RAMP=25 [RATE=0.5] | WALK=1"; exit 2; }
	@curl -sS -X PUT -H 'Content-Type: application/json' \
		-d '$(if $(HOLD),{"mode":"hold"$(comma)"value":$(HOLD)},$(if $(RAMP),{"mode":"ramp"$(comma)"to":$(RAMP)$(comma)"per_second":$(or $(RATE),0.5)},{"mode":"walk"}))' \
		-w ' (HTTP %{http_code})\n' $(SIM_TEMPERATURE)

## sweep: ramp the temperature 25 → 32 → 25 °C across Fan control's Band, then let it walk
sweep:
	@SIM_TEMPERATURE=$(SIM_TEMPERATURE) ./scripts/sweep.sh

## test: run every test: backend, frontend and identity
test: backend-test frontend-test identity-test

# The Docker the database tests start Postgres in: DOCKER_HOST if set, else
# the active Docker context's endpoint (e.g. Docker Desktop's own socket).
DOCKER_HOST ?= $(shell docker context inspect --format '{{.Endpoints.docker.Host}}' 2>/dev/null)

## backend-test: Go tests with the race detector (database tests need Docker)
backend-test:
	cd backend && DOCKER_HOST="$(DOCKER_HOST)" go test -race ./...

## identity-test: the identity service's tests against a throwaway Postgres (needs Docker and uv)
identity-test:
	cd identity && DOCKER_HOST="$(DOCKER_HOST)" TESTCONTAINERS_RYUK_DISABLED=true uv run python -m pytest

## frontend-test: Vitest in the pinned Node image
frontend-test:
	$(FRONTEND_RUN) "npm ci --no-audit --no-fund --loglevel=error && npm test"

## lint: lint and type-check backend, frontend and identity
lint: backend-lint frontend-lint identity-lint

## identity-lint: ruff (lint and format), mypy --strict and the import layers (needs uv)
# mypy loads Django's settings, which read the environment and the signing
# key: it gets the test values and a throwaway key kept in identity/.lint-keys/
# (gitignored; made once, never a real key).
identity-lint:
	cd identity && uv run ruff check . && uv run ruff format --check . && uv run lint-imports
	cd identity && export IDENTITY_PRIVATE_KEY_PATH=.lint-keys/private.pem IDENTITY_PUBLIC_KEY_PATH=.lint-keys/public.pem && \
		uv run python -m config.keygen && \
		env $$(uv run --quiet python -c "from testsupport.constants import LINT_ENV; print(' '.join(f'{k}={v}' for k, v in LINT_ENV.items()))") uv run mypy .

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
