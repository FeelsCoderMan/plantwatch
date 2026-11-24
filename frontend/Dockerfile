# syntax=docker/dockerfile:1

FROM node:22.23.1-alpine3.24 AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY . .
RUN npm run build

# Non-root nginx; listens on FRONTEND_HTTP_PORT and proxies /api to the backend.
FROM nginxinc/nginx-unprivileged:1.31.2-alpine AS runtime
COPY nginx/default.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /app/dist /usr/share/nginx/html
