"""The account rules (access.accounts) the API can't reach: the caller always
holds Manage users, so through the API the last one is always themselves.
These guard the rule for any other way in."""

from collections.abc import Callable

import pytest

from access import accounts
from access.constants import Capability, Preset
from access.grants import apply_preset, holds
from access.models import User

pytestmark = pytest.mark.django_db

ALL_BUT_MANAGE_USERS: set[Capability] = {c for c in Capability if c != Capability.WRITE_USERS}


def make_user(username: str, preset: Preset | None = None) -> User:
    user = User.objects.create_user(username, password="a-long-test-password")
    if preset is not None:
        apply_preset(user, preset, by=None)
    return user


def lose_manage_users(last: User, by: User) -> None:
    accounts.set_capabilities(last, ALL_BUT_MANAGE_USERS, last.version, by=by)


def deactivate(last: User, by: User) -> None:
    accounts.deactivate(last, by=by)


@pytest.mark.parametrize(
    "action",
    [
        pytest.param(lose_manage_users, id="taking away Manage users"),
        pytest.param(deactivate, id="deactivating them"),
    ],
)
def test_the_last_user_manager_keeps_manage_users(action: Callable[[User, User], None]) -> None:
    last = make_user("last", Preset.ADMIN)

    with pytest.raises(accounts.LastUserManager):
        action(last, make_user("other"))


def test_a_user_manager_can_lose_it_and_be_deactivated_while_another_has_it() -> None:
    first = make_user("first", Preset.ADMIN)
    second = make_user("second", Preset.ADMIN)

    accounts.set_capabilities(first, ALL_BUT_MANAGE_USERS, first.version, by=second)
    accounts.deactivate(first, by=second)

    first.refresh_from_db()
    assert (holds(first, Capability.WRITE_USERS), first.is_active) == (False, False)
