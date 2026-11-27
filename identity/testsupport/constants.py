"""Fixed values for the test run."""

import re
from pathlib import Path

# identity/, where its Dockerfile and toolchain files live.
IDENTITY_ROOT = Path(__file__).resolve().parents[1]
# The one Dockerfile: its stages name every image identity runs (ADR 0013).
IDENTITY_DOCKERFILE = IDENTITY_ROOT / "Dockerfile"
# The stage whose image is the service's Python, which the toolchain must match.
PYTHON_STAGE = "base"
# identity-postgres's stage: the tests start the same database image.
POSTGRES_STAGE = "postgres"
# A FROM instruction: optional --flags, the image, and its stage name (any
# letter case). The same pattern as backend/internal/testutil/constants.go's fromLine.
FROM_LINE = re.compile(r"^\s*FROM\s+(?:--\S+\s+)*(\S+)\s+AS\s+(\S+)", re.IGNORECASE)
# The port Postgres listens on in its container.
POSTGRES_PORT = 5432

# Where a test run's throwaway keypair is written.
KEYS_DIR_PREFIX = "identity-test-keys-"
PRIVATE_KEY_FILE = "private.pem"
PUBLIC_KEY_FILE = "public.pem"

# The environment the tests run under; secrets here are test-only.
TEST_ENV = {
    "IDENTITY_SECRET_KEY": "test-only-secret-key-0123456789abcdef",
    "PUBLIC_HOST": "localhost",
    "IDENTITY_HOST": "identity",
    "FRONTEND_HOST_PORT": "13000",
    "IDENTITY_POSTGRES_SSLMODE": "disable",
    "ACCESS_TOKEN_TTL": "5m",
    "REFRESH_TOKEN_TTL": "8h",
    "SESSION_COOKIE_SECURE": "false",
    "IDENTITY_ADMIN_PASSWORD": "test-admin-password",
    "SEED_VIEWER_PASSWORD": "test-viewer-password",
    "SEED_OPERATOR_PASSWORD": "test-operator-password",
    "LOG_LEVEL": "warning",
}

# What mypy's Django plugin needs to load the settings (no database is used).
LINT_ENV = {
    **TEST_ENV,
    "IDENTITY_POSTGRES_HOST": "unused",
    "IDENTITY_POSTGRES_PORT": "5432",
    "IDENTITY_POSTGRES_USER": "unused",
    "IDENTITY_POSTGRES_PASSWORD": "unused",
    "IDENTITY_POSTGRES_DB": "unused",
}
