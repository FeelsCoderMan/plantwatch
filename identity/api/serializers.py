"""What the API reads and what it answers. Input fields are strict: each
accepts exactly one JSON type (a number is never text, "0" never a number,
a time always has its zone, an empty query value is no value) and says which
of our error codes each of its refusals is. read_body() and read_query()
check a request against an Input serializer and report every problem at
once, in field order (rule 8); what they hand back is typed."""

from datetime import UTC, datetime
from typing import Any, ClassVar, NotRequired, TypedDict, cast

from rest_framework import serializers
from rest_framework.fields import empty
from rest_framework.request import Request
from rest_framework.settings import api_settings

from access.accounts import capabilities_of
from access.constants import GROUPS, PRESET_CAPABILITIES, Capability, Preset
from access.models import User
from access.sessions import Session
from api.constants import (
    HISTORY_PAGE,
    HISTORY_TIMESTAMP_FORMAT,
    SHARED_CODES,
    TIMESTAMP_FORMAT,
    ErrorCode,
)
from api.errors import Invalid, Problem, invalid_json


class StrictField(serializers.Field[Any, Any, Any, Any]):
    """An input field accepting one JSON type; its refusal of anything else
    is the `invalid` code it is given."""

    default_error_messages: ClassVar[dict[str, Any]] = {"invalid": "invalid", "blank": "blank"}

    def __init__(self, *, invalid: ErrorCode = ErrorCode.REQUIRED, **kwargs: Any) -> None:
        super().__init__(**kwargs)
        self.invalid_code = invalid

    def get_value(self, dictionary: Any) -> Any:
        """The value sent, as sent: an empty query value is refused like any
        other, never taken as "not sent" (DRF's default for form-like input)."""
        return dictionary.get(self.field_name, empty)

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
        if not _is_list_of_text(data):
            self.fail("invalid")
        return list(data)


class WholeNumber(StrictField):
    """A whole number, 0 or more (a JSON true isn't one, nor "0")."""

    def to_internal_value(self, data: Any) -> int:
        if not _is_whole_number(data):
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
        moment = _parse_moment(data) if isinstance(data, str) else None
        if moment is None:
            self.fail("invalid")
        return moment


class Input[V](serializers.Serializer[Any]):
    """What a request sends, read as V: its fields are strict fields only,
    each refusal one of our codes (a guard test checks every input serializer)."""


class CredentialsValues(TypedDict):
    username: str
    password: str


class Credentials(Input[CredentialsValues]):
    """A sign-in: username, then password (the order problems are reported in)."""

    username = Text()
    password = Text()


class NewUser(Credentials):
    """Step 1 of Add user: the same two fields as a sign-in."""


class NewPasswordValues(TypedDict):
    password: str


class NewPassword(Input[NewPasswordValues]):
    """A password reset."""

    password = Text()


class CapabilitiesSaveValues(TypedDict):
    capabilities: set[Capability]
    version: int


class CapabilitiesSave(Input[CapabilitiesSaveValues]):
    """What a user should hold, and the version the editor began from."""

    capabilities = Names(invalid=ErrorCode.INVALID_CAPABILITIES)
    version = WholeNumber(invalid=ErrorCode.INVALID_VERSION)

    def validate_capabilities(self, names: list[str]) -> set[Capability]:
        if not all(n in Capability.values for n in names):
            raise serializers.ValidationError(code=ErrorCode.UNKNOWN_CAPABILITY)
        return {Capability(n) for n in names}


class HistoryPageValues(TypedDict):
    limit: int
    before: NotRequired[datetime]


class HistoryPage(Input[HistoryPageValues]):
    """Which page of a user's history: entries before a moment (none: the
    newest), and how many."""

    limit = PageSize(invalid=ErrorCode.INVALID_LIMIT, required=False, default=HISTORY_PAGE)
    before = Moment(invalid=ErrorCode.INVALID_TIMESTAMP, required=False)


class UserAnswer(serializers.Serializer[Any]):  # one user, or many (a list)
    """A user as the Admin panel shows it."""

    username = serializers.CharField(source="get_username")
    active = serializers.BooleanField(source="is_active")
    capabilities = serializers.SerializerMethodField()
    version = serializers.IntegerField()

    def get_capabilities(self, user: User) -> list[str]:
        return capabilities_of(user)


class EntryAnswer(serializers.Serializer[Any]):
    """One line of a user's history: to the microsecond, so a page's cursor is exact."""

    at = serializers.DateTimeField(format=HISTORY_TIMESTAMP_FORMAT, default_timezone=UTC)
    kind = serializers.CharField()
    by = serializers.CharField(allow_null=True)
    capability = serializers.CharField(allow_null=True)


class SessionAnswer(serializers.Serializer[Session]):
    """A session as the API shows it (the same shape the Go backend used)."""

    username = serializers.CharField()
    perms = serializers.ListField(child=serializers.CharField())
    expires_at = serializers.DateTimeField(format=TIMESTAMP_FORMAT, default_timezone=UTC)


class CapabilityAnswer(serializers.Serializer[Any]):  # read many=True
    """One catalog entry: the capability, its plain label, its group."""

    capability = serializers.CharField(source="value")
    # A field named "label" shadows Field.label for mypy only: DRF moves
    # declared fields off the class.
    label = serializers.CharField()  # type: ignore[assignment]
    group = serializers.SerializerMethodField()

    def get_group(self, capability: Capability) -> str:
        return GROUPS[capability].value


class PresetAnswer(serializers.Serializer[Any]):  # read many=True
    """One preset: its name, plain label, and what it grants."""

    preset = serializers.CharField(source="value")
    label = serializers.CharField()  # type: ignore[assignment]  # as CapabilityAnswer's
    capabilities = serializers.SerializerMethodField()

    def get_capabilities(self, preset: Preset) -> list[str]:
        return [c.value for c in PRESET_CAPABILITIES[preset]]


def read_body[V](serializer_class: type[Input[V]], request: Request) -> V:
    """The JSON body checked against serializer_class: its values, or Invalid
    naming every problem. No body at all is invalid_json, as any body that
    isn't the object expected."""
    if request.stream is None:
        raise invalid_json()
    return _checked(serializer_class, request.data)


def read_query[V](serializer_class: type[Input[V]], request: Request) -> V:
    """The query string checked against serializer_class: its values, or
    Invalid naming every problem."""
    return _checked(serializer_class, request.query_params)


def catalog() -> dict[str, object]:
    """Every capability (plain label, group) and preset, in catalog order."""
    return {
        "capabilities": CapabilityAnswer(list(Capability), many=True).data,
        "presets": PresetAnswer(list(Preset), many=True).data,
    }


def session_answer(session: Session) -> dict[str, object]:
    """A session as the API shows it."""
    return dict(SessionAnswer(session).data)


class _UntranslatedCode(Exception):
    """A field refused input with a DRF code no table translates: a bug, never
    a made-up code sent to the client (it surfaces as a 500 with its cause)."""


def _checked[V](serializer_class: type[Input[V]], data: Any) -> V:
    checked = serializer_class(data=data)
    if not checked.is_valid():
        raise Invalid(_problems_of(checked))
    # What the serializer's own fields made of the input: the shape V names.
    return cast(V, dict(checked.validated_data))


def _problems_of(checked: serializers.Serializer[Any]) -> list[Problem]:
    """Every problem a serializer found, as ours, in field order."""
    problems: list[Problem] = []
    for name, details in checked.errors.items():
        if name == api_settings.NON_FIELD_ERRORS_KEY:  # the body isn't an object
            return [{"error_code": ErrorCode.INVALID_JSON}]
        code = _translate(checked.fields[name], _first_code(details))
        problems.append({"field": name, "error_code": code})
    return problems


def _first_code(details: list[Any]) -> str:
    """The code of a field's first refusal (a field's errors are never empty)."""
    first, *_ = details
    return str(first.code)


def _translate(field: serializers.Field[Any, Any, Any, Any], drf_code: str) -> ErrorCode:
    """Our code for a field's refusal: one of ours already (a serializer's own
    check), or the field's translation of DRF's."""
    if drf_code in ErrorCode._value2member_map_:
        return ErrorCode(drf_code)
    codes = field.codes() if isinstance(field, StrictField) else {}
    if drf_code not in codes:
        raise _UntranslatedCode(f"{field.field_name}: {drf_code}")
    return codes[drf_code]


def _is_list_of_text(value: object) -> bool:
    """Whether value is a list of strings."""
    return isinstance(value, list) and all(isinstance(v, str) for v in value)


def _is_whole_number(value: object) -> bool:
    """Whether value is a non-negative integer (a JSON true isn't one)."""
    return isinstance(value, int) and not isinstance(value, bool) and value >= 0


def _parse_moment(text: str) -> datetime | None:
    """text as a moment with its zone, or None if it isn't one."""
    try:
        moment = datetime.fromisoformat(text)
    except ValueError:
        return None
    return moment if moment.tzinfo is not None else None
