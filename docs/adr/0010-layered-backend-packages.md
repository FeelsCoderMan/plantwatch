# The backend is layered: domain, service, infra, transport, app

_Amended by [ADR 0012](0012-repository-and-adapter-layers.md): `infra` is now split into `infrastructure`, `repository` and `adapter`._

`backend/internal` is split into layers whose folder names say what role a package has: `domain` (the plant's types and rules, standard library only), `service` (use cases: orchestration, goroutines, queues; they declare the interfaces they need), `infra` (one wrapper per technology: Postgres, Modbus, JWT, bcrypt, Prometheus), `transport` (HTTP and the live hub), and `app` (one package per binary that wires everything and runs it). `cmd/*` holds only `main.go`; `pkg` is the plant-agnostic toolkit used across the project; `config` parses the environment for `cmd` and `app`; the Simulator is its own application. Imports point one way (`pkg ← domain ← service ← transport ← app ← cmd`, infra beside service, wired by app) and golangci-lint's `depguard` fails the build on any other direction, and on any third-party library used outside the layer that wraps it.

We chose a layered structure over hexagonal (ports/adapters) because Go's implicit interfaces already give the dependency inversion: a service declares the small interface it needs and an infra type satisfies it without knowing, so a separate ports layer would add folders and names but no decoupling. We chose layer-first folders (`internal/service/polling`) over context-first (`internal/polling/{domain,service,…}`) because context-first creates many packages literally named `domain` and `service`, meaningless names that need an alias on every import; layer-first keeps the role in the path and a glossary term or technology in the package name, and every package name under `internal/` is unique.

## Consequences

- Where code goes is decided by its role, not by judgement: a rule → `domain`, orchestration → `service`, a library call → `infra`, an endpoint → `transport/httpapi`, wiring → `app/<binary>`. `CODING_STANDARDS.md` §1 holds the recipes (a new Device, endpoint, table, control rule, technology).
- Plain reads skip the service layer: a handler declares a reader interface that infra satisfies; services exist only where there is orchestration or a rule.
- All Devices poll on one `polling.Loop` (schedule, backoff, status); a new Device supplies only its read step and a field-client method in `infra/modbusclient`.
- Test files are exempt from the layer rules, so integration tests can wire real parts (the Simulator, Postgres).
- Moving across layers is a refactor with a lint failure to guide it, not a silent drift.
