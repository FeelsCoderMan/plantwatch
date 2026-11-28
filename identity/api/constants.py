"""The HTTP API's names, paths, limits and error codes."""

from enum import StrEnum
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

# What DRF needs from the authentication class to answer a refused session
# with 401 rather than 403. The header itself is never sent (api/errors.py
# answers with the status alone).
AUTHENTICATE_HEADER = 'Cookie realm="plantwatch"'

# A body larger than this isn't read: credentials and capability lists are
# tiny (as in Go).
MAX_BODY_BYTES = 4 * 1024

# The Content-Type a body is read as JSON under: any (a body is JSON or invalid_json).
ANY_MEDIA_TYPE = "*/*"

# How a moment is written in an answer (RFC 3339, UTC, like the Go backend).
TIMESTAMP_FORMAT = "%Y-%m-%dT%H:%M:%SZ"

# How a history entry's moment is written: to the microsecond, so two saves
# in one second stay apart and a page's cursor is exact.
HISTORY_TIMESTAMP_FORMAT = "%Y-%m-%dT%H:%M:%S.%fZ"

# History pages: how many entries by default, and the most one may ask for.
HISTORY_PAGE = 50


# Error codes (rule 8; API contract, the same as the Go backend's): never
# renamed or reused.
class ErrorCode(StrEnum):
    """Every code an answer names a problem by."""

    INVALID_JSON = "invalid_json"  # the body isn't the JSON object expected
    REQUIRED = "required"  # a required field is missing (or empty, or not text)
    USERNAME_TAKEN = "username_taken"  # another user has this username
    INVALID_USERNAME = "invalid_username"  # letters, digits and @ . + - _ only; at most 150
    UNKNOWN_CAPABILITY = "unknown_capability"  # not in the capability catalog
    INVALID_CAPABILITIES = "invalid_capabilities"  # capabilities isn't a list of names
    INVALID_VERSION = "invalid_version"  # version isn't a whole number, 0 or more
    CAPABILITIES_CHANGED = "capabilities_changed"  # changed since the version the save is based on
    CANNOT_CHANGE_OWN_MANAGEMENT = "cannot_change_own_management"  # your own Manage users
    CANNOT_DEACTIVATE_SELF = "cannot_deactivate_self"  # your own account
    LAST_USER_MANAGER = "last_user_manager"  # the last active user who can manage users
    INVALID_LIMIT = "invalid_limit"  # not a whole number from 1 to HISTORY_PAGE
    INVALID_TIMESTAMP = "invalid_timestamp"  # not an RFC 3339 time with its zone
    PASSWORD_REJECTED = "password_rejected"  # noqa: S105 (an error code): breaks a rule not below


# What a refusal every input field shares becomes: missing, null or empty is required.
SHARED_CODES: dict[str, ErrorCode] = {
    "required": ErrorCode.REQUIRED,
    "null": ErrorCode.REQUIRED,
    "blank": ErrorCode.REQUIRED,
}

# The username part of a user's path: anything but a slash (letters, digits
# and @ . + - _ are what a username may have; DRF's default refuses ".").
USERNAME_PATH_PATTERN = "[^/]+"

# The request header a write's own origin is read from (ADR 0009).
ORIGIN_HEADER = "Origin"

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

# Where an unexpected failure's cause rides on its answer, for the request log.
CAUSE_ATTRIBUTE = "failure_cause"

# Log record names, and the outcomes a sign-in is logged with.
LOG_SIGN_IN = "sign_in"
OUTCOME_ACCEPTED = "accepted"
OUTCOME_REFUSED = "refused"
