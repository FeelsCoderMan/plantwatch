"""Who is calling: the session the access-token cookie carries (ADR 0009,
ADR 0011). Only the token is checked here; the user behind it is read from
the database the first time something asks (HasCapability does)."""

from typing import cast

from django.utils.functional import SimpleLazyObject
from rest_framework.authentication import BaseAuthentication
from rest_framework.exceptions import AuthenticationFailed
from rest_framework.request import Request

from access import accounts, sessions
from access.exceptions import Refused
from access.models import User
from api.constants import AUTHENTICATE_HEADER, SESSION_COOKIE


class CookieJWTAuthentication(BaseAuthentication):
    """The plantwatch_session cookie's access token: request.auth is its Session,
    request.user the user it names (loaded on first use; None if gone). No
    cookie: not signed in. A bad or expired token: a bare 401."""

    def authenticate(self, request: Request) -> tuple[User | None, sessions.Session] | None:
        token = request.COOKIES.get(SESSION_COOKIE.name, "")
        if token == "":
            return None
        try:
            session = sessions.from_access_token(token)
        except Refused as e:
            raise AuthenticationFailed from e
        # A stand-in that reads the user on first use; it is that User (or None).
        user = cast(User | None, SimpleLazyObject(lambda: accounts.find(session.username)))
        return user, session

    def authenticate_header(self, request: Request) -> str:
        """Makes a refusal a 401, not a 403 (DRF answers 403 without one)."""
        return AUTHENTICATE_HEADER
