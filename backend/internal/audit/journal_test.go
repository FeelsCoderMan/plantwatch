package audit_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// A Device status change becomes a device_status_changed Event by the system,
// queued so the board never waits for the database; once written it is also
// pushed live.
func TestStatusChangesBecomeEvents(t *testing.T) {
	tests := map[string]struct {
		from        device.Status
		health      device.Health
		wantDetails string
	}{
		"a Device going Degraded, with why": {
			from: device.StatusOnline,
			health: device.Health{
				Device: measurement.DeviceSensor, Status: device.StatusDegraded, LastError: device.ErrorTimeout,
			},
			wantDetails: `{"from":"online","to":"degraded","last_error":"timeout"}`,
		},
		"a Device coming back Online keeps its last error for the record": {
			from: device.StatusOffline,
			health: device.Health{
				Device: measurement.DeviceRelayCard, Status: device.StatusOnline, LastError: device.ErrorConnectionFailed,
			},
			wantDetails: `{"from":"offline","to":"online","last_error":"connection_failed"}`,
		},
		"a first Poll that succeeds has no last error": {
			from:        device.StatusUnknown,
			health:      device.Health{Device: measurement.DeviceSensor, Status: device.StatusOnline},
			wantDetails: `{"from":"unknown","to":"online","last_error":null}`,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			store := newGatedStore() // holds every write until released
			live := &recordingLive{}
			journal := audit.NewJournal(store, live, journalQueue, logger.Discard())
			runJournal(t, journal)

			returned := make(chan struct{})
			go func() { journal.StatusChanged(tc.from, tc.health); close(returned) }()
			select {
			case <-returned:
			case <-time.After(callDeadline):
				t.Fatal("StatusChanged waited for the database")
			}
			store.release()

			want := audit.Event{
				Type: audit.DeviceStatusChanged, Actor: audit.ActorSystem, Device: tc.health.Device,
				Details: json.RawMessage(tc.wantDetails),
			}
			got := store.waitForOne(t)
			ignore := cmpopts.IgnoreFields(audit.Event{}, "ID", "At")
			if diff := cmp.Diff(want, got, ignore, sameJSON); diff != "" {
				t.Fatalf("stored Event mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff([]audit.Event{want}, live.waitForOne(t), ignore, sameJSON); diff != "" {
				t.Fatalf("pushed Event mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// A full queue drops the status Event rather than block the board.
func TestAFullQueueNeverBlocks(t *testing.T) {
	store := newGatedStore() // never released: nothing drains
	journal := audit.NewJournal(store, &recordingLive{}, 1, logger.Discard())
	runJournal(t, journal)
	t.Cleanup(store.release)

	done := make(chan struct{})
	go func() {
		for range 5 { // far more than the queue holds while the store is stuck
			journal.StatusChanged(device.StatusOnline, device.Health{Device: measurement.DeviceSensor, Status: device.StatusDegraded})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(callDeadline):
		t.Fatal("StatusChanged blocked on a full queue")
	}
}

// runJournal runs the journal's writer until the test ends.
func runJournal(t *testing.T, j *audit.Journal) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { j.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
}

// gatedStore appends Events only once released.
type gatedStore struct {
	gate     chan struct{}
	once     sync.Once
	appended chan audit.Event
}

func newGatedStore() *gatedStore {
	return &gatedStore{gate: make(chan struct{}), appended: make(chan audit.Event, 16)}
}

func (s *gatedStore) release() { s.once.Do(func() { close(s.gate) }) }

func (s *gatedStore) Append(ctx context.Context, e audit.Event) (audit.Event, error) {
	select {
	case <-s.gate:
	case <-ctx.Done():
		return audit.Event{}, ctx.Err()
	}
	s.appended <- e
	return e, nil
}

func (s *gatedStore) waitForOne(t *testing.T) audit.Event {
	t.Helper()
	select {
	case e := <-s.appended:
		return e
	case <-time.After(callDeadline):
		t.Fatal("no Event was stored")
		return audit.Event{}
	}
}

// recordingLive keeps every Event pushed live.
type recordingLive struct {
	mu   sync.Mutex
	seen []audit.Event
}

func (r *recordingLive) PublishEvent(e audit.Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seen = append(r.seen, e)
	return nil
}

func (r *recordingLive) waitForOne(t *testing.T) []audit.Event {
	t.Helper()
	deadline := time.Now().Add(callDeadline)
	for time.Now().Before(deadline) {
		r.mu.Lock()
		got := append([]audit.Event(nil), r.seen...)
		r.mu.Unlock()
		if len(got) > 0 {
			return got
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("no Event was pushed live")
	return nil
}

// sameJSON compares JSON documents by content.
var sameJSON = cmp.Comparer(func(a, b json.RawMessage) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && cmp.Equal(x, y)
})
