# Plantwatch

An operator console and Go backend for simulated industrial devices on Modbus TCP: live values, relay control and automatic fan control.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/dashboard-dark.png">
  <img alt="The Plantwatch dashboard: Device status, live temperature and humidity, Fan control and the relays" src="docs/images/dashboard-light.png">
</picture>

**Contents:**

- [Short Description](#short-description)
- [Dependencies](#dependencies)
- [Quick Start](#quick-start)
- [Architecture](#architecture)
- [Design decisions](#design-decisions)
- [Conventions](#conventions)
- [Services and ports](#services-and-ports) (API, credentials, response rules)
- [Simulator](#simulator) (register map, Faults)
- [Metrics and Grafana](#metrics-and-grafana)
- [Fan control](#fan-control)
- [Assumptions](#assumptions)
- [Polling](#polling)
- [Live updates](#live-updates)
- [Console](#console-frontend)
- [Make targets](#make-targets)
- [Migration CLI](#migration-cli)
- [Logs](#logs)
- [Running the tests](#running-the-tests)
- [Known limitations](#known-limitations)
- [Roadmap](#roadmap)
- [AI usage](AI_USAGE.md)
- [License](#license)

## Short Description

Backend implemented with golang polls a separated Modbus Simulator over real sockets, stores every measurement into postgres and pushes it live to frontend implemented with React.js. In simulator, fan control switches fans from the temperature with hysteresis, by rules set in configuration. Operators switch relays with read-back confirmation, every action and status change lands in an Event log, and Prometheus and Grafana watch it all. Sign-in issues a JWT, and every route checks the specific Capability it needs. Capabilities are granted from admin console implemented by django framework.

## Dependencies

- Docker with Compose v2
- make
- openssl

## Quick Start

```sh
make env
docker compose up                 # .env with freshly generated secrets
```

make env command allows project to apply copy operation from .env.example to .env and generate environment values that are randomized since it is sensitive. If a `.env` or the stack's containers and volumes already exist, it lists them and asks before replacing them: Postgres keeps the password it was created with, so new secrets need new databases, and answering yes deletes the stack's data. Docker must be running.

**NOTE:** Quick start is tested on Linux/Fedora distribution and Git Bash with Windows 11. There is known-issue where docker compose initializes containers but grafana is building up later in Windows. Therefore, it is expected that after logging into the control panel, clicking grafana link might not work for 3-5 minutes. Then it will be ready.

Then open the console at <http://localhost:13000> and sign in (see [Test credentials](#test-credentials-and-capabilities)). Grafana is at <http://localhost:13001>. Admin console is at <http://localhost:13000/admin/>.

To make a Device faulty while the stack runs, inject a Fault into it (see [Faults](#faults)):

```sh
make backend-fault MODE=drop DEVICE=sensor                # the Sensor stops answering
make backend-fault MODE=delay DEVICE=sensor DELAY_MS=1000 # answers too late (timeout)
make backend-fault MODE=corrupt DEVICE=relay_card         # the relay card answers malformed frames
make backend-fault MODE=none DEVICE=sensor                # clear it: the Device recovers by itself
```

`DEVICE` is `sensor` or `relay_card`, and `MODE` is `drop`, `delay` (needs `DELAY_MS`), `corrupt` or `none`. The console's Device strip shows the Device going Degraded, then Offline, and each change lands in the Events tab.

To see Fan control switch the fan, drive the Sensor's temperature (see [Driving the temperature](#driving-the-temperature)):

```sh
make backend-temp HOLD=31                      # hold at 31 °C: above the Band, so Fan 1 turns on in Auto
make backend-temp RAMP=25 RATE=0.5             # move to 25 °C at 0.5 °C/s, then hold: Fan 1 turns off below 27 °C
make backend-temp WALK=1                       # back to the normal random walk
make backend-sweep FROM=25 TO=32 RATE=0.5      # 25 → 32 → 25 °C: one switch on and one off
```

Fan control acts only while its Mode is Auto (the default; see [Fan control](#fan-control)). Each switch lands in the Events tab, and in the backend's log: `docker compose logs -f backend | grep fan_auto_switched`. Every other make rule is listed in [Make targets](#make-targets).

## Architecture

```mermaid
flowchart LR
  browser([Browser]) -->|"HTTP, WebSocket"| frontend["frontend<br/>nginx + React console"]
  frontend -->|"/api, /api/ws"| backend["backend (Go)<br/>polling · Fan control · Event log · REST + WebSocket"]
  frontend -->|"/api/auth, /api/users, /admin"| identity["identity (Django)<br/>users · Capability grants · RS256 tokens"]
  identity --> idb[("identity-postgres<br/>users, grants")]
  keys["identity-keys (one-shot)"] -.->|"private key"| identity
  keys -.->|"public key only"| backend
  backend -->|"Modbus TCP<br/>5020 Sensor, 5021 relay card"| proxy["fault proxies"]
  proxy --> sim["modbus-sim<br/>simulated Devices"]
  backend --> db[("Postgres<br/>Measurements, Events,<br/>Fan control")]
  migrate["migrate (one-shot)"] --> db
  backend -.->|"same Go module"| migrate
  prometheus["Prometheus"] -->|"scrapes /metrics"| backend
  backend -->|"one fixed query:<br/>poll success"| prometheus
  grafana["Grafana<br/>Plant overview"] --> prometheus
  you([make backend-fault / backend-temp]) -->|"admin API"| proxy
```

The identity service signs every session token with a private key only it holds; the backend checks them with the public key alone and never calls identity on a request, so an identity outage can't stop the device backend or end a session already issued ([Sessions](#sessions-and-revocation)). The backend, its one-shot `migrate` job and the Simulator are three binaries built from one Go module (`backend/cmd/server`, `migrate`, `modbus-sim`), so the backend and the Simulator read the same register map. They meet only over Modbus TCP sockets. Each Device has its own port, behind a proxy that can inject Faults on the wire.

**Identity layers** (`identity/`, Django). The same one-way rule, enforced by import-linter:

| Package | Holds |
| --- | --- |
| `access/` | The domain: the Capability catalog and presets, `User`, `CapabilityGrant`, `AccountChange`, the grant rules, sessions and tokens, the seed command, and the Django admin |
| `api/` | HTTP only: the sign-in endpoints, cookies, the Origin check, the error shape. Imports `access`, never the reverse |
| `config/` | Settings (from the environment only), routing, request logging, the key generator: the composition root |

**Backend layers** (`backend/internal`). The folder says what role a package has; the package name says which part of the plant, or which technology, it covers. In handler → service → repository terms: handlers are `transport/httpapi`, services are `service/`, repositories are `repository/` (ADR 0012).

| Layer | Holds | Examples |
| --- | --- | --- |
| `domain/` | The plant's types and rules; standard library only, no I/O | `device` (status, health, backoff), `measurement`, `registers` (the register map), `access` (the Capability catalog, a session's Identity), `audit` (Events), `control` (the hysteresis rule) |
| `service/` | Use cases: orchestration, goroutines, queues. Each declares the interfaces it needs | `polling` (one `Loop` for every Device), `ingest`, `journal`, `fancontrol` (sign-in lives in the identity service) |
| `repository/` | One repository per database table (GORM), satisfying those interfaces | `Measurements`, `Events`, `FanControl` |
| `adapter/` | One wrapper per outside system a service or handler calls | `modbusclient`, `tokens` (checks RS256 session tokens; can't issue one), `metrics`, `promquery` (Prometheus) |
| `infrastructure/` | Only what runs and sets up a technology | `postgres` (connect with retry, ping, close, `migrations/`) |
| `transport/` | How the outside world calls in; no business rules | `httpapi` (gin routes, middleware, WebSocket), `livehub` (fan-out to consoles) |
| `app/` | One package per binary: sets up infrastructure, builds repositories and adapters, hands them to the services and transport, runs them | `server`, `modbussim`, `migrate` |
| `pkg/` | The plant-agnostic toolkit used across the project | `logger`, `env`, `apperror`, `httperror`, `httpserver` |
| `config/` | Environment → typed settings for each binary; imported only by `cmd` and `app` | |
| `simulator/` | The stand-in hardware: a separate application, outside the plant's layers | the Devices' models, Modbus servers, fault proxy, admin API |

**Frontend layers** (`frontend/src`), enforced by ESLint the same way: `lib ← api ← live ← features ← app`.

| Folder | Holds |
| --- | --- |
| `lib/` | Plain helpers and shared vocabulary: formatting, time, theme storage, labels several features show |
| `api/` | Transport, zod schemas (everything from the network is validated here), errors, the messages table, one module per endpoint |
| `live/` | The console's one store: `LiveFeed`, a facade over the WebSocket connection, the back-fill and the store, plus the pure reducers of the live state |
| `components/`, `hooks/` | What two or more features share (`ThemeProvider`, `useNow`) |
| `features/<name>` | One thing an operator sees or does: devices, measurements (with the Trend), relays, fan-control, events, session, theme. **Features never import each other** |
| `app/` | The shell that composes the features |

## Design decisions

| Decision | Why |
| --- | --- |
| **One Go module** for the backend and the Simulator, as separate binaries | Both import the same register map, its single source of truth. They still talk only over real sockets |
| **One Modbus port per Device** (instead of one port with disjoint ranges) | Faults work per connection: on a shared port, faulting the Sensor would take the relay card down too |
| **Faults come from a TCP proxy** in front of each Device | Real bytes on the wire: dropped connections, and held-back or malformed frames, which a Modbus handler can't produce |
| **A Modbus library** (`simonvetter/modbus`) on both sides | Hand-rolling a client hardened against malformed frames would cost 3–4 h. One library keeps encoding identical on both sides, and the proxy still works at the byte level |
| **HTTP with gin** | Route groups make each resource and its Capability guard read as one block (`HandlerGroup`). Its middleware chain carries request logging, recovery and the Origin check. The route-table test lists every mounted route from the engine, so no route ships unguarded |
| **PostgreSQL** (not TimescaleDB or InfluxDB) | One container holds the time series, Events and configuration; users and their grants live in the identity service's own database. At 1 Hz and a few series (about 170k rows a day), plain Postgres is enough, with an index on device, quantity and time |
| **GORM with an explicit, append-only migration chain** (gormigrate; no AutoMigrate, no raw SQL) | Fresh and upgraded databases run the same chain, and a mistake fails loudly instead of being skipped |
| **Configuration only from the environment**, with no defaults in code | A missing value is a startup error that names it, never a silent fallback |
| **Dockerfiles own build and run; `.env` owns every value** (three Dockerfiles, one compose file) | A version, start command or healthcheck is changed in one Dockerfile, a value in `.env`. Postgres, Prometheus and Grafana are targets of the backend's and identity's Dockerfiles, so even their versions are written once; tests start the database image their Dockerfile names, and guard tests keep `go.mod` and `.python-version` in step (ADR 0013) |
| **Polling never waits for storage** | A full queue drops that Poll's batch with a warning. A blocked poller would poll late and make a healthy Device look Degraded |
| **Device status in memory; its changes recorded as Events** | Status is rebuilt within one Poll after a restart, and every change is in the Event log. See [Known limitations](#known-limitations) |
| **The session in an HttpOnly cookie** (not browser storage) | Page script can never read it, and the WebSocket upgrade carries it. CSRF is handled by `SameSite=Strict` plus an `Origin` check on every state-changing request |
| **Capabilities, not roles, in the token** | Roles are named sets of Capabilities, and every route checks the specific Capability it needs. \"Viewer\", \"Operator\" and \"Admin\" exist only as presets that create grants; nothing stores a role, so nothing can disagree with the grants |
| **A separate Django identity service, RS256 tokens** | Users and grants are its only concern; the backend keeps every device rule. Only identity holds the private key, so the backend can check every token without being able to mint one, and without a request-time call: an identity outage doesn't end sessions already issued |
| **Short access tokens, refreshed** (5 min; a session lasts 8 h from sign-in) | A revoked Capability is gone at the next refresh, within 5 minutes, without the backend asking anyone on each request |
| **Fan control rules come from configuration; only their settings change at runtime** (`FAN_CONTROL_RULES`) | Which relay drives which fan is the cabinet's wiring, an installer's change, not an operator's. Operators change the rule's Mode and Band from the console. One rule for now; the backend already runs several ([To extend](#to-extend-several-rules)), where a Channel may carry several rules only if their Bands can never ask it for on and off at once (ADR 0014) |
| **Fan control acts only on fresh data**, through the operator's path | It holds without a fresh temperature, or while the relay card isn't Online. It switches with the same coil write and read-back an operator uses |
| **Layered packages with enforced import rules**, backend and frontend | The path says what role code has, and the linters catch a wrong turn before review does |
| **Patterns only where they remove something**: one polling loop for every Device, one constructor per Event type, typed tables for live messages and Event sentences, the Fan control form as a state machine | Each one replaced a growing `if` chain, a structure written twice, or a long parameter list. A pattern is added only when a second variant exists or is scheduled |

## Conventions

- **Errors:** a failure that reaches the client is an application error with a kind (one HTTP status). Only when the status is ambiguous (a `400`) does it add error codes. It never carries messages, SQL or stack traces. The console turns statuses and codes into sentences from one table.
- **Logging:** there is one logger. Every record carries an `event_name`, and each event is logged exactly once (an HTTP request is one `http_request` record).
- **No raw SQL**, in code or tests: GORM's API only.
- **Tests are table-driven** (Go: `map[string]struct` cases compared with `cmp.Diff`; TypeScript: `it.each`), and they test through each module's public interface. The console's tests fake the backend at the network with MSW.
- **Constants:** each package keeps its constants in one file (`constants.go`, `constants.ts`), each with a comment.

## Services and ports

| Service | Host port | What it is |
| --- | --- | --- |
| `frontend` | **13000** (`FRONTEND_HOST_PORT`) | The operator console (React, served by nginx, which proxies `/api` to the backend) |
| `backend` | **18080** on `127.0.0.1` only (`BACKEND_HOST_PORT`) | Go HTTP server, and `/metrics` for Prometheus |
| `postgres` | 5432 on `127.0.0.1` only (`POSTGRES_HOST_PORT`) | Device database, published for local inspection |
| `modbus-sim` | 5020 and 5021 on `127.0.0.1` only (`MODBUS_SENSOR_HOST_PORT`, `MODBUS_RELAY_HOST_PORT`) | The Simulator: the Sensor and the relay card over Modbus TCP, each through its own fault proxy |
| `modbus-sim` admin API | 8081 on `127.0.0.1` only (`SIM_ADMIN_HOST_PORT`) | Fault injection, a test and demo tool (see [Faults](#faults)); not behind nginx, unauthenticated |
| `migrate` | — | One-shot: applies migrations, then exits; `backend` starts only if it succeeds |
| `prometheus` | 9090 on `127.0.0.1` only (`PROMETHEUS_HOST_PORT`) | Scrapes the backend's `/metrics` every 5 s, keeps 2 days |
| `grafana` | **13001** on `127.0.0.1` only (`GRAFANA_HOST_PORT`) | The Plant overview dashboard; anonymous viewing, `admin` to edit (see [Metrics and Grafana](#metrics-and-grafana)) |
| `identity` | — (not published; `IDENTITY_HTTP_PORT` inside the network) | The identity service (`identity/`, Django): users, Capability grants, RS256 sign-in tokens, and the Django admin. nginx routes `/api/auth/`, `/api/users/`, `/admin/` and `/static/` to it on the console's own origin |
| `identity-postgres` | 5433 on `127.0.0.1` only (`IDENTITY_POSTGRES_HOST_PORT`) | The identity service's own database, in its own container, so a bad migration in one leaves the other alone |
| `identity-keys` | — | One-shot: makes the token signing keypair on first start and never replaces it. The private key lives in a volume only `identity` mounts; the public key in one only the Go backend mounts. Nothing is committed |
| `identity-migrate` | — | One-shot: applies the identity migrations, then creates the demo accounts (`admin`, `operator`, `viewer`) if they don't exist yet, so a restart never undoes an admin's changes |

The backend uses host port 18080 rather than 8080, because 8080 is often already taken on development machines. Change it in `.env`.

| Endpoint | Needs | Meaning |
| --- | --- | --- |
| `GET /healthz` | public | 200 while the process is up (never checks dependencies) |
| `GET /readyz` | public | 200 when the database answers, 503 otherwise |
| `GET /api/measurements/latest` | `read:sensor` | The newest Measurement per Device and Quantity, e.g. `[{"device":"sensor","quantity":"temperature","value":26.4,"unit":"°C","measured_at":"…"}]`; `[]` before the first Poll |
| `GET /api/measurements?from=&to=[&device=][&quantity=]` | `read:sensor` | Every Measurement in `[from, to)` (RFC 3339; both required; at most 1 hour), oldest first, same shape as `/latest` |
| `GET /api/devices` | `read:device_status` | Every Device's health: `[{"device":"sensor","status":"offline","last_seen":"…","last_error":"timeout","last_error_at":"…"}]`. `status` is `unknown`, `online`, `degraded` or `offline`; `last_seen` is null until the first successful Poll; `last_error`/`last_error_at` are null until the first failure and kept after recovery |
| `GET /api/relays` | `read:relay` | Every Channel's last read state: `[{"channel":1,"label":"Fan 1","on":true},…]`; `on` is null while the relay card isn't Online |
| `POST /api/relays/{channel}` | `write:relay` | Switch Channel 1–8: `{"on":true}`. The backend writes the coil, reads it back, and answers only the confirmed `{"channel","label","on"}`. Failures: `502` with `relay_unreachable`, `relay_rejected` or `readback_mismatch`; `404` for no such Channel; `409` `auto_control_active` for a Channel a [Fan control](#fan-control) rule in Auto drives. Each attempt is recorded as an Event |
| `GET /api/metrics/poll-success` | `read:device_status` | Each Device's share of Polls answered over the last 5 minutes, which the backend asks Prometheus for: `[{"device":"sensor","ratio":0.997}]`; `ratio` is null while Prometheus has no number; `503` if Prometheus can't be reached within 2 s |
| `GET /api/fan-control` | `read:relay` | Every Fan control rule, in configured order, with the fan Channels it drives and its settings: `[{"rule":"fan-1","channels":[{"channel":1,"label":"Fan 1"}],"mode":"auto","lower":27,"upper":30,"version":0,"updated_by":null,"updated_at":null}]`; who saved them and when are null until the first save. Versions count per rule |
| `PUT /api/fan-control/{rule}` | `write:thresholds` | Change one rule: `{"mode":"auto"\|"manual","lower":27,"upper":30,"version":0}`, where `version` is the one the editor started from. Answers that rule's saved settings (an unchanged save records nothing). `404` for a rule not configured. `409` `settings_changed` if someone saved since: nothing changes; read them again and decide. `409` `rules_conflict` if the Band would conflict with another rule sharing a fan Channel (some temperature above one Band and below the other), whatever the Modes: nothing changes. It can happen only with several rules ([To extend](#to-extend-several-rules)). `400` field errors: `band_too_narrow` (`upper`: less than 0.5 °C above `lower`), `out_of_range` (outside 18–35 °C), `too_precise` (more than one decimal), `invalid_mode`, `required` |
| `GET /api/events?limit=` | `read:events` | The newest Events (default 50, 1–200), newest first: `[{"id","at","type","actor","device","details":{…}}]` |
| `GET /api/ws` | any one of `read:sensor`, `read:device_status`, `read:relay`, `read:events` | WebSocket of live updates, each message sent only to a session holding its type's Capability (`measurements` `read:sensor`; `device_status` `read:device_status`; `relay_states` and `fan_control` `read:relay`; `event` `read:events`): every Poll as one text message, `{"type":"measurements","data":[…]}`, each element shaped like `/latest`'s. Each Device status change is pushed as `{"type":"device_status","data":{…}}`, shaped like one `/api/devices` element; changed relay states as `{"type":"relay_states","data":[…]}`, shaped like `/api/relays`; each new Event as `{"type":"event","data":{…}}`, shaped like one `/api/events` element; a Fan control change as `{"type":"fan_control","data":{…}}`, shaped like one `/api/fan-control` element (one rule). Clients ignore types they don't know |

**Identity service endpoints** (served by `identity`, through nginx on the console's origin):

| Endpoint | Needs | Meaning |
| --- | --- | --- |
| `POST /api/auth/login` | public | Sign in: `{"username","password"}`. Sets both session cookies and answers `{"username","perms":[…],"expires_at":"…"}` (`expires_at`: the access token's end). A wrong username or password is the same bare `401`; a missing field is `400` with `required`, a body that isn't a JSON object `400` `invalid_json` |
| `POST /api/auth/refresh` | the refresh cookie | A new access token with the grants read again, and a new refresh token (the used one is refused from then on); the same answer as sign-in. Refused: a bare `401` that clears both cookies |
| `POST /api/auth/logout` | public | Sign out: ends the refresh token and clears both cookies; bare `204` |
| `GET /api/auth/me` | the access cookie | Who is signed in: the same object as sign-in answers |
| `GET /api/users/catalog` | `read:users` | Every Capability in catalog order, with its plain label and group (`see`, `control`, `users`), and the presets: `{"capabilities":[{"capability","label","group"}],"presets":[{"preset","label","capabilities":[…]}]}` |
| `GET /api/users` | `read:users` | Every user, by username: `[{"username","active","capabilities":[…],"version"}]`. `version` goes up with every grant or revoke, wherever it's made (the Django admin too) |
| `GET /api/users/{username}` | `read:users` | One user, the same shape; `404` if there's none |
| `POST /api/users` | `write:users` | Creates a user holding nothing yet: `{"username","password"}` → `201` with the user (version 0). `400`: `username_taken` (any letter case; `catalog` is reserved), `invalid_username`, `required`, and the password rules, all that apply at once: `password_too_short`, `password_too_common`, `password_entirely_numeric`, `password_too_similar` (`password_rejected` for a rule added later) |
| `PUT /api/users/{username}/capabilities` | `write:users` | `{"capabilities":[…],"version"}`: grants and revokes so the user holds exactly these, all recorded at one moment, if nobody changed them since `version`; an unchanged set records nothing. `409`: `capabilities_changed` (someone else saved since; read the user again), `cannot_change_own_management` (your own `write:users`), `last_user_manager`. `400`, all that apply at once: `required`, `invalid_capabilities` (not a list of names), `invalid_version` (not a whole number), `unknown_capability` |
| `POST /api/users/{username}/password` | `write:users` | `{"password"}` → `204`; the user's sessions end (out within 5 minutes). `400`: the password codes above |
| `POST /api/users/{username}/deactivate` | `write:users` | Turns the account off and ends its sessions; answers the user. `409`: `cannot_deactivate_self`, `last_user_manager` |
| `POST /api/users/{username}/reactivate` | `write:users` | Turns it on again; old sessions stay ended. Answers the user |
| `GET /api/users/{username}/history?before=&limit=` | `read:users` | Newest first, up to `limit` (1–50, default 50) older than `before`, never splitting one save across pages: `[{"at","kind","by","capability"}]`, `at` to the microsecond (the next page's `before`), `kind` one of `created`, `granted`, `revoked`, `deactivated`, `reactivated`, `password_reset`, `by` `null` for the seed. `400`: `invalid_limit`, `invalid_timestamp` |
| `GET /admin/` | an admin | The Django admin: users, their Capability grants (grant, Revoke, never delete), and read-only grant and account-change histories |

Every `/api/users` request checks the caller's grants in the identity service's own database, so a revoked `read:users` or `write:users` is refused at once (`403`), even while the access token still lists it; a deactivated caller gets `401`.

### Test credentials and Capabilities

| Username | Password | Preset | May |
| --- | --- | --- | --- |
| `viewer` | `viewer-demo` (`SEED_VIEWER_PASSWORD`) | Viewer | every `read:*` Capability |
| `operator` | `operator-demo` (`SEED_OPERATOR_PASSWORD`) | Operator | every `read:*` and `write:*` Capability |
| `admin` | `IDENTITY_ADMIN_PASSWORD` in your `.env` (`make env` generates it) | Admin | everything an operator may, plus `read:users` and `write:users`; also signs in to the Django admin at <http://localhost:13000/admin/> |

These are **demo accounts**, created once by the identity service (passwords hashed with Django's default hasher) when they don't exist yet: a restart never undoes a revocation or a password change made in the admin. Change them for any real deployment. A preset is only a shortcut that creates grants; what a user may do is their grants alone. The admin is Django's own `is_staff`/`is_superuser` rather than a custom `is_platform_admin` flag, because the admin site already checks `is_staff`, and a second flag could disagree with it. The Capability catalog: `read:sensor`, `read:relay`, `read:thermocouple`, `read:events`, `read:device_status`, `write:relay`, `write:thresholds`, `write:reset`; the identity service adds `read:users` and `write:users` for managing users. `read:fan_speed` and `write:fan_speed` capabilities are not present since variable fan speed is not implemented. Therefore, changing fan's mode or its rule from frontend depends on `read:relay` and `write:relay`. This decision was made because relay is directly related with fan.

<a id="sessions-and-revocation"></a>**Sessions and revocation.** Signing in sets two **HttpOnly, `SameSite=Strict` cookies**: `plantwatch_session` (path `/api`), an RS256 access token valid for `ACCESS_TOKEN_TTL` (5 min), and `plantwatch_refresh` (path `/api/auth`), which ends the session 8 hours after sign-in (`REFRESH_TOKEN_TTL`; refreshing never extends it). The backend accepts only an access token the identity service signed for it (`iss` `plantwatch-identity`, `aud` `plantwatch-backend`, `token_type` `access`, unexpired), checked against the public key it reads at start (`JWT_PUBLIC_KEY_PATH`); it refuses to start without that key. The console refreshes the access token at 80% of its life, and after any `401` refreshes once and retries; a refreshed session reconnects the live updates quietly. **A revoked Capability is gone at the next refresh, so within 5 minutes**; signing out ends the refresh token at once, while an access token already issued lives out its minutes. Script on the page can never read it, and the WebSocket sends it on its upgrade. No valid session gets a bare `401`; a session without the route's Capability gets a bare `403`. Every state-changing request (`POST`, `PUT`, `PATCH`, `DELETE`) must carry an `Origin` whose host and port match the host it was sent to, or it gets a bare `403` (CSRF); the check runs before routing, so a state-changing request to an unknown path from elsewhere also answers `403`, not `404`. A sign-in body larger than 4 KB is refused unread (`400`, `invalid_json`). The live WebSocket is closed with code `4401` when its access token expires (the console refreshes, then reconnects). From the command line:

```sh
curl -s -c jar -H 'Origin: http://localhost:13000' -d '{"username":"operator","password":"operator-demo"}' http://localhost:13000/api/auth/login
curl -s -b jar http://localhost:13000/api/devices
```

**Seeing a revocation take effect:** sign in to the console as `operator`; in <http://localhost:13000/admin/> (as `admin`) open the user `operator`, tick **Revoke** on *Switch relays* (`write:relay`) and save. Within 5 minutes the console's relay buttons disappear without a reload, and a relay switch with that session gets `403`. For a quicker demo set `ACCESS_TOKEN_TTL=1m` in `.env` and run `docker compose up -d identity`. Every grant and revoke, with who did it and when, is in the admin's *Capability grants* list.

Upgrading an older `.env`: run `make env` again for a new one with every current variable (it asks first, and removes the stack's data).

Known limits: sign-in has no rate limiting; `SESSION_COOKIE_SECURE` is `false` because the stack serves plain HTTP (set it `true` behind HTTPS).

**Response rules.** A success returns the payload and nothing else. A failure returns its status code. When the status alone can't say what went wrong (a `400`), the body adds **error codes, never messages**: one problem is an object, several are an array.

```json
{"field": "to", "error_code": "invalid_timestamp"}
[{"field": "from", "error_code": "invalid_timestamp"}, {"field": "to", "error_code": "required"}]
```

| Error code (400) | Meaning |
| --- | --- |
| `required` | A required parameter or field is missing (`field` names it) |
| `invalid_timestamp` | A time isn't RFC 3339 (`field` names it) |
| `window_not_increasing` | `from` is not before `to` |
| `window_too_long` | The window is longer than 1 hour |
| `invalid_json` | A request body isn't the JSON object expected |
| `invalid_limit` | `limit` isn't a number from 1 to 200 (`field`: `limit`) |

| Relay error code (`502`) | Meaning |
| --- | --- |
| `relay_unreachable` | The relay card didn't answer, or too slowly |
| `relay_rejected` | The relay card refused the write (a Modbus exception) |
| `readback_mismatch` | The card answered, but reading the coil back shows the old state |

**Event types.** Each Event has an Actor (a username, or `system`) and `details` by type: `relay_switched` `{channel, label, on}`; `relay_switch_failed` `{channel, label, wanted, error_code}`; `device_status_changed` `{from, to, last_error}` (Actor `system`); `fan_auto_switched` `{rule, channel, label, on, temperature, threshold}` (Actor `system`: a Fan control rule switched a fan, with the temperature that crossed its threshold; `rule` is absent from Events recorded before rules had ids); `fan_control_changed` `{rule, from: {mode, lower, upper}, to: {…}}` (who changed which rule, from what to what: the settings' history). Events are kept forever. Each stored Event is also one backend log line (`event_name` `event_recorded`, with `event_id`, `type`, `actor`, `device` and `details`), except a Device status change, which polling logs as it happens (`device status changed`, with its cause); follow both with `docker compose logs -f backend | grep -E 'event_recorded|device_status_changed'`. An operator's Event is written within the request; status Events go through a bounded queue (64), so a slow database never delays a Poll.

| Device error code (`last_error`) | Meaning |
| --- | --- |
| `timeout` | No answer within `MODBUS_REQUEST_TIMEOUT` |
| `connection_failed` | Couldn't connect, or the connection was dropped mid-request |
| `malformed_response` | The answer wasn't a valid Modbus response |
| `modbus_exception` | The Device answered with a Modbus exception |
| `out_of_range` | A value outside the Device's specified range (see [Register map](#register-map)) |

Every other failure (`404`, `500`, `503`, …) is the status code alone. Error details are logged, never sent to the client. Every response carries an **`X-Request-ID`**, the caller's own if it's safe to log, otherwise a generated one. The same ID appears as `request_id` on the request's single `http_request` log record.

## Simulator

The Simulator (`modbus-sim`) is a separate process that hosts the simulated Devices and answers for them over real Modbus TCP. The backend only ever reaches them through a socket. Each Device has **its own port**, like real instruments at separate network addresses. That lets a fault on one Device leave the others untouched. Each Device also answers only to its configured **unit ID**. A request for any other unit ID gets exception `0x0B` (gateway target device failed to respond).

### Sensor (temperature / humidity)

Consecutive measurements must look like a real room: drifting, never jumping. The Sensor therefore follows a **bounded random walk**:

| Parameter | Value |
| --- | --- |
| Temperature range | 18–35 °C |
| Humidity range | 30–80 % RH |
| Start | Middle of each range: 26.5 °C, 55 % RH |
| Largest change per tick | ±0.2 °C, ±0.5 % RH (uniformly random) |
| Tick | `SIM_SENSOR_TICK` (1 s) |
| At a bound | The move is reflected back inside by the overshoot, so the value never sticks to an edge and never moves more than one step |

A background ticker updates the values under a lock; the Modbus server reads the latest values.

### Register map

| Device | Port | Unit ID | Object | Address | Holds | Encoding |
| --- | --- | --- | --- | --- | --- | --- |
| Sensor | `MODBUS_SENSOR_PORT` (5020) | `MODBUS_SENSOR_UNIT_ID` (1) | Input register | 0 | Temperature | °C × 10, signed 16-bit two's complement (−12.3 °C → `0xFF85`) |
| Sensor | 〃 | 〃 | Input register | 1 | Humidity | % RH × 10, unsigned |
| Relay card | `MODBUS_RELAY_PORT` (5021) | `MODBUS_RELAY_UNIT_ID` (2) | Coil | 0–7 | Channels 1–8 | 1 = on, 0 = off; all off when the Simulator starts |

The Sensor's **specified range** is −40 to 125 °C and 0 to 100 % RH. A reading outside it can't be a real measurement: the backend counts that Poll as failed (`out_of_range`) and stores nothing from it.

Channel labels come from `RELAY_LABELS` in `.env` (exactly 8, separated by commas, Channel 1 first): rename there and restart, no code change. The backend Polls the relay card every second like the Sensor, so it has its own Device status and a change made elsewhere (e.g. `mbpoll`) shows within a second.

Reading an address outside the map returns `illegal data address`. Asking for an object type the Device doesn't have (coils, discrete inputs, holding registers) returns `illegal function`.

### Faults

Each Device's public port is a **fault-injecting TCP proxy** in front of its Modbus server, so Faults are real bytes on the wire, not odd values. The admin API switches one Device's Fault:

| Mode | What the proxy does | What the backend records |
| --- | --- | --- |
| `none` | Passes everything through | — |
| `drop` | Closes the connection instead of answering | `connection_failed` |
| `delay` | Holds each response back by `delay_ms` (required, 1–60000; there is no default) | `timeout` once it exceeds the 500 ms request timeout; a short delay is just a slow Device |
| `corrupt` | Breaks each response's function code, so the frame is detectably malformed (Modbus TCP has no checksum, so altered data bytes would read as plausible wrong values) | `malformed_response` |

```sh
make backend-fault MODE=drop DEVICE=sensor              # fault the Sensor
make backend-fault MODE=drop DEVICE=relay_card
make backend-fault MODE=delay DEVICE=sensor DELAY_MS=300
make backend-fault MODE=none DEVICE=sensor              # clear it
curl -s 127.0.0.1:8081/devices/sensor/fault                     # read the current Fault
curl -s -X PUT 127.0.0.1:8081/devices/sensor/fault -d '{"mode":"corrupt"}'
```

### Driving the temperature

For trying [Fan control](#fan-control), the admin API also drives the Sensor's temperature (humidity keeps walking). The simulated room is **open loop**: the fan doesn't cool it, so a sweep behaves the same every time.

```sh
make backend-temp HOLD=31                      # hold at 31 °C at once
make backend-temp RAMP=25 RATE=0.5             # move to 25 °C at 0.5 °C/s, then hold there
make backend-temp WALK=1                       # back to the random walk
make backend-sweep FROM=25 TO=32 RATE=0.5      # hold at 25 °C, then 25 → 32 → 25 °C (about 40 s), then walk
curl -s 127.0.0.1:8081/devices/sensor/temperature               # how it's driven, and where it is
```

`make backend-sweep` first holds at FROM (below the Band), so a fan left on turns off before the sweep starts; from its "the sweep starts now" line on, the Events tab shows exactly one switch on and one off. `PUT /devices/sensor/temperature` takes `{"mode":"hold","value":31}`, `{"mode":"ramp","to":25,"per_second":0.5}` or `{"mode":"walk"}`. Temperatures must lie in 18–35 °C (`out_of_range`), a rate in (0, 5] °C/s (`invalid_rate`).

The admin API follows the same response rules as the backend: the Fault as `{"mode":"delay","delay_ms":300}` on success; on a `400`, error codes `required` / `invalid_mode` (field `mode`), `required` (field `delay_ms`: delay mode without it) / `invalid_delay` (field `delay_ms`: out of range, or given for a mode that doesn't delay) or `invalid_json`; `404` for an unknown Device.

## Metrics and Grafana

The backend exposes Prometheus metrics at **`GET /metrics`** (unauthenticated). Prometheus scrapes it over the compose network every 5 s; nginx doesn't forward it, and the backend's own port is bound to 127.0.0.1. Every metric starts with `plantwatch_`, and labels only take bounded values:

| Metric | What it counts |
| --- | --- |
| `plantwatch_polls_total{device,outcome}` | Polls, `outcome` = `ok` or the error code (`timeout`, `connection_failed`, …) |
| `plantwatch_poll_duration_seconds{device}` | How long each Poll took (histogram) |
| `plantwatch_device_status{device,status}` | 1 for each Device's current status, 0 for the others |
| `plantwatch_measurement_value{device,quantity}` | The latest temperature and humidity |
| `plantwatch_relay_on{channel,label}` | 1 on, 0 off; absent while the relay card isn't answering |
| `plantwatch_fan_auto_switches_total{rule,on}` | Fan control's switches, by rule and the state switched to (0 each way for every configured rule from the start) |
| `plantwatch_http_requests_total{method,route,status}`, `plantwatch_http_request_duration_seconds{method,route}` | Requests by route template (never the raw path; `unmatched` for none) |
| `plantwatch_measurements_dropped_total`, `plantwatch_status_events_dropped_total` | Work dropped because storage fell behind (should stay 0) |
| `plantwatch_live_connections` | Consoles connected to the live stream |

Plus the client library's Go and process metrics.

**Grafana** (<http://localhost:13001>) opens on the provisioned **Plant overview** dashboard: temperature and humidity, Device status, poll success and p95 latency, poll failures by reason, relay states, Fan control switches, live connections, dropped work, and HTTP rate and p95 per route. Anyone who can reach it may view; editing needs `GRAFANA_ADMIN_USER` (`admin`) with `GRAFANA_ADMIN_PASSWORD` from `.env` (generated by `make env`). The datasource and the dashboard come from files in `backend/infrastructure/grafana/`; the dashboard's Prometheus is a variable, so `backend/infrastructure/grafana/dashboards/plant-overview.json` imports into any Grafana. Prometheus's own UI is at <http://localhost:9090> (2 days of data).

**In the console**, each Device's line says how many of its Polls were answered in the last 5 minutes, e.g. "99.7 % of Polls answered in the last 5 minutes (Prometheus)". The backend asks Prometheus one fixed question for it (`GET /api/metrics/poll-success`, `read:device_status`; `PROMETHEUS_HOST` and `PROMETHEUS_HTTP_PORT` in `.env`), every 15 s; "Open the Grafana dashboard" in the header opens the dashboard. Until Prometheus has data the line says so, and if Prometheus can't be reached it says "Can't reach Prometheus."

## Fan control

The backend switches fan Channels from the Sensor's temperature, with **hysteresis**: **on above the upper threshold, off below the lower one, never in between**. Each **rule** has its own thresholds (the **Band**, 27.0–30.0 °C until first saved) and **Mode**, changed from the console with `write:thresholds`, saved in Postgres per rule, and applied at once, without a restart.

- **The rule comes from `.env`** (ADR 0014): `FAN_CONTROL_RULES=fan-1:1`, rule `fan-1` driving Channel 1 "Fan 1". The entry is `id:channel`; an id is 1–32 lowercase letters, digits and `-`. **One rule driving one Channel for now** ([To extend](#to-extend-several-rules)): a second rule or a second Channel is refused at start-up. Each problem (a malformed entry, a bad id, a Channel not on the card, an entry listed twice, too many rules or Channels) is reported in one `config_invalid` record on stderr. Rules only cool, so point it at a fan Channel. Renaming the id leaves its saved settings behind: the rule starts from the defaults.
- **When it decides:** on every fresh Sensor Poll, and at once when Auto is turned on or the Band changes. A value exactly on a threshold changes nothing. A fan already in the wanted state is left alone, and nothing is recorded.
- **It never acts on stale data:** after a failed Sensor Poll it **holds** until a fresh value arrives (the console says "Holding: no fresh temperature."). It also holds while the relay card isn't Online. After a failed switch it waits at least 10 s before trying again, so a stuck card can't add an Event every second.
- **Switching** goes through the operator's own path (coil write + read-back). Each switch is a `fan_auto_switched` Event, e.g. "System turned Fan 1 on: 30.4 °C rose above 30.0 °C".
- **Auto and Manual:** a Channel a rule in Auto drives is Fan control's: a manual switch of it is refused (`409` `auto_control_active`, recorded), and its tile shows "Auto" instead of a button. Turning a rule's Auto off leaves its fans as they are.
- **It acts for the plant:** a switch and its Event, and a stored change's Event, are carried out even if the person who triggered them has gone (a closed tab, a cancelled request), within 5 s. Changes are applied in the order they were stored.
- **Two people editing:** each save names the version it started from. If someone saved meanwhile, the save is refused and the console asks first, showing their setting (who, when) and yours: "Save my changes" or "Keep their changes"; Esc goes back to the form. A change pushed while a form is open never moves what that form's save is based on.

To see it, sign in as `operator`, then `make backend-sweep FROM=25 TO=32 RATE=0.5`. The Events tab shows one switch on and one off, and so does the backend's log: `docker compose logs -f backend | grep fan_auto_switched`.

### To extend: several rules

The backend already runs several rules; only the configuration limits them, to 1 rule driving 1 Channel. To allow more, raise `maxFanControlRules` (rules) and `maxChannelsPerRule` (Channels per rule) in `backend/internal/config/constants.go`. Then a rule driving several Channels repeats its id, and a Channel may carry several rules: `FAN_CONTROL_RULES=fan-1:1,fan-1:7,booster:7`. The API already lists every rule (`GET /api/fan-control`) and changes one (`PUT /api/fan-control/{rule}`); the console still shows only each rule's first fan, and a design for several rules is still to come.

- **Rules sharing a Channel:** every rule in Auto decides on each fresh value; the Channel turns on if any asks for on, off if any asks for off. So overlapping Bands act as their narrower overlap: fan-1 at 27–30 °C and booster at 28–32 °C switch the shared fan on above 30 °C (fan-1) and off below 28 °C (booster). Two rules on one Channel **conflict** when some temperature is above one's Band and below the other's (fan-1 27–30 and booster 31–34 at 30.5 °C): a save that would make one is refused (`409` `rules_conflict`), and if the saved Bands of rules brought together in `.env` conflict, the backend refuses to start, with one `fan_control_rules_conflict` record on stderr naming the Channel and both rules' Bands.


## Assumptions

The main choices the platform rests on, each explained in [Design decisions](#design-decisions):

- **Modbus through a library** (`simonvetter/modbus`), not implemented by hand.
- **One Modbus port per Device**, instead of one port with disjoint register ranges.
- **Device status is not a table of its own**: its changes are Events (see also [Known limitations](#known-limitations)).

## Polling

The backend keeps one long-lived Modbus connection per Device and Polls it every `MODBUS_POLL_INTERVAL` (1 s). Each Poll reads the Device's registers in one request, bounded by `MODBUS_REQUEST_TIMEOUT` (500 ms). The values become Measurements that share one timestamp, the backend's UTC clock when the read completed. A failed Poll closes the connection, which is reopened on the next attempt; reconnecting is bounded by the same timeout. The library's own connect would wait up to 5 s, so the backend checks reachability first.

**Device status.** Every Poll's outcome updates its Device's status: **Unknown** until the first Poll finishes; **Online** after any successful Poll; **Degraded** after a failed one; **Offline** after 3 failed Polls in a row. One success brings a Device straight back to Online. While a Device's Polls keep failing, the wait before the next attempt starts at the poll interval and doubles up to **10 s**, jittered; a success resets it, so a cleared Fault is noticed within about 10 s. Each status change is logged once (`device_status_changed`: a warning when Degraded or Offline, info on recovery, with the error) and pushed live; individual failed Polls are only logged at debug level. Status lives in memory: after a restart every Device starts Unknown and settles within one Poll.

Pollers hand each Poll's Measurements over a bounded queue to a single recorder that writes them to Postgres. **Polling never waits for storage:** if the database falls behind and the queue (64 Polls) is full, that Poll's Measurements are dropped with a `measurements_dropped` warning rather than delaying the next Poll. On shutdown the pollers stop first, then the recorder writes whatever is still queued.

## Live updates

The recorder **publishes each batch, then stores it**, so a Poll reaches the screen without waiting for the database. Publishing encodes the batch to JSON once and hands the same bytes to a hub (`internal/transport/livehub`) that fans them out to every connected console. Each connection has its own queue of 64 messages and each write must finish within 2 s. A console that falls behind, or stops reading, is cut off at once (its queued messages are discarded) and its `http_request` record becomes a warning saying why; it reconnects and back-fills, and no other console notices. On shutdown every WebSocket is closed with "going away", and the backend waits for them, within the same shutdown time limit as HTTP requests.

The console opens one WebSocket per browser tab. **On every connect, including reconnects, it back-fills over REST first** (the latest values and the 10-minute Trend window), so nothing pushed while it was away is missing. Pushes that arrive during the back-fill are merged by measurement time, so an older back-filled value never replaces a newer push. A WebSocket handshake gets the same 2 s limit as a request. The limit covers the whole answer, its download included, and a download cut off by it counts as "Can't connect to the server", never as unreadable data. The 10-minute Trend back-fill (up to ~1,200 points, ~130 KB) is the one large answer and gets five times the limit (10 s). When the connection is lost it retries after about 0.5 s, then doubling up to 10 s, each wait jittered so many consoles don't return at the same instant.

## Console (frontend)

A React + TypeScript app built with Vite and served by nginx. The browser talks only to nginx, which forwards `/api` to the backend, so there's no CORS and no backend hostname in the app. Compose passes it its ports from the same `.env`, and builds its Grafana link from `PUBLIC_HOST` and `GRAFANA_HOST_PORT`.

**Colour is state, never decoration**, and never colour alone: every coloured state also carries its word (WCAG 1.4.1). Green is healthy or on (Online, Receiving live updates, a relay that is On), amber needs attention (Degraded, Connecting, Stale, Holding), red is a fault (Offline, Live updates lost, failures), blue is automatic (Fan control in Auto, and the relay it drives), grey is neutral or not known (Manual, Off, Waiting for the first poll, Unknown, which is also hatched so it can't pass for a confirmed Off). The layout is one centred column; every container shares its width.

**"ⓘ" explains the states.** Devices, Fan control, Relays and the live status each have a small "ⓘ" button beside them (named for screen readers, e.g. "What Fan control's modes mean"). It opens a dialog listing every state that section can show, as its coloured word with one line of meaning, e.g. Degraded: "The last poll failed. The server is trying again." Esc or Close shuts it and returns focus to the button.

**Look.** One centred column under a centred header, with clearly rounded containers (12 px), softer controls (8 px) and pill-shaped state chips. Behind every screen, the sign-in page included, sits a faint wiring drawing (a relay contact, a temperature sensor, a fan and its ground), barely darker than the page in each theme; containers are solid, so no text sits on it, and it's hidden when the system asks for more contrast.

| State | What you see |
| --- | --- |
| Header | Centred: "Plantwatch", "Welcome, operator", the status line and the Grafana link. **Sign out** is a button in the top-right corner, just left of the theme switch |
| Relays | One tile per Channel: label and its state: a green "On" (with a green top edge), a grey "Off", or a hatched "Unknown" while the card isn't Online. A Channel a Fan control rule in Auto drives shows a blue "Auto" and "Fan control switches it" instead of a button. "Turn on"/"Turn off" switches it; "Switching…" until the card confirms, and the tile changes only then. A failure stays in the tile, e.g. "Couldn't switch: the relay card didn't answer." Without `write:relay` the tiles show label and state only, with no buttons |
| Fan control | Under the instruments: the Mode as a chip (blue "Auto", grey "Manual"; amber "Holding" beside it when there's no fresh temperature), "Fan 1 turns on above 30.0 °C and off below 27.0 °C.", a gauge of 18–35 °C with the Band shaded and a needle at the live temperature, and "Fan 1 is on/off". Without a fresh temperature the needle is dashed and "Holding: no fresh temperature." shows. "Change settings" (only with `write:thresholds`) opens the **Fan control settings** dialog: Mode, "Turn on above" and "Turn off below", "Save changes" and "Cancel". A refused value is explained under its field, and the "someone else changed it" question appears inside the dialog. Esc or Cancel closes it without saving, and focus returns to "Change settings" |
| Tabs | **Dashboard** (opens on sign-in: Devices, instruments, relays), **Events** and **Admin panel** under the header; ← / → move between them. Events shows only with `read:events`, the Admin panel only with `read:users` |
| Dashboard per Capability | Each section shows only with its own read Capability, independently of the others: the Device strip with `read:device_status`, the instruments with `read:sensor`, Fan control and Relays with `read:relay` (the fans are relay Channels). A session holding none of them sees "Nothing has been shared with you yet. Ask your administrator for access." instead |
| Admin panel | Read from the identity service when opened. A **permit board**: a row per user, a column per Capability under See, Control and Users; a held Capability is a solid square, one not held an empty outline, a deactivated user's row grey with "Deactivated". With `write:users` a click stages a change, shown as a dashed ring, until **Save changes** ("3 unsaved changes", Discard); each changed user is saved on their own, and a failed one stays staged with the reason on their row. Someone else's change meanwhile asks the same "Save my changes / Keep their changes" question as Fan control. Your own Manage users and Deactivate are disabled, with the reason beside them. Clicking a username opens **User: name**: grouped checkboxes, Reset password, Deactivate (asks first) or Reactivate, and the history in sentences ("admin granted See sensor readings, See relay states and Switch relays"). **Add user** takes two steps: a username and password (the rules said up front, Show password instead of a second field) create the user holding nothing, then Viewer, Operator or Admin fills the boxes to adjust before saving. Below tablet width each user is a block of what they hold; changes are made in their dialog. Leaving the tab with unsaved changes asks first. A right taken away since signing in says "Your account can no longer see users." (or "manage users") |
| Events tab | Fetched the first time the tab is opened: the newest 50, newest first, each with its local date and time (e.g. "2026-11-25 10:42:07", year first so a log spanning days reads unambiguously) and a sentence ("operator turned Fan 1 on", "Sensor went Offline: No answer within the time limit."), problems in red. New Events join at the top; after a reconnect the ones missed meanwhile are fetched again. A refused fetch ends the session; any other failure is said in the tab |
| Not signed in | A sign-in card in the middle of the page: Username, Password, "Sign in". A refusal says only "Wrong username or password." |
| Session ended (refresh refused, or 8 hours after sign-in) | Back to the sign-in form with "Your session has ended. Sign in again." An unreachable identity service never signs anyone out: the console keeps the session and tries the refresh again |
| Every Capability the live stream carries was revoked | The status line says "Your account can't see live updates." and the stream stops; the rest of the console keeps working. Losing only some of them keeps the stream, carrying what the session may still read |
| Normal | Values in large type with their unit and the time they were measured; status line "Receiving live updates" |
| Device strip | One line per Device above the instruments: its name, status and "Last seen" time; a green "Online" (with a green edge), a grey "Waiting for the first poll" when Unknown, an amber "Degraded" or red "Offline" chip and edge, with the reason (e.g. "No answer within the time limit.") otherwise |
| Live connection lost | Status line with a red "Live updates lost, reconnecting"; the last values stay and turn Stale by age |
| Stale (a Measurement older than 3 s, or its Device isn't Online) | Amber edge and a "Stale" tag; the value dims |
| Server unreachable or too slow (2 s limit) | Red banner: "Can't connect to the server. Showing values from …"; the last values stay and turn Stale by age |
| Server answered with an error | Red banner: "The server ran into a problem. Try again shortly." (503: "The server is temporarily unavailable. Try again shortly."). Status codes and internal names are never shown |
| Malformed answer | Red banner: "Received data the console can't display."; the data is rejected at the boundary and never shown as `NaN` |
| Nothing measured yet | "Waiting for the first measurement from the sensor." |

Under each value is its **Trend**: the last 10 minutes as one plain line (uPlot). It's back-filled from history on every (re)connect (with every Device's status), then extended with every pushed value. **Gaps stay gaps:** if more than 3 s pass between two Measurements, the line breaks instead of bridging the missing time. When updates stop, an amber bar marks "now" at the Trend's right edge. That happens when that Quantity's latest value turns Stale, the same rule as its Stale tag. If the history back-fill fails, the Trend says so and fills from live values instead. Hovering, or focusing a Trend and using ← / →, reads a value and its time.

**Time range.** Above both instruments, an overview strip shows the whole 10 minutes of both Quantities, like the overview in a browser's network panel. Dragging across the strip, or across either Trend, selects a range: both Trends then show just that range and the strip says "Paused: 20:23:25 to 20:25:55". The selection's edges resize it and its middle moves it (by mouse, touch, or ← / → on the focused strip or edge). The strip keeps updating while paused. **Back to live**, or a double-click, returns to following the newest values. A selection the 10-minute window has moved past entirely goes back to live by itself. Short ranges label the time axis with seconds. Each Trend also carries a text summary for screen readers (count, time span, range, gaps). Failure text comes from one table in the console, looked up by status or error code, never taken from the response.

**Small windows.** The console is usable from **320 × 568 CSS px** (WCAG 2.2 Reflow) up, with no sideways scrolling: the big values shrink with the window, faces stack and their Trends narrow, the page and face padding tighten, and the relay grid goes from 4 columns to 2, then to one column of single-row tiles. The width limits are named once, in `frontend/src/styles/sizes.css` (`@custom-media`, resolved by Lightning CSS at build time).

**Dark theme.** A slide switch sits in the top-right corner of every screen, the sign-in card included: a sun on the left, a moon on the right, and a knob resting on the theme in use (a screen reader hears "Dark theme", on or off). A first visit follows the system's `prefers-color-scheme`; a choice is remembered in the browser (`localStorage` `plantwatch-theme`; anything else stored there means light; blocked storage just isn't remembered). A small script in `index.html` applies the same rules before the first paint, so a dark page never flashes light while the app loads. The same state colours hold on the dark cabinet, each a lighter shade with dark text on its fills, and fault text in a lighter red. Switching eases the colours over 200 ms (nothing else in the console animates; no motion under "reduce motion"), and the Trends redraw in the new colours.

The typeface is **B612** (designed for Airbus cockpit displays), bundled with the app so the console needs no third-party request. The frontend uses **TypeScript 6.0**, not 7.0, because typescript-eslint doesn't support 7 yet.

## Make targets

Each system has its own Makefile (`backend/`, `frontend/`, `identity/`). The root Makefile runs any of their targets as `<system>-<target>`, and they mix in one call: `make backend-test frontend-lint identity-test`. Nothing has a default: a target stops with a message naming what it needs.

| Target | Does |
| --- | --- |
| `make env` | Write a new `.env` from `.env.example` with generated secrets; if a `.env` or the stack's containers and volumes exist, asks before replacing them (yes deletes the stack's data) |
| `make up` / `make down` | Build and start / stop the stack |
| `make test` | Every system's tests: `backend-test`, `frontend-test`, `identity-test` |
| `make lint` | Every system's checks: `backend-lint`, `frontend-lint`, `identity-lint` |
| `make backend-test` / `backend-lint` / `backend-fmt` | `go test -race` (database tests against a throwaway Postgres; Docker required, `go test -short` skips them) / golangci-lint / `gofmt` |
| `make backend-fault MODE=… DEVICE=…` | Inject a Fault into a simulated Device (`DELAY_MS` with `MODE=delay`); `MODE=none` clears it (see [Faults](#faults)) |
| `make backend-temp HOLD=…` / `RAMP=… RATE=…` / `WALK=1` | Drive the simulated temperature (see [Driving the temperature](#driving-the-temperature)) |
| `make backend-sweep FROM=… TO=… RATE=…` | FROM → TO → FROM across Fan control's Band |
| `make backend-migrate-up` / `backend-migrate-down` | Apply pending migrations / roll back the last one |
| `make frontend-test` / `frontend-lint` | Vitest / type-check, ESLint and Prettier, in the frontend Dockerfile's own `deps` stage |
| `make identity-test` / `identity-lint` | pytest against a throwaway Postgres / ruff, `mypy --strict` and import-linter (need uv) |

## Migration CLI

```sh
docker compose run --rm migrate --help        # all commands
docker compose run --rm migrate up --help     # one command's help and flags
```

## Logs

Every log line is structured, and JSON by default (`LOG_FORMAT=json|text`). Each event writes exactly one record, and every record carries an `event_name` (e.g. `http_request`, `database_connect_retry`), so you can filter and count failures by event.

## Running the tests

```sh
make test     # backend (go test -race ./..., incl. database tests), frontend (Vitest) and identity (pytest)
make lint     # golangci-lint (incl. the layer rules); the frontend's type-check, ESLint and Prettier; identity's ruff, mypy --strict and import layers
```

- **Backend:** `cd backend && go test -race ./...` (or `make -C backend test`) runs everything, including the database tests. Those start a throwaway Postgres in Docker (testcontainers), and `go test -short ./...` skips them. `make backend-test` finds Docker by itself, including Docker Desktop's own socket. To run `go test` directly with Docker Desktop, point `DOCKER_HOST` at its socket first, e.g. `export DOCKER_HOST=$(docker context inspect --format '{{.Endpoints.docker.Host}}')`.
- **Identity:** `make identity-test` runs pytest against a throwaway Postgres in Docker (testcontainers), with a throwaway RSA keypair; `make identity-lint` runs ruff, `mypy --strict` and import-linter. Both need [uv](https://docs.astral.sh/uv/), which fetches Python 3.13 itself.
- **Frontend:** `make frontend-test` runs Vitest in the frontend Dockerfile's `deps` stage, so its Node is the image's. With Node installed: `cd frontend && npm ci && npm test`.
- **What they cover:**
  - Control logic: the hysteresis rule as a table (including a 27/30 °C sweep), when rules sharing a Channel conflict and how their decisions combine, the `FAN_CONTROL_RULES` problems one by one, and the Fan control controllers with fakes (several rules, several Channels).
  - Polling: the shared loop's schedule, backoff and commands; the Device health model; relay switching with read-back against a fake card; and every Fault mode against the real Simulator.
  - Access: Capability checks on every route (a route-table test fails if a new route forgets its guard), the RS256 token check (forged, expired, wrong issuer or audience, a refresh token), CSRF and the WebSocket's session expiry.
  - Identity: sign-in, refresh and sign-out with their cookies and claims, grants read again on refresh, the grant rules, the admin pages, the seed and the key generator (pytest).
  - The console's session: refreshing ahead of time and on a 401, a refused refresh ending the session, an unreachable identity service keeping it, and a revoked live Capability.
  - Storage: the Postgres repositories and the migration chain (up, down, up).
  - Metrics: what `/metrics` exposes, and that every metric the Grafana dashboard queries exists.
  - The console: its components through the rendered UI, its live-state reducer, the Event sentences and the Fan control form's state machine.

## Known limitations

- **Measurements and Events are kept forever.** At 1 Hz that is about 170k Measurement rows a day. The plan: a retention job that deletes Measurements older than a configurable age (e.g. `MEASUREMENT_RETENTION=30d`, run hourly), or TimescaleDB with a retention policy if the volume grows.
- **Device status isn't a table of its own**. The current status lives in memory, and every change is stored as a `device_status_changed` Event, so the history is in the Event log. After a restart each Device starts Unknown and settles within one Poll. Next step: a `device_states` table written on every change, and read at start.
- **The console's first render is slow with a full Trend window.** With 10 minutes of history (about 1,200 points) the first paint takes several seconds on a slow machine, after which the console updates normally. Next step: downsample the Trend, or draw it after the first paint.
- **Revocation takes up to 5 minutes**, the access token's life: the backend checks tokens on its own, without asking the identity service per request. Signing out ends the refresh token at once, but an access token already issued lives out its minutes. Sign-in has no rate limiting.
- **An identity outage:** sessions already issued keep working until their access token runs out (at most 5 minutes), then requests fail with "Can't connect to the server." until identity is back; nobody can sign in meanwhile. The device backend itself keeps polling throughout.
- **A changed grant reaches the console at the next refresh, not at a page reload.** The access token carries the Capabilities it was signed with, and a reload reuses it, so a grant or revoke shows once the console refreshes the token (within 5 minutes; sections and the live stream follow at once) or the user signs in again.
- **One signing key, never rotated.** The identity service signs every token with one RSA key, made on first start, and tokens carry no `kid` (key ID). Rotating it today means replacing both key files and restarting, which ends every session. Next step: a `kid` in each token, the Go backend accepting a small set of public keys by `kid`, and a rotation that adds the new key before retiring the old one.
- **No self-service password change, and no forced change at first sign-in.** An admin sets a new user's first password and tells them; a reset works the same way.
- **User management is platform-wide.** `read:users` and `write:users` cover every user. They stay separate Capabilities so a later organisation scope (team leaders managing their own team's users) can build on them.
- **The username `catalog` is reserved**: `/api/users/catalog` would otherwise hide that user's own path.
- **Fan control rules only cool and only read the Sensor's temperature.** A heater rule (on below, off above) would need a direction on each rule, and a second input (such as a [thermocouple](#roadmap)) a source; neither is configurable yet.
- **One Fan control rule for now** ([To extend](#to-extend-several-rules)); the console designed for several rules is parked.
- **The simulated room is open loop:** the fan doesn't cool it, so a temperature sweep behaves the same every time.

## Roadmap

Not built yet, and how each would be done:

| Item | Approach |
|---|---|
| Automated test for mixed Capabilities | Every route already checks its own Capability. Next: seed users holding some but not all write Capabilities, test one control endpoint `200` and another `403`, and filter the live stream per message by Capability |
| Thermocouple module | A two-input module in the Simulator, polled on the same `polling.Loop`, charted, gated by `read:thermocouple`; a disconnected input shows its own fault state |
| Remote reset | A separate `reset-sim` process with a small TCP protocol; `write:reset` after confirming; the Device's data turns Unknown until it recovers; each reset is an Event |
| Faster first render | Downsample the Trend, or draw it after the first paint |
| Measurement retention | A job deleting Measurements older than a configured age |
| Alerting, Modbus RTU, tracing, a Device health score | Not designed yet |

Variable fan speed is out of scope: the fans stay on/off relay Channels. It would need commanded and feedback speed registers, its own Capabilities, a temperature curve for Auto, and a way to surface a lasting mismatch.

## License

[PolyForm Noncommercial 1.0.0](LICENSE): you may use, change and share Plantwatch for any noncommercial purpose. Commercial use is not allowed.
