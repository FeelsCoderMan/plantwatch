"""Sessions: signing in, and the RS256 access and refresh tokens that carry
who the user is and what they may do ("perms").

A session lasts from sign-in until its refresh token's expiry (one shift):
refreshing rotates the tokens and reads the user's grants again, so a revoked
capability is gone from the next access token, but never moves the end."""

import contextlib
from dataclasses import dataclass
from datetime import UTC, datetime
from typing import TypeGuard

from django.contrib.auth import authenticate
from django.db import IntegrityError, transaction
from rest_framework_simplejwt.exceptions import TokenError
from rest_framework_simplejwt.token_blacklist.models import BlacklistedToken, OutstandingToken
from rest_framework_simplejwt.tokens import AccessToken, RefreshToken, Token

from access.constants import (
    EXPIRY_CLAIM,
    PERMS_CLAIM,
    TOKEN_ID_CLAIM,
    USER_ID_CLAIM,
    USERNAME_CLAIM,
)
from access.exceptions import (
    Refused,
)
from access.grants import active_capabilities
from access.models import User


@dataclass(frozen=True)
class Session:
    """Who is signed in, with what, until when, as an access token says."""

    username: str
    perms: list[str]
    expires_at: datetime  # when the access token expires


@dataclass(frozen=True)
class IssuedSession(Session):
    """A session just started or renewed: also its end, and the tokens to
    hand out."""

    ends_at: datetime  # when the session (its refresh token) ends
    access: str
    refresh: str


def sign_in(username: str, password: str) -> IssuedSession:
    """Starts a session for a matching, active user. An unknown username and a
    wrong password are refused alike, after the same password work."""
    user = authenticate(username=username, password=password)
    if not isinstance(user, User):
        raise Refused
    return _issue(user, ends=None)


@transaction.atomic
def renew(refresh: str) -> IssuedSession:
    """Exchanges a refresh token for a new pair, reading the user's grants
    again and keeping the session's end. The used token is blacklisted before
    anything is issued, so it can't be used twice, even at the same moment."""
    try:
        old = RefreshToken(refresh)  # type: ignore[arg-type]  # checks signature, expiry and blacklist
    except TokenError as e:
        raise Refused from e
    user = User.objects.filter(pk=old[USER_ID_CLAIM]).first()
    if not is_usable(user):
        raise Refused
    _use_up(old)
    return _issue(user, ends=int(old[EXPIRY_CLAIM]))


def end(refresh: str) -> None:
    """Ends the session behind refresh, if it is still one."""
    with contextlib.suppress(TokenError):  # already over: nothing to end
        RefreshToken(refresh).blacklist()  # type: ignore[arg-type]


def end_all(user: User) -> None:
    """Ends every session user has: no refresh token of theirs works again.
    Access tokens already issued live out their minutes."""
    for outstanding in OutstandingToken.objects.filter(user=user, blacklistedtoken__isnull=True):
        BlacklistedToken.objects.get_or_create(token=outstanding)


def from_access_token(access: str) -> Session:
    """The session an access token carries."""
    try:
        token = AccessToken(access)  # type: ignore[arg-type]  # refuses a refresh token
    except TokenError as e:
        raise Refused from e
    return Session(
        username=str(token[USERNAME_CLAIM]),
        perms=list(token[PERMS_CLAIM]),
        expires_at=expiry_of(token),
    )


def is_usable(user: User | None) -> TypeGuard[User]:
    """Whether user exists and may still sign in."""
    return user is not None and user.is_active


def expiry_of(token: Token) -> datetime:
    """When token stops being accepted."""
    return datetime.fromtimestamp(int(token[EXPIRY_CLAIM]), tz=UTC)


def _use_up(token: RefreshToken) -> None:
    """Blacklists token; refused if another request already did (the
    blacklist holds one row per token)."""
    try:
        outstanding = OutstandingToken.objects.get(jti=token[TOKEN_ID_CLAIM])
        with transaction.atomic():
            _, created = BlacklistedToken.objects.get_or_create(token=outstanding)
    except (OutstandingToken.DoesNotExist, IntegrityError) as e:
        raise Refused from e
    if not created:
        raise Refused


def _issue(user: User, ends: int | None) -> IssuedSession:
    """Signs a new refresh token and its access token for user's grants now.
    ends (seconds since the epoch) keeps an existing session's end; neither
    token is given a later expiry."""
    refresh = RefreshToken.for_user(user)
    if ends is not None:
        refresh[EXPIRY_CLAIM] = ends
    refresh[USERNAME_CLAIM] = user.get_username()
    refresh[PERMS_CLAIM] = active_capabilities(user)
    access = refresh.access_token
    access[EXPIRY_CLAIM] = min(int(access[EXPIRY_CLAIM]), int(refresh[EXPIRY_CLAIM]))
    return IssuedSession(
        username=user.get_username(),
        perms=list(refresh[PERMS_CLAIM]),
        expires_at=expiry_of(access),
        ends_at=expiry_of(refresh),
        access=str(access),
        refresh=str(refresh),
    )
