# syntax=docker/dockerfile:1

# Identity's images (ADR 0011, ADR 0013): one target per container, each owning
# its start command and healthcheck. Every value (ports, workers, database,
# keys) comes from .env at run time; a missing one stops the container.

# base: the service's Python, its locked dependencies and code, and the app user.
FROM python:3.13-slim AS base
COPY --from=ghcr.io/astral-sh/uv:0.13.7 /uv /usr/local/bin/uv
ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    UV_COMPILE_BYTECODE=1 \
    UV_LINK_MODE=copy \
    UV_PROJECT_ENVIRONMENT=/opt/venv \
    PATH=/opt/venv/bin:$PATH
# The app user's ids, declared once: keygen hands this user the private key.
ENV APP_UID=10001 \
    APP_GID=10001
WORKDIR /app
COPY pyproject.toml uv.lock .python-version ./
RUN --mount=type=cache,target=/root/.cache/uv uv sync --frozen --no-dev
COPY . .
RUN groupadd --system --gid "$APP_GID" app \
 && useradd --system --uid "$APP_UID" --gid app --no-create-home app \
 && mkdir -p staticfiles && chown app:app staticfiles
USER app

# identity: sign-in, refresh, the users API and the Django admin, under
# gunicorn (start.sh). Its healthcheck asks at IDENTITY_HOST, a host it answers to.
FROM base AS identity
CMD ["./start.sh"]
HEALTHCHECK --interval=5s --timeout=3s --retries=5 --start-period=10s \
  CMD python -c "import os, urllib.request; urllib.request.urlopen('http://' + os.environ['IDENTITY_HOST'] + ':' + os.environ['IDENTITY_HTTP_PORT'] + '/healthz', timeout=2)"

# keygen (identity-keys): makes the signing keypair on first start, then exits.
# Root, because the key volumes start root-owned; it hands the private key to
# the app user.
FROM base AS keygen
USER root
CMD ["python", "-m", "config.keygen"]

# migrate (identity-migrate): applies the migrations, then creates the demo
# accounts that don't exist yet, and exits.
FROM base AS migrate
CMD ["sh", "-c", "python manage.py migrate --noinput && python manage.py seed"]

# postgres (identity-postgres): identity's own database (ADR 0004). The tests
# start the same image (testsupport reads this stage).
FROM postgres:18-alpine AS postgres
HEALTHCHECK --interval=2s --timeout=3s --retries=15 \
  CMD pg_isready -U "$POSTGRES_USER" -d "$POSTGRES_DB" || exit 1
