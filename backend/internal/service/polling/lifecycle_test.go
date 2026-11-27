package polling_test

import (
	"bytes"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/adapter/modbusclient"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/polling"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/simulator"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/testutil"
)

// A Fault takes the Sensor Degraded, then Offline, while the poller keeps
// trying and hands nothing on; clearing it brings the Sensor back by itself.
func TestPollerThroughAFault(t *testing.T) {
	addr, proxy := testutil.StartFaultySensorSimulator(t, simUnitID)
	transitions := &recordingPublisher{}
	journal := &recordingJournal{}
	logs := &syncBuffer{}
	board := polling.NewStatusBoard([]device.Device{device.Sensor}, transitions, journal,
		logger.New(logs, logger.LevelInfo, logger.FormatJSON))
	batches := runCountingPoller(t, modbusclient.Endpoint{Host: "127.0.0.1", Port: testutil.SplitPort(t, addr), UnitID: simUnitID, Timeout: requestTimeout}, board)

	waitForStatus(t, board, device.StatusOnline)
	proxy.SetFault(simulator.Fault{Mode: simulator.FaultDrop})
	waitForStatus(t, board, device.StatusOffline)
	before := batches.count()
	time.Sleep(faultHold) // still faulted: the poller keeps retrying
	if diff := cmp.Diff(before, batches.count()); diff != "" {
		t.Fatalf("batches handed on while faulted (-want +got):\n%s", diff)
	}
	proxy.SetFault(simulator.Fault{Mode: simulator.FaultNone})
	waitForStatus(t, board, device.StatusOnline)
	waitForMoreBatches(t, batches, before)

	want := []device.Status{device.StatusOnline, device.StatusDegraded, device.StatusOffline, device.StatusOnline}
	// The board publishes just after it stores a change: give the last one a moment.
	waitUntil(t, "every transition is published", func() bool { return transitions.published(len(want)) })
	if diff := cmp.Diff(want, transitions.statuses()); diff != "" {
		t.Fatalf("published transitions mismatch (-want +got):\n%s", diff)
	}
	// Each change also goes to the Event log, with the status it left.
	wantChanges := []string{"unknown→online", "online→degraded", "degraded→offline", "offline→online"}
	if diff := cmp.Diff(wantChanges, journal.changes()); diff != "" {
		t.Fatalf("journalled changes mismatch (-want +got):\n%s", diff)
	}
	// The record of going Offline says why in full, not just the code.
	offline := logLine(t, logs, `"to":"offline"`)
	if !saysWhyInFull(offline) {
		t.Fatalf("offline record lacks the error: %s", offline)
	}
}

// A reading outside the Sensor's specified range is a failed Poll, and is
// never handed on to be stored.
func TestPollerRejectsImpossibleReadings(t *testing.T) {
	tests := map[string]struct {
		reading       simulator.SensorState
		wantStatus    device.Status
		wantLastError device.ErrorCode
		wantBatches   int // handed on by the first Poll
	}{
		"hotter than the Sensor can measure": {
			reading:       simulator.SensorState{Temperature: 125.1, Humidity: 50},
			wantStatus:    device.StatusDegraded,
			wantLastError: device.ErrorOutOfRange,
		},
		"colder than the Sensor can measure": {
			reading:       simulator.SensorState{Temperature: -40.1, Humidity: 50},
			wantStatus:    device.StatusDegraded,
			wantLastError: device.ErrorOutOfRange,
		},
		"more than 100 % humidity": {
			reading:       simulator.SensorState{Temperature: 20, Humidity: 100.1},
			wantStatus:    device.StatusDegraded,
			wantLastError: device.ErrorOutOfRange,
		},
		"the edges of the range are fine": {
			reading:     simulator.SensorState{Temperature: 125, Humidity: 100},
			wantStatus:  device.StatusOnline,
			wantBatches: 1,
		},
		"the other edges too": {
			reading:     simulator.SensorState{Temperature: -40, Humidity: 0},
			wantStatus:  device.StatusOnline,
			wantBatches: 1,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			addr := testutil.StartSensorSimulatorAt(t, simUnitID, tc.reading)
			board := sensorBoard()
			batches := runCountingPoller(t, modbusclient.Endpoint{Host: "127.0.0.1", Port: testutil.SplitPort(t, addr), UnitID: simUnitID, Timeout: requestTimeout}, board)

			got := firstPolled(t, board)

			if diff := cmp.Diff(tc.wantStatus, got.Status); diff != "" {
				t.Fatalf("status mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.wantLastError, got.LastError); diff != "" {
				t.Fatalf("last error mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.wantBatches, batchesAfterFirstPoll(batches)); diff != "" {
				t.Fatalf("batches handed on mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// saysWhyInFull reports whether a status record carries both the error code
// and the full error.
func saysWhyInFull(record string) bool {
	return strings.Contains(record, `"last_error":"connection_failed"`) && strings.Contains(record, `"error":"`)
}

// syncBuffer is a log sink safe to write from pollers and read from the test.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

// logLine returns the one log line containing want.
func logLine(t *testing.T, logs *syncBuffer, want string) string {
	t.Helper()
	logs.mu.Lock()
	defer logs.mu.Unlock()
	for line := range strings.Lines(logs.buf.String()) {
		if strings.Contains(line, want) {
			return line
		}
	}
	t.Fatalf("no log line containing %s", want)
	return ""
}

// batchesAfterFirstPoll is how many batches the first Poll handed on: the
// count once that Poll's batch, if any, has had time to arrive.
func batchesAfterFirstPoll(batches *batchCounter) int {
	time.Sleep(pollInterval / 2) // before the second Poll is due
	return min(batches.count(), 1)
}

// batchCounter counts the batches a poller hands on.
type batchCounter struct {
	mu sync.Mutex
	n  int
}

func (b *batchCounter) count() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.n
}

// runCountingPoller runs a Sensor poller reporting to board until the test
// ends, counting the batches it hands on.
func runCountingPoller(t *testing.T, ep modbusclient.Endpoint, board *polling.StatusBoard) *batchCounter {
	t.Helper()
	counter := &batchCounter{}
	out := make(chan []measurement.Measurement, 1)
	drained := make(chan struct{})
	go func() {
		for range out {
			counter.mu.Lock()
			counter.n++
			counter.mu.Unlock()
		}
		close(drained)
	}()
	t.Cleanup(func() { close(out); <-drained }) // runs after the poller has stopped
	runPoller(t, ep, out, board)
	return counter
}

// waitForStatus waits until the Sensor's status is want.
func waitForStatus(t *testing.T, board *polling.StatusBoard, want device.Status) {
	t.Helper()
	waitUntil(t, "the Sensor is "+string(want), func() bool { return sensorHealth(t, board).Status == want })
}

// waitForMoreBatches waits until more than n batches have been handed on.
func waitForMoreBatches(t *testing.T, batches *batchCounter, n int) {
	t.Helper()
	waitUntil(t, "batches arrive again", func() bool { return batches.count() > n })
}

// recordingJournal keeps every status change it is told of, as "from→to".
type recordingJournal struct {
	mu   sync.Mutex
	seen []string
}

func (r *recordingJournal) StatusChanged(from device.Status, h device.Health) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seen = append(r.seen, string(from)+"→"+string(h.Status))
}

func (r *recordingJournal) changes() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.seen...)
}

// recordingPublisher keeps every published transition's status, in order.
type recordingPublisher struct {
	mu   sync.Mutex
	seen []device.Status
}

func (r *recordingPublisher) PublishStatus(h device.Health) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seen = append(r.seen, h.Status)
	return nil
}

// published reports whether at least n transitions have been published.
func (r *recordingPublisher) published(n int) bool {
	return len(r.statuses()) >= n
}

func (r *recordingPublisher) statuses() []device.Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]device.Status(nil), r.seen...)
}
