package device

import (
	"context"
	"sync"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// StatusPublisher hands a Device's new health to live subscribers. It must
// not wait for them.
type StatusPublisher interface {
	PublishStatus(h Health) error
}

// StatusJournal records a Device's status change in the Event log. It must
// not wait for storage.
type StatusJournal interface {
	StatusChanged(from Status, h Health)
}

// StatusBoard holds every Device's health. Pollers record each Poll's
// outcome; on a status change the board logs it once and publishes it.
type StatusBoard struct {
	devices   []measurement.Device // in the order All lists them
	publisher StatusPublisher
	journal   StatusJournal
	log       *logger.Logger
	observer  Observer

	mu     sync.Mutex
	health map[measurement.Device]Health
}

// NewStatusBoard returns a board with every one of devices Unknown.
func NewStatusBoard(devices []measurement.Device, publisher StatusPublisher, journal StatusJournal, log *logger.Logger, options ...BoardOption) *StatusBoard {
	health := make(map[measurement.Device]Health, len(devices))
	for _, d := range devices {
		health[d] = NewHealth(d)
	}
	b := &StatusBoard{devices: devices, publisher: publisher, journal: journal, log: log, health: health, observer: noObserver{}}
	for _, o := range options {
		o(b)
	}
	for _, d := range devices {
		b.observer.ObserveStatus(d, StatusUnknown)
	}
	return b
}

// Observer sees every Poll, status change and dropped batch (the metrics).
type Observer interface {
	ObservePoll(d measurement.Device, failure ErrorCode, took time.Duration)
	ObserveStatus(d measurement.Device, s Status)
	MeasurementsDropped()
}

// BoardOption configures a StatusBoard.
type BoardOption func(*StatusBoard)

// WithObserver reports every Poll, status change and dropped batch to o.
func WithObserver(o Observer) BoardOption {
	return func(b *StatusBoard) { b.observer = o }
}

// noObserver observes nothing (a board without metrics).
type noObserver struct{}

func (noObserver) ObservePoll(measurement.Device, ErrorCode, time.Duration) {}
func (noObserver) ObserveStatus(measurement.Device, Status)                 {}
func (noObserver) MeasurementsDropped()                                     {}

// batchDropped reports a Poll batch dropped because storage fell behind.
func (b *StatusBoard) batchDropped() {
	b.observer.MeasurementsDropped()
}

// All returns every Device's health, in the order the board was given them.
func (b *StatusBoard) All() []Health {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]Health, len(b.devices))
	for i, d := range b.devices {
		out[i] = b.health[d]
	}
	return out
}

// Record applies one Poll's outcome to d's health and returns the result.
func (b *StatusBoard) Record(ctx context.Context, d measurement.Device, o PollOutcome) Health {
	b.mu.Lock()
	before := b.health[d]
	after := before.After(o)
	b.health[d] = after
	b.mu.Unlock()

	b.observer.ObservePoll(d, o.Err, o.Took)
	if after.Status != before.Status {
		b.announce(ctx, before.Status, after)
	}
	return after
}

// announce logs one status change, publishes it, and journals it.
func (b *StatusBoard) announce(ctx context.Context, from Status, h Health) {
	fields := []logger.Field{
		logger.String("device", string(h.Device)),
		logger.String("from", string(from)),
		logger.String("to", string(h.Status)),
		logger.String("last_error", string(h.LastError)),
	}
	if h.Status == StatusOnline {
		b.log.Info(ctx, eventDeviceStatusChanged, "device status changed", fields...)
	} else {
		b.log.Warn(ctx, eventDeviceStatusChanged, "device status changed", append(fields, logger.Err(h.lastCause))...)
	}
	if err := b.publisher.PublishStatus(h); err != nil {
		b.log.Error(ctx, eventStatusPublishFailed, "publishing device status failed", err,
			logger.String("device", string(h.Device)))
	}
	b.observer.ObserveStatus(h.Device, h.Status)
	b.journal.StatusChanged(from, h)
}

// IsOnline reports whether d's status is Online now.
func (b *StatusBoard) IsOnline(d measurement.Device) bool {
	for _, h := range b.All() {
		if h.Device == d {
			return h.Status == StatusOnline
		}
	}
	return false
}
