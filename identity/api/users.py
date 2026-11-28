"""The Admin panel's API (/api/users): who may see and manage users. Every
call checks the caller's grants in this service's own database, so a revoked
capability is refused at once, even with an access token still valid. A
view reads its input (api/serializers.py), calls the account rules, and
answers; a refusal of the rules is answered by api/errors.py."""

from typing import Any, ClassVar

from django.http import Http404
from rest_framework import status
from rest_framework.request import Request
from rest_framework.response import Response
from rest_framework.views import APIView

from access import accounts
from access.accounts import everyone, find
from access.constants import Capability
from access.models import User
from api.authentication import CookieJWTAuthentication
from api.errors import Unauthorized
from api.permissions import HasCapability, SameOriginWrites
from api.serializers import (
    CapabilitiesSave,
    EntryAnswer,
    HistoryPage,
    NewPassword,
    NewUser,
    UserAnswer,
    catalog,
    read,
)


class UsersView(APIView):
    """Every users endpoint: the session cookie says who is calling; writes
    only from the page's own origin; each method only for a caller holding
    the capability `capabilities` names for it."""

    authentication_classes = (CookieJWTAuthentication,)
    permission_classes = (SameOriginWrites, HasCapability)
    capabilities: ClassVar[dict[str, Capability]] = {}


class UserList(UsersView):
    capabilities: ClassVar = {"get": Capability.READ_USERS, "post": Capability.WRITE_USERS}

    def get(self, request: Request) -> Response:
        """Every user, by username."""
        return Response(UserAnswer(everyone(), many=True).data)

    def post(self, request: Request) -> Response:
        """Creates a user holding nothing yet (step 1 of Add user)."""
        new = read(NewUser, request)
        user = accounts.create(new["username"], new["password"], by=_signed_in(request))
        return Response(_user_answer(user), status=status.HTTP_201_CREATED)


class Catalog(UsersView):
    capabilities: ClassVar = {"get": Capability.READ_USERS}

    def get(self, request: Request) -> Response:
        """Every capability (plain label, group) and preset, in catalog order."""
        return Response(catalog())


class OneUser(UsersView):
    capabilities: ClassVar = {"get": Capability.READ_USERS}

    def get(self, request: Request, username: str) -> Response:
        """One user, as in the list (read again after a conflict)."""
        return Response(_user_answer(_target(username)))


class UserCapabilities(UsersView):
    capabilities: ClassVar = {"put": Capability.WRITE_USERS}

    def put(self, request: Request, username: str) -> Response:
        """Saves what the user holds, based on the version the editor began from."""
        user = _target(username)
        save = read(CapabilitiesSave, request)
        saved = accounts.set_capabilities(
            user, save["capabilities"], save["version"], by=_signed_in(request)
        )
        return Response(_user_answer(saved))


class Password(UsersView):
    capabilities: ClassVar = {"post": Capability.WRITE_USERS}

    def post(self, request: Request, username: str) -> Response:
        """Sets a new password; the user's sessions end."""
        user = _target(username)
        password = read(NewPassword, request)["password"]
        accounts.reset_password(user, password, by=_signed_in(request))
        return Response(status=status.HTTP_204_NO_CONTENT)


class Deactivate(UsersView):
    capabilities: ClassVar = {"post": Capability.WRITE_USERS}

    def post(self, request: Request, username: str) -> Response:
        """Turns the account off; the user's sessions end."""
        user = accounts.deactivate(_target(username), by=_signed_in(request))
        return Response(_user_answer(user))


class Reactivate(UsersView):
    capabilities: ClassVar = {"post": Capability.WRITE_USERS}

    def post(self, request: Request, username: str) -> Response:
        """Turns the account on again."""
        user = accounts.reactivate(_target(username), by=_signed_in(request))
        return Response(_user_answer(user))


class History(UsersView):
    capabilities: ClassVar = {"get": Capability.READ_USERS}

    def get(self, request: Request, username: str) -> Response:
        """The user's history, newest first, a page at a time (?before=, ?limit=)."""
        user = _target(username)
        page = read(HistoryPage, request, query=True)
        entries = accounts.history(user, page.get("before"), page["limit"])
        return Response(EntryAnswer(entries, many=True).data)


def _signed_in(request: Request) -> User:
    """The caller HasCapability let through: a signed-in, active user."""
    user = request.user
    if not isinstance(user, User):
        raise Unauthorized
    return user


def _user_answer(user: User) -> dict[str, Any]:
    """A user as the Admin panel shows it."""
    return dict(UserAnswer(user).data)


def _target(username: str) -> User:
    """The user an endpoint acts on: 404 if there's none."""
    user = find(username)
    if user is None:
        raise Http404
    return user
