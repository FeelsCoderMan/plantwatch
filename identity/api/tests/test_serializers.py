"""The input serializers' declarations (seam 3): every refusal any of their
fields can make has one of our codes, so no input ever answers with a code
nobody translated (that would be a 500)."""

import pytest
from rest_framework import serializers

from api.serializers import Input, StrictField


def every_input() -> list[type[Input[object]]]:
    """Every input serializer, however deep its base."""
    found, todo = [], list(Input.__subclasses__())
    while todo:
        cls = todo.pop()
        found.append(cls)
        todo += cls.__subclasses__()
    return sorted(found, key=lambda c: c.__name__)


def test_there_are_input_serializers_to_check() -> None:
    names = [c.__name__ for c in every_input()]

    assert names == ["CapabilitiesSave", "Credentials", "HistoryPage", "NewPassword", "NewUser"]


@pytest.mark.parametrize("serializer_class", every_input(), ids=lambda c: c.__name__)
def test_every_refusal_of_every_input_field_has_our_code(
    serializer_class: type[serializers.Serializer[object]],
) -> None:
    for name, field in serializer_class().fields.items():
        assert isinstance(field, StrictField), f"{name}: not a strict field"
        untranslated = set(field.error_messages) - set(field.codes())
        assert untranslated == set(), f"{name}: {untranslated}"
