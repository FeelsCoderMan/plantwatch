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

# What a 401 names as the way to sign in (its WWW-Authenticate value): the
# session cookie, never a bearer token.
AUTHENTICATE_HEADER = 'Cookie realm="plantwatch"'

# A body larger than this isn't read: credentials and capability lists are
# tiny (as in Go).
MAX_BODY_BYTES = 4 * 1024

# The sign-in fields, in the order problems are reported.
CREDENTIAL_FIELDS = ("username", "password")

# How a moment is written in an answer (RFC 3339, UTC, like the Go backend).
TIMESTAMP_FORMAT = "%Y-%m-%dT%H:%M:%SZ"

# How a history entry's moment is written: to the microsecond, so two saves
# in one second stay apart and a page's cursor is exact.
HISTORY_TIMESTAMP_FORMAT = "%Y-%m-%dT%H:%M:%S.%fZ"

# History pages: how many entries by default, and the most one may ask for.
HISTORY_PAGE = 50

# Error codes (rule 8; API contract, the same as the Go backend's).
CODE_INVALID_JSON = "invalid_json"  # the body isn't the JSON object expected
CODE_REQUIRED = "required"  # a required field is missing
CODE_USERNAME_TAKEN = "username_taken"  # another user has this username
CODE_INVALID_USERNAME = "invalid_username"  # letters, digits and @ . + - _ only; at most 150
CODE_UNKNOWN_CAPABILITY = "unknown_capability"  # not in the capability catalog
CODE_INVALID_CAPABILITIES = "invalid_capabilities"  # capabilities isn't a list of names
CODE_INVALID_VERSION = "invalid_version"  # version isn't a whole number, 0 or more
CODE_CAPABILITIES_CHANGED = "capabilities_changed"  # changed since the version the save is based on
CODE_CANNOT_CHANGE_OWN_MANAGEMENT = "cannot_change_own_management"  # your own Manage users
CODE_CANNOT_DEACTIVATE_SELF = "cannot_deactivate_self"  # your own account
CODE_LAST_USER_MANAGER = "last_user_manager"  # the last active user who can manage users
CODE_INVALID_LIMIT = "invalid_limit"  # not a whole number from 1 to HISTORY_PAGE
CODE_INVALID_TIMESTAMP = "invalid_timestamp"  # not an RFC 3339 time with its zone
CODE_PASSWORD_REJECTED = "password_rejected"  # noqa: S105 (an error code): breaks a rule not below

# The password rules' codes, the same as Django's validators give. A code
# Django adds later is sent as password_rejected: ours are contract (rule 8).
PASSWORD_CODES = frozenset(
    {
        "password_too_short",  # fewer than 8 characters
        "password_too_common",  # on the common-passwords list
        "password_entirely_numeric",  # only digits
        "password_too_similar",  # too like the username
    }
)

# The field a password reset sends.
PASSWORD_FIELDS = ("password",)

# The fields a new user is created with, in the order problems are reported.
NEW_USER_FIELDS = ("username", "password")

# Where an unexpected failure's cause rides on its answer, for the request log.
CAUSE_ATTRIBUTE = "failure_cause"

# Log record names, and the outcomes a sign-in is logged with.
LOG_SIGN_IN = "sign_in"
OUTCOME_ACCEPTED = "accepted"
OUTCOME_REFUSED = "refused"
