package polling

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// RelayClient reads and switches the relay card's Channels; Close ends its
// connection.
type RelayClient interface {
	ReadRelays(ctx context.Context) ([]bool, error)
	WriteRelay(ctx context.Context, channel int, on bool) error
	Close()
}

// RelayStatesPublisher hands the relay card's Channel states to live
// subscribers whenever they change; nil means unknown (the card isn't
// answering). It must not wait for them.
type RelayStatesPublisher interface {
	PublishRelayStates(states []bool) error
}

// RelayCard Polls the relay card's Channels and carries out Switch commands
// between Polls on the same Loop, so a write and a Poll never interleave.
type RelayCard struct {
	client    RelayClient
	interval  time.Duration
	board     *StatusBoard
	publisher RelayStatesPublisher
	log       *logger.Logger
	commands  chan Command

	polled []bool // the last Poll's read, published once its outcome is recorded (Loop goroutine only)

	mu     sync.Mutex
	states []bool // the last read Channel states; nil until the first read
}

// RelayCardDeps is what a RelayCard is built from (a parameter object: every
// field is required).
type RelayCardDeps struct {
	Client    RelayClient          // reads and switches the card
	Interval  time.Duration        // how often to Poll while healthy
	Board     *StatusBoard         // where each Poll's outcome is recorded
	Publisher RelayStatesPublisher // who hears of changed states
	Log       *logger.Logger
}

// NewRelayCard returns the relay card's poller; call Run.
func NewRelayCard(d RelayCardDeps) *RelayCard {
	return &RelayCard{
		client: d.Client, interval: d.Interval, board: d.Board, publisher: d.Publisher, log: d.Log,
		commands: make(chan Command),
	}
}

// States returns the Channel states last read from the card (Channel 1
// first); known is false until the first successful read.
func (r *RelayCard) States() (states []bool, known bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.states), r.states != nil
}

// Switch turns channel (1..device.RelayChannels) on or off, reads the
// Channels back, and returns the state the card confirmed. It fails with
// device.ErrNoSuchChannel, ErrRelayUnreachable, ErrRelayRejected or
// ErrReadbackMismatch. ctx bounds only the wait for the Loop to take the
// command: once handed over, the switch is seen through (each request bounded
// by the request timeout), so the answer is always what the card did.
func (r *RelayCard) Switch(ctx context.Context, channel int, on bool) (bool, error) {
	if !device.IsChannel(channel) {
		return false, device.ErrNoSuchChannel
	}
	reply := make(chan switchResult, 1)
	cmd := func(ctx context.Context) { reply <- r.carryOut(ctx, channel, on) }
	select {
	case r.commands <- cmd:
	case <-ctx.Done():
		return false, fmt.Errorf("%w: %w", device.ErrRelayUnreachable, ctx.Err())
	}
	result := <-reply // the Loop always runs a command it took
	return result.on, result.err
}

// Run Polls the card on the shared Loop, carrying out Switch commands
// between Polls, until ctx is cancelled; then it closes the connection.
func (r *RelayCard) Run(ctx context.Context) {
	defer r.client.Close()
	Loop{
		Device: device.RelayCard, Poll: r.poll, Recorded: r.settle,
		Interval: r.interval, Board: r.board, Log: r.log, Commands: r.commands,
	}.Run(ctx)
}

// switchResult is the confirmed state, or why there is none.
type switchResult struct {
	on  bool
	err error
}

// carryOut writes the Channel, reads every Channel back, and confirms the one written.
func (r *RelayCard) carryOut(ctx context.Context, channel int, on bool) switchResult {
	if err := r.client.WriteRelay(ctx, channel, on); err != nil {
		return switchResult{err: device.SwitchFailure(err)}
	}
	states, err := r.client.ReadRelays(ctx)
	if err != nil {
		return switchResult{err: device.SwitchFailure(err)}
	}
	r.keep(ctx, states)
	if confirmed, _ := device.ByChannel(states, channel); confirmed != on {
		return switchResult{on: confirmed, err: device.ErrReadbackMismatch}
	}
	return switchResult{on: on}
}

// poll reads every Channel once; settle publishes what it read.
func (r *RelayCard) poll(ctx context.Context) error {
	states, err := r.client.ReadRelays(ctx)
	r.polled = states
	return err
}

// settle acts on a Poll once its outcome is recorded, so a status change
// reaches the consoles before the states that go with it. While the card
// isn't answering its states are unknown, and that is pushed at once, so no
// screen keeps showing the last read states as if they were confirmed.
func (r *RelayCard) settle(ctx context.Context, err error) {
	if err == nil {
		r.keep(ctx, r.polled)
	} else {
		r.forget(ctx)
	}
}

// forget makes the states unknown and, if they were known, publishes that.
func (r *RelayCard) forget(ctx context.Context) {
	r.mu.Lock()
	wasKnown := r.states != nil
	r.states = nil
	r.mu.Unlock()
	if wasKnown {
		r.publish(ctx, nil)
	}
}

// keep stores states and, when they changed, publishes them.
func (r *RelayCard) keep(ctx context.Context, states []bool) {
	r.mu.Lock()
	changed := !slices.Equal(r.states, states)
	r.states = slices.Clone(states)
	r.mu.Unlock()
	if changed {
		r.publish(ctx, states)
	}
}

// publish hands states (nil: unknown) to live subscribers.
func (r *RelayCard) publish(ctx context.Context, states []bool) {
	if err := r.publisher.PublishRelayStates(states); err != nil {
		r.log.Error(ctx, eventRelayPublishFailed, "publishing relay states failed", err)
	}
}
