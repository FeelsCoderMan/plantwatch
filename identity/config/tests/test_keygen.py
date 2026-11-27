"""The keypair generator run by identity-keys on every stack start: it makes
a pair only when there is none, so a restart never changes the key (which
would end every session)."""

import stat
from pathlib import Path

import pytest

from config.keygen import app_user, ensure_keypair


def paths(tmp_path: Path) -> tuple[Path, Path]:
    return tmp_path / "private" / "private.pem", tmp_path / "public" / "public.pem"


def test_a_first_start_makes_a_pair_with_a_private_key_only_its_owner_reads(tmp_path: Path) -> None:
    private, public = paths(tmp_path)

    ensure_keypair(private, public)

    assert private.read_text().startswith("-----BEGIN PRIVATE KEY-----")
    assert public.read_text().startswith("-----BEGIN PUBLIC KEY-----")
    assert stat.S_IMODE(private.stat().st_mode) == 0o600


def test_a_restart_keeps_both_keys(tmp_path: Path) -> None:
    private, public = paths(tmp_path)
    ensure_keypair(private, public)
    before = (private.read_text(), public.read_text())

    ensure_keypair(private, public)

    assert (private.read_text(), public.read_text()) == before


def test_a_lost_public_key_is_rebuilt_from_the_private_one(tmp_path: Path) -> None:
    private, public = paths(tmp_path)
    ensure_keypair(private, public)
    before = (private.read_text(), public.read_text())
    public.unlink()

    ensure_keypair(private, public)

    assert (private.read_text(), public.read_text()) == before


@pytest.mark.parametrize(
    ("uid", "gid", "want"),
    [
        pytest.param("10001", "10001", (10001, 10001), id="both set by the image"),
        pytest.param("2000", "3000", (2000, 3000), id="user and group differ"),
    ],
)
def test_the_app_user_comes_from_the_image(
    monkeypatch: pytest.MonkeyPatch, uid: str, gid: str, want: tuple[int, int]
) -> None:
    monkeypatch.setenv("APP_UID", uid)
    monkeypatch.setenv("APP_GID", gid)

    assert app_user() == want


@pytest.mark.parametrize(
    ("uid", "gid"),
    [
        pytest.param(None, "10001", id="no user id"),
        pytest.param("10001", None, id="no group id"),
        pytest.param("app", "10001", id="a user id that isn't a number"),
        pytest.param("10001", "", id="an empty group id"),
    ],
)
def test_without_a_usable_app_user_keygen_stops(
    monkeypatch: pytest.MonkeyPatch, uid: str | None, gid: str | None
) -> None:
    for name, value in (("APP_UID", uid), ("APP_GID", gid)):
        if value is None:
            monkeypatch.delenv(name, raising=False)
        else:
            monkeypatch.setenv(name, value)

    with pytest.raises(SystemExit):
        app_user()
