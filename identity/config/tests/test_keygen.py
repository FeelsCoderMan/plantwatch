"""The keypair generator run by identity-keys on every stack start: it makes
a pair only when there is none, so a restart never changes the key (which
would end every session)."""

import stat
from pathlib import Path

from config.keygen import ensure_keypair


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
