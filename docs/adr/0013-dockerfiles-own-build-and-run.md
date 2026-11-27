# Dockerfiles own build and run; .env owns every value

Amends ADR 0003. There are three Dockerfiles, one per system: `backend/`, `identity/` and `frontend/`. Each is the one place that says how its system's images are built and started: base image and version, user, start command (CMD/ENTRYPOINT) and HEALTHCHECK, one build target per container. That includes the images we don't write code for: the backend's Dockerfile has `postgres`, `prometheus` and `grafana` targets (their config copied from `backend/infrastructure/`), and identity's has its own `postgres` target. The repo-root `.env` stays the one place for values (ports, hosts, secrets, timings), read at run time, so nothing configurable is baked into an image. One compose file, the root `docker-compose.yml`, only wires the containers together: build context and target, environment, ports, volumes, dependencies.

Where a toolchain insists on its own version file (`go.mod`, `.python-version`), the Dockerfile still states the version and a guard test fails when the two disagree. Tests that start a database read the image from their Dockerfile's `postgres` stage, and the frontend's checks run in the frontend Dockerfile's own stage, so no version is written twice. Each system has its own Makefile; the root Makefile forwards `backend-…`, `frontend-…` and `identity-…` targets to them.

What a Dockerfile writes down is fixed behaviour, not configuration: base images and tool versions (golangci-lint is the backend's `lint` stage), the app user's ids, healthcheck timings, and Grafana's anonymous viewing with analytics off. A value that differs between deployments (ports, hosts, secrets, timings like the scrape interval and retention, worker counts, the public host) is never written there; it is an `.env` value, including every host a container reaches another by (`BACKEND_HOST`, `IDENTITY_HOST`, `POSTGRES_HOST`, `PROMETHEUS_HOST`, `MODBUS_SIM_HOST`).

## Consequences

- Changing a version, a start command or a healthcheck means editing one Dockerfile; changing a value means editing `.env`.
- Monitoring config is copied into its image: editing it needs `docker compose up --build`, not just a restart.
- No fallbacks anywhere: application code, Compose (`${VAR:?}`), the Makefiles and scripts all stop with a message naming the missing value.
