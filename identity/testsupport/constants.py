"""Fixed values for the test run."""

# The same Postgres the stack runs, and the port it listens on in its container.
POSTGRES_IMAGE = "postgres:18-alpine"
POSTGRES_PORT = 5432

# Where a test run's throwaway keypair is written.
KEYS_DIR_PREFIX = "identity-test-keys-"
PRIVATE_KEY_FILE = "private.pem"
PUBLIC_KEY_FILE = "public.pem"

# The environment the tests run under; secrets here are test-only.
TEST_ENV = {
    "IDENTITY_SECRET_KEY": "test-only-secret-key-0123456789abcdef",
    "IDENTITY_ALLOWED_HOSTS": "testserver,localhost",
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
