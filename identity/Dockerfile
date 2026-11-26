# syntax=docker/dockerfile:1

# The identity service: Django under gunicorn. The same image runs the
# one-shot key generator (identity-keys) and migrations (identity-migrate).
FROM python:3.13-slim AS identity
COPY --from=ghcr.io/astral-sh/uv:0.13.7 /uv /usr/local/bin/uv
ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    UV_COMPILE_BYTECODE=1 \
    UV_LINK_MODE=copy \
    UV_PROJECT_ENVIRONMENT=/opt/venv \
    PATH=/opt/venv/bin:$PATH
WORKDIR /app
COPY pyproject.toml uv.lock .python-version ./
RUN --mount=type=cache,target=/root/.cache/uv uv sync --frozen --no-dev
COPY . .
# A fixed, non-root user: keygen hands it the private key (keygen.APP_UID).
RUN groupadd --system --gid 10001 app \
 && useradd --system --uid 10001 --gid app --no-create-home app \
 && mkdir -p staticfiles && chown app:app staticfiles
USER app
