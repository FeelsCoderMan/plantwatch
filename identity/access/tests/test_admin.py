"""The Django admin (seam 3), through its real pages: grants are added and
revoked from the user's page, every change records who made it, and nothing
can be deleted, so the grant rows stay the audit log."""

import threading
import time
from typing import Any

import pytest
from django.contrib import messages
from django.contrib.admin.models import LogEntry
from django.db import connection, transaction
from django.forms import CheckboxInput
from django.test import Client

from access import accounts, exceptions, sessions
from access.constants import Capability
from access.grants import active_capabilities, grant, holders
from access.models import AccountChange, CapabilityGrant, User

pytestmark = pytest.mark.django_db

# How many times two admins race each other: a deadlock needs their steps to
# interleave, so one round alone would rarely show it.
RACE_ROUNDS = 25

# How long a console change holds the account lock before making its change,
# so an admin save racing it has read the user first. The outcome doesn't
# depend on it: a later read only makes the race not happen.
ADMIN_READS_FIRST = 0.3

INLINE = "capabilities"  # the grants inline's form prefix (CapabilityGrant.user's related_name)


@pytest.fixture
def boss() -> User:
    return User.objects.create_superuser("boss", password="boss-password-123")


@pytest.fixture
def bob() -> User:
    return User.objects.create_user("bob", password="bob-password-123")


@pytest.fixture
def client(boss: User) -> Client:
    c = Client()
    c.force_login(boss)
    return c


def change_page(user: User) -> str:
    return f"/admin/access/user/{user.pk}/change/"


def form_data(client: Client, url: str) -> dict[str, Any]:
    """What the page's forms would post as they stand: every field's current
    value, the inline's management form included (an unticked box is left
    out, as a browser does; a hidden False is sent)."""
    context = client.get(url).context
    data: dict[str, Any] = {}
    forms = [context["adminform"].form]
    for inline in context["inline_admin_formsets"]:
        formset = inline.formset
        forms += [formset.management_form, *formset.forms]
    for form in forms:
        for field in form:
            value = field.value()
            if value is None or is_unticked(field) or field.field.disabled:
                continue
            data[field.html_name] = value
    return data


def is_unticked(field: Any) -> bool:
    """Whether a bound field is a checkbox left unticked (a browser doesn't send it)."""
    return isinstance(field.field.widget, CheckboxInput) and not field.value()


def test_adding_a_grant_on_the_users_page_records_who_granted_it(
    client: Client, boss: User, bob: User
) -> None:
    data = form_data(client, change_page(bob))
    data[f"{INLINE}-0-capability"] = "write:relay"

    answer = client.post(change_page(bob), data)

    assert answer.status_code == 302
    g = CapabilityGrant.objects.get(user=bob)
    assert (g.capability, g.granted_by, g.revoked_at) == ("write:relay", boss, None)


def test_ticking_revoke_records_who_revoked_it_and_keeps_the_row(
    client: Client, boss: User, bob: User
) -> None:
    grant(bob, Capability.WRITE_RELAY, by=None)
    data = form_data(client, change_page(bob))
    data[f"{INLINE}-0-revoke"] = "on"

    answer = client.post(change_page(bob), data)

    assert answer.status_code == 302
    g = CapabilityGrant.objects.get(user=bob)
    assert (g.revoked_by, g.revoked_at is not None) == (boss, True)


def test_granting_a_capability_already_held_is_refused_in_plain_words(
    client: Client, bob: User
) -> None:
    grant(bob, Capability.WRITE_RELAY, by=None)
    data = form_data(client, change_page(bob))
    data[f"{INLINE}-1-capability"] = "write:relay"

    answer = client.post(change_page(bob), data)

    assert answer.status_code == 200
    assert b"bob already holds Switch relays." in answer.content
    assert CapabilityGrant.objects.filter(user=bob).count() == 1


@pytest.mark.parametrize(
    "url",
    [
        pytest.param("user_page", id="no Delete on a grant row"),
        pytest.param("/admin/access/capabilitygrant/", id="no delete in the grant history"),
    ],
)
def test_grants_cant_be_deleted(client: Client, bob: User, url: str) -> None:
    grant(bob, Capability.WRITE_RELAY, by=None)
    page = client.get(change_page(bob) if url == "user_page" else url)

    assert page.status_code == 200
    assert b"DELETE" not in page.content
    assert b"delete_selected" not in page.content


def test_the_grant_history_lists_every_grant_and_revoke_read_only(
    client: Client, boss: User, bob: User
) -> None:
    g = grant(bob, Capability.WRITE_RELAY, by=boss)

    history = client.get("/admin/access/capabilitygrant/")
    record = client.post(
        f"/admin/access/capabilitygrant/{g.pk}/change/", {"capability": "read:sensor"}
    )

    assert b"Switch relays" in history.content
    assert record.status_code == 403
    assert CapabilityGrant.objects.get(pk=g.pk).capability == "write:relay"


def test_a_user_added_in_the_admin_records_who_created_them(client: Client, boss: User) -> None:
    data = form_data(client, "/admin/access/user/add/")
    data.update(username="carol", password1="carol-password-123", password2="carol-password-123")

    answer = client.post("/admin/access/user/add/", data)

    assert answer.status_code == 302
    assert User.objects.get(username="carol").created_by == boss


def test_deactivating_a_user_in_the_admin_records_who_did_it(
    client: Client, boss: User, bob: User
) -> None:
    data = form_data(client, change_page(bob))
    data.pop("is_active")

    answer = client.post(change_page(bob), data)

    assert answer.status_code == 302
    change = AccountChange.objects.get(user=bob)
    assert (change.kind, change.by) == ("deactivated", boss)


def test_reactivating_a_user_in_the_admin_records_who_did_it(
    client: Client, boss: User, bob: User
) -> None:
    accounts.deactivate(bob, by=boss)
    data = form_data(client, change_page(bob))
    data["is_active"] = "on"

    answer = client.post(change_page(bob), data)

    assert answer.status_code == 302
    after = accounts.find("bob")
    assert after is not None
    assert after.is_active
    assert [(e.kind, e.by) for e in accounts.history(after, None, 10)][:1] == [
        ("reactivated", "boss")
    ]


def test_a_password_reset_in_the_admin_records_who_did_it(
    client: Client, boss: User, bob: User
) -> None:
    page = f"/admin/access/user/{bob.pk}/password/"
    new = "a-brand-new-password-456"

    answer = client.post(page, {"password1": new, "password2": new, "usable_password": "true"})

    assert answer.status_code == 302
    change = AccountChange.objects.get(user=bob)
    assert (change.kind, change.by) == ("password_reset", boss)


def test_a_password_reset_in_the_admin_ends_the_users_sessions(client: Client, bob: User) -> None:
    session = sessions.sign_in("bob", "bob-password-123")
    new = "a-brand-new-password-456"

    answer = client.post(
        f"/admin/access/user/{bob.pk}/password/",
        {"password1": new, "password2": new, "usable_password": "true"},
    )

    assert answer.status_code == 302
    with pytest.raises(exceptions.Refused):
        sessions.renew(session.refresh)


def test_deactivating_a_user_in_the_admin_ends_their_sessions(
    client: Client, boss: User, bob: User
) -> None:
    session = sessions.sign_in("bob", "bob-password-123")
    data = form_data(client, change_page(bob))
    data.pop("is_active")

    answer = client.post(change_page(bob), data)

    assert answer.status_code == 302
    bob.refresh_from_db()
    accounts.reactivate(bob, by=boss)  # back on: only an ended session refuses the refresh
    with pytest.raises(exceptions.Refused):
        sessions.renew(session.refresh)


@pytest.mark.parametrize(
    "target",
    [
        pytest.param("boss", id="yourself"),
        pytest.param("bob", id="the last user manager"),
    ],
)
def test_the_admin_refuses_a_deactivation_the_rules_refuse_and_saves_nothing(
    client: Client, boss: User, bob: User, target: str
) -> None:
    grant(bob, Capability.WRITE_USERS, by=boss)  # bob: the only one who can manage users
    user = accounts.find(target)
    assert user is not None
    data = form_data(client, change_page(user))
    data.pop("is_active")
    data["first_name"] = "Changed"

    answer = client.post(change_page(user), data)

    assert answer.status_code == 200
    assert answer.context["adminform"].form.errors
    after = accounts.find(target)
    assert after is not None
    assert (after.is_active, after.first_name) == (True, "")


@pytest.mark.parametrize(
    ("managers", "target"),
    [
        pytest.param(("boss", "bob"), "boss", id="your own"),
        pytest.param(("bob",), "bob", id="the last user manager's"),
    ],
)
def test_the_admin_refuses_revoking_manage_users_the_rules_refuse(
    client: Client, boss: User, bob: User, managers: tuple[str, ...], target: str
) -> None:
    for name in managers:
        manager = accounts.find(name)
        assert manager is not None
        grant(manager, Capability.WRITE_USERS, by=None)
    user = accounts.find(target)
    assert user is not None
    data = form_data(client, change_page(user))
    data[f"{INLINE}-0-revoke"] = "on"  # the target's one grant: Manage users

    answer = client.post(change_page(user), data)

    assert answer.status_code == 200
    assert answer.context["inline_admin_formsets"][0].formset.non_form_errors()
    assert active_capabilities(user) == ["write:users"]


def test_an_admin_save_based_on_an_old_version_is_refused_and_saves_nothing(
    client: Client, boss: User, bob: User
) -> None:
    data = form_data(client, change_page(bob))  # the page as the admin opened it
    accounts.set_capabilities(bob, {Capability.READ_EVENTS}, bob.version, by=boss)  # meanwhile
    data[f"{INLINE}-0-capability"] = "write:relay"
    data["first_name"] = "Changed"

    answer = client.post(change_page(bob), data, follow=True)

    assert [m.level for m in answer.context["messages"]] == [messages.ERROR]
    after = accounts.find("bob")
    assert after is not None
    assert (active_capabilities(after), after.first_name) == (["read:events"], "")


def test_a_grant_picked_while_adding_a_user_is_granted_by_the_admin(
    client: Client, boss: User
) -> None:
    data = form_data(client, "/admin/access/user/add/")
    data.update(username="carol", password1="carol-password-123", password2="carol-password-123")
    data[f"{INLINE}-0-capability"] = "write:relay"

    answer = client.post("/admin/access/user/add/", data)

    assert answer.status_code == 302
    carol = accounts.find("carol")
    assert carol is not None
    assert active_capabilities(carol) == ["write:relay"]
    assert [(e.kind, e.by, e.capability) for e in accounts.history(carol, None, 10)][:1] == [
        ("granted", "boss", "write:relay")
    ]


@pytest.mark.parametrize(
    ("untick", "want_refused", "want_first_name"),
    [
        pytest.param(False, False, "Changed", id="box untouched: saved, account left as it is"),
        pytest.param(True, True, "", id="box changed: refused on the page read again"),
    ],
)
def test_a_page_opened_before_the_console_deactivated_the_user_never_reactivates_them(
    client: Client,
    boss: User,
    bob: User,
    untick: bool,
    want_refused: bool,
    want_first_name: str,
) -> None:
    data = form_data(client, change_page(bob))  # bob is active as the admin opens the page
    accounts.deactivate(bob, by=boss)  # meanwhile, from the console
    data["first_name"] = "Changed"
    if untick:
        data.pop("is_active")

    answer = client.post(change_page(bob), data, follow=True)

    refused = [m.level for m in answer.context["messages"]] == [messages.ERROR]
    assert refused == want_refused
    after = accounts.find("bob")
    assert after is not None
    assert (after.is_active, after.first_name) == (False, want_first_name)


def test_a_save_without_what_the_page_showed_is_refused_as_required(
    client: Client, bob: User
) -> None:
    data = form_data(client, change_page(bob))
    data.pop("seen_active")

    answer = client.post(change_page(bob), data)

    assert answer.status_code == 200
    assert answer.context["adminform"].form.errors["seen_active"] == ["This field is required."]


def test_the_admins_change_log_lists_only_what_the_admin_changed(
    client: Client, boss: User, bob: User
) -> None:
    data = form_data(client, change_page(bob))
    accounts.deactivate(bob, by=boss)  # meanwhile, from the console
    data["first_name"] = "Changed"

    client.post(change_page(bob), data)

    entry = LogEntry.objects.filter(object_id=str(bob.pk)).latest("action_time")
    assert entry.get_change_message() == "Changed First name."


@pytest.mark.parametrize(
    "username",
    [
        pytest.param("Bob", id="another user's name in other letter case"),
        pytest.param("Catalog", id="a reserved name"),
    ],
)
def test_adding_a_user_in_the_admin_refuses_a_name_the_rules_refuse(
    client: Client, bob: User, username: str
) -> None:
    data = form_data(client, "/admin/access/user/add/")
    data.update(username=username, password1="new-password-123", password2="new-password-123")

    answer = client.post("/admin/access/user/add/", data)

    assert answer.status_code == 200
    assert "username" in answer.context["adminform"].form.errors
    assert [u.get_username() for u in accounts.everyone()] == ["bob", "boss"]


def test_an_existing_users_name_cant_be_changed_in_the_admin(client: Client, bob: User) -> None:
    data = form_data(client, change_page(bob))
    data["username"] = "robert"

    answer = client.post(change_page(bob), data)

    assert answer.status_code == 302
    assert [u.get_username() for u in accounts.everyone()] == ["bob", "boss"]


def test_the_grant_history_filters_by_user(client: Client, boss: User, bob: User) -> None:
    grant(bob, Capability.WRITE_RELAY, by=boss)
    grant(boss, Capability.READ_EVENTS, by=boss)

    page = client.get(f"/admin/access/capabilitygrant/?user__id__exact={bob.pk}")

    listing = page.context["cl"]
    assert "user" in [spec.title for spec in listing.filter_specs]
    assert [g.user for g in listing.result_list] == [bob]


@pytest.mark.django_db(transaction=True)
def test_two_admins_deactivating_each_other_at_once_leave_one_without_an_error() -> None:
    alice = User.objects.create_superuser("alice", password="alice-password-123")
    bob = User.objects.create_superuser("bob", password="bob-password-123")
    for manager in (alice, bob):
        grant(manager, Capability.WRITE_USERS, by=None)

    for _ in range(RACE_ROUNDS):
        failures = _race_each_other(alice, bob)

        assert failures == []  # one deactivated, the other refused or told why
        assert [u.get_username() for u in holders(Capability.WRITE_USERS)] in (["alice"], ["bob"])
        for user in (alice, bob):
            _turn_on(user)


def _race_each_other(alice: User, bob: User) -> list[str]:
    """alice deactivates bob while bob deactivates alice, both at once; what
    went wrong (a request that raised or answered 500), if anything."""
    pairs = [(alice, bob), (bob, alice)]
    pages = []
    for admin_user, target in pairs:
        c = Client()
        c.force_login(admin_user)
        data = form_data(c, change_page(target))
        data.pop("is_active")
        pages.append((c, change_page(target), data))
    start, failures = threading.Barrier(len(pages)), []

    def post(c: Client, url: str, data: dict[str, Any]) -> None:
        try:
            start.wait()
            answer = c.post(url, data, follow=True)
            if not _is_deactivated_or_told(answer):
                failures.append(f"{answer.status_code} {answer.redirect_chain}")
        except Exception as e:
            failures.append(f"{type(e).__name__}: {e}")
        finally:
            connection.close()

    threads = [threading.Thread(target=post, args=page) for page in pages]
    for t in threads:
        t.start()
    for t in threads:
        t.join()
    return failures


def _is_deactivated_or_told(answer: Any) -> bool:
    """Whether an admin's deactivation answered with the changelist (done),
    or showed why it was refused: a form error, or an error message on the
    page it landed on (the login page, if the other admin's deactivation of
    them went through meanwhile)."""
    if answer.status_code != 200:
        return False
    if "cl" in answer.context:  # the changelist: deactivated
        return True
    told = messages.ERROR in [m.level for m in answer.context["messages"]]
    refused_on_form = "adminform" in answer.context and bool(
        answer.context["adminform"].form.errors
    )
    return told or refused_on_form


def _turn_on(user: User) -> None:
    """Back on, for the next round, by the other admin."""
    other = User.objects.exclude(pk=user.pk).get(username__in=["alice", "bob"])
    fresh = accounts.find(user.get_username())
    assert fresh is not None
    accounts.reactivate(fresh, by=other)


@pytest.mark.django_db(transaction=True)
def test_a_name_edit_waiting_on_a_console_password_reset_keeps_the_new_password() -> None:
    boss = User.objects.create_superuser("boss", password="boss-password-123")
    bob = User.objects.create_user("bob", password="bob-password-123")
    c = Client()
    c.force_login(boss)
    data = form_data(c, change_page(bob))
    data["first_name"] = "Changed"
    locked, answered = threading.Event(), []

    def console() -> None:
        """Holds bob's account lock while the admin's save reads bob, then resets his password."""
        try:
            with transaction.atomic():
                accounts.lock_for_change(bob)
                locked.set()
                time.sleep(ADMIN_READS_FIRST)
                accounts.reset_password(bob, "a-brand-new-password-456", by=boss)
        finally:
            connection.close()

    def admin_save() -> None:
        locked.wait()
        try:
            answered.append(c.post(change_page(bob), data).status_code)
        finally:
            connection.close()

    threads = [threading.Thread(target=console), threading.Thread(target=admin_save)]
    for t in threads:
        t.start()
    for t in threads:
        t.join()

    assert answered == [302]
    sessions.sign_in("bob", "a-brand-new-password-456")  # still the password: not written back
    after = accounts.find("bob")
    assert after is not None
    assert after.first_name == "Changed"
