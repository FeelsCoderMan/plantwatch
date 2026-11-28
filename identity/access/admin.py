"""The Django admin: users with their capability grants inline, and read-only
histories of grants and account changes. Every change goes through the
account rules (access.accounts), the same as the console's: refused where they
refuse, recorded with who made it; nothing can be deleted (the rows are the
audit log)."""

from collections.abc import Callable
from typing import TYPE_CHECKING, Any

from django import forms
from django.contrib import admin, messages
from django.contrib.auth.admin import UserAdmin as DjangoUserAdmin
from django.contrib.auth.forms import AdminUserCreationForm, UserChangeForm
from django.core.exceptions import PermissionDenied, ValidationError
from django.db import transaction
from django.db.models import Model, QuerySet
from django.forms import BaseInlineFormSet
from django.http import HttpRequest, HttpResponse, HttpResponseRedirect

from access import accounts, exceptions
from access.constants import ADMIN_SEEN_FIELDS, ADMIN_TEXT, Capability
from access.models import AccountChange, CapabilityGrant, User

if TYPE_CHECKING:
    from django.contrib.admin.options import _FieldsetSpec
    from django.utils.datastructures import _ListOrTuple


# Each refusal of the account rules the admin shows, by its ADMIN_TEXT entry.
# Here, not in constants.py: it is keyed by the rules' exceptions, and
# constants.py imports nothing of ours.
REFUSAL_TEXT_KEYS: dict[type[Exception], str] = {
    exceptions.CannotDeactivateSelf: "cannot_deactivate_self",
    exceptions.CannotChangeOwnManagement: "cannot_change_own_management",
    exceptions.LastUserManager: "last_user_manager",
    exceptions.CapabilitiesChanged: "capabilities_changed",
    exceptions.ActivationChanged: "activation_changed",
}
# The same refusals, as the exceptions an except clause catches.
REFUSALS_HANDLED = tuple(REFUSAL_TEXT_KEYS)


class GrantForm(forms.ModelForm[CapabilityGrant]):
    """One grant row: a new row picks a capability; an active row can be
    revoked; a revoked row is history and can't be changed."""

    revoke = forms.BooleanField(required=False, label=ADMIN_TEXT["revoke"])

    class Meta:
        model = CapabilityGrant
        fields = ("capability",)

    def __init__(self, *args: Any, **kwargs: Any) -> None:
        super().__init__(*args, **kwargs)
        if is_existing(self.instance):
            self.fields["capability"].disabled = True
        if is_revoked(self.instance):
            self.fields["revoke"].disabled = True


class GrantFormSet(BaseInlineFormSet[CapabilityGrant, User, forms.ModelForm[CapabilityGrant]]):
    """A user's grants: new rows and ticked Revokes become the set the user
    should hold, refused (as a form error) where the account rules refuse it."""

    acting: User  # the admin making the change, set per request by GrantInline.get_formset

    def clean(self) -> None:
        super().clean()
        held = self.held()
        for form in self.forms:
            capability = form.cleaned_data.get("capability")
            if is_new_grant(form) and capability in held:
                raise ValidationError(
                    ADMIN_TEXT["already_held"].format(
                        user=self.instance.get_username(), capability=Capability(capability).label
                    )
                )
        if is_existing(self.instance):
            user, wanted = self.instance, self.wanted()
            _refuse_as_form_error(
                lambda: accounts.check_may_set_capabilities(user, wanted, self.acting), user
            )

    def held(self) -> set[Capability]:
        """What the user holds now (a new user: nothing)."""
        if not is_existing(self.instance):
            return set()
        return accounts.held(self.instance)

    def changes(self) -> tuple[list[forms.BaseForm], list[forms.BaseForm]]:
        """The rows this save changes: new grants, and active grants with
        Revoke ticked."""
        return [f for f in self.forms if is_new_grant(f)], [
            f for f in self.forms if is_revoke_ticked(f)
        ]

    def wanted(self) -> set[Capability]:
        """What the user should hold after this save: held, plus new rows,
        minus ticked Revokes."""
        new, ticked = self.changes()
        added = {Capability(f.cleaned_data["capability"]) for f in new}
        revoked = {Capability(_grant_of(f).capability) for f in ticked}
        return (self.held() | added) - revoked


class GrantInline(admin.TabularInline[CapabilityGrant, User]):
    model = CapabilityGrant
    form = GrantForm
    formset = GrantFormSet
    fk_name = "user"
    extra = 1
    can_delete = False
    readonly_fields = ("granted_by", "granted_at", "revoked_by", "revoked_at")
    verbose_name = ADMIN_TEXT["grant"]
    verbose_name_plural = ADMIN_TEXT["grants"]

    def get_formset(
        self, request: HttpRequest, obj: User | None = None, **kwargs: Any
    ) -> type[BaseInlineFormSet[CapabilityGrant, User, forms.ModelForm[CapabilityGrant]]]:
        """The grants formset, knowing who is making the change."""
        return _knowing_acting(super().get_formset(request, obj, **kwargs), request)

    def has_delete_permission(self, request: HttpRequest, obj: Any = None) -> bool:
        return False


class AccountForm(UserChangeForm[User]):
    """An existing user's page: refuses, as a form error, what the account
    rules refuse, so nothing of the save is kept. A save based on a stale
    view (someone changed the user since the page was opened) is refused
    while saving, under the account lock."""

    acting: User  # the admin making the change, set per request by UserAdmin.get_form
    # The user's version when the page was opened: a grants save based on an
    # older one is refused (someone changed them meanwhile).
    seen_version = forms.IntegerField(widget=forms.HiddenInput, min_value=0)
    # Whether the account was on when the page was opened: the Active box
    # switches it only when ticked or unticked against that, never because
    # someone else switched it meanwhile.
    seen_active = forms.NullBooleanField(widget=forms.HiddenInput)

    def __init__(self, *args: Any, **kwargs: Any) -> None:
        super().__init__(*args, **kwargs)
        self.fields["seen_version"].initial = self.instance.version
        self.fields["seen_active"].initial = self.instance.is_active

    # A plain property, not Django's cached_property: it reads cleaned_data, so a
    # copy cached before cleaning would be wrong.
    @property
    def changed_data(self) -> list[str]:  # pyright: ignore[reportIncompatibleVariableOverride]
        """What the admin changed on the page (its change log, and what is
        saved): never the hidden seen fields, and Active only when switched
        against what the page showed."""
        edited = [n for n in super().changed_data if n not in (*ADMIN_SEEN_FIELDS, "is_active")]
        return [*edited, "is_active"] if _is_switching_active(self) else edited

    def clean_seen_active(self) -> bool:
        seen = self.cleaned_data.get("seen_active")
        if seen is None:
            raise ValidationError(self.fields["seen_active"].error_messages["required"])
        return bool(seen)

    def clean(self) -> dict[str, Any] | None:
        data = super().clean()
        user = self.instance  # as stored: the form's values aren't applied yet
        if _is_deactivating(self):
            _refuse_as_form_error(lambda: accounts.check_may_deactivate(user, self.acting), user)
        return data


class NewAccountForm(AdminUserCreationForm):
    """Add user: refuses a username the account rules refuse (another user's
    in any letter case, or a reserved one), as the console does."""

    def clean_username(self) -> str:
        username = str(super().clean_username())
        if accounts.is_taken(username):
            raise ValidationError(ADMIN_TEXT["username_taken"])
        return username


@admin.register(User)
class UserAdmin(DjangoUserAdmin[User]):
    """Users, with their grants on the same page."""

    form = AccountForm
    add_form = NewAccountForm
    inlines = (GrantInline,)
    readonly_fields = ("created_by", "created_at", "last_login", "date_joined")

    def get_form(
        self, request: HttpRequest, obj: User | None = None, change: bool = False, **kwargs: Any
    ) -> type[forms.ModelForm[User]]:
        """The page's form, knowing who is making the change."""
        return _knowing_acting(super().get_form(request, obj, change=change, **kwargs), request)

    def get_readonly_fields(
        self, request: HttpRequest, obj: User | None = None
    ) -> "_ListOrTuple[str]":
        """An existing user's name is fixed: their tokens carry it."""
        fields = super().get_readonly_fields(request, obj)
        return fields if obj is None else (*fields, "username")

    def get_fieldsets(self, request: HttpRequest, obj: User | None = None) -> "_FieldsetSpec":
        """Django's fieldsets; an existing user's page also carries what it showed."""
        fieldsets = super().get_fieldsets(request, obj)
        if obj is None:
            return fieldsets
        return [*fieldsets, (None, {"fields": ADMIN_SEEN_FIELDS})]

    def changeform_view(
        self,
        request: HttpRequest,
        object_id: str | None = None,
        form_url: str = "",
        extra_context: dict[str, Any] | None = None,
    ) -> HttpResponse:
        """The user's page; a change the account rules refuse only once saving
        (a stale view, or someone changed the user after the form was checked)
        is rolled back whole and reported on the page read again."""
        try:
            return super().changeform_view(request, object_id, form_url, extra_context)
        except REFUSALS_HANDLED as e:
            user = self.get_object(request, object_id) if object_id is not None else None
            if user is None:  # only an existing user's save is refused this way
                raise
            messages.error(request, _refusal_text(e, user))
            return HttpResponseRedirect(request.get_full_path())

    def save_model(self, request: HttpRequest, obj: User, form: Any, change: bool) -> None:
        """Records who created a new user. An existing user's save takes the
        account lock first, writes only what the admin edited (never a
        password, version or on/off read before the lock), and turns the
        account on or off through the account rules."""
        if not change:
            obj.created_by = _acting(request)
            super().save_model(request, obj, form, change)
            return
        page = _as_account_form(form)
        locked = accounts.lock_for_change(obj)  # before anything of obj's is written
        switching = _is_switching_active(page)
        if switching:
            accounts.check_active_unchanged(locked, page.cleaned_data["seen_active"])
        obj.save(update_fields=_edited_fields(page))
        if switching:
            _switch_active(obj, page.cleaned_data["is_active"], by=_acting(request))

    def save_formset(self, request: HttpRequest, form: Any, formset: Any, change: bool) -> None:
        """Saves the grants through the account rules: the user ends up holding
        what the rows say, recorded with the admin as the one who did it."""
        if not isinstance(formset, GrantFormSet):
            super().save_formset(request, form, formset, change)
            return
        new, ticked = formset.changes()
        # What formset.save() would report, for the admin's own change log.
        formset.new_objects = [_grant_of(f) for f in new]
        formset.changed_objects = [(_grant_of(f), ["revoked"]) for f in ticked]
        formset.deleted_objects = []
        if not (new or ticked):
            return
        user = formset.instance
        # A user just added can't have been changed by anyone else yet.
        seen = _as_account_form(form).cleaned_data["seen_version"] if change else user.version
        accounts.set_capabilities(user, formset.wanted(), seen, by=_acting(request))

    def user_change_password(
        self, request: HttpRequest, id: str, form_url: str = ""
    ) -> HttpResponse:
        """Django's password form; a password it sets is a reset like the
        console's: the user's sessions end and it is recorded."""
        with transaction.atomic():
            before = self.get_object(request, id)
            response = super().user_change_password(request, id, form_url)
            after = self.get_object(request, id)
            changed = _with_new_password(before, after)  # None: no new password
            if changed is not None:
                accounts.password_was_set(changed, by=_acting(request))
        return response


class ReadOnlyAdmin[M: Model](admin.ModelAdmin[M]):
    """A history list: viewable, never added to, changed or deleted."""

    actions = None

    def has_add_permission(self, request: HttpRequest) -> bool:
        return False

    def has_change_permission(self, request: HttpRequest, obj: Any = None) -> bool:
        return False

    def has_delete_permission(self, request: HttpRequest, obj: Any = None) -> bool:
        return False


@admin.register(CapabilityGrant)
class GrantHistoryAdmin(ReadOnlyAdmin[CapabilityGrant]):
    """Every grant and revoke, who did it and when."""

    list_display = ("user", "capability", "granted_by", "granted_at", "revoked_by", "revoked_at")
    list_filter = ("user", "capability", "granted_at", "revoked_at")
    search_fields = ("user__username",)

    def get_queryset(self, request: HttpRequest) -> QuerySet[CapabilityGrant]:
        return super().get_queryset(request).select_related("user", "granted_by", "revoked_by")


@admin.register(AccountChange)
class AccountChangeAdmin(ReadOnlyAdmin[AccountChange]):
    """Deactivations, reactivations and password resets, who did them and when."""

    list_display = ("user", "kind", "by", "at")
    list_filter = ("user", "kind", "at")
    search_fields = ("user__username",)


def is_existing(row: Model) -> bool:
    """Whether row is saved (not a new, empty one)."""
    return row.pk is not None


def is_revoked(row: CapabilityGrant) -> bool:
    """Whether row is a saved grant that was revoked."""
    return is_existing(row) and not accounts.is_active_grant(row)


def is_new_grant(form: forms.BaseForm) -> bool:
    """Whether a row is a new grant with a capability picked."""
    row = _row_of(form)
    return row is not None and not is_existing(row) and bool(form.cleaned_data.get("capability"))


def is_revoke_ticked(form: forms.BaseForm) -> bool:
    """Whether an active grant's Revoke box was ticked."""
    row = _row_of(form)
    return (
        row is not None and accounts.is_active_grant(row) and bool(form.cleaned_data.get("revoke"))
    )


def _is_switching_active(form: forms.BaseForm) -> bool:
    """Whether the Active box was ticked or unticked against how the page
    showed the account."""
    return bool(form.cleaned_data.get("is_active")) != bool(form.cleaned_data.get("seen_active"))


def _is_deactivating(form: forms.BaseForm) -> bool:
    """Whether the save turns the account off (the box unticked)."""
    return _is_switching_active(form) and not form.cleaned_data.get("is_active")


def _refuse_as_form_error(check: Callable[[], None], user: User) -> None:
    """Runs an account-rule check; a refusal becomes a form error naming it."""
    try:
        check()
    except REFUSALS_HANDLED as e:
        raise ValidationError(_refusal_text(e, user)) from e


def _edited_fields(page: "AccountForm") -> list[str]:
    """The user's own columns the admin edited on the page (not on/off, which
    only the rules switch; not many-to-many fields, which Django saves after)."""
    columns = {f.name for f in User._meta.concrete_fields}
    return [n for n in page.changed_data if n in columns and n != "is_active"]


def _refusal_text(refused: Exception, user: User) -> str:
    """What the admin is told about a change the account rules refused."""
    return ADMIN_TEXT[REFUSAL_TEXT_KEYS[type(refused)]].format(user=user.get_username())


def _with_new_password(before: User | None, after: User | None) -> User | None:
    """The user, if the password form stored a new password for them."""
    if before is None or after is None:  # no such user: Django answered 404
        return None
    return after if _is_password_changed(before, after) else None


def _is_password_changed(before: User, after: User) -> bool:
    """Whether a new password was stored (a usable one, or password sign-in
    turned off): the stored hash changed."""
    return before.password != after.password


def _grant_of(form: forms.BaseForm) -> CapabilityGrant:
    """The grant a row's form edits (a row known to be a grant row)."""
    row = _row_of(form)
    if row is None:
        raise TypeError(form)
    return row


def _as_account_form(form: object) -> AccountForm:
    """An existing user's page form, narrowed from what Django hands over."""
    if not isinstance(form, AccountForm):
        raise TypeError(form)
    return form


def _row_of(form: forms.BaseForm) -> CapabilityGrant | None:
    """The grant a row's form edits, if it is a grant form."""
    row = getattr(form, "instance", None)
    return row if isinstance(row, CapabilityGrant) else None


def _switch_active(user: User, active: bool, by: User) -> None:
    """Turns user's account on or off through the account rules."""
    if active:
        accounts.reactivate(user, by=by)
    else:
        accounts.deactivate(user, by=by)


def _knowing_acting[F: type](cls: F, request: HttpRequest) -> F:
    """cls (a form or formset class) with the admin making the change as acting."""
    return type(cls.__name__, (cls,), {"acting": _acting(request)})  # type: ignore[return-value]


def _acting(request: HttpRequest) -> User:
    """The admin making the change (every admin page needs a signed-in staff user)."""
    user = request.user
    if not isinstance(user, User):
        raise PermissionDenied
    return user
