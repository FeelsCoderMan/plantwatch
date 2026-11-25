// Package audit is the Event log's vocabulary: what happened, when, to which
// Device, and who caused it. It has no storage or transport concerns.
package audit

import (
	"encoding/json"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
)

// Type names what kind of Event happened. Part of the API contract.
type Type string

// Event is one recorded happening worth auditing. Details' shape depends on
// Type (see the README's Event types).
type Event struct {
	ID      int64
	At      time.Time
	Type    Type
	Actor   string // a User's username, or ActorSystem
	Device  measurement.Device
	Details json.RawMessage
}
