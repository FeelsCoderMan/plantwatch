"""Images and versions come from the Dockerfile, written once (ADR 0013): the
tests start the database image identity-postgres runs, and the toolchain's
Python (.python-version, requires-python) must match the image's."""

import tomllib
from pathlib import Path

import pytest
from packaging.specifiers import SpecifierSet

from testsupport.constants import IDENTITY_DOCKERFILE, IDENTITY_ROOT, PYTHON_STAGE
from testsupport.dockerfiles import image_version, stage_image

MULTI_STAGE = """# syntax=docker/dockerfile:1
# FROM inside a comment is not a stage
FROM python:3.13-slim AS base
FROM base AS identity
from --platform=linux/amd64 postgres:18-alpine as Postgres
"""


@pytest.mark.parametrize(
    ("stage", "want"),
    [
        pytest.param("base", "python:3.13-slim", id="a stage from an image"),
        pytest.param("identity", "base", id="a stage from another stage"),
        pytest.param("postgres", "postgres:18-alpine", id="any letter case, with a flag"),
    ],
)
def test_a_stage_names_its_image(tmp_path: Path, stage: str, want: str) -> None:
    path = tmp_path / "Dockerfile"
    path.write_text(MULTI_STAGE)

    assert stage_image(path, stage) == want


@pytest.mark.parametrize(
    "stage",
    [
        pytest.param("grafana", id="a stage the Dockerfile lacks"),
        pytest.param("stage", id="a name only inside a comment"),
    ],
)
def test_a_stage_the_dockerfile_lacks_is_refused(tmp_path: Path, stage: str) -> None:
    path = tmp_path / "Dockerfile"
    path.write_text(MULTI_STAGE)

    with pytest.raises(ValueError, match=f"no stage named {stage}"):
        stage_image(path, stage)


@pytest.mark.parametrize(
    ("image", "want"),
    [
        pytest.param("python:3.13-slim", "3.13", id="a variant after the version"),
        pytest.param("postgres:18", "18", id="a bare version"),
    ],
)
def test_an_image_version_is_its_tag_before_any_variant(image: str, want: str) -> None:
    assert image_version(image) == want


def test_the_toolchain_python_is_the_images() -> None:
    image_python = image_version(stage_image(IDENTITY_DOCKERFILE, PYTHON_STAGE))
    pinned = (IDENTITY_ROOT / ".python-version").read_text().strip()
    project = tomllib.loads((IDENTITY_ROOT / "pyproject.toml").read_text())["project"]
    required = project["requires-python"]

    assert pinned == image_python
    assert image_python in SpecifierSet(required)
