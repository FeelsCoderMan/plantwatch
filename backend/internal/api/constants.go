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

// Error codes for 502 answers: how a Device failed to carry out a command.
// Part of the API contract.
const (
	codeRelayUnreachable apperror.Code = "relay_unreachable" // the relay card didn't answer (or too slowly)
	codeRelayRejected    apperror.Code = "relay_rejected"    // the relay card refused the write
	codeReadbackMismatch apperror.Code = "readback_mismatch" // the relay card answered, but didn't take the new state
)

// Events listing sizes.
const (
	defaultEventsLimit = 50  // Events listed when ?limit= is absent
	maxEventsLimit     = 200 // the most one listing may ask for
)

// codeInvalidLimit: a 400 code for a limit that isn't 1–maxEventsLimit.
const codeInvalidLimit apperror.Code = "invalid_limit"

// fieldLimit is the events listing's size parameter.
const fieldLimit = "limit"

// fieldOn is the relay command's wanted state.
const fieldOn = "on"

// auditTimeout bounds storing an operator action's Event, which happens even
// after the caller has given up.
const auditTimeout = 5 * time.Second

// maxCommandBytes caps a command body: commands are tiny.
const maxCommandBytes = 1 << 10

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
// the API contract.
const (
	liveTypeMeasurements = "measurements"  // data: a batch of Measurements from one Poll
	liveTypeDeviceStatus = "device_status" // data: one Device's health after its status changed
	liveTypeEvent        = "event"         // data: one newly stored Event
	liveTypeRelayStates  = "relay_states"  // data: every Channel's state, after they changed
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
