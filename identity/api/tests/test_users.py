"""The users API (/api/users), through Django's test client: who may see and
manage users, the lock-out guards, conflicts, and that every action is
recorded with who and when. Responses follow rule 8."""

from typing import Any

import pytest
from django.test import Client

from access.constants import Capability, Preset
from access.grants import apply_preset, grant, revoke
from access.models import CapabilityGrant, User

pytestmark = pytest.mark.django_db

ORIGIN = "http://testserver"
LOGIN = "/api/auth/login"
USERS = "/api/users"
PASSWORD = "a-long-test-password"


@pytest.fixture
def client() -> Client:
    return Client(HTTP_ORIGIN=ORIGIN)


def make_user(username: str, *capabilities: Capability, preset: Preset | None = None) -> User:
    user = User.objects.create_user(username, password=PASSWORD)
    if preset is not None:
        apply_preset(user, preset, by=None)
    for capability in capabilities:
        grant(user, capability, by=None)
    return user


def sign_in(client: Client, username: str) -> None:
    answer = client.post(
        LOGIN, {"username": username, "password": PASSWORD}, content_type="application/json"
    )
    assert answer.status_code == 200


def signed_in_as(client: Client, *capabilities: Capability, preset: Preset | None = None) -> User:
    user = make_user("caller", *capabilities, preset=preset)
    sign_in(client, "caller")
    return user


def get(client: Client, path: str) -> Any:
    return client.get(path)


@pytest.mark.parametrize(
    ("capabilities", "signed_in", "want"),
    [
        pytest.param((), False, 401, id="not signed in"),
        pytest.param((Capability.READ_SENSOR,), True, 403, id="without read:users"),
        pytest.param((Capability.WRITE_USERS,), True, 403, id="write:users alone doesn't read"),
        pytest.param((Capability.READ_USERS,), True, 200, id="with read:users"),
    ],
)
def test_listing_users_needs_read_users(
    client: Client, capabilities: tuple[Capability, ...], signed_in: bool, want: int
) -> None:
    make_user("caller", *capabilities)
    if signed_in:
        sign_in(client, "caller")

    assert get(client, USERS).status_code == want


def revoke_read_users(user: User) -> None:
    held = CapabilityGrant.objects.get(
        user=user, capability=Capability.READ_USERS, revoked_at__isnull=True
    )
    revoke(held, by=None)


def deactivate_directly(user: User) -> None:
    user.is_active = False
    user.save(update_fields=["is_active"])


@pytest.mark.parametrize(
    ("change", "want"),
    [
        pytest.param(revoke_read_users, 403, id="read:users revoked"),
        pytest.param(deactivate_directly, 401, id="deactivated"),
    ],
)
def test_a_caller_changed_since_signing_in_is_refused_at_once(
    client: Client, change: Any, want: int
) -> None:
    user = signed_in_as(client, Capability.READ_USERS)
    change(user)  # the access token in the cookie still says read:users

    assert get(client, USERS).status_code == want


def test_the_list_shows_each_user_by_username(client: Client) -> None:
    signed_in_as(client, Capability.READ_USERS)
    make_user("bob", preset=Preset.VIEWER)
    deactivate_directly(make_user("alice", Capability.WRITE_RELAY))

    rows = get(client, USERS).json()

    assert [(r["username"], r["active"], r["capabilities"]) for r in rows] == [
        ("alice", False, ["write:relay"]),
        (
            "bob",
            True,
            [
                "read:sensor",
                "read:relay",
                "read:thermocouple",
                "read:fan_speed",
                "read:events",
                "read:device_status",
            ],
        ),
        ("caller", True, ["read:users"]),
    ]
    assert all(isinstance(r["version"], int) for r in rows)


def post(client: Client, path: str, body: dict[str, Any] | None = None) -> Any:
    return client.post(path, body or {}, content_type="application/json")


def put(client: Client, path: str, body: dict[str, Any]) -> Any:
    return client.put(path, body, content_type="application/json")


# Each endpoint, the capability it needs, and a call that would succeed.
ENDPOINTS = [
    pytest.param(Capability.READ_USERS, lambda c: get(c, "/api/users/catalog"), id="catalog"),
    pytest.param(Capability.READ_USERS, lambda c: get(c, "/api/users/target"), id="one user"),
    pytest.param(
        Capability.READ_USERS, lambda c: get(c, "/api/users/target/history"), id="history"
    ),
    pytest.param(
        Capability.WRITE_USERS,
        lambda c: post(c, USERS, {"username": "newcomer", "password": "plum-tractor-41"}),
        id="create",
    ),
    pytest.param(
        Capability.WRITE_USERS,
        lambda c: put(
            c, "/api/users/target/capabilities", {"capabilities": ["read:sensor"], "version": 0}
        ),
        id="set capabilities",
    ),
    pytest.param(
        Capability.WRITE_USERS,
        lambda c: post(c, "/api/users/target/password", {"password": "plum-tractor-41"}),
        id="reset password",
    ),
    pytest.param(
        Capability.WRITE_USERS, lambda c: post(c, "/api/users/target/deactivate"), id="deactivate"
    ),
    pytest.param(
        Capability.WRITE_USERS, lambda c: post(c, "/api/users/target/reactivate"), id="reactivate"
    ),
]


@pytest.mark.parametrize(("needs", "call"), ENDPOINTS)
def test_each_endpoint_refuses_a_caller_without_its_capability(
    client: Client, needs: Capability, call: Any
) -> None:
    make_user("target")
    others = [c for c in (Capability.READ_USERS, Capability.WRITE_USERS) if c != needs]
    signed_in_as(client, *others)

    assert call(client).status_code == 403


@pytest.mark.parametrize(("needs", "call"), ENDPOINTS)
def test_each_endpoint_answers_a_caller_with_its_capability(
    client: Client, needs: Capability, call: Any
) -> None:
    make_user("target")
    signed_in_as(client, needs)

    assert call(client).status_code in {200, 201, 204}


@pytest.mark.parametrize(("needs", "call"), ENDPOINTS)
def test_each_endpoint_refuses_without_a_session(
    client: Client, needs: Capability, call: Any
) -> None:
    make_user("target")

    assert call(client).status_code == 401


@pytest.mark.parametrize(
    "call",
    [
        pytest.param(lambda c: get(c, "/api/users/nobody"), id="one user"),
        pytest.param(lambda c: get(c, "/api/users/nobody/history"), id="history"),
        pytest.param(
            lambda c: put(c, "/api/users/nobody/capabilities", {"capabilities": [], "version": 0}),
            id="set capabilities",
        ),
        pytest.param(
            lambda c: post(c, "/api/users/nobody/password", {"password": "plum-tractor-41"}),
            id="reset password",
        ),
        pytest.param(lambda c: post(c, "/api/users/nobody/deactivate"), id="deactivate"),
        pytest.param(lambda c: post(c, "/api/users/nobody/reactivate"), id="reactivate"),
    ],
)
def test_an_unknown_user_is_not_found(client: Client, call: Any) -> None:
    signed_in_as(client, preset=Preset.ADMIN)

    assert call(client).status_code == 404


@pytest.mark.parametrize(
    "call",
    [
        pytest.param(
            lambda c: post(c, USERS, {"username": "newcomer", "password": "plum-tractor-41"}),
            id="create",
        ),
        pytest.param(
            lambda c: put(c, "/api/users/target/capabilities", {"capabilities": [], "version": 0}),
            id="set capabilities",
        ),
        pytest.param(
            lambda c: post(c, "/api/users/target/password", {"password": "plum-tractor-41"}),
            id="reset password",
        ),
        pytest.param(lambda c: post(c, "/api/users/target/deactivate"), id="deactivate"),
        pytest.param(lambda c: post(c, "/api/users/target/reactivate"), id="reactivate"),
    ],
)
def test_a_write_from_another_origin_is_refused(client: Client, call: Any) -> None:
    make_user("target")
    signed_in_as(client, preset=Preset.ADMIN)
    foreign = Client(HTTP_ORIGIN="http://evil.example")
    foreign.cookies = client.cookies

    assert call(foreign).status_code == 403


def test_creating_a_user_gives_them_nothing_yet_and_records_who(client: Client) -> None:
    admin = signed_in_as(client, preset=Preset.ADMIN)

    answer = post(client, USERS, {"username": "newcomer", "password": "plum-tractor-41"})

    assert answer.status_code == 201
    assert answer.json() == {
        "username": "newcomer",
        "active": True,
        "capabilities": [],
        "version": 0,
    }
    newcomer = User.objects.get(username="newcomer")
    assert newcomer.created_by == admin
    assert newcomer.check_password("plum-tractor-41")


@pytest.mark.parametrize(
    ("body", "want"),
    [
        pytest.param(
            {"username": "caller", "password": "plum-tractor-41"},
            {"field": "username", "error_code": "username_taken"},
            id="username taken",
        ),
        pytest.param(
            {"username": "Caller", "password": "plum-tractor-41"},
            {"field": "username", "error_code": "username_taken"},
            id="username taken in another case",
        ),
        pytest.param(
            {"username": "new user!", "password": "plum-tractor-41"},
            {"field": "username", "error_code": "invalid_username"},
            id="username with a space and a !",
        ),
        pytest.param(
            {"username": "newcomer", "password": "plum41"},
            {"field": "password", "error_code": "password_too_short"},
            id="password too short",
        ),
        pytest.param(
            {"username": "newcomer", "password": "password123"},
            {"field": "password", "error_code": "password_too_common"},
            id="password too common",
        ),
        pytest.param(
            {"username": "newcomer", "password": "40271938465"},
            {"field": "password", "error_code": "password_entirely_numeric"},
            id="password only numbers",
        ),
        pytest.param(
            {"username": "newcomer", "password": "newcomer1"},
            {"field": "password", "error_code": "password_too_similar"},
            id="password like the username",
        ),
        pytest.param(
            {"username": "", "password": "plum-tractor-41"},
            {"field": "username", "error_code": "required"},
            id="no username",
        ),
        pytest.param(
            {"username": "newcomer"},
            {"field": "password", "error_code": "required"},
            id="no password",
        ),
    ],
)
def test_creating_a_user_says_what_is_wrong(
    client: Client, body: dict[str, str], want: dict[str, str]
) -> None:
    signed_in_as(client, preset=Preset.ADMIN)

    answer = post(client, USERS, body)

    assert (answer.status_code, answer.json()) == (400, want)
    assert not User.objects.filter(username="newcomer").exists()


def test_several_password_problems_are_all_said(client: Client) -> None:
    signed_in_as(client, preset=Preset.ADMIN)

    answer = post(client, USERS, {"username": "newcomer", "password": "1234"})

    assert (answer.status_code, answer.json()) == (
        400,
        [
            {"field": "password", "error_code": "password_too_short"},
            {"field": "password", "error_code": "password_too_common"},
            {"field": "password", "error_code": "password_entirely_numeric"},
        ],
    )


def capabilities_of(client: Client, username: str) -> Any:
    return get(client, f"/api/users/{username}").json()


def save(client: Client, username: str, capabilities: list[str], version: int) -> Any:
    return put(
        client,
        f"/api/users/{username}/capabilities",
        {"capabilities": capabilities, "version": version},
    )


def test_one_user_is_shown_as_in_the_list(client: Client) -> None:
    signed_in_as(client, Capability.READ_USERS)
    make_user("bob", Capability.READ_EVENTS)

    assert capabilities_of(client, "bob") == {
        "username": "bob",
        "active": True,
        "capabilities": ["read:events"],
        "version": 1,
    }


def test_saving_capabilities_grants_and_revokes_to_match(client: Client) -> None:
    signed_in_as(client, preset=Preset.ADMIN)
    make_user("bob", Capability.READ_SENSOR, Capability.WRITE_RELAY)  # version 2

    answer = save(client, "bob", ["read:events", "read:sensor"], 2)

    assert answer.status_code == 200
    body = answer.json()
    assert body["capabilities"] == ["read:sensor", "read:events"]
    assert body["version"] > 2
    assert capabilities_of(client, "bob") == body


def test_a_save_based_on_an_older_version_changes_nothing(client: Client) -> None:
    signed_in_as(client, preset=Preset.ADMIN)
    make_user("bob", Capability.READ_SENSOR, Capability.WRITE_RELAY)  # version 2
    before = capabilities_of(client, "bob")

    answer = save(client, "bob", ["read:events"], 1)

    assert (answer.status_code, answer.json()) == (409, {"error_code": "capabilities_changed"})
    assert capabilities_of(client, "bob") == before


def test_a_save_based_on_the_newer_version_overwrites(client: Client) -> None:
    signed_in_as(client, preset=Preset.ADMIN)
    make_user("bob", Capability.READ_SENSOR)  # version 1
    theirs = save(client, "bob", ["read:relay"], 1).json()

    mine = save(client, "bob", ["read:events"], theirs["version"])

    assert (mine.status_code, mine.json()["capabilities"]) == (200, ["read:events"])


def test_an_unchanged_save_changes_nothing(client: Client) -> None:
    signed_in_as(client, preset=Preset.ADMIN)
    make_user("bob", Capability.READ_SENSOR)  # version 1

    answer = save(client, "bob", ["read:sensor"], 1)

    assert (answer.status_code, answer.json()["version"]) == (200, 1)


def test_a_grant_made_in_the_django_admin_moves_the_version(client: Client) -> None:
    signed_in_as(client, preset=Preset.ADMIN)
    bob = make_user("bob")
    seen = capabilities_of(client, "bob")["version"]
    grant(bob, Capability.READ_SENSOR, by=None)  # what the admin page calls

    answer = save(client, "bob", ["read:events"], seen)

    assert answer.status_code == 409


def test_you_cant_remove_your_own_manage_users(client: Client) -> None:
    signed_in_as(client, preset=Preset.ADMIN)
    me = capabilities_of(client, "caller")
    without_manage = [c for c in me["capabilities"] if c != "write:users"]

    answer = save(client, "caller", without_manage, me["version"])

    assert (answer.status_code, answer.json()) == (
        409,
        {"error_code": "cannot_change_own_management"},
    )
    assert "write:users" in capabilities_of(client, "caller")["capabilities"]


def test_you_can_change_your_other_capabilities(client: Client) -> None:
    signed_in_as(client, preset=Preset.ADMIN)
    me = capabilities_of(client, "caller")

    answer = save(client, "caller", ["read:users", "write:users"], me["version"])

    assert (answer.status_code, answer.json()["capabilities"]) == (
        200,
        ["read:users", "write:users"],
    )


@pytest.mark.parametrize(
    ("body", "want"),
    [
        pytest.param(
            {"capabilities": ["read:sensor", "fly:drone"], "version": 0},
            {"field": "capabilities", "error_code": "unknown_capability"},
            id="a capability not in the catalog",
        ),
        pytest.param(
            {"capabilities": "read:sensor", "version": 0},
            {"field": "capabilities", "error_code": "invalid_capabilities"},
            id="capabilities not a list",
        ),
        pytest.param(
            {"version": 0},
            {"field": "capabilities", "error_code": "required"},
            id="no capabilities",
        ),
        pytest.param(
            {"capabilities": []},
            {"field": "version", "error_code": "required"},
            id="no version",
        ),
        pytest.param(
            {"capabilities": [], "version": "0"},
            {"field": "version", "error_code": "invalid_version"},
            id="version not a number",
        ),
        pytest.param(
            {"capabilities": [], "version": True},
            {"field": "version", "error_code": "invalid_version"},
            id="version a boolean",
        ),
    ],
)
def test_saving_capabilities_says_what_is_wrong(
    client: Client, body: dict[str, Any], want: dict[str, str]
) -> None:
    signed_in_as(client, preset=Preset.ADMIN)
    make_user("bob")

    answer = put(client, "/api/users/bob/capabilities", body)

    assert (answer.status_code, answer.json()) == (400, want)


def test_the_catalog_names_and_groups_every_capability_and_preset(client: Client) -> None:
    signed_in_as(client, Capability.READ_USERS)

    catalog = get(client, "/api/users/catalog").json()

    assert [(c["capability"], c["group"]) for c in catalog["capabilities"]] == [
        ("read:sensor", "see"),
        ("read:relay", "see"),
        ("read:thermocouple", "see"),
        ("read:fan_speed", "see"),
        ("read:events", "see"),
        ("read:device_status", "see"),
        ("write:relay", "control"),
        ("write:fan_speed", "control"),
        ("write:thresholds", "control"),
        ("write:reset", "control"),
        ("read:users", "users"),
        ("write:users", "users"),
    ]
    assert catalog["capabilities"][0]["label"] == "See sensor readings"
    assert catalog["capabilities"][-1]["label"] == "Manage users and their capabilities"
    presets = {p["preset"]: p for p in catalog["presets"]}
    assert [p["preset"] for p in catalog["presets"]] == ["viewer", "operator", "admin"]
    assert (len(presets["viewer"]["capabilities"]), presets["viewer"]["label"]) == (6, "Viewer")
    assert len(presets["operator"]["capabilities"]) == 10
    assert len(presets["admin"]["capabilities"]) == 12


def test_the_name_catalog_is_reserved(client: Client) -> None:
    signed_in_as(client, preset=Preset.ADMIN)

    answer = post(client, USERS, {"username": "catalog", "password": "plum-tractor-41"})

    assert (answer.status_code, answer.json()) == (
        400,
        {"field": "username", "error_code": "username_taken"},
    )


REFRESH = "/api/auth/refresh"


def signed_in_target(username: str = "bob") -> Client:
    """bob, signed in on his own browser."""
    make_user(username, Capability.READ_SENSOR)
    theirs = Client(HTTP_ORIGIN=ORIGIN)
    sign_in(theirs, username)
    return theirs


def test_resetting_a_password_sets_it_and_ends_their_sessions(client: Client) -> None:
    signed_in_as(client, preset=Preset.ADMIN)
    bob = signed_in_target()

    answer = post(client, "/api/users/bob/password", {"password": "plum-tractor-41"})

    assert answer.status_code == 204
    assert bob.post(REFRESH).status_code == 401
    assert User.objects.get(username="bob").check_password("plum-tractor-41")


@pytest.mark.parametrize(
    ("body", "want"),
    [
        pytest.param(
            {"password": "plum41"},
            {"field": "password", "error_code": "password_too_short"},
            id="too short",
        ),
        pytest.param(
            {"password": "password123"},
            {"field": "password", "error_code": "password_too_common"},
            id="too common",
        ),
        pytest.param({}, {"field": "password", "error_code": "required"}, id="no password"),
    ],
)
def test_resetting_a_password_says_what_is_wrong(
    client: Client, body: dict[str, str], want: dict[str, str]
) -> None:
    signed_in_as(client, preset=Preset.ADMIN)
    bob = signed_in_target()

    answer = post(client, "/api/users/bob/password", body)

    assert (answer.status_code, answer.json()) == (400, want)
    assert bob.post(REFRESH).status_code == 200


def test_deactivating_signs_them_out_and_reactivating_doesnt_bring_the_session_back(
    client: Client,
) -> None:
    signed_in_as(client, preset=Preset.ADMIN)
    bob = signed_in_target()

    off = post(client, "/api/users/bob/deactivate")
    on = post(client, "/api/users/bob/reactivate")

    assert (off.status_code, off.json()["active"]) == (200, False)
    assert (on.status_code, on.json()["active"]) == (200, True)
    assert bob.post(REFRESH).status_code == 401
    sign_in(bob, "bob")  # a new sign-in works again


def test_a_deactivated_user_cant_sign_in(client: Client) -> None:
    signed_in_as(client, preset=Preset.ADMIN)
    make_user("bob")

    post(client, "/api/users/bob/deactivate")

    answer = client.post(
        LOGIN, {"username": "bob", "password": PASSWORD}, content_type="application/json"
    )
    assert answer.status_code == 401


def test_you_cant_deactivate_yourself(client: Client) -> None:
    signed_in_as(client, preset=Preset.ADMIN)

    answer = post(client, "/api/users/caller/deactivate")

    assert (answer.status_code, answer.json()) == (409, {"error_code": "cannot_deactivate_self"})
    assert User.objects.get(username="caller").is_active


def history(client: Client, username: str, query: str = "") -> Any:
    return get(client, f"/api/users/{username}/history{query}").json()


def test_every_change_is_in_the_history_with_who_newest_first(client: Client) -> None:
    signed_in_as(client, preset=Preset.ADMIN)
    post(client, USERS, {"username": "bob", "password": "plum-tractor-41"})
    save(client, "bob", ["read:sensor", "write:relay"], 0)
    save(client, "bob", ["read:sensor"], 2)
    post(client, "/api/users/bob/password", {"password": "plum-tractor-42"})
    post(client, "/api/users/bob/deactivate")
    post(client, "/api/users/bob/reactivate")

    entries = history(client, "bob")

    # entries of one moment (one save) come in catalog order
    assert [(e["kind"], e["by"], e["capability"]) for e in entries] == [
        ("reactivated", "caller", None),
        ("deactivated", "caller", None),
        ("password_reset", "caller", None),
        ("revoked", "caller", "write:relay"),
        ("granted", "caller", "read:sensor"),
        ("granted", "caller", "write:relay"),
        ("created", "caller", None),
    ]


def test_the_changes_of_one_save_share_one_moment(client: Client) -> None:
    signed_in_as(client, preset=Preset.ADMIN)
    make_user("bob", Capability.READ_SENSOR)  # version 1
    save(client, "bob", ["read:relay", "read:events"], 1)  # one revoke, two grants

    entries = history(client, "bob")[:3]

    assert {e["kind"] for e in entries} == {"granted", "revoked"}
    assert len({e["at"] for e in entries}) == 1


def test_a_change_with_no_one_behind_it_says_so(client: Client) -> None:
    signed_in_as(client, Capability.READ_USERS)
    make_user("bob", Capability.READ_SENSOR)  # as the seed does: by no one

    assert [(e["kind"], e["by"]) for e in history(client, "bob")] == [
        ("granted", None),
        ("created", None),
    ]


def test_older_history_comes_a_page_at_a_time_without_splitting_a_save(client: Client) -> None:
    signed_in_as(client, preset=Preset.ADMIN)
    make_user("bob")
    save(client, "bob", ["read:sensor", "read:relay", "read:events"], 0)  # one moment, 3 entries
    post(client, "/api/users/bob/deactivate")

    first = history(client, "bob", "?limit=2")
    older = history(client, "bob", f"?limit=2&before={first[-1]['at']}")

    assert [e["kind"] for e in first] == ["deactivated", "granted", "granted", "granted"]
    assert [e["kind"] for e in older] == ["created"]


@pytest.mark.parametrize(
    ("query", "want"),
    [
        pytest.param("?limit=0", {"field": "limit", "error_code": "invalid_limit"}, id="limit 0"),
        pytest.param("?limit=51", {"field": "limit", "error_code": "invalid_limit"}, id="limit 51"),
        pytest.param("?limit=x", {"field": "limit", "error_code": "invalid_limit"}, id="limit x"),
        pytest.param(
            "?before=yesterday",
            {"field": "before", "error_code": "invalid_timestamp"},
            id="before not a time",
        ),
    ],
)
def test_history_paging_says_what_is_wrong(
    client: Client, query: str, want: dict[str, str]
) -> None:
    signed_in_as(client, Capability.READ_USERS)
    make_user("bob")

    answer = get(client, f"/api/users/bob/history{query}")

    assert (answer.status_code, answer.json()) == (400, want)
