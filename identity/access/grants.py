"""The grant rules: grant, revoke, what a user holds, and presets."""

from django.db import transaction
from django.db.models import QuerySet
from django.utils import timezone

from access.constants import (
    CATALOG_ORDER,
    PRESET_CAPABILITIES,
    AccountChangeKind,
    Capability,
    Preset,
)
from access.models import CapabilityGrant, User


class GrantExists(Exception):
    """The user already holds this capability."""


class AlreadyRevoked(Exception):
    """The grant was revoked before."""


def grant(user: User, capability: Capability, by: User | None) -> CapabilityGrant:
    """Gives user capability, recording who gave it; refused while one is active."""
    if holds(user, capability):
        raise GrantExists(capability)
    return CapabilityGrant.objects.create(user=user, capability=capability, granted_by=by)


def revoke(held: CapabilityGrant, by: User | None) -> None:
    """Ends held, recording who ended it and when; the row stays as history."""
    if not is_active(held):
        raise AlreadyRevoked(held.capability)
    held.revoked_by = by
    held.revoked_at = timezone.now()
    held.save(update_fields=["revoked_by", "revoked_at"])


def active_capabilities(user: User) -> list[str]:
    """What user holds now, in catalog order."""
    held = _active_grants(user).values_list("capability", flat=True)
    return sorted(held, key=lambda c: CATALOG_ORDER.get(c, len(CATALOG_ORDER)))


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


def _active_grants(user: User) -> QuerySet[CapabilityGrant]:
    """user's grants that haven't been revoked."""
    return CapabilityGrant.objects.filter(user=user, revoked_at__isnull=True)
