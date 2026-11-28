package journal_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/control"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/journal"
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
				Device: device.Sensor, Status: device.StatusDegraded, LastError: device.ErrorTimeout,
			},
			wantDetails: `{"from":"online","to":"degraded","last_error":"timeout"}`,
		},
		"a Device coming back Online keeps its last error for the record": {
			from: device.StatusOffline,
			health: device.Health{
				Device: device.RelayCard, Status: device.StatusOnline, LastError: device.ErrorConnectionFailed,
			},
			wantDetails: `{"from":"offline","to":"online","last_error":"connection_failed"}`,
		},
		"a first Poll that succeeds has no last error": {
			from:        device.StatusUnknown,
			health:      device.Health{Device: device.Sensor, Status: device.StatusOnline},
			wantDetails: `{"from":"unknown","to":"online","last_error":null}`,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			store := newGatedStore() // holds every write until released
			live := &recordingLive{}
			journal := journal.New(store, live, journalQueue, logger.Discard())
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
				Type: audit.TypeDeviceStatusChanged, Actor: audit.ActorSystem, Device: tc.health.Device,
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
	journal := journal.New(store, &recordingLive{}, 1, logger.Discard())
	runJournal(t, journal)
	t.Cleanup(store.release)

	done := make(chan struct{})
	go func() {
		for range 5 { // far more than the queue holds while the store is stuck
			journal.StatusChanged(device.StatusOnline, device.Health{Device: device.Sensor, Status: device.StatusDegraded})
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
func runJournal(t *testing.T, j *journal.Journal) {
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

// Each stored Event but a Device status change is logged once, after it is
// stored, with what the Event log holds: a status change has its own line
// (polling's "device status changed"), and an Event that failed to store
// is logged as that failure only.
func TestRecordedEventsAreLogged(t *testing.T) {
	at := time.Date(2026, 11, 28, 20, 13, 54, 0, time.UTC)
	fan := control.Fan{Channel: 1, Label: "Fan 1"}
	manual := control.Settings{Mode: control.ModeManual, Band: control.Band{Lower: 27, Upper: 30}}
	auto := control.Settings{Mode: control.ModeAuto, Band: control.Band{Lower: 27, Upper: 30}}
	tests := map[string]struct {
		event    audit.Event
		storeErr error
		want     []string // the event_recorded lines, as JSON
	}{
		"an operator's relay switch": {
			event: audit.RelaySwitched(at, audit.User("operator"), 2, "Heater", true),
			want: []string{`{"event_id":41,"type":"relay_switched","actor":"operator","device":"relay_card",
				"details":{"channel":2,"label":"Heater","on":true}}`},
		},
		"a relay switch that failed": {
			event: audit.RelaySwitchFailed(at, audit.User("operator"), 1, "Fan 1", true, "auto_control_active"),
			want: []string{`{"event_id":41,"type":"relay_switch_failed","actor":"operator","device":"relay_card",
				"details":{"channel":1,"label":"Fan 1","wanted":true,"error_code":"auto_control_active"}}`},
		},
		"Fan control switching a fan": {
			event: audit.FanAutoSwitched(at, "fan-1", fan, true, 30.5, 30),
			want: []string{`{"event_id":41,"type":"fan_auto_switched","actor":"system","device":"relay_card",
				"details":{"rule":"fan-1","channel":1,"label":"Fan 1","on":true,"temperature":30.5,"threshold":30}}`},
		},
		"a change to Fan control's settings": {
			event: audit.FanControlChanged(at, audit.User("operator"), "fan-1", manual, auto),
			want: []string{`{"event_id":41,"type":"fan_control_changed","actor":"operator","device":"relay_card",
				"details":{"rule":"fan-1","from":{"mode":"manual","lower":27,"upper":30},"to":{"mode":"auto","lower":27,"upper":30}}}`},
		},
		"a Device status change has its own line": {
			event: audit.DeviceStatusChanged(at, device.StatusOnline,
				device.Health{Device: device.Sensor, Status: device.StatusOffline, LastError: device.ErrorTimeout}),
			want: nil,
		},
		"an Event that failed to store": {
			event:    audit.FanAutoSwitched(at, "fan-1", fan, true, 30.5, 30),
			storeErr: errors.New("database down"),
			want:     nil,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			var logs bytes.Buffer
			store := &numberingStore{id: 41, err: tc.storeErr}
			journal := journal.New(store, &recordingLive{}, journalQueue,
				logger.New(&logs, logger.LevelInfo, logger.FormatJSON))

			_, _ = journal.Record(context.Background(), tc.event)

			if diff := cmp.Diff(tc.want, recordedLines(t, &logs), sameJSONText); diff != "" {
				t.Fatalf("event_recorded lines mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// numberingStore stores each Event with id, or fails with err.
type numberingStore struct {
	id  int64
	err error
}

func (s *numberingStore) Append(_ context.Context, e audit.Event) (audit.Event, error) {
	if s.err != nil {
		return audit.Event{}, s.err
	}
	e.ID = s.id
	return e, nil
}

// recordedLines returns each event_recorded line in logs, keeping only the
// Event's own fields (not time, level or message), as JSON.
func recordedLines(t *testing.T, logs *bytes.Buffer) []string {
	t.Helper()
	var lines []string
	for _, line := range bytes.Split(bytes.TrimSpace(logs.Bytes()), []byte("\n")) {
		var fields map[string]any
		if err := json.Unmarshal(line, &fields); err != nil || fields["event_name"] != "event_recorded" {
			continue
		}
		if fields["level"] != "INFO" || fields["msg"] != "event recorded" {
			t.Fatalf("event_recorded line has level %v, msg %v; want INFO, event recorded", fields["level"], fields["msg"])
		}
		for _, k := range []string{"time", "level", "msg", "event_name"} {
			delete(fields, k)
		}
		kept, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		lines = append(lines, string(kept))
	}
	return lines
}

// sameJSONText compares JSON texts by content.
var sameJSONText = cmp.Comparer(func(a, b string) bool {
	return cmp.Equal(json.RawMessage(a), json.RawMessage(b), sameJSON)
})
