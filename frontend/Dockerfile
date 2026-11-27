# syntax=docker/dockerfile:1

# The console's images (ADR 0013). Every value comes from .env: the ports at
# run time, the Grafana link at build time (Vite builds it into the app).

# deps: Node and the locked packages. make frontend-test and frontend-lint run
# in this stage too, so Node's version is written only here.
FROM node:22.23.1-alpine3.24 AS deps
WORKDIR /app
COPY package.json package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund

# build: the production bundle.
FROM deps AS build
COPY . .
ARG VITE_GRAFANA_URL
ENV VITE_GRAFANA_URL=$VITE_GRAFANA_URL
RUN test -n "$VITE_GRAFANA_URL" && npm run build

# runtime: non-root nginx serving the bundle on FRONTEND_HTTP_PORT and proxying
# the API (nginx/default.conf.template, filled from the environment at start).
FROM nginxinc/nginx-unprivileged:1.31.2-alpine AS runtime
COPY nginx/default.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /app/dist /usr/share/nginx/html
# 127.0.0.1, not localhost: localhost resolves to IPv6 first, and nginx listens on IPv4.
HEALTHCHECK --interval=5s --timeout=3s --retries=5 \
  CMD wget -q -O /dev/null "http://127.0.0.1:${FRONTEND_HTTP_PORT}/" || exit 1
