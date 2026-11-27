"""The API's routes: /api/auth/login, /refresh, /logout, /me; and /api/users."""

from django.urls import path

from api import users, views

urlpatterns = [
    path("auth/login", views.Login.as_view()),
    path("auth/refresh", views.Refresh.as_view()),
    path("auth/logout", views.Logout.as_view()),
    path("auth/me", views.Me.as_view()),
    path("users", users.UserList.as_view()),
    path("users/catalog", users.Catalog.as_view()),  # before users/<username>
    path("users/<str:username>", users.OneUser.as_view()),
    path("users/<str:username>/capabilities", users.UserCapabilities.as_view()),
    path("users/<str:username>/password", users.Password.as_view()),
    path("users/<str:username>/deactivate", users.Deactivate.as_view()),
    path("users/<str:username>/reactivate", users.Reactivate.as_view()),
    path("users/<str:username>/history", users.History.as_view()),
]
