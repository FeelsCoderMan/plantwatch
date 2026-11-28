"""What the API reads and what it answers. Input fields are strict: each
accepts exactly one JSON type (a number is never text, "0" never a number,
a time always has its zone) and says which of our error codes each of its
refusals is. read() checks a body or a query against a serializer and
reports every problem at once, in field order (rule 8)."""

from datetime import UTC, datetime
from typing import Any, ClassVar

from rest_framework import serializers
from rest_framework.request import Request

from access.constants import GROUPS, PRESET_CAPABILITIES, Capability, Preset
from access.grants import active_capabilities
from access.models import User
from access.sessions import Session
from api.constants import HISTORY_PAGE, HISTORY_TIMESTAMP_FORMAT, TIMESTAMP_FORMAT, ErrorCode
from api.errors import Invalid, Problem, invalid_json

# What a refusal every field shares becomes: missing, null or empty is required.
SHARED_CODES: dict[str, ErrorCode] = {
    "required": ErrorCode.REQUIRED,
    "null": ErrorCode.REQUIRED,
    "blank": ErrorCode.REQUIRED,
}

# A serializer's own refusal (the body isn't an object), under this key.
NON_FIELD = "non_field_errors"


class UntranslatedCode(Exception):
    """A field refused input with a DRF code no table translates: a bug, never
    a made-up code sent to the client."""


class StrictField(serializers.Field):  # type: ignore[type-arg]
    """An input field accepting one JSON type; its refusal of anything else
    is the `invalid` code it is given."""

    default_error_messages: ClassVar[dict[str, Any]] = {"invalid": "invalid", "blank": "blank"}

    def __init__(self, *, invalid: ErrorCode = ErrorCode.REQUIRED, **kwargs: Any) -> None:
        super().__init__(**kwargs)
        self.invalid_code = invalid

    def codes(self) -> dict[str, ErrorCode]:
        """Each DRF code this field can refuse with, as ours."""
        return {**SHARED_CODES, "invalid": self.invalid_code}

    def to_representation(self, value: Any) -> Any:
        return value


class Text(StrictField):
    """A non-empty string, as sent (never trimmed: it may be a password)."""

    def to_internal_value(self, data: Any) -> str:
        if not isinstance(data, str):
            self.fail("invalid")
        if data == "":
            self.fail("blank")
        return data


class Names(StrictField):
    """A list of strings."""

    def to_internal_value(self, data: Any) -> list[str]:
        if not is_list_of_text(data):
            self.fail("invalid")
        return list(data)


class WholeNumber(StrictField):
    """A whole number, 0 or more (a JSON true isn't one, nor "0")."""

    def to_internal_value(self, data: Any) -> int:
        if not is_whole_number(data):
            self.fail("invalid")
        return int(data)


class PageSize(StrictField):
    """A query's page size: digits only, from 1 to HISTORY_PAGE."""

    def to_internal_value(self, data: Any) -> int:
        size = int(data) if isinstance(data, str) and data.isdigit() else 0
        if not 1 <= size <= HISTORY_PAGE:
            self.fail("invalid")
        return size


class Moment(StrictField):
    """A moment with its zone (RFC 3339), as a query sends it."""

    def to_internal_value(self, data: Any) -> datetime:
        moment = parse_moment(data) if isinstance(data, str) else None
        if moment is None:
            self.fail("invalid")
        return moment


class Input(serializers.Serializer):  # type: ignore[type-arg]
    """What a request sends: its fields are strict fields only, each refusal
    one of our codes (a guard test checks every input serializer)."""


class Credentials(Input):
    """A sign-in: username, then password (the order problems are reported in)."""

    username = Text()
    password = Text()


class NewUser(Credentials):
    """Step 1 of Add user: the same two fields as a sign-in."""


class NewPassword(Input):
    """A password reset."""

    password = Text()


class CapabilitiesSave(Input):
    """What a user should hold, and the version the editor began from."""

    capabilities = Names(invalid=ErrorCode.INVALID_CAPABILITIES)
    version = WholeNumber(invalid=ErrorCode.INVALID_VERSION)

    def validate_capabilities(self, names: list[str]) -> set[Capability]:
        if not all(n in Capability.values for n in names):
            raise serializers.ValidationError(code=ErrorCode.UNKNOWN_CAPABILITY)
        return {Capability(n) for n in names}


class HistoryPage(Input):
    """Which page of a user's history: entries before a moment (none: the
    newest), and how many."""

    limit = PageSize(invalid=ErrorCode.INVALID_LIMIT, required=False, default=HISTORY_PAGE)
    before = Moment(invalid=ErrorCode.INVALID_TIMESTAMP, required=False)


class UserAnswer(serializers.Serializer):  # type: ignore[type-arg]
    """A user as the Admin panel shows it."""

    username = serializers.CharField(source="get_username")
    active = serializers.BooleanField(source="is_active")
    capabilities = serializers.SerializerMethodField()
    version = serializers.IntegerField()

    def get_capabilities(self, user: User) -> list[str]:
        return active_capabilities(user)


class EntryAnswer(serializers.Serializer):  # type: ignore[type-arg]
    """One line of a user's history: to the microsecond, so a page's cursor is exact."""

    at = serializers.DateTimeField(format=HISTORY_TIMESTAMP_FORMAT, default_timezone=UTC)
    kind = serializers.CharField()
    by = serializers.CharField(allow_null=True)
    capability = serializers.CharField(allow_null=True)


class SessionAnswer(serializers.Serializer):  # type: ignore[type-arg]
    """A session as the API shows it (the same shape the Go backend used)."""

    username = serializers.CharField()
    perms = serializers.ListField(child=serializers.CharField())
    expires_at = serializers.DateTimeField(format=TIMESTAMP_FORMAT, default_timezone=UTC)


def read(serializer_class: type[Input], request: Request, *, query: bool = False) -> dict[str, Any]:
    """The body (or, with query, the query string) checked against
    serializer_class: its values, or Invalid naming every problem."""
    data = request.query_params if query else _body(request)
    checked = serializer_class(data=data)
    if not checked.is_valid():
        raise Invalid(problems_of(checked))
    return dict(checked.validated_data)


def problems_of(checked: serializers.Serializer) -> list[Problem]:  # type: ignore[type-arg]
    """Every problem a serializer found, as ours, in field order."""
    problems: list[Problem] = []
    for name, details in checked.errors.items():
        if name == NON_FIELD:
            return [{"error_code": ErrorCode.INVALID_JSON}]
        code = _translate(checked.fields[name], str(details[0].code))
        problems.append({"field": name, "error_code": code})
    return problems


def catalog() -> dict[str, Any]:
    """Every capability (plain label, group) and preset, in catalog order."""
    return {
        "capabilities": [
            {"capability": c.value, "label": c.label, "group": GROUPS[c].value} for c in Capability
        ],
        "presets": [
            {
                "preset": p.value,
                "label": p.label,
                "capabilities": [c.value for c in PRESET_CAPABILITIES[p]],
            }
            for p in Preset
        ],
    }


def session_answer(session: Session) -> dict[str, Any]:
    """A session as the API shows it."""
    return dict(SessionAnswer(session).data)


def is_list_of_text(value: object) -> bool:
    """Whether value is a list of strings."""
    return isinstance(value, list) and all(isinstance(v, str) for v in value)


def is_whole_number(value: object) -> bool:
    """Whether value is a non-negative integer (a JSON true isn't one)."""
    return isinstance(value, int) and not isinstance(value, bool) and value >= 0


def parse_moment(text: str) -> datetime | None:
    """text as a moment with its zone, or None if it isn't one."""
    try:
        moment = datetime.fromisoformat(text)
    except ValueError:
        return None
    return moment if moment.tzinfo is not None else None


def _body(request: Request) -> Any:
    """The request's JSON body; no body at all is invalid_json, as any body
    that isn't the object expected."""
    if request.stream is None:
        raise invalid_json()
    return request.data


def _translate(field: serializers.Field, drf_code: str) -> ErrorCode:  # type: ignore[type-arg]
    """Our code for a field's refusal: one of ours already (a serializer's own
    check), or the field's translation of DRF's."""
    if drf_code in ErrorCode._value2member_map_:
        return ErrorCode(drf_code)
    codes = field.codes() if isinstance(field, StrictField) else {}
    if drf_code not in codes:
        raise UntranslatedCode(f"{field.field_name}: {drf_code}")
    return codes[drf_code]
