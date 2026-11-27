#!/bin/sh
# Starts the identity service (identity/Dockerfile's identity target): collects
# the Django admin's static files, then serves under gunicorn. Its port and
# worker count come from .env; a missing one stops the container with its name.
set -eu
: "${IDENTITY_HTTP_PORT:?is required}"
: "${IDENTITY_WORKERS:?is required}"

python manage.py collectstatic --noinput --verbosity 0
exec gunicorn config.wsgi --bind "0.0.0.0:${IDENTITY_HTTP_PORT}" --workers "${IDENTITY_WORKERS}"
