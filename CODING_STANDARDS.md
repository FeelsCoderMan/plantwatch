# Coding Standards

Read this before every code change. These rules override personal preference and default habits.

## 1. Package layout: layers (ADRs 0010, 0012)

The folder says **what role** a package has; the package name says **which part of the plant** (a glossary term) or **which technology** it wraps. Every package name under `internal/` is unique, so no import needs an alias.

| Layer | Holds | May import |
|---|---|---|
| `internal/domain/<concept>` | The plant's types and rules (`device`, `measurement`, `registers`, `access`, `audit`, `control`). No I/O, no goroutines, no third-party libraries. | standard library, `pkg`, other `domain` packages |
| `internal/service/<job>` | Use cases: orchestration, goroutines, queues, in-memory state (`polling`, `ingest`, `journal`, `fancontrol`). **Declares the interfaces it needs** (stores, publishers, field clients). | standard library, `domain`, `pkg` |
| `internal/repository` | One repository per database table (`Measurements`, `Events`, `FanControl`), built from `*postgres.DB` and querying through `DB.Gorm()`. Satisfies the store and reader interfaces its consumers declare. | `domain`, `pkg`, `infrastructure/postgres`, GORM |
| `internal/adapter/<system>` | One wrapper per outside system a service or handler calls, satisfying the interface it declares (`modbusclient`, `tokens` (verifies the identity service's RS256 tokens; never issues one), `metrics`, `promquery`). Takes its own small options type, never `config`. | `domain`, `pkg`, its one library |
| `internal/infrastructure/<technology>` | Only what runs and sets up a technology: `postgres` connects (with retry), pings, closes, and runs `migrations/`. Holds no queries and no business calls. Takes its own small options type, never `config`. | `pkg`, its one library |
| `internal/transport/<surface>` | How the outside world calls us (`httpapi`, `livehub`). Translates HTTP ↔ service calls; no business rules. | `domain`, `service` (types and sentinel errors), `pkg`, gin/websocket |
| `internal/app/<binary>` | Composition: sets up infrastructure, builds adapters and repositories, hands them to services and transport, runs them (`server`, `modbussim`, `migrate`), and logs a failure once (`config.StartupFailed`). The only layer that knows every other. | everything in `internal/` except other `app` packages |
| `cmd/<binary>/main.go` | Only `main` → `run`: OS signals, `config.Load`, exit code. No helpers, no other files. (`migrate` hands its command line to the app instead, which reads it before loading config, so `--help` needs no settings.) | its own `app` package, `config` |
| `internal/pkg/<name>` | The toolkit: **used across the project and knows nothing about the plant** (`logger`, `env`, `apperror`, `httperror`, `httpserver`). | standard library, third-party |
| `internal/config` | Environment → typed settings per binary, the logger built from them, exit codes. Imported only by `cmd` and `app`. | `pkg`, `domain` |
| `internal/simulator` | The stand-in hardware: a separate application, not part of the plant's layers. | `domain`, `pkg`, modbus |
| `internal/testutil` | Test-only helpers. Production code never imports it. | anything |
| `backend/infrastructure/<tool>` (outside `internal/`) | No Go code: config `backend/Dockerfile`'s `prometheus` and `grafana` targets copy into their images. Not a layer; nothing imports it. | — |

- **Interfaces live with their consumer** (rule 2). Services declare what they need; repositories and adapters satisfy it implicitly; `app` plugs them together.
- **Plain reads skip the service layer:** a handler that only reads declares a small reader interface that a repository, an adapter (or the status board) satisfies. A service exists only where there's orchestration or a rule.
- **Each package's doc comment opens with its layer:** `// Package polling is the service that …`, `// Package repository is the repository layer: …`, `// Package modbusclient is the adapter around …`, `// Package postgres is the infrastructure around …`, `// Package logger is the toolkit's …`.
- **Enforced by golangci-lint `depguard`** (`backend/.golangci.yml`): one rule per layer, plus one per third-party library naming the only layer that may use it (gin and websocket → `transport`, gorm → `infrastructure/postgres` and `repository`, pgx and gormigrate → `infrastructure/postgres`, modbus → `adapter/modbusclient` and `simulator`, jwt → `adapter/tokens` (and `testutil/testtokens`, which mints tokens for tests), the Prometheus client → `adapter/metrics`). Test files are exempt, so integration tests can wire real parts.

### Recipes

- **A new Device** (e.g. the thermocouple): its register addresses in `domain/registers` → its types in `domain/device` / `domain/measurement` → a read method on a field client in `adapter/modbusclient` → its Poll step on a `polling.Loop` in `service/polling` → its stand-in in `simulator` → wiring in `app/server` → an endpoint in `transport/httpapi` if it needs one.
- **A new endpoint:** one file in `transport/httpapi` + one line in `handlerGroups` (`app/server/handlers.go`) + one line in the route-table test (`app/server/routes_test.go`).
- **A new table:** a migration in `infrastructure/postgres/migrations` + a repository in `repository` + the consumer's interface.
- **A new control rule** (variable fan speed, remote reset): the rule in `domain/control`, pure and table-tested → its use case in `service/…` → its endpoint.
- **A new technology** (e.g. MQTT): its adapter in `adapter/<system>`, satisfying an existing service interface (no service changes); anything it must start or set up in `infrastructure/<technology>`.

### Build, run and configuration (ADR 0013)

- **Three Dockerfiles, one per system** (`backend/`, `identity/`, `frontend/`), one target per container. Each target owns its base image and version, user, start command and HEALTHCHECK. Images we don't write code for (Postgres, Prometheus, Grafana) are targets too, so no version is written twice.
- **One compose file**, the root `docker-compose.yml`: wiring only (build context and target, environment, ports, volumes, dependencies); every `${VAR}` is `${VAR:?…}`.
- **Every value in the root `.env`**, read at run time; never baked into an image, never defaulted in a Dockerfile, Compose file, Makefile or script.
- **A Makefile per system**; the root Makefile forwards `<system>-<target>`. A target stops with a message naming any argument it needs.
- Where a toolchain needs its own version file (`go.mod`, `.python-version`), a guard test keeps it equal to the Dockerfile's.

## 2. DRY and idiomatic Go

- Follow *Effective Go* and the *Go Code Review Comments* wiki.
- Don't repeat logic. When the same steps appear twice, extract them; the third copy is a defect.
- Accept interfaces, return concrete types. Define small interfaces in the **consumer** package, not next to the implementation.
- **Rule of two for abstractions.** Add an interface, strategy, table or pattern only when there are two variants: in the code, or already planned. Never for a hypothetical third. A pattern must remove something a reader holds in their head (a growing `if` chain, a structure written twice, a long parameter list, a rule mixed into plumbing), and its doc comment names it ("the template every Device's polling runs on", "a parameter object", "the composite publisher", "one factory per Event type").
- **More than four required constructor parameters → one `<Type>Deps` struct** (a parameter object), every field required; optional parts stay functional options (`WithObserver`). This covers constructors of long-lived parts (services, pollers, handlers). Value factories such as the audit Event constructors stay positional: each argument has its own meaning and the factory's name fixes them.
- `context.Context` is the first parameter of anything that does I/O or may block.
- Wrap errors with context: `fmt.Errorf("connect database: %w", err)`. Never discard an error silently.
- No stutter (`config.Config` is fine as a root type; avoid `logger.LoggerConfig`).
- Code must pass `gofmt`, `go vet`, `golangci-lint` and `go test -race`.

## 3. Logging goes through our logger package only

- Application code — **including `main`** — never calls `slog`, `log`, or `fmt.Print*` directly for logging.
- All logging uses the project logger package (`internal/pkg/logger`), which exposes logging methods and field helpers so call sites never build `slog.Attr` values by hand.
- The logger is the only package that imports `log/slog` (and the standard `log`).
- **There is exactly one logger: `logger.Logger`.** Third-party libraries that insist on their own logging interface (GORM, the Modbus library, …) get an **adapter** that satisfies their interface and forwards every call to `logger.Logger`. An adapter never writes output itself, never has its own format or sink, and is named as an adapter: `…LogAdapter` types in `…_log_adapter.go` files, or `(*Logger).AsStdLogger(event)` for code that wants a standard `*log.Logger`. A library is never left on its default logger, which would print outside our format and without an `event_name`.
- **One event, one log record.** Each thing that happens is logged exactly once, at one place. Don't log the same failure in the function that hit it and again in its caller; return it and let one place log it. An HTTP request is a single `http_request` record written by the request logger, carrying any error the handler attached via `respond`.
- **Every record has an `event_name`.** Logger methods take a `logger.Event` before the message (`log.Error(ctx, eventDatabaseQueryFailed, "query failed", err, …)`); the logger writes it under the `event_name` key so errors can be tracked and counted by event. Event names are `snake_case` constants declared in the package's `constants.go`; reuse an existing event for the same occurrence rather than inventing a synonym.

## 3a. No raw SQL strings

- Every database query goes through GORM's API: struct conditions (`Where(&row{Device: d})`), clause types (`clause.OrderByColumn{…}`), `Distinct(columns…)`, `Create`, `Take`, `Find`. Column names may appear as named constants; SQL syntax may not.
- Never `Raw`, `Exec`, or SQL fragments in strings (`Select("DISTINCT ON …")`, `Order("x DESC")`, `Where("a = ?")`), in production code **or tests**.
- Schema changes go through `Migrator()` on frozen structs (ADR 0002). Prefer tags GORM understands natively (`not null`, `index:…`, `precision:…`, `scale:…`) over `type:` tags that spell out SQL type names.
- If GORM's API genuinely can't express a query, stop and raise it rather than reaching for a raw string.

## 4. Pass the minimum

- A function or constructor receives only the values it uses — not the whole `config.Config`, not a struct "just in case".
- `internal/app/<binary>` (composition) is the only place that sees the full configuration; it hands each module its own section, individual fields, or its own small options type.
- Prefer a dedicated small struct or explicit parameters over a large shared one.

## 5. Name compound conditions

- Compound or repeated conditions get a named helper, e.g. `isCommand(args, "up")` instead of `len(args) == 1 && args[0] == "up"`.
- A reader should understand the condition from its name without decoding the expression.

### Don't index slices inline; get, bind, reuse

- Never scatter `len(x) == 0` / `len(x) > 0` checks and `x[0]`, `x[1:]` indexing through a function. Bounds checks and indexing live in **one getter helper** that returns the value plus an `ok` flag, e.g. `splitFirst(args) (first string, rest []string, ok bool)`.
- Call the getter **once**, bind the results to **named variables**, and reuse those names: `name, flags, hasName := splitFirst(args)`, then `isHelpFlag(name)`, `findCommand(name)`, `parseCommandFlags(cmd, flags, …)`.
- The same applies to library accessors with the same shape (`fs.NArg() > 0` + `fs.Arg(0)` → `extra, _, hasExtra := splitFirst(fs.Args())`).
- The only places `len()` and indexing appear are inside such a getter or a named predicate (e.g. `hasProblems()`), and when sizing an allocation (`make([]T, len(x))`), where it reads clearly on its own.

## 6. Constants live in one file per package

- Each package keeps its constants in `constants.go`. No `const` blocks scattered across other files of the package.
- Every constant has a short comment explaining what it controls.
- A constant that needs to change per environment moves to `.env.example` instead (ADR 0003).

## 7. Hide implementation details

- A file should read top-down as *what* happens; the *how* lives in well-named unexported functions further down or in another file.
- `main` is only signals → `config.Load` → `app.Run` → exit code, and `app.Run` reads as a short sequence of named steps (connect → build services → serve). Wiring detail lives in well-named helpers.
- Exported surface first, helpers after. A reader should know roughly what a file does from its exported names and be able to pinpoint where a problem lives.
- Don't export what callers don't need.

## 8. HTTP responses: payload on success, error codes on failure

Applies to every endpoint. Handlers never call `c.JSON`, `c.Status`, `c.AbortWith*` or write bodies directly; they use the plain functions in `internal/transport/httpapi/response.go` (`respond`, `respondErr`, and `abort` in middleware).

**Success:** the status code plus the payload itself. Nothing else: no envelope, no `status`/`message`/`success`/`code` fields. No payload means the status alone.

```json
[{"device":"sensor","quantity":"temperature","value":26.4,"unit":"°C","measured_at":"…"}]
```

**Failure:** the status code, plus **error codes only when the status alone doesn't say what went wrong.** Never error messages.

- **Status says it all → no body.** `401`, `403`, `404`, `500`, `503` and similar are self-explanatory. Send the status alone.
- **Status is ambiguous → error code(s).** Chiefly `400 Bad Request` (which input, and what's wrong with it), and likewise `409`/`422` if we use them. An error code is a stable `snake_case` string naming the problem (`invalid_timestamp`, `window_too_long`). The client turns codes into human text. The server never sends prose, internal error strings, SQL, or stack traces.

- **One error:** a single object. Include `field` only when the error is about a specific input.
  ```json
  {"error_code": "window_too_long"}
  {"field": "from", "error_code": "invalid_timestamp"}
  ```
- **Several errors** (typically validation): an array of the same objects, one per problem.
  ```json
  [{"field": "from", "error_code": "invalid_timestamp"}, {"field": "to", "error_code": "required"}]
  ```

**Rules for codes:**
- Every code is a named constant (Go `constants.go`) and is part of the API contract: never rename or reuse one for a different meaning.
- Every code the backend can send is listed in the README's API section.
- Each `apperror` kind maps to one status (invalid → 400, not found → 404, unavailable → 503, internal → 500). Only `invalid` (and any future kind whose status is ambiguous) carries codes in the body; the others send the status alone. An error that isn't an `apperror` becomes a bare `500`.
- The error's cause is attached for the single `http_request` log record (rule 3); it never reaches the response.

**Frontend:** the text shown for a failure is looked up in one messages table (`src/api/errorMessages.ts` or similar): **by status** for bodiless failures (500, 503, 404, …), and **by `error_code`** when the body carries codes (object or array, e.g. a 400). An unknown code or status falls back to a generic message. The frontend never displays text from the response body.

Framework-generated responses (panics via the custom recovery, unknown routes via `NoRoute`) follow the same rules.

### Router layout (`internal/transport/httpapi`)

- `router.go` builds the engine, attaches shared middleware and the not-found handler, then calls `RegisterHandler` on the groups it is **given**: `NewRouter(log, groups ...HandlerGroup)`. It never decides which groups exist.
- Middleware lives in `middleware.go`.
- Each group of related endpoints is a handler type (one file per group, e.g. `health.go`) with an exported constructor returning `HandlerGroup` that takes only what the group uses (e.g. `NewHealth(db)`), and mounts its own routes in `RegisterHandler(r gin.IRouter)` — using `r.Group("/api/<resource>")` for a resource's endpoints. Exception: the health probes (`/healthz`, `/readyz`) mount at the root, where orchestrators expect them.
- The composition root chooses the groups: `internal/app/server/handlers.go` lists them and injects them into `NewRouter`. Adding a group = one new file in `internal/transport/httpapi` + one line in `handlerGroups` + one line in the route-table test (`internal/app/server/routes_test.go`) saying what each route demands. A guarded group takes an `httpapi.Access` and puts `access.Require(capability…)` on each route.

## 9. Errors: what the client sees vs what we log

- Use the project application-error package (`internal/pkg/apperror`) for errors that cross the HTTP edge. An application error carries:
  - a **kind** (invalid, not found, unavailable, internal, …) that maps to an HTTP status;
  - for kinds whose status is ambiguous (validation): the **error code(s)**, with the field when about one input, that go to the client (rule 8);
  - the **wrapped cause**, for logs only.
- `respond` is the one place an error is both logged and turned into a status. Below the handler, functions return errors and never log them too. Never log *and* return the same error.
- The client gets the status code, plus error code(s) only when the status is ambiguous (e.g. 400). Never internal error text, SQL, stack traces, or addresses.
- The log gets the full chain, recovered with `errors.As` / `errors.Unwrap`.
- Unknown errors are treated as `internal`: a bare `500`.

## 10. Tests are table-driven

Follows Dave Cheney, *Prefer table driven tests* (2019), and the TDD loop: write the failing case first, then the code.

- **Every test with more than one case is a table.** Adding a case is adding one entry, never a new test function.
- **Cases are a map keyed by the case name**: `tests := map[string]struct{ … }{ "trailing separator": {…} }`. The name is the label in failure output, and map order is random, so each run shuffles the cases and exposes cases that depend on shared state or on each other.
- The case struct is anonymous, with named fields: the inputs and `want…` fields for the expected results. Expected values are literals from the spec, never recomputed the way the code computes them.
- **Run each case as a subtest**: `for name, tc := range tests { t.Run(name, func(t *testing.T) { … }) }`. `t.Fatalf` then stops only that case, and one case can be run alone: `go test -run 'TestLoad/missing_variable' -v`.
- **Compare with `github.com/google/go-cmp/cmp`**: `if diff := cmp.Diff(tc.want, got); diff != "" { t.Fatalf("… mismatch (-want +got):\n%s", diff) }`. Never pass the diff as the format string itself.
- Test through the module's interface (the agreed seam), never its internals; shared setup goes in small helpers marked `t.Helper()`.
- A test with exactly one meaningful case may stay a plain test; turn it into a table as soon as a second case appears.

## 11. TypeScript & React (`frontend/`)

The Go rules above carry over; these are their TypeScript forms.

- **Strict types.** `tsconfig` stays strict (`strict`, `noUncheckedIndexedAccess`, `exactOptionalPropertyTypes`). No `any`; use `unknown` and narrow it.
- **Validate at the boundary.** Everything from the network is `unknown` until a `zod` schema has checked it in `src/api/`. Components only ever see typed, validated data.
- **Messages come from status or error code.** The text for a failure comes from one messages table: keyed by status for bodiless failures, by `error_code` when the body carries codes (single object or array, rule 8). Never render text from a response body. Unknown codes fall back to a generic message for the status.
- **Plain language on screen.** Text shown to people names only what an operator knows (the server, a device, a value) and never internals: no "backend", "database", status codes or error codes. "Can't connect to the server.", not "Can't reach the backend (502)."
- **Errors are typed and distinct.** API failures are specific error classes (`BackendUnreachableError`, `BackendErrorAnswer`, `UnreadableAnswerError`), so the UI says what actually happened. A proxy's 502/504 means "unreachable", not "the backend answered with an error".
- **Every request has a time limit.** A request that takes longer than its limit counts as a failure; nothing may hang the UI in "loading".
- **The screen never lies or flickers.** State that must survive between polls (last values, last problem, last answer time) lives in the query's own data (see `LatestOutcome`), not in a library status that resets on refetch.
- **Constants in `constants.ts`** per folder (`src/api/constants.ts`, `src/app/constants.ts`, `src/features/<name>/constants.ts`), each with a comment. Includes UI copy tables, timings, and status codes. A constant lives with its only user; one used by several folders goes to the lowest layer they share (`lib/constants.ts` for shared labels and units). There is no `src/constants.ts`.
- **Named conditions and getters.** Compound conditions get a named function (`isStale`, `isGatewayFailure`, `isWaitingForFirst`). No inline `x[0]` or `x.length` checks outside a getter or named predicate.
- **Absolute imports only.** Every import inside `src/` uses the `@/` alias (`@/api/schema`, `@/features/measurements/Trend/Trend`), never `./` or `../`. The alias is defined once, in `tsconfig.json` `paths`; Vite reads it via `resolve.tsconfigPaths`. CSS `@import` can't use the alias, so stylesheets that depend on each other are imported in order from TypeScript (`main.tsx` imports `@/styles/tokens.css` before `@/styles/global.css`). One exception: a stylesheet that uses a named size limit (`@media (--below-tablet)`) imports `src/styles/sizes.css` itself, by relative path, because Lightning CSS resolves `@custom-media` at build time only from what the file imports; `sizes.css` holds nothing but those names, so importing it twice adds nothing to the page.
- **One folder per component.** A component's `.tsx`, its `.module.css`, and its test live together in a folder named after it: `MeasurementsPanel/MeasurementsPanel.tsx`, `MeasurementsPanel/MeasurementsPanel.module.css`, `MeasurementsPanel/MeasurementsPanel.test.tsx`. A component never borrows another component's stylesheet. Non-component modules (hooks, formatting, API) stay flat in their feature folder.
- **Layout by layer** (enforced by ESLint `no-restricted-imports` in `eslint.config.js`; imports point one way, `lib ← api ← live ← features ← app`):

  | Folder | Holds | May import |
  |---|---|---|
  | `src/lib` | Plain helpers and shared vocabulary: formatting (`format.ts`, incl. `deviceLabel`, `celsius`), time, theme storage, labels several folders show (`DEVICE_LABELS`, Mode names, `APP_TITLE`) | nothing else in `src/` |
  | `src/api` | Transport, zod schemas, errors, the messages table, one module per endpoint, API paths and live message types | `lib` |
  | `src/live` | The console's one store: `LiveFeed` (WebSocket, back-fill, reconnect), `LiveProvider`/`useLive`, and the reducers and selectors of the live state (`withEvents`, `withBackFill`, `uniqueSince`, `isDeviceOnline`, `isStale`), the Redux slice pattern | `lib`, `api` |
  | `src/components`, `src/hooks` | Components and hooks two or more features or the app share (`ThemeProvider`/`useTheme`, `useNow`) | `lib` (and each other) |
  | `src/features/<name>` (kebab-case) | One thing an operator does or sees: its components, its own helpers and constants | the layers above, **never another feature** |
  | `src/app` | The shell: composes features (`App`, `Console`, `Shell`, `SessionGate`, `StatusLine`, `Tabs`) | everything |
  | `src/test` | Test-only helpers (MSW server, render helpers) | everything; **no production file imports it** |

  What two features share moves down a layer; code with one user stays with it (`Tabs` is only the app's, so it lives in `app/`). Test files are exempt from the layer rule. Relative imports (`./`, `../`) fail lint everywhere, tests included, so the rule can't be bypassed. `src/styles/tokens.css` is the only place colours and type sizes are defined.
- **Design tokens only.** Components use CSS Modules and `var(--token)`. No raw hex values or font sizes outside `tokens.css`.
- **Tests are table-driven** with `it.each`, test through the rendered UI with React Testing Library, and fake the backend at the network with MSW, never by mocking our own modules. A state that should persist is asserted to **hold steady** over several refresh cycles, not just to appear once. **The one exception:** a download cut off part-way by its time limit can't be faked with MSW (aborting mid-body trips an assertion inside jsdom's HTTP client), so that test stubs the browser's `fetch` itself, at the same network boundary, as a browser behaves; the test says why. Browser APIs jsdom lacks (`WebSocket` handshakes that hang, layout, pointer capture) are stubbed the same way.
- **Clean tooling:** `tsc --noEmit`, ESLint (typescript-eslint `strictTypeChecked`), and Prettier all pass (`make frontend-lint`).

## 12. Python & Django (`identity/`)

The Go rules above carry over; these are their Python forms. The identity service owns users, capability grants and tokens, and nothing else: no device knowledge, ever (ADR 0011).

- **Layout by layer** (enforced by import-linter in `identity/pyproject.toml`; imports point one way):

  | Package | Holds | May import |
  |---|---|---|
  | `access/` | The domain: the capability catalog and presets, `User`, `CapabilityGrant`, `AccountChange`, the grant/revoke rules (`access/grants.py` and similar), the seed command, and the Django admin for these models | Django, nothing of ours |
  | `api/` | HTTP only, on DRF's own parts (ADR 0015): `authentication.py` (the session cookie), `permissions.py` (`SameOriginWrites`, `HasCapability`, `HasSession`), `serializers.py` (strict input fields, answers), `errors.py` (the one refusal table and the error shape), `viewsets.py` (`SessionViewSet`, `UserViewSet`) on one router in `urls.py`, cookies. An action reads its input through a serializer, calls `access`, and answers; it holds no rule and catches no refusal (the one exception: `login` and `refresh` catch `Refused`, to log a refused sign-in and to clear the cookies of a refused refresh) | `access` |
  | `config/` | Settings (from the environment only, ADR 0003), URL routing, WSGI, logging setup: the composition root | everything |

  Business rules live in `access`, never in a view or a serializer; a rule written twice is a bug waiting.
- **Adding to the API** (ADR 0015):
  - **A read:** a method with `@action` on the viewset (or a standard one: `list`, `retrieve`), its entry in the viewset's `capabilities` table, and a serializer for what it answers (and an `Input` serializer for any query it reads).
  - **A write:** the same, plus its function in `access/accounts.py` (the rule, under `lock_for_change` if it touches what the last-user-manager rule guards) and an `Input` serializer for its body.
  - **A refusal:** its exception in `access/exceptions.py` and its row in `api/errors.py`'s `REFUSALS` (status, code, field); a new code is a new `ErrorCode` member.
  - Input fields are the strict fields in `api/serializers.py`, never DRF's stock ones (they accept "0" as a number, a number as text, trim whitespace). Guard tests fail when an action has no `capabilities` entry or an input field can refuse with an untranslated code.
- **The Django admin changes accounts only through `access/accounts.py`**, like the API: the same rules and the same lock, refusals shown as form errors (enforced by import-linter: `access.admin` never imports `access.grants`). The one exception: Django's own password forms (add user, set password) keep setting the password, with the same validators; what must follow is still `accounts`' (`is_taken`, `password_was_set`).
- **Constants in `constants.py`** per package, each with a comment: error codes, cookie names and paths, lifetimes, claim names, catalog entries. Error codes are API contract (rule 8): never renamed or reused.
- **Name compound conditions** (rule 5): `is_active_grant(grant)`, `holds(user, capability)`, `is_last_user_manager(user)`, not inline `a and not b or c`.
- **Pass the minimum** (rule 4): a function takes what it uses (`revoke(grant, by)`), not a request or a whole view.
- **Type hints everywhere**, checked by `mypy --strict` with `django-stubs` and `djangorestframework-stubs`. No `Any` except where a library forces it, and then narrowed at once.
- **No raw SQL** (rule 3a): schema only through models and migrations (`makemigrations`, reviewed, never edited once applied); queries only through the ORM.
- **Settings only from the environment.** Every required variable is read at start and a missing or malformed one stops the service with a message naming it; no silent defaults for anything secret or deployment-specific.
- **HTTP responses follow rule 8.** Success: the status plus the payload, no envelope. Failure: the status alone, or error codes (`{"error_code": …}`, with `field` for an input) when the status is ambiguous. DRF's default `{"detail": "…"}` prose never reaches a client: one exception handler (`api/errors.py`) turns every failure into rule 8's shape.
- **Errors** (rule 9): `access` raises specific exceptions, all in `access/exceptions.py` (`GrantExists`, `LastUserManager`); `api/errors.py` maps each to a status and code in one table; the failure is logged once, at the edge, never logged and re-raised.
- **Logging** through the standard `logging` module only, configured once in `config/` as JSON on stdout with the same fields as Go (level, message, request ID). No `print`. Never a password or a token in a log.
- **Tests are table-driven** (rule 10): `@pytest.mark.parametrize` with readable `ids` (or `pytest.param(..., id="…")`) for every test with more than one case. Test through the agreed seam (the Django test client for HTTP and admin pages, the `access` functions for rules), against a real Postgres, never by mocking our own modules. Expected values are literals from the spec.
- **Clean tooling:** `ruff check`, `ruff format --check`, `mypy --strict`, `lint-imports` and `pytest` all pass (`make identity-lint`, `make identity-test`).
