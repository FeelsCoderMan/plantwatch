"""Who may call an endpoint: writes only from the page's own origin (CSRF
defence, ADR 0009, the same rule the Go backend applies), and each action
only for a signed-in, active user holding the capability its view's table
names for it."""

from typing import Any, TypeGuard
from urllib.parse import urlsplit

from rest_framework.exceptions import NotAuthenticated, PermissionDenied
from rest_framework.permissions import SAFE_METHODS, BasePermission
from rest_framework.request import Request
from rest_framework.views import APIView

from access.constants import Capability
from access.grants import holds
from access.models import User
from access.sessions import Session
from api.constants import ORIGIN_HEADER


class SameOriginWrites(BasePermission):
    """Refuses (403) a write whose Origin is missing or names another host."""

    def has_permission(self, request: Request, view: APIView) -> bool:
        if request.method not in SAFE_METHODS and not _from_own_origin(request):
            raise PermissionDenied  # 403 whoever is calling: no session is read first
        return True


class HasCapability(BasePermission):
    """Lets an action through for a signed-in, active user who holds the
    capability the view's `capabilities` table names for it, read from the
    database on every call (a revoked capability is refused at once). No
    usable user: 401. Without the capability, or an action the table leaves
    out: 403, never allowed by accident."""

    def has_permission(self, request: Request, view: APIView) -> bool:
        action = getattr(view, "action", None)
        if not _is_answered(action, view):  # nothing answers this method: DRF says 405
            return True
        user = request.user
        if not _is_usable_user(user):
            raise NotAuthenticated
        needs = _capability_for(view, action)
        return needs is not None and holds(user, needs)


class HasSession(BasePermission):
    """Lets a request through with a valid session token (the authentication
    class checked it); 401 without one. The user isn't read: a token alone
    says who is signed in, with what, until when."""

    def has_permission(self, request: Request, view: APIView) -> bool:
        if not isinstance(request.auth, Session):
            raise NotAuthenticated
        return True


def _from_own_origin(request: Request) -> bool:
    """Whether the Origin header names the host (and port) the request was sent to.
    A missing or opaque ("null") Origin never does."""
    origin = urlsplit(request.headers.get(ORIGIN_HEADER, "")).netloc
    return origin != "" and origin.lower() == request.get_host().lower()


def _is_answered(action: str | None, view: APIView) -> TypeGuard[str]:
    """Whether the view has an action answering the request (OPTIONS is DRF's
    "metadata", which no view here answers)."""
    return action is not None and hasattr(view, action)


def _is_usable_user(user: Any) -> TypeGuard[User]:
    """Whether user is a user who exists and may still sign in."""
    return isinstance(user, User) and user.is_active


def _capability_for(view: APIView, action: str) -> Capability | None:
    """What the view's table says action needs; None if it leaves it out."""
    table: dict[str, Capability] = getattr(view, "capabilities", {})
    return table.get(action)
