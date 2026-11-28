"""Every refusal of the domain rules, by what happened. The API and the
admin turn each into what their caller sees (api/errors.py, access/admin.py)."""


class UsernameTaken(Exception):
    """Another user already has this username (in any letter case)."""


class InvalidUsername(Exception):
    """The username has characters a username can't, or is too long."""


class PasswordRejected(Exception):
    """The password breaks one or more of the password rules."""

    def __init__(self, rules: list[str]) -> None:
        super().__init__(rules)
        self.rules = rules  # each broken rule, by its Django code, in check order


class CapabilitiesChanged(Exception):
    """Someone changed the user's capabilities since the version the save is based on."""


class CannotChangeOwnManagement(Exception):
    """A user can't remove their own Manage users: they'd lock themselves out."""


class LastUserManager(Exception):
    """The last active user who can manage users keeps Manage users."""


class ActivationChanged(Exception):
    """Someone turned the account on or off since the change was based on it."""


class CannotDeactivateSelf(Exception):
    """A user can't deactivate their own account."""


class GrantExists(Exception):
    """The user already holds this capability."""


class AlreadyRevoked(Exception):
    """The grant was revoked before."""


class Refused(Exception):
    """The credentials or token don't start or continue a session."""
