"""One log record per request, with a request ID the answer carries back.
An unexpected failure's cause rides on that same record (rule 3)."""

import logging
import time
import traceback
import uuid
from collections.abc import Callable

from django.http import HttpRequest, HttpResponse

from api.errors import attach_cause, cause_of
from config.constants import LOG_HTTP_REQUEST, REQUEST_ID_HEADER

log = logging.getLogger(__name__)


class RequestLog:
    """Logs "http_request" with method, path, status, duration and request ID;
    at error level, with the cause, when the request failed unexpectedly."""

    def __init__(self, get_response: Callable[[HttpRequest], HttpResponse]) -> None:
        self.get_response = get_response

    def __call__(self, request: HttpRequest) -> HttpResponse:
        request_id = request.headers.get(REQUEST_ID_HEADER) or uuid.uuid4().hex
        started = time.monotonic()
        response = self.get_response(request)
        response[REQUEST_ID_HEADER] = request_id
        fields: dict[str, object] = {
            "method": request.method,
            "path": request.path,
            "status": response.status_code,
            "duration_ms": round((time.monotonic() - started) * 1000, 1),
            "request_id": request_id,
        }
        cause = cause_of(response) or cause_of(request)
        if cause is None:
            log.info(LOG_HTTP_REQUEST, extra=fields)
        else:
            fields["error"] = "".join(traceback.format_exception(cause))
            log.error(LOG_HTTP_REQUEST, extra=fields)
        return response

    def process_exception(self, request: HttpRequest, exception: Exception) -> None:
        """Keeps a view's unexpected failure for this request's one record;
        Django still answers it (500)."""
        attach_cause(request, exception)
