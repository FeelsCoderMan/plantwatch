"""Makes the RSA keypair that signs and checks sign-in tokens, once.

Run by the one-shot identity-keys service on every stack start, before Django
exists (python -m config.keygen): the private key goes to a volume only the
identity service mounts, the public key to one only the Go backend mounts
(ADR 0011); identity derives its own verifying key from the private one. An
existing private key is never replaced (that would end every session); a lost
public key is rebuilt from it. Key rotation is out of scope (README).
"""

import os
import sys
from pathlib import Path

from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric import rsa

from config.constants import (
    APP_USER_VARIABLES,
    KEY_BITS,
    KEY_PATH_VARIABLES,
    PRIVATE_KEY_MODE,
    PUBLIC_EXPONENT,
    PUBLIC_KEY_MODE,
)


def ensure_keypair(private: Path, public: Path) -> None:
    """Writes the keypair if there is none, and the public key if it is missing."""
    if not private.is_file():
        _write(private, new_private_key_pem(), PRIVATE_KEY_MODE)
    if not public.is_file():
        _write(public, public_key_pem(private.read_bytes()), PUBLIC_KEY_MODE)


def new_private_key_pem() -> bytes:
    """A fresh RSA private key, PEM-encoded."""
    key = rsa.generate_private_key(public_exponent=PUBLIC_EXPONENT, key_size=KEY_BITS)
    return key.private_bytes(
        serialization.Encoding.PEM,
        serialization.PrivateFormat.PKCS8,
        serialization.NoEncryption(),
    )


def public_key_pem(private_pem: bytes) -> bytes:
    """The public half of a PEM private key, PEM-encoded."""
    key = serialization.load_pem_private_key(private_pem, password=None)
    return key.public_key().public_bytes(
        serialization.Encoding.PEM, serialization.PublicFormat.SubjectPublicKeyInfo
    )


def _write(path: Path, data: bytes, mode: int) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(data)
    path.chmod(mode)


def key_paths() -> tuple[Path, Path]:
    """Where the private and public keys go; both are required."""
    private, public = (os.environ.get(name, "") for name in KEY_PATH_VARIABLES)
    if not (private and public):
        sys.exit(f"{' and '.join(KEY_PATH_VARIABLES)} are required")
    return Path(private), Path(public)


def app_user() -> tuple[int, int]:
    """The image's app user and group ids, set by the Dockerfile; both required."""
    uid, gid = (os.environ.get(name, "") for name in APP_USER_VARIABLES)
    if not are_whole_numbers(uid, gid):
        names = " and ".join(APP_USER_VARIABLES)
        sys.exit(f"{names} must be whole numbers, set by identity/Dockerfile")
    return int(uid), int(gid)


def are_whole_numbers(*values: str) -> bool:
    """Whether every value is a whole number."""
    return all(value.isdigit() for value in values)


def is_root() -> bool:
    """Whether this runs as root (the one-shot identity-keys container does)."""
    return os.geteuid() == 0


def main() -> None:
    private, public = key_paths()
    ensure_keypair(private, public)
    if is_root():  # volumes start root-owned: hand the private key to the app user
        os.chown(private, *app_user())


if __name__ == "__main__":
    main()
