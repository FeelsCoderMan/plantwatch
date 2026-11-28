"""The Admin panel's API (/api/users): who may see and manage users. Every
call checks the caller's grants in this service's own database, so a revoked
capability is refused at once, even with an access token still valid."""

from datetime import UTC, datetime
from typing import Any, ClassVar, TypeGuard

from django.http import Http404
from rest_framework import status
from rest_framework.request import Request
from rest_framework.response import Response
from rest_framework.views import APIView

from access import accounts, exceptions
from access.accounts import everyone, find
from access.constants import GROUPS, PRESET_CAPABILITIES, Capability, Preset
from access.grants import active_capabilities
from access.models import User
from api.authentication import CookieJWTAuthentication
from api.bodies import json_object, text_fields
from api.constants import (
    CODE_CANNOT_CHANGE_OWN_MANAGEMENT,
    CODE_CANNOT_DEACTIVATE_SELF,
    CODE_CAPABILITIES_CHANGED,
    CODE_INVALID_CAPABILITIES,
    CODE_INVALID_LIMIT,
    CODE_INVALID_TIMESTAMP,
    CODE_INVALID_USERNAME,
    CODE_INVALID_VERSION,
    CODE_LAST_USER_MANAGER,
    CODE_PASSWORD_REJECTED,
    CODE_REQUIRED,
    CODE_UNKNOWN_CAPABILITY,
    CODE_USERNAME_TAKEN,
    HISTORY_PAGE,
    HISTORY_TIMESTAMP_FORMAT,
    NEW_USER_FIELDS,
    PASSWORD_CODES,
    PASSWORD_FIELDS,
)
from api.errors import Conflict, Invalid, Unauthorized, field_problem
from api.permissions import HasCapability, SameOriginWrites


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
        return Response([_user_body(u) for u in everyone()])

    def post(self, request: Request) -> Response:
        """Creates a user holding nothing yet (step 1 of Add user)."""
        by = _signed_in(request)
        fields = text_fields(request, NEW_USER_FIELDS)
        try:
            user = accounts.create(fields["username"], fields["password"], by=by)
        except exceptions.UsernameTaken:
            raise field_problem("username", CODE_USERNAME_TAKEN) from None
        except exceptions.InvalidUsername:
            raise field_problem("username", CODE_INVALID_USERNAME) from None
        except exceptions.PasswordRejected as e:
            raise _password_problems(e) from None
        return Response(_user_body(user), status=status.HTTP_201_CREATED)


class Catalog(UsersView):
    capabilities: ClassVar = {"get": Capability.READ_USERS}

    def get(self, request: Request) -> Response:
        """Every capability (plain label, group) and preset, in catalog order."""
        return Response(
            {
                "capabilities": [
                    {"capability": c.value, "label": c.label, "group": GROUPS[c].value}
                    for c in Capability
                ],
                "presets": [
                    {
                        "preset": p.value,
                        "label": p.label,
                        "capabilities": [c.value for c in PRESET_CAPABILITIES[p]],
                    }
                    for p in Preset
                ],
            }
        )


class OneUser(UsersView):
    capabilities: ClassVar = {"get": Capability.READ_USERS}

    def get(self, request: Request, username: str) -> Response:
        """One user, as in the list (read again after a conflict)."""
        return Response(_user_body(_target(username)))


class UserCapabilities(UsersView):
    capabilities: ClassVar = {"put": Capability.WRITE_USERS}

    def put(self, request: Request, username: str) -> Response:
        """Saves what the user holds, based on the version the editor began from."""
        by = _signed_in(request)
        user = _target(username)
        wanted, version = _capabilities_body(request)
        try:
            saved = accounts.set_capabilities(user, wanted, version, by=by)
        except exceptions.CapabilitiesChanged:
            raise Conflict(CODE_CAPABILITIES_CHANGED) from None
        except exceptions.CannotChangeOwnManagement:
            raise Conflict(CODE_CANNOT_CHANGE_OWN_MANAGEMENT) from None
        except exceptions.LastUserManager:
            raise Conflict(CODE_LAST_USER_MANAGER) from None
        return Response(_user_body(saved))


class Password(UsersView):
    capabilities: ClassVar = {"post": Capability.WRITE_USERS}

    def post(self, request: Request, username: str) -> Response:
        """Sets a new password; the user's sessions end."""
        by = _signed_in(request)
        user = _target(username)
        password = text_fields(request, PASSWORD_FIELDS)["password"]
        try:
            accounts.reset_password(user, password, by=by)
        except exceptions.PasswordRejected as e:
            raise _password_problems(e) from None
        return Response(status=status.HTTP_204_NO_CONTENT)


class Deactivate(UsersView):
    capabilities: ClassVar = {"post": Capability.WRITE_USERS}

    def post(self, request: Request, username: str) -> Response:
        """Turns the account off; the user's sessions end."""
        by = _signed_in(request)
        try:
            user = accounts.deactivate(_target(username), by=by)
        except exceptions.CannotDeactivateSelf:
            raise Conflict(CODE_CANNOT_DEACTIVATE_SELF) from None
        except exceptions.LastUserManager:
            raise Conflict(CODE_LAST_USER_MANAGER) from None
        return Response(_user_body(user))


class Reactivate(UsersView):
    capabilities: ClassVar = {"post": Capability.WRITE_USERS}

    def post(self, request: Request, username: str) -> Response:
        """Turns the account on again."""
        by = _signed_in(request)
        return Response(_user_body(accounts.reactivate(_target(username), by=by)))


class History(UsersView):
    capabilities: ClassVar = {"get": Capability.READ_USERS}

    def get(self, request: Request, username: str) -> Response:
        """The user's history, newest first, a page at a time (?before=, ?limit=)."""
        user = _target(username)
        before, limit = _page(request)
        return Response([_entry_body(e) for e in accounts.history(user, before, limit)])


def _signed_in(request: Request) -> User:
    """The caller HasCapability let through: a signed-in, active user."""
    user = request.user
    if not isinstance(user, User):
        raise Unauthorized
    return user


def _user_body(user: User) -> dict[str, Any]:
    """A user as the Admin panel shows it."""
    return {
        "username": user.get_username(),
        "active": user.is_active,
        "capabilities": active_capabilities(user),
        "version": user.version,
    }


def _target(username: str) -> User:
    """The user an endpoint acts on: 404 if there's none."""
    user = find(username)
    if user is None:
        raise Http404
    return user


def _password_problems(rejected: exceptions.PasswordRejected) -> Invalid:
    """Every password rule broken, each as its code."""
    return Invalid(
        [{"field": "password", "error_code": _password_code(rule)} for rule in rejected.rules]
    )


def _password_code(rule: str) -> str:
    """Our code for a broken password rule."""
    return rule if rule in PASSWORD_CODES else CODE_PASSWORD_REJECTED


def _capabilities_body(request: Request) -> tuple[set[Capability], int]:
    """The capabilities wanted (every one in the catalog) and the version
    the save is based on: missing is required, the wrong kind invalid."""
    data = json_object(request)
    names, version = data.get("capabilities"), data.get("version")
    if names is None:
        raise field_problem("capabilities", CODE_REQUIRED)
    if not _is_list_of_text(names):
        raise field_problem("capabilities", CODE_INVALID_CAPABILITIES)
    if version is None:
        raise field_problem("version", CODE_REQUIRED)
    if not _is_whole_number(version):
        raise field_problem("version", CODE_INVALID_VERSION)
    if not all(n in Capability.values for n in names):
        raise field_problem("capabilities", CODE_UNKNOWN_CAPABILITY)
    return {Capability(n) for n in names}, version


def _is_list_of_text(value: object) -> TypeGuard[list[str]]:
    """Whether value is a list of strings."""
    return isinstance(value, list) and all(isinstance(v, str) for v in value)


def _is_whole_number(value: object) -> TypeGuard[int]:
    """Whether value is a non-negative integer (a JSON true isn't one)."""
    return isinstance(value, int) and not isinstance(value, bool) and value >= 0


def _page(request: Request) -> tuple[datetime | None, int]:
    """Which history page: entries before a moment (none: the newest), and how many."""
    limit_text = request.query_params.get("limit", str(HISTORY_PAGE))
    before_text = request.query_params.get("before")
    limit = int(limit_text) if limit_text.isdigit() else 0
    if not 1 <= limit <= HISTORY_PAGE:
        raise field_problem("limit", CODE_INVALID_LIMIT)
    if before_text is None:
        return None, limit
    before = _parse_moment(before_text)
    if before is None:
        raise field_problem("before", CODE_INVALID_TIMESTAMP)
    return before, limit


def _parse_moment(text: str) -> datetime | None:
    """text as a moment with its zone, or None if it isn't one."""
    try:
        moment = datetime.fromisoformat(text)
    except ValueError:
        return None
    return moment if moment.tzinfo is not None else None


def _entry_body(entry: accounts.Entry) -> dict[str, Any]:
    return {
        "at": entry.at.astimezone(UTC).strftime(HISTORY_TIMESTAMP_FORMAT),
        "kind": entry.kind,
        "by": entry.by,
        "capability": entry.capability,
    }
