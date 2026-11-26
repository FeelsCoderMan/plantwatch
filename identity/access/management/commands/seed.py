"""Creates the demo accounts once: admin (the Admin preset and the Django
admin site), operator and viewer. An account that already exists is left
alone, so a restart never undoes a revocation or a password change."""

import logging
from typing import Any

from django.conf import settings
from django.core.management.base import BaseCommand
from django.db import transaction

from access.constants import LOG_SEEDED, SEED_ACCOUNTS
from access.grants import apply_preset
from access.models import User

log = logging.getLogger(__name__)


class Command(BaseCommand):
    help = "Create the demo accounts that don't exist yet."

    @transaction.atomic
    def handle(self, *args: Any, **options: Any) -> None:
        for username, preset, superuser in SEED_ACCOUNTS:
            if User.objects.filter(username=username).exists():
                continue
            password = settings.SEED_PASSWORDS[username]
            if superuser:
                user = User.objects.create_superuser(username, password=password)
            else:
                user = User.objects.create_user(username, password=password)
            apply_preset(user, preset, by=None)
            log.info(LOG_SEEDED, extra={"username": username, "preset": preset})
