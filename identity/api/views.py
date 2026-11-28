"""Sign-in, refresh, sign-out and "who am I" (ADR 0009, ADR 0011)."""

import logging

from rest_framework import status
from rest_framework.request import Request
from rest_framework.response import Response
from rest_framework.views import APIView

from access import exceptions, sessions
from access.sessions import Session
from api.authentication import CookieJWTAuthentication
from api.constants import LOG_SIGN_IN, OUTCOME_ACCEPTED, OUTCOME_REFUSED, REFRESH_COOKIE
from api.cookies import clear_session, set_session
from api.errors import Unauthorized
from api.permissions import HasSession, SameOriginWrites
from api.serializers import Credentials, read, session_answer

log = logging.getLogger(__name__)


class AuthView(APIView):
    """Every sign-in endpoint: writes only from the page's own origin. No
    session is read on the way in (a stale cookie never stops a sign-in)."""

    authentication_classes = ()
    permission_classes = (SameOriginWrites,)


class Login(AuthView):
    def post(self, request: Request) -> Response:
        """Checks the password and starts a session. An unknown username and a
        wrong password get the same bare 401."""
        credentials = read(Credentials, request)
        username, password = credentials["username"], credentials["password"]
        try:  # caught here, not in api/errors.py: a refused sign-in is logged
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
        try:  # caught here, not in api/errors.py: a refused refresh clears the cookies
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


class Me(APIView):
    """Who is signed in: from the session cookie's token alone."""

    authentication_classes = (CookieJWTAuthentication,)
    permission_classes = (SameOriginWrites, HasSession)

    def get(self, request: Request) -> Response:
        """Who is signed in, with what, until when."""
        return Response(session_answer(_session_of(request)))


def _session_of(request: Request) -> Session:
    """The session HasSession let through."""
    session = request.auth
    if not isinstance(session, Session):
        raise Unauthorized
    return session


def _started(session: Session) -> Response:
    """The answer to a sign-in or refresh: the session, with its cookies."""
    response = Response(session_answer(session))
    set_session(response, session)
    return response
