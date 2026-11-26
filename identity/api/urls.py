"""The API's routes: /api/auth/login, /refresh, /logout, /me."""

from django.urls import path

from api import views

urlpatterns = [
    path("auth/login", views.Login.as_view()),
    path("auth/refresh", views.Refresh.as_view()),
    path("auth/logout", views.Logout.as_view()),
    path("auth/me", views.Me.as_view()),
]
