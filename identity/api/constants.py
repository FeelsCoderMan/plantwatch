"""The HTTP API's names, paths, limits and error codes."""

from typing import Literal, NamedTuple


class Cookie(NamedTuple):
    """An HttpOnly cookie: its name, and the paths it travels with."""

    name: str
    path: str


# The two session cookies (ADR 0009). The access token goes with every API
# call; the refresh token only to the sign-in paths.
SESSION_COOKIE = Cookie("plantwatch_session", "/api")
REFRESH_COOKIE = Cookie("plantwatch_refresh", "/api/auth")
COOKIE_SAMESITE: Literal["Strict"] = "Strict"

# A sign-in body larger than this isn't read: credentials are tiny (as in Go).
MAX_CREDENTIALS_BYTES = 4 * 1024

# The sign-in fields, in the order problems are reported.
CREDENTIAL_FIELDS = ("username", "password")

# How a moment is written in an answer (RFC 3339, UTC, like the Go backend).
TIMESTAMP_FORMAT = "%Y-%m-%dT%H:%M:%SZ"

# Error codes (rule 8; API contract, the same as the Go backend's).
CODE_INVALID_JSON = "invalid_json"  # the body isn't the JSON object expected
CODE_REQUIRED = "required"  # a required field is missing

# Where an unexpected failure's cause rides on its answer, for the request log.
CAUSE_ATTRIBUTE = "failure_cause"

# Log record names, and the outcomes a sign-in is logged with.
LOG_SIGN_IN = "sign_in"
OUTCOME_ACCEPTED = "accepted"
OUTCOME_REFUSED = "refused"
