"""The API tests' shared fixture: a test client on the console's own origin."""

import pytest
from django.test import Client

from api.tests.support import ORIGIN


@pytest.fixture
def client() -> Client:
    return Client(HTTP_ORIGIN=ORIGIN)
