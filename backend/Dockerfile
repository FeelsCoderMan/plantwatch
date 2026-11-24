# syntax=docker/dockerfile:1

# One build stage compiles every binary; each runtime target copies its own.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/...

# Runtime base: pinned Alpine with curl for Compose healthchecks, non-root user.
FROM alpine:3.24 AS runtime
RUN apk add --no-cache curl \
 && addgroup -S app && adduser -S -G app app
USER app

FROM runtime AS server
COPY --from=build /out/server /usr/local/bin/server
ENTRYPOINT ["/usr/local/bin/server"]

FROM runtime AS migrate
COPY --from=build /out/migrate /usr/local/bin/migrate
# The command (up/down) comes from Compose.
ENTRYPOINT ["/usr/local/bin/migrate"]

FROM runtime AS modbus-sim
COPY --from=build /out/modbus-sim /usr/local/bin/modbus-sim
ENTRYPOINT ["/usr/local/bin/modbus-sim"]
