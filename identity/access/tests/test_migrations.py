"""Data migrations, run forward from the state before them on a real Postgres."""

import pytest
from django.db import connection
from django.db.migrations.executor import MigrationExecutor
from django.utils import timezone

pytestmark = pytest.mark.django_db(transaction=True)

BEFORE_FAN_SPEED_REMOVED = [("access", "0004_grant_time_settable")]
FAN_SPEED_REMOVED = [("access", "0005_remove_fan_speed")]


def test_removing_fan_speed_deletes_its_grants_and_keeps_every_other() -> None:
    executor = MigrationExecutor(connection)
    executor.migrate(BEFORE_FAN_SPEED_REMOVED)
    old = executor.loader.project_state(BEFORE_FAN_SPEED_REMOVED).apps
    user = old.get_model("access", "User").objects.create(username="bob")
    grants = old.get_model("access", "CapabilityGrant").objects
    for capability, revoked_at in [
        ("read:fan_speed", None),
        ("write:fan_speed", None),
        ("write:fan_speed", timezone.now()),  # a revoked one: history of nothing
        ("read:relay", None),
        ("write:relay", timezone.now()),
    ]:
        grants.create(user=user, capability=capability, revoked_at=revoked_at)

    executor = MigrationExecutor(connection)
    executor.migrate(FAN_SPEED_REMOVED)
    new = executor.loader.project_state(FAN_SPEED_REMOVED).apps
    left = new.get_model("access", "CapabilityGrant").objects.order_by("capability")

    assert [g.capability for g in left] == ["read:relay", "write:relay"]
