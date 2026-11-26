package device

import "time"

// The plant's Devices.
const (
	Sensor    Device = "sensor"     // the temperature/humidity Sensor
	RelayCard Device = "relay_card" // the 8-Channel Relay card
)

// The Sensor's specified measuring range.
const (
	sensorMinTemperature = -40.0 // °C
	sensorMaxTemperature = 125.0 // °C
	sensorMinHumidity    = 0.0   // % RH
	sensorMaxHumidity    = 100.0 // % RH
)

// RelayChannels is how many Channels the relay card has (Channel 1 to 8).
const RelayChannels = 8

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
