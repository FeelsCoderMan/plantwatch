"""The seed command: creates the demo accounts once. Running it again (every
stack start) never undoes what an admin changed since."""

import pytest
from django.conf import settings
from django.core.management import call_command

from access.grants import active_capabilities, revoke
from access.models import CapabilityGrant, User

pytestmark = pytest.mark.django_db


@pytest.mark.parametrize(
    ("username", "users", "superuser"),
    [
        pytest.param("admin", True, True, id="admin: the Admin preset, and the Django admin site"),
        pytest.param("operator", False, False, id="operator: the Operator preset"),
        pytest.param("viewer", False, False, id="viewer: the Viewer preset"),
    ],
)
def test_seeding_creates_the_demo_accounts(username: str, users: bool, superuser: bool) -> None:
    call_command("seed")

    user = User.objects.get(username=username)
    assert user.check_password(settings.SEED_PASSWORDS[username])
    assert ("write:users" in active_capabilities(user), user.is_superuser) == (users, superuser)


def test_seeding_again_keeps_revocations_and_password_changes() -> None:
    call_command("seed")
    operator = User.objects.get(username="operator")
    revoke(CapabilityGrant.objects.get(user=operator, capability="write:relay"), by=None)
    operator.set_password("changed-by-the-admin")
    operator.save()

    call_command("seed")

    operator.refresh_from_db()
    assert "write:relay" not in active_capabilities(operator)
    assert operator.check_password("changed-by-the-admin")
