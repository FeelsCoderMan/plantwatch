"""Managing accounts from the Admin panel: finding, creating, changing what a
user holds, resetting passwords, and (de)activating, each recorded with who
did it and when."""

from dataclasses import dataclass
from datetime import datetime

from django.contrib.auth.password_validation import validate_password
from django.core.exceptions import ValidationError
from django.db import transaction
from django.db.models import Q, QuerySet
from django.utils import timezone

from access import sessions
from access.constants import (
    CATALOG_ORDER,
    RESERVED_USERNAMES,
    AccountChangeKind,
    Capability,
    HistoryKind,
)
from access.grants import (
    activation_change,
    active_capabilities,
    active_grants_of,
    grant,
    holders,
    is_active,
    revoke,
)
from access.models import AccountChange, CapabilityGrant, User


class UsernameTaken(Exception):
    """Another user already has this username (in any letter case)."""


class InvalidUsername(Exception):
    """The username has characters a username can't, or is too long."""


class PasswordRejected(Exception):
    """The password breaks one or more of the password rules."""

    def __init__(self, rules: list[str]) -> None:
        super().__init__(rules)
        self.rules = rules  # each broken rule, by its Django code, in check order


class CapabilitiesChanged(Exception):
    """Someone changed the user's capabilities since the version the save is based on."""


class CannotChangeOwnManagement(Exception):
    """A user can't remove their own Manage users: they'd lock themselves out."""


class LastUserManager(Exception):
    """The last active user who can manage users keeps Manage users."""


class ActivationChanged(Exception):
    """Someone turned the account on or off since the change was based on it."""


class CannotDeactivateSelf(Exception):
    """A user can't deactivate their own account."""


@dataclass(frozen=True)
class Entry:
    """One line of a user's history: what happened, when, and by whom."""

    at: datetime
    kind: str  # a HistoryKind or an AccountChangeKind
    by: str | None  # the username behind it; None for the seed
    capability: str | None = None  # for a grant or a revoke


def find(username: str) -> User | None:
    """The user named username, if there is one."""
    return User.objects.filter(username=username).first()


def everyone() -> QuerySet[User]:
    """Every user, by username."""
    return User.objects.order_by("username")


def create(username: str, password: str, by: User) -> User:
    """A new, active user holding nothing yet, created by by."""
    if is_taken(username):
        raise UsernameTaken(username)
    user = User(username=username, created_by=by)
    try:
        user.clean_fields(exclude=_all_but("username"))
    except ValidationError as e:
        raise InvalidUsername(username) from e
    _check_password(password, user)
    user.set_password(password)
    user.save()
    return user


@transaction.atomic
def set_capabilities(user: User, wanted: set[Capability], version: int, by: User) -> User:
    """Grants and revokes so user holds exactly wanted, all at one moment,
    if nobody has changed user since version. A set unchanged records nothing."""
    locked = lock_for_change(user)
    check_unchanged(locked, version)
    holding = held(locked)
    adding, removing = wanted - holding, holding - wanted
    _check_may_remove(locked, removing, by)
    at = timezone.now()
    for capability in sorted(adding, key=CATALOG_ORDER.__getitem__):
        grant(locked, capability, by=by, at=at)
    for held_grant in active_grants_of(locked, removing):
        revoke(held_grant, by=by, at=at)
    locked.refresh_from_db(fields=["version"])
    return locked


@transaction.atomic
def reset_password(user: User, password: str, by: User) -> None:
    """Sets user's password and ends their sessions (out within the access
    token's minutes)."""
    _check_password(password, user)
    user.set_password(password)
    user.save(update_fields=["password"])
    password_was_set(user, by)


def password_was_set(user: User, by: User) -> None:
    """What follows any new password, wherever it was set (here, or the Django
    admin's own password form): user's sessions end, and the reset is recorded."""
    sessions.end_all(user)
    _record(user, AccountChangeKind.PASSWORD_RESET, by)


@transaction.atomic
def deactivate(user: User, by: User) -> User:
    """Turns user's account off and ends their sessions; never yourself, nor
    the last who can manage users. Already off: nothing changes."""
    locked = lock_for_change(user)
    check_may_deactivate(locked, by)
    if locked.is_active:
        _set_active(locked, False, by)
        sessions.end_all(locked)
    return locked


@transaction.atomic
def reactivate(user: User, by: User) -> User:
    """Turns user's account on again (as stored, under the account lock):
    they sign in anew. Already on: nothing changes."""
    locked = lock_for_change(user)
    if not locked.is_active:
        _set_active(locked, True, by)
    return locked


def history(user: User, before: datetime | None, limit: int) -> list[Entry]:
    """user's history, newest first: the limit newest entries older than
    before, plus any more of the last one's moment, so a save is never split
    across pages. Entries of one moment come in catalog order."""
    older = [e for e in _all_entries(user) if before is None or e.at < before]
    page = older[:limit]
    last = _last_moment(page)
    return page + [e for e in older[limit:] if e.at == last]


def held(user: User) -> set[Capability]:
    """What user holds now."""
    return set(map(Capability, active_capabilities(user)))


def is_active_grant(row: CapabilityGrant) -> bool:
    """Whether a grant row hasn't been revoked (for the admin, which reaches
    the grant rules only through this module)."""
    return is_active(row)


def is_taken(username: str) -> bool:
    """Whether username is reserved or another user has it, in any letter case."""
    return (
        username.lower() in RESERVED_USERNAMES
        or User.objects.filter(username__iexact=username).exists()
    )


def is_last_user_manager(user: User) -> bool:
    """Whether user is the only active user who can manage users."""
    return list(holders(Capability.WRITE_USERS)) == [user]


def lock_for_change(user: User) -> User:
    """Locks user and every active user who can manage users until the
    transaction ends, in one query in one order (no deadlock): two changes
    that would each leave the other the last user manager run one after the
    other. Take it before writing anything of user's. user's row, as locked."""
    managers = holders(Capability.WRITE_USERS).values("pk")
    rows = User.objects.select_for_update().filter(Q(pk=user.pk) | Q(pk__in=managers))
    return next(row for row in rows.order_by("pk") if row.pk == user.pk)


def check_unchanged(user: User, version: int) -> None:
    """Refuses a capabilities change based on an older version of user's:
    someone changed them meanwhile."""
    if user.version != version:
        raise CapabilitiesChanged(user.get_username())


def check_active_unchanged(user: User, seen_active: bool) -> None:
    """Refuses turning user's account on or off when someone already switched
    it since it was seen (on when seen_active)."""
    if user.is_active != seen_active:
        raise ActivationChanged(user.get_username())


def check_may_set_capabilities(user: User, wanted: set[Capability], by: User) -> None:
    """Refuses a save that takes Manage users from yourself, or from the last
    who has it."""
    _check_may_remove(user, held(user) - wanted, by)


def check_may_deactivate(user: User, by: User) -> None:
    """Refuses deactivating yourself, or the last who can manage users."""
    if user == by:
        raise CannotDeactivateSelf
    if is_last_user_manager(user):
        raise LastUserManager


def _check_may_remove(user: User, removing: set[Capability], by: User) -> None:
    """Refuses removing Manage users from yourself, or from the last who has it."""
    if Capability.WRITE_USERS not in removing:
        return
    if user == by:
        raise CannotChangeOwnManagement
    if is_last_user_manager(user):
        raise LastUserManager


def _all_entries(user: User) -> list[Entry]:
    """Every entry of user's history, newest first."""
    grants_made = CapabilityGrant.objects.filter(user=user).select_related(
        "granted_by", "revoked_by"
    )
    entries = [Entry(user.created_at, HistoryKind.CREATED, _name(user.created_by))]
    for g in grants_made:
        entries.append(Entry(g.granted_at, HistoryKind.GRANTED, _name(g.granted_by), g.capability))
        if g.revoked_at is not None:
            entries.append(
                Entry(g.revoked_at, HistoryKind.REVOKED, _name(g.revoked_by), g.capability)
            )
    for change in AccountChange.objects.filter(user=user).select_related("by"):
        entries.append(Entry(change.at, change.kind, _name(change.by)))
    entries.sort(key=_in_catalog_order)
    entries.sort(key=lambda e: e.at, reverse=True)  # stable: a moment keeps catalog order
    return entries


def _last_moment(page: list[Entry]) -> datetime | None:
    """When the last entry of page happened; None for an empty page."""
    return page[-1].at if page else None


def _in_catalog_order(entry: Entry) -> int:
    return CATALOG_ORDER.get(entry.capability or "", len(CATALOG_ORDER))


def _name(user: User | None) -> str | None:
    return user.get_username() if user is not None else None


def _set_active(user: User, active: bool, by: User) -> None:
    user.is_active = active
    user.save(update_fields=["is_active"])
    _record(user, activation_change(active), by)


def _record(user: User, kind: AccountChangeKind, by: User | None) -> None:
    """Records a change to user's account, by whom; when is now."""
    AccountChange.objects.create(user=user, kind=kind, by=by)


def _check_password(password: str, user: User) -> None:
    """Refuses a password that breaks a rule, naming every rule it breaks."""
    try:
        validate_password(password, user)
    except ValidationError as e:
        raise PasswordRejected([str(err.code) for err in e.error_list]) from e


def _all_but(field: str) -> list[str]:
    """Every User field except field, to check that one alone."""
    return [f.name for f in User._meta.get_fields() if f.name != field]
