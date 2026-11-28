"""The API's endpoints, as viewsets on one router (api/urls.py): sign-in at
/api/auth/ (ADR 0009, ADR 0011), and the Admin panel's users at /api/users/.

An action reads its input (api/serializers.py), calls the account rules,
and answers; a refusal of the rules is answered by api/errors.py. Adding
one: a method with @action, its entry in the viewset's capabilities table,
and a serializer for what it reads (CODING_STANDARDS §12)."""

import logging
from typing import ClassVar

from django.http import Http404
from rest_framework import status, viewsets
from rest_framework.decorators import action
from rest_framework.request import Request
from rest_framework.response import Response

from access import accounts, exceptions, sessions
from access.accounts import everyone, find
from access.constants import Capability
from access.models import User
from access.sessions import IssuedSession, Session
from api.authentication import CookieJWTAuthentication
from api.constants import (
    LOG_SIGN_IN,
    OUTCOME_ACCEPTED,
    OUTCOME_REFUSED,
    REFRESH_COOKIE,
    USERNAME_PATH_PATTERN,
)
from api.cookies import clear_session, set_session
from api.errors import Unauthorized
from api.permissions import HasCapability, HasSession, SameOriginWrites
from api.serializers import (
    CapabilitiesSave,
    Credentials,
    EntryAnswer,
    HistoryPage,
    NewPassword,
    NewUser,
    UserAnswer,
    catalog,
    read_body,
    read_query,
    session_answer,
)

log = logging.getLogger(__name__)


class ApiViewSet(viewsets.ViewSet):
    """What every viewset here shares: the session is read only when a
    permission asks who is calling (so a write from another origin is refused,
    403, before any token is looked at), and OPTIONS isn't answered (405)."""

    metadata_class = None

    def perform_authentication(self, request: Request) -> None:
        """Nothing up front: request.user is read on first use."""


class SessionViewSet(ApiViewSet):
    """Sign-in, refresh, sign-out and "who am I". Writes only from the page's
    own origin; no session is read on the way in, except by "me" (a stale
    cookie never stops a sign-in)."""

    authentication_classes = ()
    permission_classes = (SameOriginWrites,)

    @action(detail=False, methods=["post"])
    def login(self, request: Request) -> Response:
        """Checks the password and starts a session. An unknown username and a
        wrong password get the same bare 401."""
        credentials = read_body(Credentials, request)
        username, password = credentials["username"], credentials["password"]
        try:  # caught here, not in api/errors.py: a refused sign-in is logged
            session = sessions.sign_in(username, password)
        except exceptions.Refused:
            log.info(LOG_SIGN_IN, extra={"username": username, "outcome": OUTCOME_REFUSED})
            raise Unauthorized from None
        log.info(LOG_SIGN_IN, extra={"username": username, "outcome": OUTCOME_ACCEPTED})
        return _started(session)

    @action(detail=False, methods=["post"])
    def refresh(self, request: Request) -> Response:
        """Exchanges the refresh cookie for a new pair, with the grants read
        again; a refused refresh clears both cookies."""
        try:  # caught here, not in api/errors.py: a refused refresh clears the cookies
            session = sessions.renew(request.COOKIES.get(REFRESH_COOKIE.name, ""))
        except exceptions.Refused:
            response = Response(status=status.HTTP_401_UNAUTHORIZED)
            clear_session(response)
            return response
        return _started(session)

    @action(detail=False, methods=["post"])
    def logout(self, request: Request) -> Response:
        """Ends the session: the refresh token can't be used again, and both
        cookies are cleared. An access token already issued lives out its minutes."""
        sessions.end(request.COOKIES.get(REFRESH_COOKIE.name, ""))
        response = Response(status=status.HTTP_204_NO_CONTENT)
        clear_session(response)
        return response

    @action(
        detail=False,
        methods=["get"],
        authentication_classes=(CookieJWTAuthentication,),
        permission_classes=(SameOriginWrites, HasSession),
    )
    def me(self, request: Request) -> Response:
        """Who is signed in, with what, until when: from the token alone."""
        return Response(session_answer(_session_of(request)))


class UserViewSet(ApiViewSet):
    """The Admin panel's users. Every call checks the caller's grants in this
    service's own database, so a revoked capability is refused at once, even
    with an access token still valid."""

    authentication_classes = (CookieJWTAuthentication,)
    permission_classes = (SameOriginWrites, HasCapability)
    lookup_field = "username"
    lookup_value_regex = USERNAME_PATH_PATTERN
    # What each action needs (HasCapability refuses one left out).
    capabilities: ClassVar[dict[str, Capability]] = {
        "list": Capability.READ_USERS,
        "retrieve": Capability.READ_USERS,
        "catalog": Capability.READ_USERS,
        "history": Capability.READ_USERS,
        "create": Capability.WRITE_USERS,
        "set_capabilities": Capability.WRITE_USERS,
        "reset_password": Capability.WRITE_USERS,
        "deactivate": Capability.WRITE_USERS,
        "reactivate": Capability.WRITE_USERS,
    }

    def list(self, request: Request) -> Response:
        """Every user, by username."""
        return Response(UserAnswer(everyone(), many=True).data)

    def create(self, request: Request) -> Response:
        """Creates a user holding nothing yet (step 1 of Add user)."""
        new = read_body(NewUser, request)
        user = accounts.create(new["username"], new["password"], by=_signed_in(request))
        return Response(UserAnswer(user).data, status=status.HTTP_201_CREATED)

    def retrieve(self, request: Request, username: str) -> Response:
        """One user, as in the list (read again after a conflict)."""
        return Response(UserAnswer(_target(username)).data)

    @action(detail=False, methods=["get"])
    def catalog(self, request: Request) -> Response:
        """Every capability (plain label, group) and preset, in catalog order."""
        return Response(catalog())

    @action(detail=True, methods=["put"], url_path="capabilities")
    def set_capabilities(self, request: Request, username: str) -> Response:
        """Saves what the user holds, based on the version the editor began from."""
        user = _target(username)
        save = read_body(CapabilitiesSave, request)
        saved = accounts.set_capabilities(
            user, save["capabilities"], save["version"], by=_signed_in(request)
        )
        return Response(UserAnswer(saved).data)

    @action(detail=True, methods=["post"], url_path="password")
    def reset_password(self, request: Request, username: str) -> Response:
        """Sets a new password; the user's sessions end."""
        user = _target(username)
        password = read_body(NewPassword, request)["password"]
        accounts.reset_password(user, password, by=_signed_in(request))
        return Response(status=status.HTTP_204_NO_CONTENT)

    @action(detail=True, methods=["post"])
    def deactivate(self, request: Request, username: str) -> Response:
        """Turns the account off; the user's sessions end."""
        user = accounts.deactivate(_target(username), by=_signed_in(request))
        return Response(UserAnswer(user).data)

    @action(detail=True, methods=["post"])
    def reactivate(self, request: Request, username: str) -> Response:
        """Turns the account on again."""
        user = accounts.reactivate(_target(username), by=_signed_in(request))
        return Response(UserAnswer(user).data)

    @action(detail=True, methods=["get"])
    def history(self, request: Request, username: str) -> Response:
        """The user's history, newest first, a page at a time (?before=, ?limit=)."""
        user = _target(username)
        page = read_query(HistoryPage, request)
        entries = accounts.history(user, page.get("before"), page["limit"])
        return Response(EntryAnswer(entries, many=True).data)


def _started(session: IssuedSession) -> Response:
    """The answer to a sign-in or refresh: the session, with its cookies."""
    response = Response(session_answer(session))
    set_session(response, session)
    return response


def _session_of(request: Request) -> Session:
    """The session HasSession let through."""
    session = request.auth
    if not isinstance(session, Session):
        raise Unauthorized
    return session


def _signed_in(request: Request) -> User:
    """The caller HasCapability let through: a signed-in, active user."""
    user = request.user
    if not isinstance(user, User):
        raise Unauthorized
    return user


def _target(username: str) -> User:
    """The user an action acts on: 404 if there's none."""
    user = find(username)
    if user is None:
        raise Http404
    return user
