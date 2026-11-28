"""What the API answered before it moved onto DRF, kept (seam 1): DRF's
defaults would change each of these, and the older tests don't send them."""

import json

import pytest
from django.test import Client

from access.constants import Capability
from api.tests.support import ORIGIN, PASSWORD, make_user, signed_in_as

pytestmark = pytest.mark.django_db

CREDENTIALS = json.dumps({"username": "bob", "password": PASSWORD})


@pytest.mark.parametrize(
    "content_type",
    [
        pytest.param("text/plain", id="sent as text"),
        pytest.param("application/x-www-form-urlencoded", id="sent as a form"),
    ],
)
def test_a_json_body_is_read_whatever_its_content_type_says(content_type: str) -> None:
    make_user("bob")

    answer = Client(HTTP_ORIGIN=ORIGIN).post(
        "/api/auth/login", CREDENTIALS, content_type=content_type
    )

    assert answer.status_code == 200


@pytest.mark.parametrize(
    ("query", "want"),
    [
        pytest.param(
            "?limit=", {"field": "limit", "error_code": "invalid_limit"}, id="limit empty"
        ),
        pytest.param(
            "?before=", {"field": "before", "error_code": "invalid_timestamp"}, id="before empty"
        ),
    ],
)
def test_an_empty_history_query_value_is_refused(query: str, want: dict[str, str]) -> None:
    client = Client(HTTP_ORIGIN=ORIGIN)
    signed_in_as(client, Capability.READ_USERS)
    make_user("bob")

    answer = client.get(f"/api/users/bob/history{query}")

    assert (answer.status_code, answer.json()) == (400, want)


@pytest.mark.parametrize(
    ("client", "method", "path"),
    [
        pytest.param(Client(HTTP_ORIGIN="http://elsewhere"), "post", "/api/users", id="no session"),
        pytest.param(
            Client(HTTP_ORIGIN="http://elsewhere", HTTP_COOKIE="plantwatch_session=not-a-token"),
            "post",
            "/api/users",
            id="a bad token",
        ),
        pytest.param(Client(), "delete", "/api/users/bob", id="no Origin, a method not taken"),
    ],
)
def test_a_write_from_another_origin_is_refused_before_any_session_is_read(
    client: Client, method: str, path: str
) -> None:
    answer = getattr(client, method)(path, "{}", content_type="application/json")

    assert (answer.status_code, answer.content) == (403, b"")


@pytest.mark.parametrize(
    "path", ["/api/users", "/api/users/bob", "/api/auth/me", "/api/auth/login"]
)
def test_options_is_not_answered(path: str) -> None:
    client = Client(HTTP_ORIGIN=ORIGIN)
    signed_in_as(client, Capability.READ_USERS, Capability.WRITE_USERS)

    answer = client.options(path)

    assert answer.status_code == 405
