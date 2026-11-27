package polling_test

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/adapter/modbusclient"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/polling"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/simulator"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/testutil"
)

// Each Fault, set on the proxy in front of a real Sensor, is seen by the
// backend's own Poll code as the documented error code.
func TestFaultsAsSeenByAPoll(t *testing.T) {
	tests := map[string]struct {
		fault         simulator.Fault
		wantStatus    device.Status
		wantLastError device.ErrorCode
	}{
		"no Fault reads fine": {
			fault:      simulator.Fault{Mode: simulator.FaultNone},
			wantStatus: device.StatusOnline,
		},
		"a dropped connection": {
			fault:         simulator.Fault{Mode: simulator.FaultDrop},
			wantStatus:    device.StatusDegraded,
			wantLastError: device.ErrorConnectionFailed,
		},
		"a response held back past the request timeout": {
			fault:         simulator.Fault{Mode: simulator.FaultDelay, Delay: longDelay},
			wantStatus:    device.StatusDegraded,
			wantLastError: device.ErrorTimeout,
		},
		"a response held back briefly still reads fine": {
			fault:      simulator.Fault{Mode: simulator.FaultDelay, Delay: shortDelay},
			wantStatus: device.StatusOnline,
		},
		"a malformed response": {
			fault:         simulator.Fault{Mode: simulator.FaultCorrupt},
			wantStatus:    device.StatusDegraded,
			wantLastError: device.ErrorMalformedResponse,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			addr, proxy := testutil.StartFaultySensorSimulator(t, simUnitID)
			proxy.SetFault(tc.fault)
			board := sensorBoard()

			runCountingPoller(t, modbusclient.Endpoint{Host: "127.0.0.1", Port: testutil.SplitPort(t, addr), UnitID: simUnitID, Timeout: requestTimeout}, board)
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
func firstPolled(t *testing.T, board *polling.StatusBoard) device.Health {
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
func sensorHealth(t *testing.T, board *polling.StatusBoard) device.Health {
	t.Helper()
	for _, h := range board.All() {
		if h.Device == device.Sensor {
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
func sensorBoard() *polling.StatusBoard {
	return polling.NewStatusBoard([]device.Device{device.Sensor}, nopStatusPublisher{}, nopJournal{}, logger.Discard())
}
