"""Sign-in, refresh, sign-out and "who am I" (ADR 0009, ADR 0011)."""

import logging
from typing import Any

from rest_framework import status
from rest_framework.request import Request
from rest_framework.response import Response
from rest_framework.views import APIView

from access import exceptions, sessions
from access.sessions import Session
from api.bodies import text_fields
from api.constants import (
    CREDENTIAL_FIELDS,
    LOG_SIGN_IN,
    OUTCOME_ACCEPTED,
    OUTCOME_REFUSED,
    REFRESH_COOKIE,
    SESSION_COOKIE,
    TIMESTAMP_FORMAT,
)
from api.cookies import clear_session, set_session
from api.errors import Unauthorized
from api.origin import SameOriginWrites

log = logging.getLogger(__name__)


class AuthView(APIView):
    """Every sign-in endpoint: writes only from the page's own origin."""

    permission_classes = (SameOriginWrites,)


class Login(AuthView):
    def post(self, request: Request) -> Response:
        """Checks the password and starts a session. An unknown username and a
        wrong password get the same bare 401."""
        credentials = text_fields(request, CREDENTIAL_FIELDS)
        username, password = credentials["username"], credentials["password"]
        try:
            session = sessions.sign_in(username, password)
        except exceptions.Refused:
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
        except exceptions.Refused:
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
        except exceptions.Refused:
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
