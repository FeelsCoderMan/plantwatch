"""Sign-in, refresh, sign-out and "who am I" (ADR 0009, ADR 0011)."""

import json
import logging
from typing import Any

from rest_framework import status
from rest_framework.request import Request
from rest_framework.response import Response
from rest_framework.views import APIView

from access import sessions
from access.sessions import Session
from api.constants import (
    CODE_REQUIRED,
    CREDENTIAL_FIELDS,
    LOG_SIGN_IN,
    MAX_CREDENTIALS_BYTES,
    OUTCOME_ACCEPTED,
    OUTCOME_REFUSED,
    REFRESH_COOKIE,
    SESSION_COOKIE,
    TIMESTAMP_FORMAT,
)
from api.cookies import clear_session, set_session
from api.errors import Invalid, Unauthorized, invalid_json
from api.origin import SameOriginWrites

log = logging.getLogger(__name__)


class AuthView(APIView):
    """Every sign-in endpoint: writes only from the page's own origin."""

    permission_classes = (SameOriginWrites,)


class Login(AuthView):
    def post(self, request: Request) -> Response:
        """Checks the password and starts a session. An unknown username and a
        wrong password get the same bare 401."""
        username, password = _credentials(request)
        try:
            session = sessions.sign_in(username, password)
        except sessions.Refused:
            log.info(LOG_SIGN_IN, extra={"username": username, "outcome": OUTCOME_REFUSED})
            raise Unauthorized from None
        log.info(LOG_SIGN_IN, extra={"username": username, "outcome": OUTCOME_ACCEPTED})
        return _started(session)


class Refresh(AuthView):
    def post(self, request: Request) -> Response:
        """Exchanges the refresh cookie for a new pair, with the grants read
        again; a refused refresh clears both cookies."""
        try:
            session = sessions.renew(request.COOKIES.get(REFRESH_COOKIE.name, ""))
        except sessions.Refused:
            response = Response(status=status.HTTP_401_UNAUTHORIZED)
            clear_session(response)
            return response
        return _started(session)


class Logout(AuthView):
    def post(self, request: Request) -> Response:
        """Ends the session: the refresh token can't be used again, and both
        cookies are cleared. An access token already issued lives out its minutes."""
        sessions.end(request.COOKIES.get(REFRESH_COOKIE.name, ""))
        response = Response(status=status.HTTP_204_NO_CONTENT)
        clear_session(response)
        return response


class Me(AuthView):
    def get(self, request: Request) -> Response:
        """Who is signed in, with what, until when."""
        try:
            session = sessions.from_access_token(request.COOKIES.get(SESSION_COOKIE.name, ""))
        except sessions.Refused:
            raise Unauthorized from None
        return Response(_session_body(session))


def _started(session: Session) -> Response:
    """The answer to a sign-in or refresh: the session, with its cookies."""
    response = Response(_session_body(session))
    set_session(response, session)
    return response


def _session_body(session: Session) -> dict[str, Any]:
    """A session as the API shows it (the same shape the Go backend used)."""
    return {
        "username": session.username,
        "perms": session.perms,
        "expires_at": session.expires_at.strftime(TIMESTAMP_FORMAT),
    }


def _credentials(request: Request) -> tuple[str, str]:
    """The username and password from a JSON body; a body that isn't a JSON
    object, or is too large, is invalid_json; empty fields are required."""
    body = request.body
    if is_too_large(body):
        raise invalid_json()
    try:
        data = json.loads(body)
    except ValueError:
        raise invalid_json() from None
    if not isinstance(data, dict):
        raise invalid_json()
    values = {f: data.get(f) for f in CREDENTIAL_FIELDS}
    missing = [f for f in CREDENTIAL_FIELDS if not is_filled(values[f])]
    if missing:
        raise Invalid([{"field": f, "error_code": CODE_REQUIRED} for f in missing])
    return str(values["username"]), str(values["password"])


def is_filled(value: object) -> bool:
    """Whether a credential field holds a non-empty string."""
    return isinstance(value, str) and value != ""


def is_too_large(body: bytes) -> bool:
    """Whether a sign-in body is larger than credentials ever are."""
    return len(body) > MAX_CREDENTIALS_BYTES
