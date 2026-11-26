"""The Django admin: users with their capability grants inline, and read-only
histories of grants and account changes. Every change goes through the grant
rules, so it is recorded with who made it; nothing can be deleted (the rows
are the audit log)."""

from typing import Any

from django import forms
from django.contrib import admin
from django.contrib.auth.admin import UserAdmin as DjangoUserAdmin
from django.core.exceptions import ValidationError
from django.db.models import Model, QuerySet
from django.forms import BaseInlineFormSet
from django.http import HttpRequest, HttpResponse

from access import grants
from access.constants import ADMIN_TEXT, AccountChangeKind, Capability
from access.models import AccountChange, CapabilityGrant, User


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
    """Refuses a new grant of a capability the user already holds."""

    def clean(self) -> None:
        super().clean()
        held = (
            set(grants.active_capabilities(self.instance)) if is_existing(self.instance) else set()
        )
        for form in self.forms:
            capability = form.cleaned_data.get("capability")
            if is_new_grant(form) and capability in held:
                raise ValidationError(
                    ADMIN_TEXT["already_held"].format(
                        user=self.instance.get_username(), capability=Capability(capability).label
                    )
                )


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

    def has_delete_permission(self, request: HttpRequest, obj: Any = None) -> bool:
        return False


@admin.register(User)
class UserAdmin(DjangoUserAdmin[User]):
    """Users, with their grants on the same page."""

    inlines = (GrantInline,)
    readonly_fields = ("created_by", "created_at", "last_login", "date_joined")

    def save_model(self, request: HttpRequest, obj: User, form: Any, change: bool) -> None:
        """Records who created a new user, and who (de)activated one."""
        if not change:
            obj.created_by = _acting(request)
        super().save_model(request, obj, form, change)
        if is_activation_changed(form, change):
            _record(obj, grants.activation_change(obj.is_active), request)

    def save_formset(self, request: HttpRequest, form: Any, formset: Any, change: bool) -> None:
        """Grants new rows and revokes ticked ones through the grant rules,
        recording the admin as the one who did it."""
        if formset.model is not CapabilityGrant:
            super().save_formset(request, form, formset, change)
            return
        # What formset.save() would report, for the admin's own change log.
        formset.new_objects, formset.changed_objects, formset.deleted_objects = [], [], []
        for f in formset.forms:
            if is_new_grant(f):
                capability = Capability(f.cleaned_data["capability"])
                formset.new_objects.append(
                    grants.grant(form.instance, capability, by=_acting(request))
                )
            elif is_revoke_ticked(f):
                grants.revoke(f.instance, by=_acting(request))
                formset.changed_objects.append((f.instance, ["revoked"]))

    def user_change_password(
        self, request: HttpRequest, id: str, form_url: str = ""
    ) -> HttpResponse:
        """Django's password form; a password it sets is recorded as a reset."""
        response = super().user_change_password(request, id, form_url)
        if is_password_set(request, response):
            user = self.get_object(request, id)
            if user is not None:
                _record(user, AccountChangeKind.PASSWORD_RESET, request)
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
    return is_existing(row) and not grants.is_active(row)


def is_new_grant(form: forms.BaseForm) -> bool:
    """Whether a row is a new grant with a capability picked."""
    row = _row_of(form)
    return row is not None and not is_existing(row) and bool(form.cleaned_data.get("capability"))


def is_revoke_ticked(form: forms.BaseForm) -> bool:
    """Whether an active grant's Revoke box was ticked."""
    row = _row_of(form)
    return row is not None and grants.is_active(row) and bool(form.cleaned_data.get("revoke"))


def is_activation_changed(form: Any, change: bool) -> bool:
    """Whether a save of an existing user turned their account on or off."""
    return change and "is_active" in form.changed_data


def is_password_set(request: HttpRequest, response: HttpResponse) -> bool:
    """Whether the password form was submitted and accepted (it redirects)."""
    return request.method == "POST" and response.status_code == 302


def _row_of(form: forms.BaseForm) -> CapabilityGrant | None:
    """The grant a row's form edits, if it is a grant form."""
    row = getattr(form, "instance", None)
    return row if isinstance(row, CapabilityGrant) else None


def _record(user: User, kind: AccountChangeKind, request: HttpRequest) -> None:
    """Records an account change made by the admin behind request."""
    AccountChange.objects.create(user=user, kind=kind, by=_acting(request))


def _acting(request: HttpRequest) -> User | None:
    """The admin making the change."""
    user = request.user
    return user if isinstance(user, User) else None
