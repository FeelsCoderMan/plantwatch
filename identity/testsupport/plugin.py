"""A pytest plugin (loaded with -p before Django starts) that gives the tests
a real Postgres and a throwaway RSA keypair through the same environment
variables the service reads in production."""

import atexit
import os
import tempfile
from pathlib import Path

from testcontainers.postgres import PostgresContainer

from config.keygen import ensure_keypair
from testsupport.constants import (
    IDENTITY_DOCKERFILE,
    KEYS_DIR_PREFIX,
    POSTGRES_PORT,
    POSTGRES_STAGE,
    PRIVATE_KEY_FILE,
    PUBLIC_KEY_FILE,
    TEST_ENV,
)
from testsupport.dockerfiles import stage_image

_keys = Path(tempfile.mkdtemp(prefix=KEYS_DIR_PREFIX))
_private, _public = _keys / PRIVATE_KEY_FILE, _keys / PUBLIC_KEY_FILE
ensure_keypair(_private, _public)

_postgres = PostgresContainer(stage_image(IDENTITY_DOCKERFILE, POSTGRES_STAGE))
_postgres.start()
atexit.register(_postgres.stop)

os.environ.update(TEST_ENV)
os.environ.update(
    {
        "IDENTITY_PRIVATE_KEY_PATH": str(_private),
        "IDENTITY_PUBLIC_KEY_PATH": str(_public),
        "IDENTITY_POSTGRES_HOST": _postgres.get_container_host_ip(),
        "IDENTITY_POSTGRES_PORT": str(_postgres.get_exposed_port(POSTGRES_PORT)),
        "IDENTITY_POSTGRES_USER": _postgres.username,
        "IDENTITY_POSTGRES_PASSWORD": _postgres.password,
        "IDENTITY_POSTGRES_DB": _postgres.dbname,
    }
)
