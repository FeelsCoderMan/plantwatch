"""Django settings, every value from the environment (ADR 0003)."""

from pathlib import Path

import django_stubs_ext

from config import env, keygen
from config.constants import TOKEN_AUDIENCE, TOKEN_ISSUER

# Lets admin and form classes be written with type parameters (ModelForm[User]).
django_stubs_ext.monkeypatch()

BASE_DIR = Path(__file__).resolve().parent.parent

SECRET_KEY = env.required("IDENTITY_SECRET_KEY")
DEBUG = False
# The hosts the service answers to, both from .env: the one people open the
# console on (nginx passes it through), and its own name on the Compose network
# (its healthcheck asks there).
PUBLIC_HOST = env.required("PUBLIC_HOST")
ALLOWED_HOSTS = [PUBLIC_HOST, env.required("IDENTITY_HOST")]

# The admin posts forms only from the console's own origin: nginx on
# FRONTEND_HOST_PORT, on the public host.
CSRF_TRUSTED_ORIGINS = [f"http://{PUBLIC_HOST}:{env.required('FRONTEND_HOST_PORT')}"]

INSTALLED_APPS = [
    "django.contrib.admin",
    "django.contrib.auth",
    "django.contrib.contenttypes",
    "django.contrib.sessions",
    "django.contrib.messages",
    "django.contrib.staticfiles",
    "rest_framework",
    "rest_framework_simplejwt.token_blacklist",
    "access",
    "api",
]

MIDDLEWARE = [
    "config.middleware.RequestLog",
    "django.middleware.security.SecurityMiddleware",
    "whitenoise.middleware.WhiteNoiseMiddleware",
    "django.contrib.sessions.middleware.SessionMiddleware",
    "django.middleware.common.CommonMiddleware",
    "django.middleware.csrf.CsrfViewMiddleware",
    "django.contrib.auth.middleware.AuthenticationMiddleware",
    "django.contrib.messages.middleware.MessageMiddleware",
    "django.middleware.clickjacking.XFrameOptionsMiddleware",
]

ROOT_URLCONF = "config.urls"
WSGI_APPLICATION = "config.wsgi.application"

TEMPLATES = [
    {
        "BACKEND": "django.template.backends.django.DjangoTemplates",
        "DIRS": [],
        "APP_DIRS": True,
        "OPTIONS": {
            "context_processors": [
                "django.template.context_processors.request",
                "django.contrib.auth.context_processors.auth",
                "django.contrib.messages.context_processors.messages",
            ],
        },
    },
]

# Identity data lives in its own database, in its own container (ADR 0004).
DATABASES = {
    "default": {
        "ENGINE": "django.db.backends.postgresql",
        "HOST": env.required("IDENTITY_POSTGRES_HOST"),
        "PORT": env.required_int("IDENTITY_POSTGRES_PORT"),
        "USER": env.required("IDENTITY_POSTGRES_USER"),
        "PASSWORD": env.required("IDENTITY_POSTGRES_PASSWORD"),
        "NAME": env.required("IDENTITY_POSTGRES_DB"),
        "OPTIONS": {"sslmode": env.required("IDENTITY_POSTGRES_SSLMODE")},
    }
}

AUTH_USER_MODEL = "access.User"
DEFAULT_AUTO_FIELD = "django.db.models.BigAutoField"

AUTH_PASSWORD_VALIDATORS = [
    {"NAME": "django.contrib.auth.password_validation.UserAttributeSimilarityValidator"},
    {"NAME": "django.contrib.auth.password_validation.MinimumLengthValidator"},
    {"NAME": "django.contrib.auth.password_validation.CommonPasswordValidator"},
    {"NAME": "django.contrib.auth.password_validation.NumericPasswordValidator"},
]

LANGUAGE_CODE = "en"
TIME_ZONE = "UTC"
USE_I18N = False
USE_TZ = True

# The admin's own files, served by whitenoise under /static/ (nginx proxies it).
STATIC_URL = "static/"
STATIC_ROOT = BASE_DIR / "staticfiles"

# Behind nginx over plain HTTP in the stack; true only behind HTTPS.
# The API's session cookies (ADR 0009) and the admin's own share one switch.
API_COOKIE_SECURE = env.required_bool("SESSION_COOKIE_SECURE")
SESSION_COOKIE_SECURE = API_COOKIE_SECURE
CSRF_COOKIE_SECURE = API_COOKIE_SECURE
SESSION_COOKIE_PATH = "/admin/"  # the admin's own session never travels with API calls
CSRF_COOKIE_PATH = "/admin/"

REST_FRAMEWORK = {
    "DEFAULT_AUTHENTICATION_CLASSES": [],
    "DEFAULT_PERMISSION_CLASSES": [],
    "DEFAULT_RENDERER_CLASSES": ["rest_framework.renderers.JSONRenderer"],
    "DEFAULT_PARSER_CLASSES": ["rest_framework.parsers.JSONParser"],
    "EXCEPTION_HANDLER": "api.errors.handle",
    "UNAUTHENTICATED_USER": None,
}

# RS256: only this service holds the private key, and checks its own tokens
# with the public half of it; the Go backend gets the public key alone (ADR 0011).
_PRIVATE_KEY = env.required_file("IDENTITY_PRIVATE_KEY_PATH")
SIMPLE_JWT = {
    "ALGORITHM": "RS256",
    "SIGNING_KEY": _PRIVATE_KEY,
    "VERIFYING_KEY": keygen.public_key_pem(_PRIVATE_KEY.encode()).decode(),
    "ISSUER": TOKEN_ISSUER,
    "AUDIENCE": TOKEN_AUDIENCE,
    "ACCESS_TOKEN_LIFETIME": env.required_duration("ACCESS_TOKEN_TTL"),
    "REFRESH_TOKEN_LIFETIME": env.required_duration("REFRESH_TOKEN_TTL"),
    "ROTATE_REFRESH_TOKENS": True,
    "BLACKLIST_AFTER_ROTATION": True,
    "UPDATE_LAST_LOGIN": True,
    "LEEWAY": 0,
}

# The demo accounts the seed command creates once (demo only; README).
SEED_PASSWORDS = {
    "admin": env.required("IDENTITY_ADMIN_PASSWORD"),
    "viewer": env.required("SEED_VIEWER_PASSWORD"),
    "operator": env.required("SEED_OPERATOR_PASSWORD"),
}

LOGGING = {
    "version": 1,
    "disable_existing_loggers": False,
    "formatters": {"json": {"()": "config.logs.JSONFormatter"}},
    "handlers": {"stdout": {"class": "logging.StreamHandler", "formatter": "json"}},
    "root": {"handlers": ["stdout"], "level": env.required("LOG_LEVEL").upper()},
    # Django's own line per 4xx/5xx answer would repeat RequestLog's one
    # record (rule 3), which carries the failure's cause instead.
    "loggers": {"django.request": {"handlers": [], "level": "CRITICAL", "propagate": False}},
}
