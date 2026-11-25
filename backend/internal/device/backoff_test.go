package device_test

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
)

func TestHealthNextPollIn(t *testing.T) {
	// The production rule: a 1 s poll interval; while failing, 1 s doubling
	// to 10 s, each wait jittered to between half and all of its ceiling.
	// random is pinned to its extremes.
	const interval = time.Second

	tests := map[string]struct {
		failures int // failed Polls in a row
		random   float64
		want     time.Duration
	}{
		"a healthy Device is Polled at the interval": {failures: 0, random: 0, want: time.Second},
		"jitter never touches the healthy interval":  {failures: 0, random: 1, want: time.Second},
		"first retry, least jitter":                  {failures: 1, random: 0, want: 500 * time.Millisecond},
		"first retry, most jitter":                   {failures: 1, random: 1, want: time.Second},
		"each further failure doubles the wait":      {failures: 3, random: 1, want: 4 * time.Second},
		"capped at 10 s":                             {failures: 5, random: 1, want: 10 * time.Second},
		"still capped long after, with least jitter": {failures: 40, random: 0, want: 5 * time.Second},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			h := device.NewHealth(measurement.DeviceSensor)
			for i := range tc.failures {
				h = h.After(device.PollOutcome{At: time.Unix(int64(i), 0), Err: device.ErrorTimeout})
			}

			got := h.NextPollIn(interval, func() float64 { return tc.random })

			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Fatalf("wait mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
