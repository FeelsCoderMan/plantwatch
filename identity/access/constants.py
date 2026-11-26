"""The capability catalog and the presets built from it.

Each is a plain string, one for each thing to see or do. Granting one never
implies another. The Go backend checks the device capabilities on each route; the two
users capabilities are this service's own (the console's Users tab).
"""

from django.db import models


class Capability(models.TextChoices):
    """Every capability that can be granted, in catalog order."""

    READ_SENSOR = "read:sensor", "See sensor readings"
    READ_RELAY = "read:relay", "See relay states"
    READ_THERMOCOUPLE = "read:thermocouple", "See thermocouple readings"
    READ_FAN_SPEED = "read:fan_speed", "See fan speed"
    READ_EVENTS = "read:events", "See the event log"
    READ_DEVICE_STATUS = "read:device_status", "See device status"
    WRITE_RELAY = "write:relay", "Switch relays"
    WRITE_FAN_SPEED = "write:fan_speed", "Set fan speed"
    WRITE_THRESHOLDS = "write:thresholds", "Change Fan control settings"
    WRITE_RESET = "write:reset", "Reset devices"
    READ_USERS = "read:users", "See users and their capabilities"
    WRITE_USERS = "write:users", "Manage users and their capabilities"


# Catalog order, for sorting what a user holds.
CATALOG_ORDER = {c.value: i for i, c in enumerate(Capability)}

_USERS: list[Capability] = [Capability.READ_USERS, Capability.WRITE_USERS]
_READS: list[Capability] = [c for c in Capability if c.startswith("read:") and c not in _USERS]
_WRITES: list[Capability] = [c for c in Capability if c.startswith("write:") and c not in _USERS]


class Preset(models.TextChoices):
    """Shortcuts that grant a set of capabilities; nothing stores them."""

    VIEWER = "viewer", "Viewer"
    OPERATOR = "operator", "Operator"
    ADMIN = "admin", "Admin"


# What each preset grants: Viewer reads everything, Operator also controls
# everything, Admin also manages users.
PRESET_CAPABILITIES: dict[Preset, list[Capability]] = {
    Preset.VIEWER: _READS,
    Preset.OPERATOR: _READS + _WRITES,
    Preset.ADMIN: _READS + _WRITES + _USERS,
}


class AccountChangeKind(models.TextChoices):
    """What an AccountChange records."""

    DEACTIVATED = "deactivated", "Deactivated"
    REACTIVATED = "reactivated", "Reactivated"
    PASSWORD_RESET = "password_reset", "Password reset"


# The longest capability or change name stored.
NAME_LENGTH = 64

# The token claims this service writes (the Go backend reads username and perms).
USERNAME_CLAIM = "username"
PERMS_CLAIM = "perms"
USER_ID_CLAIM = "user_id"  # simplejwt's own, to find the user again on refresh
EXPIRY_CLAIM = "exp"  # when a token stops being accepted (seconds since the epoch)
TOKEN_ID_CLAIM = "jti"  # noqa: S105 (a claim name, not a secret): a token's ID, to blacklist it

# What the Django admin says (plain language: an admin reads it).
ADMIN_TEXT = {
    "grant": "Capability",
    "grants": "Capabilities (revoked ones stay as history)",
    "revoke": "Revoke",
    "already_held": "{user} already holds {capability}.",
}

# The demo accounts the seed command creates once: username, preset, and
# whether the account may also use the Django admin site.
SEED_ACCOUNTS = [
    ("admin", Preset.ADMIN, True),
    ("operator", Preset.OPERATOR, False),
    ("viewer", Preset.VIEWER, False),
]

# Log record names.
LOG_SEEDED = "seeded"
