"""Constants of the composition root."""

# The comment that marks a variable in .env.example as read only by this service.
IDENTITY_MARKER = "# IDENTITY:"

# Seconds in each unit a duration may use (Go's spelling: 30s, 5m, 8h).
DURATION_UNITS = {"h": 3600, "m": 60, "s": 1}

# Where the identity service's API and admin are served, behind nginx on the
# console's origin (ADR 0009: same origin, no CORS).
API_PREFIX = "api/"
ADMIN_PREFIX = "admin/"

# The header that carries a request's ID, as in the Go services.
REQUEST_ID_HEADER = "X-Request-ID"

# The one log record each request leaves.
LOG_HTTP_REQUEST = "http_request"

# The health probe compose and orchestrators call.
HEALTH_PATH = "healthz"

# The JWT claims the Go backend checks: who issued the token, and for whom.
TOKEN_ISSUER = "plantwatch-identity"  # noqa: S105 (a public claim value, not a secret)
TOKEN_AUDIENCE = "plantwatch-backend"  # noqa: S105 (a public claim value, not a secret)

# The token signing keypair (config.keygen): RSA size and exponent, who may
# read each file (the private key only its owner), and where the keys go.
KEY_BITS = 2048
PUBLIC_EXPONENT = 65537
PRIVATE_KEY_MODE = 0o600
PUBLIC_KEY_MODE = 0o644
KEY_PATH_VARIABLES = ("IDENTITY_PRIVATE_KEY_PATH", "IDENTITY_PUBLIC_KEY_PATH")

# The identity image's app user and group ids, who must read the private key:
# set once by the Dockerfile (ENV), not by .env (ADR 0013).
APP_USER_VARIABLES = ("APP_UID", "APP_GID")

# A duration as Go writes it: one or more number-and-unit pairs (1h30m).
DURATION_PATTERN = r"(?:\d+[hms])+"
DURATION_PART = r"(\d+)([hms])"
