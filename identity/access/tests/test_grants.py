"""The grant rules (seam 2): grants are append-only, so their rows are the
audit log; one active grant per user and capability; presets are shortcuts
that create grants, never a stored role."""

import pytest
from django.db import IntegrityError

from access.constants import Capability, Preset
from access.exceptions import AlreadyRevoked, GrantExists
from access.grants import (
    active_capabilities,
    apply_preset,
    grant,
    revoke,
)
from access.models import CapabilityGrant, User

pytestmark = pytest.mark.django_db

READS = [
    "read:sensor",
    "read:relay",
    "read:thermocouple",
    "read:fan_speed",
    "read:events",
    "read:device_status",
]
WRITES = ["write:relay", "write:fan_speed", "write:thresholds", "write:reset"]
USERS = ["read:users", "write:users"]


@pytest.fixture
def admin() -> User:
    return User.objects.create_user("alice", password="unused-in-these-tests")


@pytest.fixture
def bob() -> User:
    return User.objects.create_user("bob", password="unused-in-these-tests")


def test_a_grant_records_who_granted_it(admin: User, bob: User) -> None:
    g = grant(bob, Capability.WRITE_RELAY, by=admin)

    assert (g.capability, g.granted_by, g.revoked_at) == ("write:relay", admin, None)
    assert g.granted_at is not None


def test_revoking_records_who_and_when_and_keeps_the_row(admin: User, bob: User) -> None:
    g = grant(bob, Capability.WRITE_RELAY, by=admin)

    revoke(g, by=admin)

    g.refresh_from_db()
    assert (g.revoked_by, g.revoked_at is not None) == (admin, True)
    assert CapabilityGrant.objects.filter(user=bob).count() == 1


def test_a_revoked_grant_cant_be_revoked_again(admin: User, bob: User) -> None:
    g = grant(bob, Capability.WRITE_RELAY, by=admin)
    revoke(g, by=admin)

    with pytest.raises(AlreadyRevoked):
        revoke(g, by=admin)


def test_a_second_active_grant_is_refused(admin: User, bob: User) -> None:
    grant(bob, Capability.WRITE_RELAY, by=admin)

    with pytest.raises(GrantExists):
        grant(bob, Capability.WRITE_RELAY, by=admin)


def test_granting_again_after_a_revoke_is_allowed(admin: User, bob: User) -> None:
    revoke(grant(bob, Capability.WRITE_RELAY, by=admin), by=admin)

    assert grant(bob, Capability.WRITE_RELAY, by=admin).revoked_at is None


def test_the_database_itself_refuses_two_active_grants(admin: User, bob: User) -> None:
    CapabilityGrant.objects.create(user=bob, capability="write:relay", granted_by=admin)

    with pytest.raises(IntegrityError):
        CapabilityGrant.objects.create(user=bob, capability="write:relay", granted_by=admin)


def test_active_capabilities_leave_out_revoked_ones_in_catalog_order(
    admin: User, bob: User
) -> None:
    grant(bob, Capability.WRITE_RELAY, by=admin)
    revoked = grant(bob, Capability.READ_EVENTS, by=admin)
    grant(bob, Capability.READ_SENSOR, by=admin)
    revoke(revoked, by=admin)

    assert active_capabilities(bob) == ["read:sensor", "write:relay"]


@pytest.mark.parametrize(
    ("preset", "want"),
    [
        pytest.param(Preset.VIEWER, READS, id="Viewer reads everything and controls nothing"),
        pytest.param(Preset.OPERATOR, READS + WRITES, id="Operator reads and controls everything"),
        pytest.param(
            Preset.ADMIN, READS + WRITES + USERS, id="Admin is Operator plus user management"
        ),
    ],
)
def test_presets_create_the_grants(admin: User, bob: User, preset: Preset, want: list[str]) -> None:
    apply_preset(bob, preset, by=admin)

    assert active_capabilities(bob) == want


def test_a_preset_keeps_grants_already_held(admin: User, bob: User) -> None:
    held = grant(bob, Capability.READ_SENSOR, by=admin)

    apply_preset(bob, Preset.VIEWER, by=admin)

    assert CapabilityGrant.objects.get(user=bob, capability="read:sensor") == held
