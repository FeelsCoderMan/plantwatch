"""Turns every API failure into rule 8's shape: the status alone, or error
codes when the status is ambiguous; never DRF's {"detail": "…"} prose. An
unexpected failure's cause rides on the answer to the one request log record
(config.middleware), never logged here as well."""

from typing import Any

from django.http import Http404, HttpRequest, HttpResponse
from rest_framework import exceptions, status
from rest_framework.response import Response

from api.constants import CAUSE_ATTRIBUTE, CODE_INVALID_JSON

Problem = dict[str, str]


class Invalid(exceptions.APIException):
    """A 400 carrying one problem (an object) or several (an array)."""

    status_code = status.HTTP_400_BAD_REQUEST

    def __init__(self, problems: list[Problem]) -> None:
        super().__init__()
        self.problems = problems


class Unauthorized(exceptions.APIException):
    """A bare 401: no valid session."""

    status_code = status.HTTP_401_UNAUTHORIZED


class Forbidden(exceptions.APIException):
    """A bare 403: signed in, without the capability this needs."""

    status_code = status.HTTP_403_FORBIDDEN


class Conflict(exceptions.APIException):
    """A 409 carrying the one code that says what clashed."""

    status_code = status.HTTP_409_CONFLICT

    def __init__(self, code: str) -> None:
        super().__init__()
        self.problems: list[Problem] = [{"error_code": code}]


def field_problem(field: str, code: str) -> Invalid:
    """A 400 about one input: its field and what's wrong with it."""
    return Invalid([{"field": field, "error_code": code}])


def invalid_json() -> Invalid:
    """The body isn't the JSON object expected."""
    return Invalid([{"error_code": CODE_INVALID_JSON}])


def handle(exc: Exception, context: dict[str, Any]) -> Response:
    """The one place a failure becomes a response."""
    if isinstance(exc, exceptions.ParseError):
        exc = invalid_json()
    if isinstance(exc, Http404):
        exc = exceptions.NotFound()
    if isinstance(exc, Invalid | Conflict):
        return Response(_one_or_many(exc.problems), status=exc.status_code)
    if isinstance(exc, exceptions.APIException):
        return Response(status=exc.status_code)
    response = Response(status=status.HTTP_500_INTERNAL_SERVER_ERROR)
    attach_cause(response, exc)
    return response


def _one_or_many(problems: list[Problem]) -> Problem | list[Problem]:
    """One problem as an object, several as an array (rule 8)."""
    return problems[0] if len(problems) == 1 else problems


def attach_cause(carrier: HttpResponse | HttpRequest, cause: BaseException) -> None:
    """Hands an unexpected failure's cause to the request log record, on the
    answer (from the API) or the request (from Django, for any other view)."""
    setattr(carrier, CAUSE_ATTRIBUTE, cause)


def cause_of(carrier: HttpResponse | HttpRequest) -> BaseException | None:
    """The failure attached to carrier, if any."""
    cause = getattr(carrier, CAUSE_ATTRIBUTE, None)
    return cause if isinstance(cause, BaseException) else None
