"""The sign-in API (seam 1), through Django's test client: login, refresh,
logout and me, the two HttpOnly cookies, and the claims the Go backend
checks. Responses follow rule 8: a payload on success, a bare status or error
codes on failure."""

from datetime import UTC, datetime, timedelta
from http.cookies import Morsel
from typing import Any

import jwt
import pytest
from django.conf import settings
from django.test import Client
from django.test.utils import override_settings
from rest_framework_simplejwt import tokens
from rest_framework_simplejwt.tokens import RefreshToken

from access.constants import Capability, Preset
from access.grants import apply_preset, grant, revoke
from access.models import CapabilityGrant, User

pytestmark = pytest.mark.django_db

ORIGIN = "http://testserver"
LOGIN, REFRESH, LOGOUT, ME = (
    "/api/auth/login",
    "/api/auth/refresh",
    "/api/auth/logout",
    "/api/auth/me",
)
PASSWORD = "a-long-test-password"


@pytest.fixture
def client() -> Client:
    return Client(HTTP_ORIGIN=ORIGIN)


@pytest.fixture
def operator() -> User:
    user = User.objects.create_user("operator", password=PASSWORD)
    apply_preset(user, Preset.OPERATOR, by=None)
    return user


def sign_in(client: Client, username: str = "operator", password: str = PASSWORD) -> Any:
    return client.post(
        LOGIN, {"username": username, "password": password}, content_type="application/json"
    )


def cookie(client: Client, name: str) -> Morsel[str]:
    return client.cookies[name]


def claims(token: str, *, check_times: bool = True) -> dict[str, Any]:
    """A token's claims, checked as the Go backend will (signature, issuer,
    audience); check_times=False reads a token minted on a moved clock."""
    return jwt.decode(
        token,
        str(settings.SIMPLE_JWT["VERIFYING_KEY"]),
        algorithms=["RS256"],
        audience="plantwatch-backend",
        issuer="plantwatch-identity",
        options={"verify_exp": check_times, "verify_iat": check_times},
    )


def test_signing_in_answers_who_with_what_until_when(client: Client, operator: User) -> None:
    answer = sign_in(client)

    assert answer.status_code == 200
    body = answer.json()
    assert (body["username"], body["perms"][0], body["perms"][-1]) == (
        "operator",
        "read:sensor",
        "write:reset",
    )
    assert "expires_at" in body


@pytest.mark.parametrize(
    ("name", "path", "max_age"),
    [
        pytest.param(
            "plantwatch_session", "/api", 300, id="the access cookie: whole API, 5 minutes"
        ),
        pytest.param(
            "plantwatch_refresh",
            "/api/auth",
            28800,
            id="the refresh cookie: sign-in paths only, 8 hours",
        ),
    ],
)
def test_signing_in_sets_both_cookies_httponly_and_strict(
    client: Client, operator: User, name: str, path: str, max_age: int
) -> None:
    sign_in(client)

    c = cookie(client, name)
    assert (c["path"], c["httponly"], c["samesite"]) == (path, True, "Strict")
    # as long as its token has left: the token's expiry is in whole seconds
    assert max_age - 1 <= int(c["max-age"]) <= max_age


@pytest.mark.parametrize(
    ("token_cookie", "token_type"),
    [
        pytest.param("plantwatch_session", "access", id="the access token"),
        pytest.param("plantwatch_refresh", "refresh", id="the refresh token"),
    ],
)
def test_tokens_carry_the_claims_the_backend_checks(
    client: Client, operator: User, token_cookie: str, token_type: str
) -> None:
    sign_in(client)

    c = claims(cookie(client, token_cookie).value)
    assert (c["token_type"], c["username"]) == (token_type, "operator")
    assert {"jti", "iat", "exp"} <= c.keys()
    assert "write:relay" in c["perms"]


def test_the_access_token_lasts_five_minutes(client: Client, operator: User) -> None:
    sign_in(client)

    c = claims(cookie(client, "plantwatch_session").value)
    assert c["exp"] - c["iat"] == 300


def test_perms_hold_only_active_grants(client: Client, operator: User) -> None:
    revoke(CapabilityGrant.objects.get(user=operator, capability="write:relay"), by=None)

    perms = sign_in(client).json()["perms"]

    assert "write:relay" not in perms
    assert "write:thresholds" in perms


@pytest.mark.parametrize(
    ("username", "password", "deactivate"),
    [
        pytest.param("nobody", PASSWORD, False, id="an unknown username"),
        pytest.param("operator", "wrong-password", False, id="a wrong password"),
        pytest.param("operator", PASSWORD, True, id="a deactivated account"),
    ],
)
def test_a_refused_sign_in_is_a_bare_401_with_no_cookies(
    client: Client, operator: User, username: str, password: str, deactivate: bool
) -> None:
    if deactivate:
        operator.is_active = False
        operator.save()

    answer = sign_in(client, username, password)

    assert (answer.status_code, answer.content) == (401, b"")
    assert "plantwatch_session" not in client.cookies


@pytest.mark.parametrize(
    ("body", "want"),
    [
        pytest.param("not json", {"error_code": "invalid_json"}, id="a body that isn't JSON"),
        pytest.param(
            '{"password": "x"}',
            {"field": "username", "error_code": "required"},
            id="a missing username",
        ),
        pytest.param(
            "{}",
            [
                {"field": "username", "error_code": "required"},
                {"field": "password", "error_code": "required"},
            ],
            id="both missing",
        ),
    ],
)
def test_a_malformed_sign_in_says_what_is_wrong(client: Client, body: str, want: object) -> None:
    answer = client.post(LOGIN, body, content_type="application/json")

    assert (answer.status_code, answer.json()) == (400, want)


@pytest.mark.parametrize("path", [LOGIN, REFRESH, LOGOUT])
@pytest.mark.parametrize(
    "origin",
    [
        pytest.param(None, id="no Origin"),
        pytest.param("http://evil.example", id="another site's Origin"),
    ],
)
def test_a_write_from_another_origin_is_refused(
    operator: User, path: str, origin: str | None
) -> None:
    headers = {} if origin is None else {"Origin": origin}
    answer = Client(headers=headers).post(path, {}, content_type="application/json")

    assert (answer.status_code, answer.content) == (403, b"")


def test_refreshing_reads_the_grants_again(client: Client, operator: User) -> None:
    sign_in(client)
    revoke(CapabilityGrant.objects.get(user=operator, capability="write:relay"), by=None)
    grant(operator, Capability.READ_USERS, by=None)

    answer = client.post(REFRESH)

    assert answer.status_code == 200
    perms = answer.json()["perms"]
    assert ("write:relay" in perms, "read:users" in perms) == (False, True)
    assert "write:relay" not in claims(cookie(client, "plantwatch_session").value)["perms"]


def test_refreshing_rotates_and_a_used_refresh_token_is_refused(
    client: Client, operator: User
) -> None:
    sign_in(client)
    first = cookie(client, "plantwatch_refresh").value

    client.post(REFRESH)
    assert cookie(client, "plantwatch_refresh").value != first

    replay = Client(HTTP_ORIGIN=ORIGIN)
    replay.cookies["plantwatch_refresh"] = first
    assert replay.post(REFRESH).status_code == 401


@pytest.mark.parametrize(
    "setup",
    [
        pytest.param("no cookie", id="no refresh cookie"),
        pytest.param("garbage", id="a refresh cookie that isn't a token"),
        pytest.param("deactivated", id="an account deactivated since sign-in"),
        pytest.param("logged out", id="a refresh token ended by logout"),
    ],
)
def test_a_refused_refresh_is_a_401_that_clears_the_cookies(
    client: Client, operator: User, setup: str
) -> None:
    if setup != "no cookie":
        sign_in(client)
    if setup == "garbage":
        client.cookies["plantwatch_refresh"] = "not-a-token"
    if setup == "deactivated":
        operator.is_active = False
        operator.save()
    if setup == "logged out":
        token = cookie(client, "plantwatch_refresh").value
        client.post(LOGOUT)
        client.cookies["plantwatch_refresh"] = token

    answer = client.post(REFRESH)

    assert (answer.status_code, answer.content) == (401, b"")
    assert cookie(client, "plantwatch_session").value == ""


def test_logging_out_clears_both_cookies(client: Client, operator: User) -> None:
    sign_in(client)

    answer = client.post(LOGOUT)

    assert answer.status_code == 204
    assert (
        cookie(client, "plantwatch_session").value,
        cookie(client, "plantwatch_refresh").value,
    ) == ("", "")


def test_me_answers_from_the_access_cookie(client: Client, operator: User) -> None:
    sign_in(client)

    answer = client.get(ME)

    assert answer.status_code == 200
    assert answer.json()["username"] == "operator"


@pytest.mark.parametrize(
    "token",
    [
        pytest.param(None, id="no access cookie"),
        pytest.param("not-a-token", id="an access cookie that isn't a token"),
        pytest.param("refresh", id="a refresh token in the access cookie"),
    ],
)
def test_me_without_a_valid_access_token_is_401(
    client: Client, operator: User, token: str | None
) -> None:
    if token == "refresh":
        sign_in(client)
        client.cookies["plantwatch_session"] = cookie(client, "plantwatch_refresh").value
    elif token is not None:
        client.cookies["plantwatch_session"] = token

    assert client.get(ME).status_code == 401


@override_settings(API_COOKIE_SECURE=True)
def test_cookies_are_secure_when_configured(client: Client, operator: User) -> None:
    sign_in(client)

    assert (
        cookie(client, "plantwatch_session")["secure"],
        cookie(client, "plantwatch_refresh")["secure"],
    ) == (
        True,
        True,
    )


def test_a_refresh_keeps_the_sessions_end(
    client: Client, operator: User, monkeypatch: pytest.MonkeyPatch
) -> None:
    sign_in(client)
    ends = claims(cookie(client, "plantwatch_refresh").value)["exp"]
    an_hour_later = datetime.now(tz=UTC) + timedelta(hours=1)
    monkeypatch.setattr(tokens, "aware_utcnow", lambda: an_hour_later)  # simplejwt's clock

    client.post(REFRESH)

    renewed = claims(cookie(client, "plantwatch_refresh").value, check_times=False)
    assert renewed["exp"] == ends
    # the cookie lasts until the session's end, not a fresh 8 hours
    assert (
        int(cookie(client, "plantwatch_refresh")["max-age"])
        <= ends - int(datetime.now(tz=UTC).timestamp()) + 1
    )


def test_an_access_token_never_outlives_its_session(
    client: Client, operator: User, monkeypatch: pytest.MonkeyPatch
) -> None:
    # simplejwt reads the refresh lifetime once, at import: a session that
    # ends in 2 minutes, sooner than an access token's 5.
    monkeypatch.setattr(RefreshToken, "lifetime", timedelta(minutes=2))
    sign_in(client)

    access = claims(cookie(client, "plantwatch_session").value)
    refresh = claims(cookie(client, "plantwatch_refresh").value)
    assert access["exp"] == refresh["exp"]
    assert int(cookie(client, "plantwatch_session")["max-age"]) <= 120
