# Infra is split into infrastructure, repository and adapter

Amends ADR 0010. The `infra` layer held three kinds of code under one name: setting up a technology (the Postgres connection and migrations), the database repositories, and the wrappers services call to reach outside systems (Modbus, session tokens, Prometheus). We split it by role so the folder again says what a package does:

- `internal/infrastructure/<technology>`: only what runs and sets up infrastructure. Today `infrastructure/postgres`: connect with retry, ping, close, the GORM log adapter, and `migrations/`.
- `internal/repository`: one package holding a repository per table (`Measurements`, `Events`, `FanControl`). Each is built from `*postgres.DB` and queries through `DB.Gorm()`.
- `internal/adapter/<system>`: one wrapper per outside system, satisfying an interface a service or handler declares (`modbusclient`, `tokens`, `metrics`, `promquery`).

This gives the backend the handler (`transport/httpapi`) → service → repository shape many Go developers know, without changing how dependencies point: services and transport still declare the interfaces they need, repositories and adapters satisfy them implicitly, and `app` wires them. We chose one `repository` package over `repository/postgres` (its name would clash with `infrastructure/postgres` and need an alias, against the unique-name rule) and over a package per table (`fancontrol` would clash with `service/fancontrol`).

## Consequences

- A new table: a migration in `infrastructure/postgres/migrations` + a repository in `repository` + the consumer's interface.
- A new technology (e.g. MQTT): its adapter in `adapter/<system>`; anything it must start or set up in `infrastructure/<technology>`.
- GORM is allowed in exactly two packages, `infrastructure/postgres` and `repository`; depguard fails the build anywhere else.
