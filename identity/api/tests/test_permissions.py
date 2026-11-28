"""HasCapability (seam 2), with a stand-in view: what each action needs comes
from the view's own table, and an action the table leaves out is refused,
never allowed by accident."""

from dataclasses import dataclass, field
from types import SimpleNamespace

import pytest

from access.constants import Capability, Preset
from access.grants import apply_preset
from access.models import User
from api.permissions import HasCapability

pytestmark = pytest.mark.django_db


@dataclass
class StandInView:
    """A view as HasCapability sees it: the action asked for, the table, and
    the actions it answers (as a viewset's methods)."""

    action: str
    capabilities: dict[str, Capability] = field(default_factory=dict)

    def list(self) -> None:
        """An action this view answers."""

    def destroy(self) -> None:
        """Another action this view answers."""


@pytest.fixture
def admin_user() -> User:
    """A user who holds every capability."""
    user = User.objects.create_user("holder", password="a-long-test-password")
    apply_preset(user, Preset.ADMIN, by=None)
    return user


@pytest.mark.parametrize(
    ("table", "action", "want"),
    [
        pytest.param({"list": Capability.READ_USERS}, "list", True, id="listed and held"),
        pytest.param({"list": Capability.READ_USERS}, "destroy", False, id="left out of the table"),
        pytest.param({}, "list", False, id="an empty table"),
        pytest.param({}, "metadata", True, id="one it doesn't answer: left to DRF's 405"),
    ],
)
def test_an_action_needs_what_its_views_table_says(
    admin_user: User, table: dict[str, Capability], action: str, want: bool
) -> None:
    request = SimpleNamespace(user=admin_user)

    allowed = HasCapability().has_permission(request, StandInView(action, table))  # type: ignore[arg-type]

    assert allowed is want
