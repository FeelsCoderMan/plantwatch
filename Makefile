# The whole stack's targets. Each system has its own Makefile (backend/,
# frontend/, identity/); any of their targets runs from here as
# <system>-<target>, and they mix in one call:
#   make backend-test frontend-lint identity-test
#   make backend-fault MODE=drop DEVICE=sensor
.PHONY: env up down test lint

SYSTEMS := backend frontend identity

## env: write a new .env from .env.example with generated secrets (asks before replacing .env and the stack's data)
env:
	@./scripts/make-env.sh

## up: build and start the whole stack
up:
	docker compose up --build

## down: stop the stack
down:
	docker compose down

## test: every system's tests
test: $(addsuffix -test,$(SYSTEMS))

## lint: every system's lint and type checks
lint: $(addsuffix -lint,$(SYSTEMS))

## <system>-<target>: run <target> from that system's Makefile
backend-%:
	@$(MAKE) --no-print-directory -C backend $*

frontend-%:
	@$(MAKE) --no-print-directory -C frontend $*

identity-%:
	@$(MAKE) --no-print-directory -C identity $*
