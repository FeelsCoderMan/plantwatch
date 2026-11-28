"""Reading a request's body: JSON only, and small (credentials and capability
lists are tiny, as in Go). Anything else is invalid_json (api/errors.py)."""

import io
from collections.abc import Mapping
from typing import IO, Any

from rest_framework.exceptions import ParseError
from rest_framework.parsers import JSONParser

from api.constants import ANY_MEDIA_TYPE, MAX_BODY_BYTES


class SmallJSONParser(JSONParser):
    """DRF's JSON parser, refusing a body larger than any this API reads, and
    reading every body as JSON whatever its Content-Type says (as the API
    always has: no 415)."""

    media_type = ANY_MEDIA_TYPE

    def parse(
        self,
        stream: IO[Any],
        media_type: str | None = None,
        parser_context: Mapping[str, Any] | None = None,
    ) -> Any:
        body = stream.read(MAX_BODY_BYTES + 1)
        if _is_too_large(body):
            raise ParseError
        return super().parse(io.BytesIO(body), media_type, parser_context)


def _is_too_large(body: bytes) -> bool:
    """Whether a body is larger than any this API reads."""
    return len(body) > MAX_BODY_BYTES
