// Package audit is the domain model of the Event log: what happened, when,
// to which Device, who caused it (the Actor), and each Event type's details.
// It has no storage or transport concerns.
package audit

import (
	"encoding/json"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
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
	Device  device.Device
	Details json.RawMessage
}
