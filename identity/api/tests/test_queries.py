"""How much the user list asks the database (seam 4): a fixed number of
queries, however many users there are, never one more per user."""

import pytest
from django.db import connection
from django.test import Client
from django.test.utils import CaptureQueriesContext

from access.constants import Capability, Preset
from api.tests.test_users import ORIGIN, get, make_user, signed_in_as

pytestmark = pytest.mark.django_db


def queries_for_the_list(client: Client) -> int:
    with CaptureQueriesContext(connection) as asked:
        assert get(client, "/api/users").status_code == 200
    return len(asked)


def test_the_user_list_asks_as_much_for_many_users_as_for_few() -> None:
    client = Client(HTTP_ORIGIN=ORIGIN)
    signed_in_as(client, Capability.READ_USERS)
    make_user("first", preset=Preset.VIEWER)
    few = queries_for_the_list(client)
    for n in range(5):
        make_user(f"more-{n}", preset=Preset.OPERATOR)

    many = queries_for_the_list(client)

    assert many == few
