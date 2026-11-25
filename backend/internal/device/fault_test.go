package device_test

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/sim"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/testutil"
)

// Each Fault, set on the proxy in front of a real Sensor, is seen by the
// backend's own Poll code as the documented error code.
func TestFaultsAsSeenByAPoll(t *testing.T) {
	tests := map[string]struct {
		fault         sim.Fault
		wantStatus    device.Status
		wantLastError device.ErrorCode
	}{
		"no Fault reads fine": {
			fault:      sim.Fault{Mode: sim.FaultNone},
			wantStatus: device.StatusOnline,
		},
		"a dropped connection": {
			fault:         sim.Fault{Mode: sim.FaultDrop},
			wantStatus:    device.StatusDegraded,
			wantLastError: device.ErrorConnectionFailed,
		},
		"a response held back past the request timeout": {
			fault:         sim.Fault{Mode: sim.FaultDelay, Delay: longDelay},
			wantStatus:    device.StatusDegraded,
			wantLastError: device.ErrorTimeout,
		},
		"a response held back briefly still reads fine": {
			fault:      sim.Fault{Mode: sim.FaultDelay, Delay: shortDelay},
			wantStatus: device.StatusOnline,
		},
		"a malformed response": {
			fault:         sim.Fault{Mode: sim.FaultCorrupt},
			wantStatus:    device.StatusDegraded,
			wantLastError: device.ErrorMalformedResponse,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			addr, proxy := testutil.StartFaultySensorSimulator(t, simUnitID)
			proxy.SetFault(tc.fault)
			board := sensorBoard()

			runCountingPoller(t, device.Endpoint{Host: "127.0.0.1", Port: testutil.SplitPort(t, addr), UnitID: simUnitID}, board)
			got := firstPolled(t, board)

			if diff := cmp.Diff(tc.wantStatus, got.Status); diff != "" {
				t.Fatalf("status mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.wantLastError, got.LastError); diff != "" {
				t.Fatalf("last error mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// firstPolled waits for the Sensor's first Poll to finish and returns its health.
func firstPolled(t *testing.T, board *device.StatusBoard) device.Health {
	t.Helper()
	waitUntil(t, "the first Poll finished", func() bool {
		return sensorHealth(t, board).Status != device.StatusUnknown
	})
	return sensorHealth(t, board)
}

// waitUntil waits up to statusWait for done to hold, failing the test if it never does.
func waitUntil(t *testing.T, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(statusWait)
	for time.Now().Before(deadline) {
		if done() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("timed out waiting until %s", what)
}

// sensorHealth is the Sensor's entry on the board.
func sensorHealth(t *testing.T, board *device.StatusBoard) device.Health {
	t.Helper()
	for _, h := range board.All() {
		if h.Device == measurement.DeviceSensor {
			return h
		}
	}
	t.Fatal("the board has no Sensor")
	return device.Health{}
}

// nopJournal accepts every status change and records nothing.
type nopJournal struct{}

func (nopJournal) StatusChanged(device.Status, device.Health) {}

// nopStatusPublisher accepts every transition and does nothing with it.
type nopStatusPublisher struct{}

func (nopStatusPublisher) PublishStatus(device.Health) error { return nil }

// sensorBoard is a board for the Sensor alone, publishing nowhere.
func sensorBoard() *device.StatusBoard {
	return device.NewStatusBoard([]measurement.Device{measurement.DeviceSensor}, nopStatusPublisher{}, nopJournal{}, logger.Discard())
}
