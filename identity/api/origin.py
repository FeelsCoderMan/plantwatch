"""CSRF defence for the API (ADR 0009): a request that changes state must come
from the page's own origin, the same rule the Go backend applies."""

from urllib.parse import urlsplit

from rest_framework.permissions import SAFE_METHODS, BasePermission
from rest_framework.request import Request
from rest_framework.views import APIView


class SameOriginWrites(BasePermission):
    """Refuses (403) a write whose Origin is missing or names another host."""

    def has_permission(self, request: Request, view: APIView) -> bool:
        return request.method in SAFE_METHODS or from_own_origin(request)


def from_own_origin(request: Request) -> bool:
    """Whether the Origin header names the host (and port) the request was sent to.
    A missing or opaque ("null") Origin never does."""
    origin = urlsplit(request.headers.get("Origin", "")).netloc
    return origin != "" and origin.lower() == request.get_host().lower()
