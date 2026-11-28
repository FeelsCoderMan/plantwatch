"""The routes (seam 1, and seam 3 for the declarations): every username a
user can have reaches its own endpoints."""

from typing import Any

import pytest
from django.test import Client

from access.constants import Capability
from api.permissions import HasCapability
from api.tests.test_users import ORIGIN, get, make_user, signed_in_as
from api.urls import router

pytestmark = pytest.mark.django_db


@pytest.fixture
def client() -> Client:
    return Client(HTTP_ORIGIN=ORIGIN)


@pytest.mark.parametrize(
    "username",
    [
        pytest.param("ana.lopez", id="with a dot"),
        pytest.param("ops@plant-2+night_shift", id="with @ + - _"),
    ],
)
def test_a_user_is_reached_by_any_name_a_username_may_have(client: Client, username: str) -> None:
    signed_in_as(client, Capability.READ_USERS)
    make_user(username)

    one = get(client, f"/api/users/{username}")
    history = get(client, f"/api/users/{username}/history")

    assert (one.status_code, one.json()["username"]) == (200, username)
    assert history.status_code == 200


@pytest.mark.parametrize(
    ("method", "path"),
    [
        pytest.param("get", "/api/users/bob/capabilities", id="GET a save"),
        pytest.param("delete", "/api/users/bob", id="DELETE a user"),
        pytest.param("get", "/api/auth/login", id="GET sign-in"),
    ],
)
def test_a_method_an_endpoint_doesnt_take_is_not_allowed(
    client: Client, method: str, path: str
) -> None:
    signed_in_as(client, Capability.READ_USERS, Capability.WRITE_USERS)
    make_user("bob")

    answer = getattr(client, method)(path)

    assert answer.status_code == 405


def routed_actions() -> list[tuple[str, str]]:
    """Every (viewset, action) the router routes, for viewsets that check capabilities."""
    found = []
    for _, viewset, _ in router.registry:
        if HasCapability not in getattr(viewset, "permission_classes", ()):
            continue
        for route in router.get_routes(viewset):
            actions = router.get_method_map(viewset, route.mapping).values()
            found += [(viewset.__name__, a) for a in actions]
    return sorted(found)


def test_every_routed_action_says_what_capability_it_needs() -> None:
    missing = [(name, a) for name, a in routed_actions() if a not in _viewset(name).capabilities]

    assert routed_actions() != []
    assert missing == []


def _viewset(name: str) -> type[Any]:
    return next(v for _, v, _ in router.registry if v.__name__ == name)
