"""Turns every API failure into rule 8's shape: the status alone, or error
codes when the status is ambiguous; never DRF's {"detail": "…"} prose. Each
refusal of the domain rules is answered by one table, so no view catches
one. An unexpected failure's cause rides on the answer to the one request
log record (config.middleware), never logged here as well."""

from typing import Any

from django.http import Http404, HttpRequest, HttpResponse
from rest_framework import exceptions, status
from rest_framework.response import Response

from access import exceptions as refusals
from api.constants import CAUSE_ATTRIBUTE, PASSWORD_CODES, ErrorCode

Problem = dict[str, str]

# Each refusal of the domain rules the API answers: its status, its code, and
# the input it is about (None: the request as a whole). Here, not in
# constants.py: it is keyed by the rules' exceptions. PasswordRejected is
# answered apart: one problem per rule it breaks.
REFUSALS: dict[type[Exception], tuple[int, ErrorCode, str | None]] = {
    refusals.UsernameTaken: (status.HTTP_400_BAD_REQUEST, ErrorCode.USERNAME_TAKEN, "username"),
    refusals.InvalidUsername: (status.HTTP_400_BAD_REQUEST, ErrorCode.INVALID_USERNAME, "username"),
    refusals.CapabilitiesChanged: (status.HTTP_409_CONFLICT, ErrorCode.CAPABILITIES_CHANGED, None),
    refusals.CannotChangeOwnManagement: (
        status.HTTP_409_CONFLICT,
        ErrorCode.CANNOT_CHANGE_OWN_MANAGEMENT,
        None,
    ),
    refusals.CannotDeactivateSelf: (
        status.HTTP_409_CONFLICT,
        ErrorCode.CANNOT_DEACTIVATE_SELF,
        None,
    ),
    refusals.LastUserManager: (status.HTTP_409_CONFLICT, ErrorCode.LAST_USER_MANAGER, None),
}


class Invalid(exceptions.APIException):
    """A 400 carrying one problem (an object) or several (an array)."""

    status_code = status.HTTP_400_BAD_REQUEST

    def __init__(self, problems: list[Problem]) -> None:
        super().__init__()
        self.problems = problems


class Unauthorized(exceptions.APIException):
    """A bare 401: no valid session."""

    status_code = status.HTTP_401_UNAUTHORIZED


def invalid_json() -> Invalid:
    """The body isn't the JSON object expected."""
    return Invalid([{"error_code": ErrorCode.INVALID_JSON}])


def handle(exc: Exception, context: dict[str, Any]) -> Response:
    """The one place a failure becomes a response."""
    if isinstance(exc, exceptions.ParseError):
        exc = invalid_json()
    if isinstance(exc, Http404):
        exc = exceptions.NotFound()
    if isinstance(exc, refusals.PasswordRejected):
        exc = Invalid(_password_problems(exc))
    refusal = _refusal_for(exc)
    if refusal is not None:
        return _refusal(refusal)
    if isinstance(exc, Invalid):
        return Response(_one_or_many(exc.problems), status=exc.status_code)
    if isinstance(exc, exceptions.APIException):
        return Response(status=exc.status_code)
    response = Response(status=status.HTTP_500_INTERNAL_SERVER_ERROR)
    attach_cause(response, exc)
    return response


def _password_problems(rejected: refusals.PasswordRejected) -> list[Problem]:
    """Every password rule broken, each as its code (one Django adds later
    is sent as password_rejected: ours are contract)."""
    return [{"field": "password", "error_code": _password_code(rule)} for rule in rejected.rules]


def attach_cause(carrier: HttpResponse | HttpRequest, cause: BaseException) -> None:
    """Hands an unexpected failure's cause to the request log record, on the
    answer (from the API) or the request (from Django, for any other view)."""
    setattr(carrier, CAUSE_ATTRIBUTE, cause)


def cause_of(carrier: HttpResponse | HttpRequest) -> BaseException | None:
    """The failure attached to carrier, if any."""
    cause = getattr(carrier, CAUSE_ATTRIBUTE, None)
    return cause if isinstance(cause, BaseException) else None


def _refusal_for(exc: Exception) -> tuple[int, ErrorCode, str | None] | None:
    """The table's row for exc, or for the nearest refusal it is a kind of."""
    return next((REFUSALS[c] for c in type(exc).__mro__ if c in REFUSALS), None)


def _refusal(refusal: tuple[int, ErrorCode, str | None]) -> Response:
    """A domain refusal as its status and its one problem."""
    status_code, code, field = refusal
    problem: Problem = {"error_code": code}
    if field is not None:
        problem = {"field": field, **problem}
    return Response(problem, status=status_code)


def _password_code(rule: str) -> str:
    """Our code for a broken password rule."""
    return rule if rule in PASSWORD_CODES else ErrorCode.PASSWORD_REJECTED


def _one_or_many(problems: list[Problem]) -> Problem | list[Problem]:
    """One problem as an object, several as an array (rule 8)."""
    return problems[0] if len(problems) == 1 else problems
