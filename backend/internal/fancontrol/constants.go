package fancontrol

import (
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// retryAfter is how long Fan control waits after a failed switch before it
// tries again, so a stuck relay card can't add an Event every Poll.
const retryAfter = 10 * time.Second

// actTimeout bounds what Fan control does for the plant once it has
// decided (a switch and its Event, or recording a change), however long the
// caller who triggered it waits.
const actTimeout = 5 * time.Second

// Log events.
const (
	eventRecordFailed  logger.Event = "fan_control_record_failed"  // a Fan control Event could not be recorded
	eventPublishFailed logger.Event = "fan_control_publish_failed" // a settings change could not be pushed live
)

// DefaultSettings apply until Fan control is first saved: Auto, on above
// 30.0 °C, off below 27.0 °C.
var DefaultSettings = Settings{Mode: ModeAuto, Band: Band{Lower: 27, Upper: 30}}

// The Modes (part of the API contract).
const (
	ModeAuto   Mode = "auto"   // Fan control drives the fan Channel
	ModeManual Mode = "manual" // only people switch it
)

// The Actions Decide can return.
const (
	Leave   Action = iota // change nothing
	TurnOn                // switch the fan on
	TurnOff               // switch the fan off
)

// RuleFan1 is the id of the one Fan control rule (Sensor temperature → the
// fan Channel). A second zone would be a second rule.
const RuleFan1 = "fan-1"
