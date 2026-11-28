package httpapi

import (
	"net/http"
	"regexp"
	"time"

	"github.com/coder/websocket"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/access"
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
	liveTypeFanControl   = "fan_control"   // Fan control's settings changed
)

// liveNeeds is the Capability a session must hold to receive each live
// message type: the one table the handshake and every connection's filter
// read.
var liveNeeds = map[string]access.Capability{
	liveTypeMeasurements: access.ReadSensor,
	liveTypeDeviceStatus: access.ReadDeviceStatus,
	liveTypeRelayStates:  access.ReadRelay,
	liveTypeFanControl:   access.ReadRelay, // the fans are relay Channels
	liveTypeEvent:        access.ReadEvents,
}

// SessionCookie is the HttpOnly cookie holding the session token (ADR 0009),
// set by the identity service (ADR 0011).
const SessionCookie = "plantwatch_session"

// identityKey is the gin context key for the signed-in Identity.
const identityKey = "identity"

// Fan control (PUT /api/fan-control/:rule).
const (
	paramRule    = "rule"    // the path parameter naming the rule changed
	fieldMode    = "mode"    // Auto or Manual
	fieldLower   = "lower"   // the threshold the fan turns off below, °C
	fieldUpper   = "upper"   // the threshold the fan turns on above, °C
	fieldVersion = "version" // the settings version the editor started from

	codeInvalidMode       apperror.Code = "invalid_mode"        // mode is neither auto nor manual
	codeOutOfRange        apperror.Code = "out_of_range"        // a threshold is outside the Sensor's specified range
	codeTooPrecise        apperror.Code = "too_precise"         // a threshold has more than one decimal place
	codeBandTooNarrow     apperror.Code = "band_too_narrow"     // upper is less than minBandWidth above lower
	codeSettingsChanged   apperror.Code = "settings_changed"    // the save was based on settings someone has since changed
	codeRulesConflict     apperror.Code = "rules_conflict"      // the Band would conflict with another rule sharing a fan Channel
	codeAutoControlActive apperror.Code = "auto_control_active" // the Channel is Fan control's while it is in Auto

	minThreshold     = 18.0 // °C: the lowest the Sensor is specified for
	maxThreshold     = 35.0 // °C: the highest the Sensor is specified for
	minBandWidth     = 0.5  // °C: narrower would act as a single threshold, and the fan would chatter
	decimalTolerance = 1e-9 // float slack when checking tenths
)

// unmatchedRoute is the metrics route label of a request no route matched.
const unmatchedRoute = "unmatched"

// otherMethod is the metrics method label of a request whose method isn't standard.
const otherMethod = "other"

// standardMethods are the methods counted under their own name in metrics.
var standardMethods = []string{
	http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
	http.MethodPatch, http.MethodDelete, http.MethodOptions,
}
