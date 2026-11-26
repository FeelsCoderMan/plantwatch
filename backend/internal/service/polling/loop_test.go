package polling_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/polling"
)

// The Loop Polls at once, then waits what the Device's health asks for: the
// interval while healthy, doubling while Polls fail; each outcome is recorded
// on the board, with the failure's code.
func TestLoopSchedule(t *testing.T) {
	timeout := &device.PollError{Code: device.ErrorTimeout, Cause: errors.New("no answer")}
	tests := map[string]struct {
		outcomes      []error // one per Poll
		wantPauses    []time.Duration
		wantStatuses  []device.Status // after each Poll
		wantLastError device.ErrorCode
	}{
		"a healthy Device is Polled every interval": {
			outcomes:     []error{nil, nil, nil},
			wantPauses:   []time.Duration{loopInterval, loopInterval, loopInterval},
			wantStatuses: []device.Status{device.StatusOnline, device.StatusOnline, device.StatusOnline},
		},
		"a failing Device is retried later and later, then goes Offline": {
			outcomes:      []error{timeout, timeout, timeout},
			wantPauses:    []time.Duration{loopInterval, 2 * loopInterval, 4 * loopInterval},
			wantStatuses:  []device.Status{device.StatusDegraded, device.StatusDegraded, device.StatusOffline},
			wantLastError: device.ErrorTimeout,
		},
		"a recovered Device is back on the interval": {
			outcomes:      []error{timeout, timeout, nil},
			wantPauses:    []time.Duration{loopInterval, 2 * loopInterval, loopInterval},
			wantStatuses:  []device.Status{device.StatusDegraded, device.StatusDegraded, device.StatusOnline},
			wantLastError: device.ErrorTimeout,
		},
		"an unclassified failure is a failed connection": {
			outcomes:      []error{errors.New("connection reset")},
			wantPauses:    []time.Duration{loopInterval},
			wantStatuses:  []device.Status{device.StatusDegraded},
			wantLastError: device.ErrorConnectionFailed,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			board := sensorBoard()
			var pauses []time.Duration
			var statuses []device.Status
			polls := 0
			loop := polling.Loop{
				Device:   device.Sensor,
				Interval: loopInterval,
				Board:    board,
				Log:      logger.Discard(),
				Random:   func() float64 { return 1 }, // the whole wait, no jitter
				Poll: func(context.Context) error {
					outcome := tc.outcomes[polls]
					polls++
					return outcome
				},
				After: func(d time.Duration) <-chan time.Time {
					pauses = append(pauses, d.Round(loopRounding))
					statuses = append(statuses, statusOf(board, device.Sensor))
					if polls == len(tc.outcomes) {
						cancel() // every outcome used: stop, with no Poll coming due
						return nil
					}
					return firedAt(time.Now())
				},
			}
			loop.Run(ctx)

			if diff := cmp.Diff(tc.wantPauses, pauses); diff != "" {
				t.Fatalf("pauses mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.wantStatuses, statuses); diff != "" {
				t.Fatalf("statuses mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.wantLastError, lastErrorOf(board, device.Sensor)); diff != "" {
				t.Fatalf("last error mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// A command handed to the Loop runs between Polls, never during one.
func TestLoopRunsCommandsBetweenPolls(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	trace := &steps{}
	release := make(chan struct{})
	commands := make(chan polling.Command)
	loop := polling.Loop{
		Device: device.Sensor, Interval: loopInterval, Board: sensorBoard(), Log: logger.Discard(),
		Commands: commands,
		Poll: func(context.Context) error {
			trace.add("poll started")
			<-release
			trace.add("poll ended")
			return nil
		},
		After: func(time.Duration) <-chan time.Time { return nil }, // the next Poll never comes due
	}
	done := make(chan struct{})
	go func() { loop.Run(ctx); close(done) }()
	waitUntil(t, "the first Poll starts", func() bool { return trace.has("poll started") })

	sent := make(chan struct{})
	go func() {
		commands <- func(context.Context) { trace.add("command") }
		close(sent)
	}()
	time.Sleep(commandHold)
	if trace.has("command") {
		t.Fatal("a command ran during a Poll")
	}
	close(release)
	<-sent
	waitUntil(t, "the command runs", func() bool { return trace.has("command") })
	cancel()
	<-done

	want := []string{"poll started", "poll ended", "command"}
	if diff := cmp.Diff(want, trace.all()); diff != "" {
		t.Fatalf("order mismatch (-want +got):\n%s", diff)
	}
}

// Once cancelled while waiting, the Loop returns and Polls no more.
func TestLoopStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	polls := 0
	var mu sync.Mutex
	loop := polling.Loop{
		Device: device.Sensor, Interval: loopInterval, Board: sensorBoard(), Log: logger.Discard(),
		Poll: func(context.Context) error {
			mu.Lock()
			defer mu.Unlock()
			polls++
			return nil
		},
		After: func(time.Duration) <-chan time.Time { return nil },
	}
	done := make(chan struct{})
	go func() { loop.Run(ctx); close(done) }()
	waitUntil(t, "the first Poll", func() bool { mu.Lock(); defer mu.Unlock(); return polls == 1 })
	cancel()
	select {
	case <-done:
	case <-time.After(shutdownDeadline):
		t.Fatal("Run did not return after cancel")
	}
	mu.Lock()
	defer mu.Unlock()
	if diff := cmp.Diff(1, polls); diff != "" {
		t.Fatalf("polls mismatch (-want +got):\n%s", diff)
	}
}

// firedAt is a timer channel that has already fired.
func firedAt(at time.Time) <-chan time.Time {
	ch := make(chan time.Time, 1)
	ch <- at
	return ch
}

// statusOf is d's status on board.
func statusOf(board *polling.StatusBoard, d device.Device) device.Status {
	h, _ := healthOf(board, d)
	return h.Status
}

// lastErrorOf is d's last error on board.
func lastErrorOf(board *polling.StatusBoard, d device.Device) device.ErrorCode {
	h, _ := healthOf(board, d)
	return h.LastError
}

// healthOf is d's health on board, if the board holds d.
func healthOf(board *polling.StatusBoard, d device.Device) (device.Health, bool) {
	for _, h := range board.All() {
		if h.Device == d {
			return h, true
		}
	}
	return device.Health{}, false
}

// steps records what happened, in order, from any goroutine.
type steps struct {
	mu   sync.Mutex
	list []string
}

func (s *steps) add(step string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = append(s.list, step)
}

func (s *steps) has(step string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Contains(s.list, step)
}

func (s *steps) all() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.list)
}
