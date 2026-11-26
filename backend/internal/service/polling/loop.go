package polling

import (
	"context"
	"math/rand/v2"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// Command is work handed to a Loop, run on its goroutine between Polls, so it
// never interleaves with a Poll on the same connection (e.g. a relay switch).
type Command func(ctx context.Context)

// Loop is the template every Device's polling runs on: it Polls at once,
// records each outcome on the board, and waits what the Device's health asks
// for (the interval while healthy, backing off while failing), carrying out
// Commands while it waits, until ctx is cancelled. A Device supplies only its
// Poll step.
type Loop struct {
	Device   device.Device
	Poll     func(ctx context.Context) error      // one read of the Device, handing its results on
	Recorded func(ctx context.Context, err error) // optional: runs once the Poll's outcome is on the board
	Interval time.Duration
	Board    *StatusBoard
	Log      *logger.Logger
	Commands <-chan Command                       // optional: none for a Device that takes no commands
	After    func(time.Duration) <-chan time.Time // optional: time.After when nil
	Random   func() float64                       // optional, [0, 1): rand.Float64 when nil
}

// Run polls until ctx is cancelled. A Poll cut short by shutdown says nothing
// about the Device, so it isn't recorded.
func (l Loop) Run(ctx context.Context) {
	for {
		started := time.Now()
		err := l.Poll(ctx)
		if isShuttingDown(ctx) {
			return
		}
		health := l.record(ctx, pollSpan{started: started, ended: time.Now().UTC()}, err)
		l.recorded(ctx, err)
		pause := time.Until(started.Add(health.NextPollIn(l.Interval, l.random())))
		if !l.wait(ctx, pause) {
			return
		}
	}
}

// pollSpan is when a Poll started and when it ended.
type pollSpan struct {
	started time.Time
	ended   time.Time // UTC
}

// record records one Poll's outcome on the board (a failure also at debug
// level: the board logs the status change itself) and returns the health.
func (l Loop) record(ctx context.Context, span pollSpan, err error) device.Health {
	outcome := device.PollOutcome{At: span.ended, Took: span.ended.Sub(span.started)}
	if err != nil {
		l.Log.Debug(ctx, eventDevicePollFailed, "poll failed", logger.String("device", string(l.Device)), logger.Err(err))
		outcome.Err, outcome.Cause = device.CodeOf(err), err
	}
	return l.Board.Record(ctx, l.Device, outcome)
}

// wait waits for pause, carrying out Commands meanwhile; false when ctx ends first.
func (l Loop) wait(ctx context.Context, pause time.Duration) bool {
	due := l.after(pause)
	for {
		select {
		case <-ctx.Done():
			return false
		case cmd := <-l.Commands:
			cmd(ctx)
		case <-due:
			return true
		}
	}
}

// recorded runs Recorded, if the Device has one.
func (l Loop) recorded(ctx context.Context, err error) {
	if l.Recorded != nil {
		l.Recorded(ctx, err)
	}
}

func (l Loop) after(d time.Duration) <-chan time.Time {
	if l.After == nil {
		return time.After(d)
	}
	return l.After(d)
}

func (l Loop) random() func() float64 {
	if l.Random == nil {
		return rand.Float64
	}
	return l.Random
}

// isShuttingDown reports whether the poller has been asked to stop.
func isShuttingDown(ctx context.Context) bool {
	return ctx.Err() != nil
}
