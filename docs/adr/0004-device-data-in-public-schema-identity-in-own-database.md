# Device data lives in the default schema; the identity service gets its own database

Device tables live in Postgres's default `public` schema of the `plantwatch` database. The Django identity service will get a separate database, not a separate schema. We wanted a dedicated `device` schema, but GORM can create tables and not schemas, and we chose to keep all schema changes in GORM (no SQL files, no raw SQL statements, no Postgres init scripts). A separate database for identity data isolates identity more strongly than a schema would: a bad migration in one database leaves the other alone.

## Consequences

- Until the identity service exists, the backend's own sign-in keeps a small `users` table (username, bcrypt hash, Role) in the device database, created by an ordinary migration. Users then move to the identity service's own database and that table is dropped.
- Update, 2026-11-26: the identity database runs in its own Postgres container (`identity-postgres`, its own volume and credentials). The Postgres image creates the database from `POSTGRES_DB`, so no init script or raw SQL is needed; on one server, a second database would have needed either, and an init script only runs on a fresh volume. The schema comes only from Django's models and migrations, as the device schema comes only from GORM's.
- Update, 2026-11-27: Users have moved. Migration `202611270001_drop_users` drops the device database's `users` table (its rollback recreates it empty, so the chain still goes down and up); Users and their Capability grants live only in the identity database.
