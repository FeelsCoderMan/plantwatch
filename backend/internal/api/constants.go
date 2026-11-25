package api

import (
	"regexp"
	"time"

	"github.com/coder/websocket"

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
	codeInvalidJSON         apperror.Code = "invalid_json"          // a request body isn't the JSON object expected
)

// Request IDs.
const (
	requestIDHeader = "X-Request-ID" // read from the caller, echoed in the response
	requestIDKey    = "request_id"   // gin context key and log field
	requestIDBytes  = 16             // random bytes in a generated ID (32 hex digits)
)

// safeRequestID matches a caller-supplied ID we are willing to log.
var safeRequestID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// closeSessionExpired is the WebSocket close code sent when the session
// expires (4000–4999 are free for applications); the console then asks the
// operator to sign in again. Part of the API contract.
const closeSessionExpired websocket.StatusCode = 4401

// liveWriteTimeout bounds each write to a live connection; a client that
// can't take a message in time is disconnected and reconnects.
const liveWriteTimeout = 2 * time.Second

// Live message types: the "type" field of each message on /api/ws. Part of
// the API contract. Reserved for later: events (05).
const (
	liveTypeMeasurements = "measurements"  // data: a batch of Measurements from one Poll
	liveTypeDeviceStatus = "device_status" // data: one Device's health after its status changed
)

// SessionCookie is the HttpOnly cookie holding the session token (ADR 0009).
const SessionCookie = "plantwatch_session"

// identityKey is the gin context key for the signed-in Identity.
const identityKey = "identity"

// sessionCookiePath scopes the session cookie to the API (ADR 0009).
const sessionCookiePath = "/api"

// maxCredentialsBytes caps a sign-in body: credentials are tiny, so a larger
// body is refused without being read.
const maxCredentialsBytes = 4 << 10
