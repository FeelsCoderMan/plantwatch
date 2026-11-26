"""The Django admin (seam 3), through its real pages: grants are added and
revoked from the user's page, every change records who made it, and nothing
can be deleted, so the grant rows stay the audit log."""

from typing import Any

import pytest
from django.test import Client

from access.constants import Capability
from access.grants import grant
from access.models import AccountChange, CapabilityGrant, User

pytestmark = pytest.mark.django_db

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
    value, the inline's management form included."""
    context = client.get(url).context
    data: dict[str, Any] = {}
    forms = [context["adminform"].form]
    for inline in context["inline_admin_formsets"]:
        formset = inline.formset
        forms += [formset.management_form, *formset.forms]
    for form in forms:
        for field in form:
            value = field.value()
            if value is None or value is False or field.field.disabled:
                continue
            data[field.html_name] = value
    return data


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


def test_a_password_reset_in_the_admin_records_who_did_it(
    client: Client, boss: User, bob: User
) -> None:
    page = f"/admin/access/user/{bob.pk}/password/"
    new = "a-brand-new-password-456"

    answer = client.post(page, {"password1": new, "password2": new, "usable_password": "true"})

    assert answer.status_code == 302
    change = AccountChange.objects.get(user=bob)
    assert (change.kind, change.by) == ("password_reset", boss)


def test_the_grant_history_filters_by_user(client: Client, boss: User, bob: User) -> None:
    grant(bob, Capability.WRITE_RELAY, by=boss)
    grant(boss, Capability.READ_EVENTS, by=boss)

    page = client.get(f"/admin/access/capabilitygrant/?user__id__exact={bob.pk}")

    listing = page.context["cl"]
    assert "user" in [spec.title for spec in listing.filter_specs]
    assert [g.user for g in listing.result_list] == [bob]
