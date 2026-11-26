package server

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/measurement"
)

// Every publication reaches every target, in order; a target that fails
// doesn't stop the others, and its failure is reported.
func TestFanOut(t *testing.T) {
	errConsoles := errors.New("consoles unavailable")
	tests := map[string]struct {
		publish func(f fanOut) error
		want    string
	}{
		"Measurements":    {publish: func(f fanOut) error { return f.Publish([]measurement.Measurement{{}}) }, want: "measurements"},
		"relay states":    {publish: func(f fanOut) error { return f.PublishRelayStates([]bool{true}) }, want: "relay states"},
		"an Event":        {publish: func(f fanOut) error { return f.PublishEvent(audit.Event{}) }, want: "event"},
		"a Device status": {publish: func(f fanOut) error { return f.PublishStatus(device.Health{}) }, want: "status"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			consoles := &recordingTarget{name: "consoles", err: errConsoles}
			metrics := &recordingTarget{name: "metrics"}

			err := tc.publish(fanOut{consoles, metrics})

			if !errors.Is(err, errConsoles) {
				t.Fatalf("error = %v, want the consoles' failure", err)
			}
			got := []string{consoles.got, metrics.got}
			if diff := cmp.Diff([]string{"consoles: " + tc.want, "metrics: " + tc.want}, got); diff != "" {
				t.Fatalf("publications mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// recordingTarget remembers the last publication it was handed, and fails
// every one with err.
type recordingTarget struct {
	name string
	err  error
	got  string
}

func (r *recordingTarget) took(what string) error {
	r.got = r.name + ": " + what
	return r.err
}

func (r *recordingTarget) Publish([]measurement.Measurement) error { return r.took("measurements") }
func (r *recordingTarget) PublishRelayStates([]bool) error         { return r.took("relay states") }
func (r *recordingTarget) PublishEvent(audit.Event) error          { return r.took("event") }
func (r *recordingTarget) PublishStatus(device.Health) error       { return r.took("status") }
