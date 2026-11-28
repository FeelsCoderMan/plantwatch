"""What the API tests share: the console's origin, a test password, and
making, signing in and calling as users through Django's test client."""

from typing import Any

from django.test import Client

from access.constants import Capability, Preset
from access.grants import apply_preset, grant
from access.models import User

ORIGIN = "http://testserver"  # the console's own origin, as the test client sends it
LOGIN = "/api/auth/login"
PASSWORD = "a-long-test-password"  # every test user's password


def make_user(username: str, *capabilities: Capability, preset: Preset | None = None) -> User:
    user = User.objects.create_user(username, password=PASSWORD)
    if preset is not None:
        apply_preset(user, preset, by=None)
    for capability in capabilities:
        grant(user, capability, by=None)
    return user


def sign_in(client: Client, username: str) -> None:
    answer = client.post(
        LOGIN, {"username": username, "password": PASSWORD}, content_type="application/json"
    )
    assert answer.status_code == 200


def signed_in_as(client: Client, *capabilities: Capability, preset: Preset | None = None) -> User:
    user = make_user("caller", *capabilities, preset=preset)
    sign_in(client, "caller")
    return user


def get(client: Client, path: str) -> Any:
    return client.get(path)


def post(client: Client, path: str, body: dict[str, Any] | None = None) -> Any:
    return client.post(path, body or {}, content_type="application/json")


def put(client: Client, path: str, body: dict[str, Any]) -> Any:
    return client.put(path, body, content_type="application/json")
