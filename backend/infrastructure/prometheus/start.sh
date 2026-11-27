#!/bin/sh
# Starts Prometheus (backend/Dockerfile's prometheus target). Its config file
# can't read the environment, so the template is filled from .env's values
# first; a missing one stops the container with its name.
set -eu
: "${BACKEND_HOST:?is required}"
: "${BACKEND_HTTP_PORT:?is required}"
: "${PROMETHEUS_HTTP_PORT:?is required}"
: "${PROMETHEUS_SCRAPE_INTERVAL:?is required}"
: "${PROMETHEUS_RETENTION:?is required}"

sed -e "s|\${BACKEND_HOST}|${BACKEND_HOST}|g" \
    -e "s|\${BACKEND_HTTP_PORT}|${BACKEND_HTTP_PORT}|g" \
    -e "s|\${PROMETHEUS_SCRAPE_INTERVAL}|${PROMETHEUS_SCRAPE_INTERVAL}|g" \
    /etc/prometheus/prometheus.yml.template > /prometheus/prometheus.yml

exec /bin/prometheus \
  --config.file=/prometheus/prometheus.yml \
  --storage.tsdb.path=/prometheus \
  --storage.tsdb.retention.time="${PROMETHEUS_RETENTION}" \
  --web.listen-address=":${PROMETHEUS_HTTP_PORT}"
