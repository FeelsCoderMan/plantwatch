"""What a request with several things wrong is told (seam 1): every problem
at once, in field order (rule 8: an array when there are several)."""

import pytest
from django.test import Client

from access.constants import Capability
from api.tests.test_users import ORIGIN, make_user, put, signed_in_as

pytestmark = pytest.mark.django_db


@pytest.fixture
def client() -> Client:
    return Client(HTTP_ORIGIN=ORIGIN)


def test_a_capabilities_save_missing_both_fields_is_told_both(client: Client) -> None:
    signed_in_as(client, Capability.WRITE_USERS)
    make_user("target")

    answer = put(client, "/api/users/target/capabilities", {})

    assert answer.status_code == 400
    assert answer.json() == [
        {"field": "capabilities", "error_code": "required"},
        {"field": "version", "error_code": "required"},
    ]
