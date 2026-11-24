# Plantwatch

An operator console and Go backend for simulated industrial devices on Modbus TCP: live values, relay control and automatic fan control.

> **Status:** early skeleton. The Go backend starts against Postgres, migrates its schema, and serves health probes. Device simulators, the React UI, auth, and metrics land in later steps. The full README (architecture, register map, API, credentials, trade-offs) comes with the Core release.

## Run it

Requirements: Docker with Compose v2, `make`, `openssl`.

```sh
make env              # create backend/.env from backend/.env.example (generates secrets)
docker compose up     # or: make up (rebuilds images first)
```

`make env` never overwrites an existing `.env`. It fills every variable marked `# REQUIRED:` with a random value and links the repo-root `.env` to `backend/.env`. That way, Docker Compose and the containers read the same file: **`backend/.env` is the single source of truth**. Every setting is required, and nothing has a built-in default. Without `make env`, Compose stops with `run make env`.

## Services and ports

| Service | Host port | What it is |
|---|---|---|
| `backend` | **18080** (`BACKEND_HOST_PORT`) | Go HTTP server |
| `postgres` | 5432 on `127.0.0.1` only (`POSTGRES_HOST_PORT`) | Device database, published for local inspection |
| `migrate` | — | One-shot: applies migrations, then exits; `backend` starts only if it succeeds |

The backend uses host port 18080 rather than 8080, because 8080 is often already taken on development machines. Change it in `backend/.env`.

| Endpoint | Meaning |
|---|---|
| `GET /healthz` | 200 while the process is up (never checks dependencies) |
| `GET /readyz` | 200 when the database answers, 503 otherwise |

Responses carry their meaning in the status code. Error details are logged, never sent to the client.

## Make targets

| Target | Does |
|---|---|
| `make env` | Create `.env` files and the root `.env` link (never overwrites) |
| `make up` / `make down` | Build and start / stop the stack |
| `make test` | `go test -race ./...` in `backend/` |
| `make lint` | `golangci-lint` from its pinned Docker image |
| `make fmt` | `gofmt` the backend |
| `make migrate-up` / `make migrate-down` | Apply pending migrations / roll back the last one |

## Migration CLI

```sh
docker compose run --rm migrate --help        # all commands
docker compose run --rm migrate up --help     # one command's help and flags
```

## Logs

Every log line is structured, and JSON by default (`LOG_FORMAT=json|text`). Each event writes exactly one record, and every record carries an `event_name` (e.g. `http_request`, `database_connect_retry`), so you can filter and count failures by event.
