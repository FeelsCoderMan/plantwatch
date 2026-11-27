# The console's targets. From the repo root: make frontend-<target>.
.PHONY: test lint deps

# Checks run in the Dockerfile's own deps stage, so Node's version is written
# only there (ADR 0013). The source is mounted over it; node_modules stays the
# image's (an anonymous volume, seeded from the image).
DEPS_IMAGE := plantwatch-frontend-deps
RUN        := docker run --rm -v "$(CURDIR):/app" -v /app/node_modules $(DEPS_IMAGE)

## test: Vitest
test: deps
	$(RUN) npm test

## lint: type-check, ESLint and Prettier
lint: deps
	$(RUN) npm run lint

## deps: build the deps stage (Node and the locked packages)
deps:
	docker build --quiet --target deps -t $(DEPS_IMAGE) . >/dev/null
