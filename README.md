# Plantwatch

An operator console and Go backend for simulated industrial devices on Modbus TCP: live values, relay control and automatic fan control.

> **Status:** early skeleton. The Go backend starts against Postgres, migrates its schema, and serves health probes. The Simulator serves the temperature/humidity Sensor over Modbus TCP; polling, the React UI, auth, and metrics land in later steps. The full README (architecture, register map, API, credentials, trade-offs) comes with the Core release.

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
