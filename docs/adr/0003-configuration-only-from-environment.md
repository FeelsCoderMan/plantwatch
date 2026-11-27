# Configuration comes only from the environment, with no defaults in code

_Amended by [ADR 0013](0013-dockerfiles-own-build-and-run.md): each system's Dockerfile owns how its containers are built and started; `.env` stays the one place for values._

Every runtime setting is read from environment variables, and Go code has no fallback values: a missing or invalid variable is a startup error. On a config error the backend logs every problem at once, as JSON on stderr (because `LOG_FORMAT` may itself be the bad value), and exits with code 1. One repo-root `.env.example` lists every variable (it replaced per-app files, so a plain `cp .env.example .env && docker compose up` works). Compose substitutes `${…}` from the root `.env` and hands it to every container, so each value is defined once. Secrets sit under a `# REQUIRED:` comment with obviously dev-only placeholder values (`dev-only-…`), never real secrets. `make env` copies the file (never overwriting) and replaces each placeholder with a freshly generated random value.

## Considered Options

- **Working dev placeholders in `.env.example`**: **chosen later** (first rejected here). `cp .env.example .env && docker compose up` should start the stack on a fresh clone, and a hard fail outweighs the cost. The trade-off: known values sit in the repo. They are marked `dev-only-` so they can't pass for secrets, `make env` replaces every one, and the README says to use `make env` beyond a local demo. The "must be filled" rule still holds: an empty value is still an error.
- **Placeholders like `<key>`**: a placeholder is a real string to the loader, so it would be accepted as the key unless special-cased; an empty value fails naturally.
