package device

import (
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// Log events.
const (
	eventDevicePollFailed    logger.Event = "device_poll_failed"           // debug: one Poll failed; the connection is reopened next time
	eventMeasurementsDropped logger.Event = "measurements_dropped"         // the channel was full, so a batch was discarded
	eventDeviceStatusChanged logger.Event = "device_status_changed"        // a Device's status changed (one record per change)
	eventStatusPublishFailed logger.Event = "device_status_publish_failed" // a status change could not be sent to live subscribers
	eventRelayPublishFailed  logger.Event = "relay_states_publish_failed"  // relay states could not be sent to live subscribers
	eventModbusClient        logger.Event = "modbus_client"                // the Modbus library's own messages, at debug
)

// Device statuses: the values clients see (GET /api/devices, device_status).
const (
	StatusUnknown  Status = "unknown"  // no Poll has finished yet
	StatusOnline   Status = "online"   // the last Poll succeeded
	StatusDegraded Status = "degraded" // a Poll failed, not yet Offline
	StatusOffline  Status = "offline"  // offlineAfterFailures Polls in a row failed
)

// maxRetryWait caps the wait between Polls of a failing Device, so a cleared
// Fault is noticed within about this long.
const maxRetryWait = 10 * time.Second

// offlineAfterFailures is how many failed Polls in a row make a Device Offline.
const offlineAfterFailures = 3

// Poll error codes: part of the API contract (last_error). Never rename or
// reuse one; list every one in the README.
const (
	ErrorTimeout           ErrorCode = "timeout"            // no answer within the request timeout
	ErrorConnectionFailed  ErrorCode = "connection_failed"  // couldn't connect, or the connection was dropped
	ErrorMalformedResponse ErrorCode = "malformed_response" // the answer wasn't a valid Modbus frame
	ErrorModbusException   ErrorCode = "modbus_exception"   // the Device refused the request
	ErrorOutOfRange        ErrorCode = "out_of_range"       // a value outside the Device's specified range
)

// Why a switch failed (part of the API contract: SwitchErrorCode).
const (
	codeRelayUnreachable ErrorCode = "relay_unreachable" // the relay card didn't answer (or too slowly)
	codeRelayRejected    ErrorCode = "relay_rejected"    // the relay card refused the write
	codeReadbackMismatch ErrorCode = "readback_mismatch" // the relay card answered, but didn't take the new state
)

// Statuses lists every Device status, in order of first appearance (a new
// slice each time: callers can't change the list).
func Statuses() []Status {
	return []Status{StatusUnknown, StatusOnline, StatusDegraded, StatusOffline}
}
