# The backend system's targets. From the repo root: make backend-<target>
# (e.g. make backend-test, make backend-fault MODE=drop DEVICE=sensor).
.PHONY: test lint fmt migrate-up migrate-down fault temp sweep sim-admin

# The one compose file and the one .env, at the repo root (ADR 0013).
COMPOSE  := docker compose -f ../docker-compose.yml
ENV_FILE := ../.env

# Checks run in the Dockerfile's own lint stage, so golangci-lint's version is
# written only there.
LINT_IMAGE := plantwatch-backend-lint

# The Docker the database tests start Postgres in: an explicit DOCKER_HOST, or
# the active Docker context's endpoint (e.g. Docker Desktop's own socket).
DOCKER_HOST ?= $(shell docker context inspect --format '{{.Endpoints.docker.Host}}' 2>/dev/null)

# env_value reads one variable from .env; require stops a target when a value is missing.
env_value = $(shell sed -n 's/^$(1)=//p' $(ENV_FILE) 2>/dev/null)
require   = $(if $($(1)),,$(error $(1) is required: $(2)))

# The Simulator's admin API: Compose publishes it on the host's loopback only
# (docker-compose.yml), on SIM_ADMIN_HOST_PORT from .env.
SIM_ADMIN_HOST      := 127.0.0.1
SIM_ADMIN_HOST_PORT := $(call env_value,SIM_ADMIN_HOST_PORT)
SIM_ADMIN           := http://$(SIM_ADMIN_HOST):$(SIM_ADMIN_HOST_PORT)
SIM_TEMPERATURE     := $(SIM_ADMIN)/devices/sensor/temperature
comma := ,

## test: Go tests with the race detector (database tests need Docker)
test:
	DOCKER_HOST="$(DOCKER_HOST)" go test -race ./...

## lint: golangci-lint, in the Dockerfile's lint stage
lint:
	docker build --quiet --target lint -t $(LINT_IMAGE) . >/dev/null
	docker run --rm -v "$(CURDIR):/app" -w /app $(LINT_IMAGE) golangci-lint run

## fmt: format the Go code
fmt:
	gofmt -w .

## migrate-up / migrate-down: apply pending / roll back the last migration
migrate-up:
	$(COMPOSE) run --rm migrate up

migrate-down:
	$(COMPOSE) run --rm migrate down

## fault: inject a Fault into a simulated Device: MODE=drop|delay|corrupt|none DEVICE=sensor|relay_card [DELAY_MS=… with delay]
fault: sim-admin
	$(call require,MODE,MODE=drop|delay|corrupt|none)
	$(call require,DEVICE,DEVICE=sensor|relay_card)
	$(if $(filter delay,$(MODE)),$(call require,DELAY_MS,DELAY_MS=<1-60000> with MODE=delay))
	@curl -sS -X PUT -H 'Content-Type: application/json' \
		-d '{"mode":"$(MODE)"$(if $(DELAY_MS),$(comma)"delay_ms":$(DELAY_MS))}' \
		-w ' (HTTP %{http_code})\n' \
		$(SIM_ADMIN)/devices/$(DEVICE)/fault

## temp: drive the simulated temperature: HOLD=31 | RAMP=25 RATE=0.5 | WALK=1
temp: sim-admin
	$(if $(HOLD)$(RAMP)$(WALK),,$(error one of HOLD=31, RAMP=25 RATE=0.5 or WALK=1 is required))
	$(if $(RAMP),$(call require,RATE,RATE=<°C per second> with RAMP))
	@curl -sS -X PUT -H 'Content-Type: application/json' \
		-d '$(if $(HOLD),{"mode":"hold"$(comma)"value":$(HOLD)},$(if $(RAMP),{"mode":"ramp"$(comma)"to":$(RAMP)$(comma)"per_second":$(RATE)},{"mode":"walk"}))' \
		-w ' (HTTP %{http_code})\n' $(SIM_TEMPERATURE)

## sweep: FROM (below the Band) → TO (above it) → FROM at RATE °C/s, then walk
sweep: sim-admin
	$(call require,FROM,FROM=<°C below the Band>)
	$(call require,TO,TO=<°C above the Band>)
	$(call require,RATE,RATE=<°C per second>)
	@SIM_TEMPERATURE=$(SIM_TEMPERATURE) ./scripts/sweep.sh $(FROM) $(TO) $(RATE)

# sim-admin: the targets above need the admin API's host port from .env.
sim-admin:
	$(call require,SIM_ADMIN_HOST_PORT,missing from .env (copy .env.example to .env, or run make env))
