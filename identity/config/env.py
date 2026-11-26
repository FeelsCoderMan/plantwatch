"""Reads the service's configuration from the environment (ADR 0003).

Every variable is required: a missing or malformed one stops the service at
start with a message naming it, never a silent default.
"""

import os
import re
from datetime import timedelta
from pathlib import Path

from config.constants import DURATION_PART, DURATION_PATTERN, DURATION_UNITS

# Every variable read so far, for the test that keeps .env.example in step.
READ: set[str] = set()


class ConfigError(Exception):
    """A required environment variable is missing or malformed."""


def required(name: str) -> str:
    """The value of name; missing or empty stops the service."""
    READ.add(name)
    value = os.environ.get(name, "")
    if value == "":
        raise ConfigError(f"{name} is required (copy .env.example to .env, or run make env)")
    return value


def required_int(name: str) -> int:
    """name as a whole number."""
    value = required(name)
    if not value.isdigit():
        raise ConfigError(f"{name} must be a whole number, got {value!r}")
    return int(value)


def required_bool(name: str) -> bool:
    """name as true or false."""
    value = required(name).lower()
    if value not in ("true", "false"):
        raise ConfigError(f"{name} must be true or false, got {value!r}")
    return value == "true"


def required_list(name: str) -> list[str]:
    """name as a comma-separated list, each item trimmed."""
    return [item.strip() for item in required(name).split(",") if item.strip()]


def required_duration(name: str) -> timedelta:
    """name as a duration the way Go writes it: 30s, 5m, 8h, 1h30m."""
    value = required(name)
    if not is_duration(value):
        raise ConfigError(f"{name} must be a duration such as 30s, 5m or 8h, got {value!r}")
    parts = re.findall(DURATION_PART, value)
    return sum((timedelta(seconds=int(n) * DURATION_UNITS[unit]) for n, unit in parts), timedelta())


def is_duration(value: str) -> bool:
    """Whether value is written as Go writes a duration (30s, 5m, 1h30m)."""
    return re.fullmatch(DURATION_PATTERN, value) is not None


def required_file(name: str) -> str:
    """The contents of the file name points to."""
    path = Path(required(name))
    if not path.is_file():
        raise ConfigError(f"{name} points to {path}, which is not a readable file")
    return path.read_text()
