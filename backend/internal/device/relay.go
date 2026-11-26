package device

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/registers"
)

// RelayStatesPublisher hands the relay card's Channel states to live
// subscribers whenever they change; nil means unknown (the card isn't
// answering). It must not wait for them.
type RelayStatesPublisher interface {
	PublishRelayStates(states []bool) error
}

// RelayPoller Polls the relay card's coils, reporting each Poll's outcome to
// the board, and carries out Switch commands between Polls on the same
// connection, so a write and a Poll never interleave.
type RelayPoller struct {
	endpoint  Endpoint
	timing    PollTiming
	board     *StatusBoard
	publisher RelayStatesPublisher
	log       *logger.Logger
	commands  chan switchCommand

	mu     sync.Mutex
	states []bool // the last read Channel states; nil until the first read
}

// NewRelayPoller returns a poller for the relay card at endpoint; call Run.
func NewRelayPoller(endpoint Endpoint, timing PollTiming, board *StatusBoard, publisher RelayStatesPublisher, log *logger.Logger) *RelayPoller {
	return &RelayPoller{
		endpoint: endpoint, timing: timing, board: board, publisher: publisher, log: log,
		commands: make(chan switchCommand),
	}
}

// States returns the Channel states last read from the card (Channel 1
// first); known is false until the first successful read.
func (p *RelayPoller) States() (states []bool, known bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.states), p.states != nil
}

// Switch turns channel (1..RelayChannels) on or off, reads the coil back,
// and returns the state the card confirmed. It fails with ErrNoSuchChannel,
// ErrRelayUnreachable, ErrRelayRejected or ErrReadbackMismatch. ctx bounds
// only the wait for the poller to take the command: once handed over, the
// switch is seen through (each request bounded by the request timeout), so
// the answer is always what the card did, never a guess.
func (p *RelayPoller) Switch(ctx context.Context, channel int, on bool) (bool, error) {
	coil, ok := coilOf(channel)
	if !ok {
		return false, ErrNoSuchChannel
	}
	reply := make(chan switchResult, 1)
	select {
	case p.commands <- switchCommand{coil: coil, on: on, reply: reply}:
	case <-ctx.Done():
		return false, fmt.Errorf("%w: %w", ErrRelayUnreachable, ctx.Err())
	}
	r := <-reply // Run always replies to a command it took
	return r.on, r.err
}

// Run Polls immediately, then as the card's health asks (the interval while
// healthy, backing off while failing), carrying out Switch commands in
// between, until ctx is cancelled; then it closes the connection.
func (p *RelayPoller) Run(ctx context.Context) {
	conn := newConnection(p.endpoint, p.timing.Timeout, p.log)
	defer conn.close()

	next := time.Now()
	for {
		timer := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case cmd := <-p.commands:
			timer.Stop()
			cmd.reply <- p.carryOut(ctx, conn, cmd)
		case <-timer.C:
			started := time.Now()
			health := p.poll(ctx, conn)
			next = started.Add(health.NextPollIn(p.timing.Interval, rand.Float64))
		}
	}
}

// switchCommand asks Run to set one coil and report back.
type switchCommand struct {
	coil  uint16
	on    bool
	reply chan<- switchResult
}

// switchResult is the confirmed state, or why there is none.
type switchResult struct {
	on  bool
	err error
}

// carryOut writes the coil, reads every coil back, and confirms the one written.
func (p *RelayPoller) carryOut(ctx context.Context, conn *connection, cmd switchCommand) switchResult {
	if err := conn.writeCoil(ctx, cmd.coil, cmd.on); err != nil {
		return switchResult{err: switchFailure(err)}
	}
	states, err := conn.readCoils(ctx, registers.RelayFirstCoil, registers.RelayChannels)
	if err != nil {
		return switchResult{err: switchFailure(err)}
	}
	p.keep(ctx, states)
	if confirmed, _ := coilState(states, cmd.coil); confirmed != cmd.on {
		return switchResult{on: confirmed, err: ErrReadbackMismatch}
	}
	return switchResult{on: cmd.on}
}

// poll reads every coil once and records the outcome. While the card isn't
// Online its states are unknown, and that is pushed at once, so no screen
// keeps showing the last read states as if they were confirmed.
func (p *RelayPoller) poll(ctx context.Context, conn *connection) Health {
	started := time.Now()
	states, err := conn.readCoils(ctx, registers.RelayFirstCoil, registers.RelayChannels)
	at := time.Now().UTC()
	if isShuttingDown(ctx) {
		return Health{}
	}
	health := recordPoll(ctx, p.board, p.log, measurement.DeviceRelayCard, pollSpan{started: started, ended: at}, err)
	if err == nil {
		p.keep(ctx, states)
	} else {
		p.forget(ctx)
	}
	return health
}

// forget makes the states unknown and, if they were known, publishes that.
func (p *RelayPoller) forget(ctx context.Context) {
	p.mu.Lock()
	wasKnown := p.states != nil
	p.states = nil
	p.mu.Unlock()
	if wasKnown {
		p.publish(ctx, nil)
	}
}

// keep stores states and, when they changed, publishes them.
func (p *RelayPoller) keep(ctx context.Context, states []bool) {
	p.mu.Lock()
	changed := !slices.Equal(p.states, states)
	p.states = slices.Clone(states)
	p.mu.Unlock()
	if changed {
		p.publish(ctx, states)
	}
}

// publish hands states (nil: unknown) to live subscribers.
func (p *RelayPoller) publish(ctx context.Context, states []bool) {
	if err := p.publisher.PublishRelayStates(states); err != nil {
		p.log.Error(ctx, eventRelayPublishFailed, "publishing relay states failed", err)
	}
}

// coilOf is channel's coil, if the card has that Channel.
func coilOf(channel int) (uint16, bool) {
	if channel < 1 || channel > registers.RelayChannels {
		return 0, false
	}
	return registers.RelayFirstCoil + uint16(channel-1), true //nolint:gosec // range-checked just above
}

// coilState is the state of coil within states read from the first coil.
func coilState(states []bool, coil uint16) (bool, bool) {
	i := int(coil - registers.RelayFirstCoil)
	if i >= len(states) {
		return false, false
	}
	return states[i], true
}
