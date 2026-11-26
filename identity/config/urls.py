"""URL routing: the API under /api/, the admin under /admin/, the health probe at the root."""

from django.contrib import admin
from django.http import HttpRequest, HttpResponse
from django.urls import include, path

from config.constants import ADMIN_PREFIX, API_PREFIX, HEALTH_PATH


def healthz(_request: HttpRequest) -> HttpResponse:
    """Answers 204 while the service is up."""
    return HttpResponse(status=204)


urlpatterns = [
    path(HEALTH_PATH, healthz),
    path(ADMIN_PREFIX, admin.site.urls),
    path(API_PREFIX, include("api.urls")),
]
