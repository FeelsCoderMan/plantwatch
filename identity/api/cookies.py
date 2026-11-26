"""Setting and clearing the two session cookies."""

from datetime import UTC, datetime

from django.conf import settings
from rest_framework.response import Response

from access.sessions import Session
from api.constants import COOKIE_SAMESITE, REFRESH_COOKIE, SESSION_COOKIE, Cookie


def set_session(response: Response, session: Session) -> None:
    """Stores the session's tokens, each cookie lasting as long as its token."""
    _set(response, SESSION_COOKIE, session.access, _seconds_until(session.expires_at))
    _set(response, REFRESH_COOKIE, session.refresh, _seconds_until(session.ends_at))


def clear_session(response: Response) -> None:
    """Removes both cookies."""
    _set(response, SESSION_COOKIE, "", 0)
    _set(response, REFRESH_COOKIE, "", 0)


def _seconds_until(moment: datetime | None) -> int:
    """Whole seconds from now until moment (none left once it has passed)."""
    if moment is None:
        return 0
    return max(0, round((moment - datetime.now(tz=UTC)).total_seconds()))


def _set(response: Response, cookie: Cookie, value: str, max_age: int) -> None:
    response.set_cookie(
        cookie.name,
        value,
        max_age=max_age,
        path=cookie.path,
        secure=settings.API_COOKIE_SECURE,
        httponly=True,
        samesite=COOKIE_SAMESITE,
    )
