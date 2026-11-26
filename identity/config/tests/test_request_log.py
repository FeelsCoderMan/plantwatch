"""Every request leaves one JSON-ready log record, like the Go services: what
was asked, the answer's status, how long it took, and a request ID (the
caller's X-Request-ID, or a new one), which the answer carries back."""

import logging
from typing import Any

import pytest
from django.http import HttpRequest, HttpResponse
from django.test import Client, RequestFactory

from api.errors import attach_cause
from config.middleware import RequestLog

pytestmark = pytest.mark.django_db


def logged_request(caplog: pytest.LogCaptureFixture, headers: dict[str, str]) -> tuple[Any, str]:
    """The one http_request record a request to /api/auth/me left, and the
    request ID its answer carried back."""
    with caplog.at_level(logging.INFO, logger="config.middleware"):
        answer = Client(headers=headers).get("/api/auth/me")
    records = [r for r in caplog.records if r.getMessage() == "http_request"]
    assert len(records) == 1
    return records[0], answer["X-Request-ID"]


def test_a_request_is_logged_once_with_what_was_asked_and_the_answer(
    caplog: pytest.LogCaptureFixture,
) -> None:
    record, answered_id = logged_request(caplog, {})

    assert (record.method, record.path, record.status) == ("GET", "/api/auth/me", 401)
    assert record.request_id == answered_id


def test_the_callers_request_id_is_kept(caplog: pytest.LogCaptureFixture) -> None:
    record, answered_id = logged_request(caplog, {"X-Request-ID": "abc-123"})

    assert (record.request_id, answered_id) == ("abc-123", "abc-123")


def test_a_failure_is_logged_once_on_its_request_with_its_cause(
    caplog: pytest.LogCaptureFixture,
) -> None:
    def failing(_request: HttpRequest) -> HttpResponse:
        response = HttpResponse(status=500)
        attach_cause(response, RuntimeError("the database went away"))
        return response

    with caplog.at_level(logging.INFO):
        RequestLog(failing)(RequestFactory().get("/api/auth/me"))

    assert [(r.getMessage(), r.levelname) for r in caplog.records] == [("http_request", "ERROR")]
    assert "the database went away" in caplog.records[0].error  # type: ignore[attr-defined]
