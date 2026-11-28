"""The account rules (access.accounts) the API can't reach: the caller always
holds Manage users, so through the API the last one is always themselves.
These guard the rule for any other way in."""

import threading
import time
from collections.abc import Callable

import pytest
from django.db import connection, transaction

from access import accounts, exceptions
from access.constants import Capability, Preset
from access.grants import apply_preset, holders, holds
from access.models import User

pytestmark = pytest.mark.django_db

# How long the first of two racing changes stays uncommitted once made, so the
# second has begun before it commits.
SECOND_GETS_GOING = 0.3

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

    with pytest.raises(exceptions.LastUserManager):
        action(last, make_user("other"))


def test_a_user_manager_can_lose_it_and_be_deactivated_while_another_has_it() -> None:
    first = make_user("first", Preset.ADMIN)
    second = make_user("second", Preset.ADMIN)

    accounts.set_capabilities(first, ALL_BUT_MANAGE_USERS, first.version, by=second)
    accounts.deactivate(first, by=second)

    first.refresh_from_db()
    assert (holds(first, Capability.WRITE_USERS), first.is_active) == (False, False)


@pytest.mark.django_db(transaction=True)
@pytest.mark.parametrize(
    "action",
    [
        pytest.param(lose_manage_users, id="taking Manage users from each other"),
        pytest.param(deactivate, id="deactivating each other"),
    ],
)
def test_two_user_managers_acting_on_each_other_at_once_leave_one(
    action: Callable[[User, User], None],
) -> None:
    alice = make_user("alice", Preset.ADMIN)
    bob = make_user("bob", Preset.ADMIN)
    first_done, refused = threading.Event(), []

    def first() -> None:
        """Acts on bob and holds its transaction open until the second has begun."""
        try:
            with transaction.atomic():
                action(User.objects.get(pk=bob.pk), alice)
                first_done.set()
                time.sleep(SECOND_GETS_GOING)
        finally:
            connection.close()

    def second() -> None:
        """Acts on alice while the first's change is still uncommitted."""
        first_done.wait()
        try:
            action(User.objects.get(pk=alice.pk), bob)
        except exceptions.LastUserManager:
            refused.append(True)
        finally:
            connection.close()

    threads = [threading.Thread(target=first), threading.Thread(target=second)]
    for t in threads:
        t.start()
    for t in threads:
        t.join()

    assert refused == [True]
    assert [u.get_username() for u in holders(Capability.WRITE_USERS)] == ["alice"]
