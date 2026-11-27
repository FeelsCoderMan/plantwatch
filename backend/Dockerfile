# syntax=docker/dockerfile:1

# The backend system's images (ADR 0013): one target per container, each owning
# its start command and healthcheck. Every value (ports, hosts, secrets,
# timings) comes from .env at run time.

# build: compiles every Go binary. Its image is the Go that go.mod must match
# (a test checks).
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/...

# lint: golangci-lint, pinned here like every other tool and image. Not a
# container: make backend-lint runs it over the mounted source.
FROM golangci/golangci-lint:v2.15.0-alpine AS lint

# runtime: pinned Alpine with curl for healthchecks, and a non-root user.
FROM alpine:3.24 AS runtime
RUN apk add --no-cache curl \
 && addgroup -S app && adduser -S -G app app
USER app

# server: the device-facing backend.
FROM runtime AS server
COPY --from=build /out/server /usr/local/bin/server
ENTRYPOINT ["/usr/local/bin/server"]
HEALTHCHECK --interval=5s --timeout=3s --retries=5 --start-period=5s \
  CMD curl -fsS "http://localhost:${BACKEND_HTTP_PORT}/readyz" || exit 1

# migrate: applies pending migrations, then exits. `down` rolls back the last
# one instead (make backend-migrate-down).
FROM runtime AS migrate
COPY --from=build /out/migrate /usr/local/bin/migrate
ENTRYPOINT ["/usr/local/bin/migrate"]
CMD ["up"]

# modbus-sim: the Simulator's Devices, their fault proxies and its admin API.
FROM runtime AS modbus-sim
COPY --from=build /out/modbus-sim /usr/local/bin/modbus-sim
ENTRYPOINT ["/usr/local/bin/modbus-sim"]
HEALTHCHECK --interval=5s --timeout=3s --retries=5 \
  CMD nc -z localhost "${MODBUS_SENSOR_PORT}" || exit 1

# postgres: the device database. The Go tests start the same image (testutil
# reads this stage).
FROM postgres:18-alpine AS postgres
HEALTHCHECK --interval=2s --timeout=3s --retries=15 \
  CMD pg_isready -U "$POSTGRES_USER" -d "$POSTGRES_DB" || exit 1

# prometheus: scrapes the backend's /metrics. Its config can't read the
# environment, so start.sh fills the template first.
FROM prom/prometheus:v3.5.0 AS prometheus
COPY infrastructure/prometheus/prometheus.yml.template /etc/prometheus/prometheus.yml.template
COPY --chmod=0755 infrastructure/prometheus/start.sh /etc/prometheus/start.sh
ENTRYPOINT ["/etc/prometheus/start.sh"]
HEALTHCHECK --interval=5s --timeout=3s --retries=5 \
  CMD wget -q -O /dev/null "http://127.0.0.1:${PROMETHEUS_HTTP_PORT}/-/ready" || exit 1

# grafana: the Plant overview dashboard, provisioned with its Prometheus
# datasource. Anyone who reaches it may view; editing needs the admin.
FROM grafana/grafana:12.1.1 AS grafana
ENV GF_AUTH_ANONYMOUS_ENABLED=true \
    GF_AUTH_ANONYMOUS_ORG_ROLE=Viewer \
    GF_USERS_ALLOW_SIGN_UP=false \
    GF_ANALYTICS_REPORTING_ENABLED=false \
    GF_ANALYTICS_CHECK_FOR_UPDATES=false \
    GF_DASHBOARDS_DEFAULT_HOME_DASHBOARD_PATH=/etc/grafana/dashboards/plant-overview.json
COPY infrastructure/grafana/provisioning /etc/grafana/provisioning
COPY infrastructure/grafana/dashboards /etc/grafana/dashboards
HEALTHCHECK --interval=5s --timeout=3s --retries=10 \
  CMD wget -q -O /dev/null "http://127.0.0.1:${GF_SERVER_HTTP_PORT}/api/health" || exit 1
