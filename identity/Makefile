# The identity service's targets. From the repo root: make identity-<target>.
.PHONY: test lint

# The Docker the tests start Postgres in: an explicit DOCKER_HOST, or the
# active Docker context's endpoint (e.g. Docker Desktop's own socket).
DOCKER_HOST ?= $(shell docker context inspect --format '{{.Endpoints.docker.Host}}' 2>/dev/null)

## test: the tests against a throwaway Postgres (needs Docker and uv)
test:
	DOCKER_HOST="$(DOCKER_HOST)" TESTCONTAINERS_RYUK_DISABLED=true uv run python -m pytest

## lint: ruff (lint and format), the import layers and mypy --strict (needs uv)
# mypy loads Django's settings, which read the environment and the signing key:
# it gets the test values and a throwaway key kept in .lint-keys/ (gitignored,
# never in an image; made once, never a real key).
lint:
	uv run ruff check . && uv run ruff format --check . && uv run lint-imports
	export IDENTITY_PRIVATE_KEY_PATH=.lint-keys/private.pem IDENTITY_PUBLIC_KEY_PATH=.lint-keys/public.pem && \
		uv run python -m config.keygen && \
		env $$(uv run --quiet python -c "from testsupport.constants import LINT_ENV; print(' '.join(f'{k}={v}' for k, v in LINT_ENV.items()))") uv run mypy .
