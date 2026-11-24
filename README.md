# Plantwatch

An operator console and Go backend for simulated industrial devices on Modbus TCP: live values, relay control and automatic fan control.

> **Status:** early skeleton. The Go backend starts against Postgres, migrates its schema, and serves health probes. The Simulator serves the temperature/humidity Sensor over Modbus TCP, and the backend Polls it every second and stores each Measurement. The React UI, auth, and metrics land in later steps. The full README (architecture, register map, API, credentials, trade-offs) comes with the Core release.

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
| `modbus-sim` | 5020 on `127.0.0.1` only (`MODBUS_SENSOR_HOST_PORT`) | The Simulator: the Sensor over Modbus TCP |
| `migrate` | — | One-shot: applies migrations, then exits; `backend` starts only if it succeeds |

The backend uses host port 18080 rather than 8080, because 8080 is often already taken on development machines. Change it in `backend/.env`.

| Endpoint | Meaning |
|---|---|
| `GET /healthz` | 200 while the process is up (never checks dependencies) |
| `GET /readyz` | 200 when the database answers, 503 otherwise |
| `GET /api/measurements/latest` | The newest Measurement per Device and Quantity, e.g. `[{"device":"sensor","quantity":"temperature","value":26.4,"unit":"°C","measured_at":"…"}]`; `[]` before the first Poll (unauthenticated until auth lands) |

Responses carry their meaning in the status code. Error details are logged, never sent to the client.

## Simulator

The Simulator (`modbus-sim`) is a separate process that hosts the simulated Devices and answers for them over real Modbus TCP. The backend only ever reaches them through a socket. Each Device has **its own port**, like real instruments at separate network addresses. That lets a fault on one Device leave the others untouched. Each Device also answers only to its configured **unit ID**. A request for any other unit ID gets exception `0x0B` (gateway target device failed to respond).

### Sensor (temperature / humidity)

Consecutive measurements must look like a real room: drifting, never jumping. The Sensor therefore follows a **bounded random walk**:

| Parameter | Value |
|---|---|
| Temperature range | 18–35 °C |
| Humidity range | 30–80 % RH |
| Start | Middle of each range: 26.5 °C, 55 % RH |
| Largest change per tick | ±0.2 °C, ±0.5 % RH (uniformly random) |
| Tick | `SIM_SENSOR_TICK` (1 s) |
| At a bound | The move is reflected back inside by the overshoot, so the value never sticks to an edge and never moves more than one step |

A background ticker updates the values under a lock; the Modbus server reads the latest values.

### Register map

| Device | Port | Unit ID | Object | Address | Holds | Encoding |
|---|---|---|---|---|---|---|
| Sensor | `MODBUS_SENSOR_PORT` (5020) | `MODBUS_SENSOR_UNIT_ID` (1) | Input register | 0 | Temperature | °C × 10, signed 16-bit two's complement (−12.3 °C → `0xFF85`) |
| Sensor | 〃 | 〃 | Input register | 1 | Humidity | % RH × 10, unsigned |

Reading an address outside the map returns `illegal data address`. Asking for an object type the Device doesn't have (coils, discrete inputs, holding registers) returns `illegal function`.

## Assumptions

- **Modbus is implemented with a library** (`github.com/simonvetter/modbus`) rather than by hand. We judged that a hand-written server and client, hardened against the malformed frames that fault injection sends, would cost 3–4 hours. The same library on both sides keeps encoding identical. Raw protocol work still happens in the fault proxy, which manipulates Modbus frames byte by byte.

## Polling

The backend keeps one long-lived Modbus connection per Device and Polls it every `MODBUS_POLL_INTERVAL` (1 s). Each Poll reads the Device's registers in one request, bounded by `MODBUS_REQUEST_TIMEOUT` (500 ms). The values become Measurements that share one timestamp, the backend's UTC clock when the read completed. A failed Poll is logged (`device_poll_failed`), and the connection is reopened on the next Poll. Reconnecting is bounded by the same timeout. The library's own connect would wait up to 5 s, so the backend checks reachability first.

Pollers hand each Poll's Measurements over a bounded queue to a single recorder that writes them to Postgres. **Polling never waits for storage:** if the database falls behind and the queue (64 Polls) is full, that Poll's Measurements are dropped with a `measurements_dropped` warning rather than delaying the next Poll. On shutdown the pollers stop first, then the recorder writes whatever is still queued.

## Make targets

| Target | Does |
|---|---|
| `make env` | Create `.env` files and the root `.env` link (never overwrites) |
| `make up` / `make down` | Build and start / stop the stack |
| `make test` | `go test -race ./...` in `backend/`, including database tests against a throwaway Postgres (Docker required; `go test -short` skips them) |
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
