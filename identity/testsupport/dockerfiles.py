"""Reads images from the Dockerfile, so a version is written only there (ADR 0013).
backend/internal/testutil/dockerfile.go reads the backend's the same way; a fix
to one belongs in both."""

from pathlib import Path

from testsupport.constants import FROM_LINE


def stage_image(dockerfile: Path, stage: str) -> str:
    """The image the named stage is built from."""
    for line in dockerfile.read_text().splitlines():
        match = FROM_LINE.match(line)
        if match and is_stage(match.group(2), stage):
            return match.group(1)
    raise ValueError(f"{dockerfile}: no stage named {stage}")


def image_version(image: str) -> str:
    """An image tag's version, without a variant: python:3.13-slim → 3.13."""
    _, _, tag = image.partition(":")
    version, _, _ = tag.partition("-")
    return version


def is_stage(name: str, stage: str) -> bool:
    """Whether a FROM line's stage name is stage (Docker ignores letter case)."""
    return name.lower() == stage.lower()
