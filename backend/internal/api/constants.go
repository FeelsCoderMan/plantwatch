package api

import (
	"net/http"
	"regexp"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/apperror"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// readinessPingTimeout bounds how long /readyz waits for the database.
const readinessPingTimeout = 2 * time.Second

// eventHTTPRequest names the single log record written per HTTP request.
const eventHTTPRequest logger.Event = "http_request"

// maxHistorySpan is the longest window one history request may ask for.
const maxHistorySpan = time.Hour

// Error codes for 400 responses (rule 8). Part of the API contract: never
// rename or reuse one; list every one in the README.
const (
	codeRequired            apperror.Code = "required"              // a required parameter is missing
	codeInvalidTimestamp    apperror.Code = "invalid_timestamp"     // a time is not RFC 3339
	codeWindowNotIncreasing apperror.Code = "window_not_increasing" // from is not before to
	codeWindowTooLong       apperror.Code = "window_too_long"       // the window is longer than maxHistorySpan
)

// kindStatus is the HTTP status for each failure kind.
var kindStatus = map[apperror.Kind]int{
	apperror.KindInternal:    http.StatusInternalServerError,
	apperror.KindInvalid:     http.StatusBadRequest,
	apperror.KindNotFound:    http.StatusNotFound,
	apperror.KindUnavailable: http.StatusServiceUnavailable,
}

// Request IDs.
const (
	requestIDHeader = "X-Request-ID" // read from the caller, echoed in the response
	requestIDKey    = "request_id"   // gin context key and log field
	requestIDBytes  = 16             // random bytes in a generated ID (32 hex digits)
)

// safeRequestID matches a caller-supplied ID we are willing to log.
var safeRequestID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
