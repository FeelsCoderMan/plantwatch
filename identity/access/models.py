"""Users, capability grants and account changes. Grants and changes are
append-only: their rows are the audit log (ADR 0011)."""

from typing import ClassVar

from django.conf import settings
from django.contrib.auth.models import AbstractUser
from django.db import models
from django.db.models import Q
from django.utils import timezone

from access.constants import NAME_LENGTH, AccountChangeKind, Capability


class User(AbstractUser):
    """A person who signs in. The admin is Django's own is_staff/is_superuser;
    what a user may do in the console is only their capability grants."""

    created_by = models.ForeignKey(
        settings.AUTH_USER_MODEL, null=True, blank=True, on_delete=models.SET_NULL, related_name="+"
    )
    created_at = models.DateTimeField(auto_now_add=True)
    # Goes up with every grant or revoke, wherever it's made: an Admin panel
    # save based on an older version is refused (someone changed it meanwhile).
    version = models.PositiveIntegerField(default=0)


class CapabilityGrant(models.Model):
    """One capability given to one user, by someone, until revoked."""

    user = models.ForeignKey(
        settings.AUTH_USER_MODEL, on_delete=models.CASCADE, related_name="capabilities"
    )
    capability = models.CharField(max_length=NAME_LENGTH, choices=Capability.choices)
    granted_by = models.ForeignKey(
        settings.AUTH_USER_MODEL, null=True, blank=True, on_delete=models.SET_NULL, related_name="+"
    )
    granted_at = models.DateTimeField(default=timezone.now)
    revoked_by = models.ForeignKey(
        settings.AUTH_USER_MODEL, null=True, blank=True, on_delete=models.SET_NULL, related_name="+"
    )
    revoked_at = models.DateTimeField(null=True, blank=True)

    class Meta:
        ordering: ClassVar = ["granted_at"]
        constraints: ClassVar = [
            models.UniqueConstraint(
                fields=["user", "capability"],
                condition=Q(revoked_at__isnull=True),
                name="one_active_grant_per_capability",
            )
        ]

    def __str__(self) -> str:
        return f"{self.capability} for {self.user}"


class AccountChange(models.Model):
    """A change to an account that has no who-and-when of its own:
    deactivation, reactivation, a password reset."""

    user = models.ForeignKey(
        settings.AUTH_USER_MODEL, on_delete=models.CASCADE, related_name="changes"
    )
    kind = models.CharField(max_length=NAME_LENGTH, choices=AccountChangeKind.choices)
    by = models.ForeignKey(
        settings.AUTH_USER_MODEL, null=True, blank=True, on_delete=models.SET_NULL, related_name="+"
    )
    at = models.DateTimeField(auto_now_add=True)

    class Meta:
        ordering: ClassVar = ["at"]

    def __str__(self) -> str:
        return f"{self.user} {self.kind}"
