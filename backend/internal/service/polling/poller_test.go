package polling_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/adapter/modbusclient"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/polling"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/testutil"
)

func TestSensor_Poll(t *testing.T) {
	tests := map[string]struct {
		pollUnitID uint8
		want       []measurement.Measurement // nil = no batch expected
	}{
		"decodes the Sensor's registers into one batch": {
			pollUnitID: simUnitID,
			want: []measurement.Measurement{
				{Device: device.Sensor, Quantity: measurement.QuantityTemperature, Value: 26.5},
				{Device: device.Sensor, Quantity: measurement.QuantityHumidity, Value: 55},
			},
		},
		"wrong unit ID yields nothing": {
			pollUnitID: simUnitID + 1,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			addr := testutil.StartSensorSimulator(t, simUnitID)
			out := make(chan []measurement.Measurement, 1)
			before := time.Now().UTC()

			runPoller(t, modbusclient.Endpoint{Host: "127.0.0.1", Port: testutil.SplitPort(t, addr), UnitID: tc.pollUnitID, Timeout: requestTimeout}, out, sensorBoard())

			got, ok := receive(out, 3*pollInterval)
			if tc.want == nil {
				if ok {
					t.Fatalf("want no batch, got %+v", got)
				}
				return
			}
			if !ok {
				t.Fatal("no batch arrived")
			}
			if diff := cmp.Diff(tc.want, got, cmpopts.IgnoreFields(measurement.Measurement{}, "MeasuredAt")); diff != "" {
				t.Fatalf("batch mismatch (-want +got):\n%s", diff)
			}
			assertSharedRecentUTCTimestamp(t, got, before)
		})
	}
}

// runPoller runs a Sensor poller against ep, feeding out and reporting to
// board, until the test ends.
func runPoller(t *testing.T, ep modbusclient.Endpoint, out chan<- []measurement.Measurement, board *polling.StatusBoard) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	poller := polling.NewSensor(polling.SensorDeps{Client: modbusclient.NewSensor(ep), Interval: pollInterval, Out: out, Temperatures: polling.DiscardTemperatures, Board: board, Log: logger.Discard()})
	go func() { poller.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
}

// receive waits up to wait for a batch.
func receive(in <-chan []measurement.Measurement, wait time.Duration) ([]measurement.Measurement, bool) {
	select {
	case b := <-in:
		return b, true
	case <-time.After(wait):
		return nil, false
	}
}

// assertSharedRecentUTCTimestamp checks every Measurement in the batch carries
// the same UTC timestamp, taken no earlier than before.
func assertSharedRecentUTCTimestamp(t *testing.T, batch []measurement.Measurement, before time.Time) {
	t.Helper()
	first := batch[0].MeasuredAt
	if first.Location() != time.UTC || first.Before(before) {
		t.Fatalf("timestamp %v: want UTC, not before %v", first, before)
	}
	for _, m := range batch {
		if !m.MeasuredAt.Equal(first) {
			t.Fatalf("timestamps differ within one Poll: %v vs %v", m.MeasuredAt, first)
		}
	}
}
