package polling_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/polling"
)

// A switch writes the Channel, reads every Channel back, and answers only
// what the card confirmed; each way it can fail has its own error.
func TestRelayCardSwitch(t *testing.T) {
	refused := &device.PollError{Code: device.ErrorModbusException, Cause: errors.New("illegal data value")}
	noAnswer := &device.PollError{Code: device.ErrorTimeout, Cause: errors.New("no answer")}
	allOff := make([]bool, device.RelayChannels)
	tests := map[string]struct {
		channel    int
		on         bool
		writeErr   error
		readBack   []bool // what the card reports after the write
		readErr    error
		wantOn     bool
		wantErr    error
		wantWrites []string
	}{
		"a confirmed switch answers the new state": {
			channel: 3, on: true, readBack: channelOn(3),
			wantOn: true, wantWrites: []string{"3 on"},
		},
		"a card that kept the old state is a read-back mismatch": {
			channel: 3, on: true, readBack: allOff,
			wantOn: false, wantErr: device.ErrReadbackMismatch, wantWrites: []string{"3 on"},
		},
		"a refused write is rejected": {
			channel: 3, on: true, writeErr: refused,
			wantErr: device.ErrRelayRejected, wantWrites: []string{"3 on"},
		},
		"an unanswered write is unreachable": {
			channel: 3, on: true, writeErr: noAnswer,
			wantErr: device.ErrRelayUnreachable, wantWrites: []string{"3 on"},
		},
		"an unanswered read-back is unreachable": {
			channel: 3, on: true, readErr: noAnswer,
			wantErr: device.ErrRelayUnreachable, wantWrites: []string{"3 on"},
		},
		"a Channel the card doesn't have is refused without writing": {
			channel: device.RelayChannels + 1, on: true,
			wantErr: device.ErrNoSuchChannel,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			client := &fakeRelayClient{states: allOff}
			card := runRelayCard(t, client)
			waitUntil(t, "the first Poll", func() bool { _, known := card.States(); return known })
			client.afterWrite(tc.writeErr, tc.readBack, tc.readErr)

			on, err := card.Switch(t.Context(), tc.channel, tc.on)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}
			if diff := cmp.Diff(tc.wantOn, on); diff != "" {
				t.Fatalf("confirmed state mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.wantWrites, client.written()); diff != "" {
				t.Fatalf("writes mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// Each Poll's outcome is recorded before the relay states it read are
// published: a status change reaches the consoles before the states that go
// with it (known once Online, unknown once the card stops answering).
func TestRelayCardPublishesStatusBeforeStates(t *testing.T) {
	client := &fakeRelayClient{states: channelOn(1)}
	pushes := &steps{}
	board := polling.NewStatusBoard([]device.Device{device.RelayCard}, tracingPublisher{pushes}, nopJournal{}, logger.Discard())
	card := polling.NewRelayCard(polling.RelayCardDeps{Client: client, Interval: pollInterval, Board: board, Publisher: tracingPublisher{pushes}, Log: logger.Discard()})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { card.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()

	waitUntil(t, "the card is Online", func() bool { return pushes.has("states known") })
	client.goDown()
	waitUntil(t, "the card stops answering", func() bool { return pushes.has("states unknown") })

	want := []string{"status online", "states known", "status degraded", "states unknown"}
	if diff := cmp.Diff(want, pushes.all()); diff != "" {
		t.Fatalf("push order mismatch (-want +got):\n%s", diff)
	}
}

// tracingPublisher records status and relay-state pushes in one order.
type tracingPublisher struct {
	trace *steps
}

func (p tracingPublisher) PublishStatus(h device.Health) error {
	p.trace.add("status " + string(h.Status))
	return nil
}

func (p tracingPublisher) PublishRelayStates(states []bool) error {
	if states == nil {
		p.trace.add("states unknown")
	} else {
		p.trace.add("states known")
	}
	return nil
}

// runRelayCard runs a relay card over client until the test ends.
func runRelayCard(t *testing.T, client *fakeRelayClient) *polling.RelayCard {
	t.Helper()
	board := polling.NewStatusBoard([]device.Device{device.RelayCard}, nopStatusPublisher{}, nopJournal{}, logger.Discard())
	card := polling.NewRelayCard(polling.RelayCardDeps{Client: client, Interval: pollInterval, Board: board, Publisher: nopRelayPublisher{}, Log: logger.Discard()})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { card.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	return card
}

// channelOn is every Channel off except channel.
func channelOn(channel int) []bool {
	states := make([]bool, device.RelayChannels)
	states[channel-1] = true
	return states
}

// fakeRelayClient is a relay card that answers Polls with states and, once
// told what a write does, answers the write and the read-back that follows.
type fakeRelayClient struct {
	mu       sync.Mutex
	states   []bool
	writeErr error
	readErr  error
	down     bool // every read fails, as if the card stopped answering
	writes   []string
}

// goDown makes every later read fail.
func (f *fakeRelayClient) goDown() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.down = true
}

// afterWrite sets what the next write returns and what reads return after it.
func (f *fakeRelayClient) afterWrite(writeErr error, readBack []bool, readErr error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.writeErr, f.readErr = writeErr, readErr
	if readBack != nil {
		f.states = readBack
	}
}

func (f *fakeRelayClient) ReadRelays(context.Context) ([]bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down {
		return nil, &device.PollError{Code: device.ErrorTimeout, Cause: errors.New("no answer")}
	}
	if f.readErr != nil && f.hasWritten() {
		return nil, f.readErr
	}
	return slices.Clone(f.states), nil
}

func (f *fakeRelayClient) WriteRelay(_ context.Context, channel int, on bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.writes = append(f.writes, writeLabel(channel, on))
	return f.writeErr
}

func (*fakeRelayClient) Close() {}

// hasWritten reports whether any write has been made (callers hold mu).
func (f *fakeRelayClient) hasWritten() bool {
	return len(f.writes) > 0
}

func (f *fakeRelayClient) written() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.writes)
}

// writeLabel names one write, e.g. "3 on".
func writeLabel(channel int, on bool) string {
	state := "off"
	if on {
		state = "on"
	}
	return strconv.Itoa(channel) + " " + state
}
