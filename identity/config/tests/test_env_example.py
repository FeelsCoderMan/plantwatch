"""The repo-root .env.example documents exactly what this service reads: a
variable it reads but the file lacks would be missing from the .env `make env` makes, and
an "# IDENTITY:" variable it never reads is a stale setting."""

from pathlib import Path

from config import env
from config.constants import IDENTITY_MARKER, KEY_PATH_VARIABLES

ENV_EXAMPLE = Path(__file__).resolve().parents[3] / ".env.example"


def documented() -> tuple[set[str], set[str]]:
    """Every variable in .env.example, and the ones marked identity-only."""
    every, identity_only = set(), set()
    marked = False
    for raw in ENV_EXAMPLE.read_text().splitlines():
        line = raw.strip()
        if line.startswith(IDENTITY_MARKER):
            marked = True
            continue
        if line == "" or line.startswith("#"):
            continue
        name = line.split("=", 1)[0].strip()
        every.add(name)
        if marked:
            identity_only.add(name)
        marked = False
    return every, identity_only


def test_every_variable_the_service_reads_is_documented() -> None:
    every, _ = documented()

    assert env.READ - every == set()


def test_every_identity_variable_is_read() -> None:
    _, identity_only = documented()
    read = env.READ | set(KEY_PATH_VARIABLES)  # the key generator reads the key paths

    assert identity_only - read == set()
