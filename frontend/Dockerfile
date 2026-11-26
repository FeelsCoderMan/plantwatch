# syntax=docker/dockerfile:1

FROM node:22.23.1-alpine3.24 AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY . .
# Built into the app (Vite reads VITE_* from the environment at build time).
ARG VITE_GRAFANA_URL
ENV VITE_GRAFANA_URL=$VITE_GRAFANA_URL
RUN test -n "$VITE_GRAFANA_URL" && npm run build

# Non-root nginx; listens on FRONTEND_HTTP_PORT and proxies /api to the backend.
FROM nginxinc/nginx-unprivileged:1.31.2-alpine AS runtime
COPY nginx/default.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /app/dist /usr/share/nginx/html
