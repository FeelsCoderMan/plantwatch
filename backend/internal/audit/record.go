package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
)

// Recorder stores an Event now.
type Recorder interface {
	Record(ctx context.Context, e Event) (Event, error)
}

// Draft is an Event about to be recorded, its details not yet encoded.
type Draft struct {
	At      time.Time
	Type    Type
	Actor   string
	Device  measurement.Device
	Details any // encoded as JSON (see details.go)
}

// Record encodes d's details and stores the Event with rec.
func Record(ctx context.Context, rec Recorder, d Draft) error {
	body, err := json.Marshal(d.Details)
	if err != nil {
		return fmt.Errorf("encode %s details: %w", d.Type, err)
	}
	_, err = rec.Record(ctx, Event{At: d.At, Type: d.Type, Actor: d.Actor, Device: d.Device, Details: body})
	return err
}
