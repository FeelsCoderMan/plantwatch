"""The service answers only to the hosts .env names: PUBLIC_HOST (the console's
address, through nginx) and IDENTITY_HOST (its own name on the Compose network,
which its healthcheck uses). No other host is allowed, and the admin trusts only
forms posted from the console's own origin."""

import pytest
from django.conf import settings
from django.test import Client


@pytest.mark.parametrize(
    ("host", "want"),
    [
        pytest.param("localhost:13000", 204, id="the public host, as nginx passes it"),
        pytest.param("identity:8000", 204, id="its own host, as its healthcheck asks"),
        pytest.param("127.0.0.1:8000", 400, id="a host .env doesn't name"),
        pytest.param("evil.example", 400, id="any other host"),
    ],
)
def test_only_the_hosts_env_names_are_answered(client: Client, host: str, want: int) -> None:
    response = client.get("/healthz", HTTP_HOST=host)

    assert response.status_code == want


def test_the_admin_trusts_only_the_consoles_origin() -> None:
    assert settings.CSRF_TRUSTED_ORIGINS == ["http://localhost:13000"]
