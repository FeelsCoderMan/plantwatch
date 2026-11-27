# GORM with gormigrate: one explicit, append-only migration chain, no AutoMigrate

The device database is accessed through GORM, using `gorm.io/driver/postgres` (which runs on pgx), and its schema is managed only by a gormigrate migration chain written in Go. There are no `.sql` files, no raw SQL statements, and no `AutoMigrate`, including gormigrate's `InitSchema`. AutoMigrate silently skips tables and columns that already exist, which hides mistakes. Instead, each migration calls explicit `Migrator()` operations (`CreateTable`, `AddColumn`, …) that fail loudly, on struct copies frozen inside the migration, and has a matching `Rollback`. Every database, empty or existing, runs the same chain, so fresh and upgraded databases are identical by construction. Migrations run in a transaction (`UseTransaction`). The binary refuses to start against a database that has migration IDs it doesn't know (`ValidateUnknownMigrations`), which protects an older binary from a newer schema without needing app version numbers. Migrations are append-only: IDs are timestamped, and a committed migration is never edited, only superseded by a new one.

## Consequences

- An integration test runs up → down to empty → up, and uses the live models against the result. It catches broken rollbacks and live models that no longer match the tables.
- Migrations are not part of the server. A separate `migrate` binary (`up`, or `down` for the last migration only) runs as a one-shot Compose service; the server starts only after it exits successfully, and the server binary doesn't link gormigrate at all.
