package simulator

import (
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/apperror"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// Sensor walk bounds and step limits (18–35 °C, 30–80 % RH).
const (
	minTemperature     = 18.0 // °C
	maxTemperature     = 35.0 // °C
	minHumidity        = 30.0 // % RH
	maxHumidity        = 80.0 // % RH
	maxTemperatureStep = 0.2  // largest temperature change per tick, °C
	maxHumidityStep    = 0.5  // largest humidity change per tick, % RH
)

// Where the Sensor's walk starts: the middle of each range.
const (
	SensorStartTemperature = (minTemperature + maxTemperature) / 2 // 26.5 °C
	SensorStartHumidity    = (minHumidity + maxHumidity) / 2       // 55 % RH
)

// Modbus server limits for each simulated Device.
const (
	idleClientTimeout = 30 * time.Second // a client idle this long is disconnected
	maxClients        = 5                // the backend plus the occasional mbpoll
)

// Fault modes (ADR 0008). The names are part of the admin API.
const (
	FaultNone    FaultMode = "none"    // pass everything through
	FaultDrop    FaultMode = "drop"    // close each connection instead of forwarding its next response
	FaultDelay   FaultMode = "delay"   // hold each response back by Fault.Delay
	FaultCorrupt FaultMode = "corrupt" // break each response's function code
)

// Modbus TCP framing, as the fault proxy reads it.
const (
	mbapHeaderLength    = 7    // transaction ID (2), protocol ID (2), length (2), unit ID (1)
	mbapLengthOffset    = 4    // where the 2-byte length field starts
	functionCodeOffset  = 7    // the PDU's first byte, right after the header
	corruptFunctionCode = 0x00 // not a Modbus function code: clients reject the frame
)

// Delay mode limits: the default, and the range the admin API accepts.
const (
	defaultDelay = 2 * time.Second  // longer than the backend's 500 ms request timeout
	minDelay     = time.Millisecond // shorter means nothing
	maxDelay     = 60 * time.Second // longer would only look like a hang
)

// maxRampRate is the fastest a temperature ramp may move, °C per second:
// faster than a room ever changes, and Polls a second apart would see
// little of it.
const maxRampRate = 5.0

// Admin API fields and error codes (400). Part of the admin API contract.
const (
	fieldMode      = "mode"       // the Fault or drive mode
	fieldDelayMs   = "delay_ms"   // the delay, in milliseconds
	fieldValue     = "value"      // a held temperature, °C
	fieldTo        = "to"         // a ramp's target, °C
	fieldPerSecond = "per_second" // a ramp's rate, °C per second

	codeRequired     apperror.Code = "required"      // a required field is missing
	codeInvalidMode  apperror.Code = "invalid_mode"  // not a mode the endpoint knows
	codeOutOfRange   apperror.Code = "out_of_range"  // a temperature outside the Sensor's 18–35 °C
	codeInvalidRate  apperror.Code = "invalid_rate"  // a ramp rate that isn't positive, or above maxRampRate
	codeInvalidDelay apperror.Code = "invalid_delay" // outside 1 ms–60 s, or given for a mode that doesn't delay
	codeInvalidJSON  apperror.Code = "invalid_json"  // the body isn't a JSON object
)

// Log events.
const (
	eventModbusServer logger.Event = "modbus_server" // the Modbus library's own messages
	eventAdminRequest logger.Event = "http_request"  // one record per admin API request
)
