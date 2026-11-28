"""The API's routes, from its viewsets: /api/auth/login, /refresh, /logout,
/me; /api/users, /api/users/catalog, /api/users/<username> and its actions.
No trailing slashes (the paths the console and nginx use)."""

from rest_framework.routers import SimpleRouter

from api.viewsets import SessionViewSet, UserViewSet

router = SimpleRouter(trailing_slash=False)
router.register("auth", SessionViewSet, basename="session")
router.register("users", UserViewSet, basename="user")  # users/catalog routes before users/<name>

urlpatterns = router.urls
