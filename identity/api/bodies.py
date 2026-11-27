"""Reading a request's JSON body: a small object, never trusted until checked."""

import json
from typing import Any

from rest_framework.request import Request

from api.constants import CODE_REQUIRED, MAX_BODY_BYTES
from api.errors import Invalid, invalid_json


def json_object(request: Request) -> dict[str, Any]:
    """The body as a JSON object; anything else, or a body too large, is invalid_json."""
    body = request.body
    if is_too_large(body):
        raise invalid_json()
    try:
        data = json.loads(body)
    except ValueError:
        raise invalid_json() from None
    if not isinstance(data, dict):
        raise invalid_json()
    return data


def text_fields(request: Request, names: tuple[str, ...]) -> dict[str, str]:
    """The named fields of a JSON body, each a non-empty string; an empty or
    missing one is reported as required, in the order names lists them."""
    data = json_object(request)
    missing = [n for n in names if not is_filled(data.get(n))]
    if missing:
        raise Invalid([{"field": n, "error_code": CODE_REQUIRED} for n in missing])
    return {n: str(data[n]) for n in names}


def is_filled(value: object) -> bool:
    """Whether a field holds a non-empty string."""
    return isinstance(value, str) and value != ""


def is_too_large(body: bytes) -> bool:
    """Whether a body is larger than any this API reads."""
    return len(body) > MAX_BODY_BYTES
