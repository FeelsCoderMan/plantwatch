"""The grant rules: grant, revoke, what a user holds, and presets."""

from collections.abc import Iterable
from datetime import datetime

from django.db import transaction
from django.db.models import F, QuerySet
from django.utils import timezone

from access.constants import (
    CATALOG_ORDER,
    PRESET_CAPABILITIES,
    AccountChangeKind,
    Capability,
    Preset,
)
from access.exceptions import (
    AlreadyRevoked,
    GrantExists,
)
from access.models import CapabilityGrant, User


def grant(
    user: User, capability: Capability, by: User | None, at: datetime | None = None
) -> CapabilityGrant:
    """Gives user capability, recording who gave it and when (now, or at: the
    moment of a save that changes several); refused while one is active."""
    if holds(user, capability):
        raise GrantExists(capability)
    given = CapabilityGrant.objects.create(
        user=user, capability=capability, granted_by=by, granted_at=at or timezone.now()
    )
    _bump_version(user)
    return given


def revoke(held: CapabilityGrant, by: User | None, at: datetime | None = None) -> None:
    """Ends held, recording who ended it and when (now, or at); the row stays
    as history."""
    if not is_active(held):
        raise AlreadyRevoked(held.capability)
    held.revoked_by = by
    held.revoked_at = at or timezone.now()
    held.save(update_fields=["revoked_by", "revoked_at"])
    _bump_version(held.user)


def active_capabilities(user: User) -> list[str]:
    """What user holds now, in catalog order."""
    return in_catalog_order(_active_grants(user).values_list("capability", flat=True))


def in_catalog_order(names: Iterable[str]) -> list[str]:
    """Capability names sorted as the catalog lists them."""
    return sorted(names, key=lambda c: CATALOG_ORDER.get(c, len(CATALOG_ORDER)))


def active_grants() -> QuerySet[CapabilityGrant]:
    """Every grant that hasn't been revoked."""
    return CapabilityGrant.objects.filter(revoked_at__isnull=True)


@transaction.atomic
def apply_preset(user: User, preset: Preset, by: User | None) -> None:
    """Grants every capability of preset that user doesn't hold yet."""
    for capability in PRESET_CAPABILITIES[preset]:
        if not holds(user, capability):
            grant(user, capability, by=by)


def holds(user: User, capability: Capability) -> bool:
    """Whether user has an active grant of capability."""
    return _active_grants(user).filter(capability=capability).exists()


def is_active(held: CapabilityGrant) -> bool:
    """Whether held hasn't been revoked."""
    return held.revoked_at is None


def activation_change(active: bool) -> AccountChangeKind:
    """The AccountChange that records an account turned on or off."""
    return AccountChangeKind.REACTIVATED if active else AccountChangeKind.DEACTIVATED


def active_grants_of(user: User, capabilities: set[Capability]) -> QuerySet[CapabilityGrant]:
    """user's active grants of capabilities."""
    return _active_grants(user).filter(capability__in=capabilities)


def holders(capability: Capability) -> QuerySet[User]:
    """Active users holding capability now."""
    return User.objects.filter(
        is_active=True, capabilities__capability=capability, capabilities__revoked_at__isnull=True
    ).distinct()


def _bump_version(user: User) -> None:
    """Marks user's capabilities as changed (in the database, so two changes
    at once both count), and refreshes the instance's copy."""
    User.objects.filter(pk=user.pk).update(version=F("version") + 1)
    user.refresh_from_db(fields=["version"])


def _active_grants(user: User) -> QuerySet[CapabilityGrant]:
    """user's grants that haven't been revoked."""
    return active_grants().filter(user=user)
