package polling

import (
	"context"
	"sync"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// StatusPublisher hands a Device's new health to live subscribers. It must
// not wait for them.
type StatusPublisher interface {
	PublishStatus(h device.Health) error
}

// StatusJournal records a Device's status change in the Event log. It must
// not wait for storage.
type StatusJournal interface {
	StatusChanged(from device.Status, h device.Health)
}

// StatusBoard holds every Device's health. Pollers record each Poll's
// outcome; on a status change the board logs it once and publishes it.
type StatusBoard struct {
	devices   []device.Device // in the order All lists them
	publisher StatusPublisher
	journal   StatusJournal
	log       *logger.Logger
	observer  Observer

	mu     sync.Mutex
	health map[device.Device]device.Health
}

// NewStatusBoard returns a board with every one of devices Unknown.
func NewStatusBoard(devices []device.Device, publisher StatusPublisher, journal StatusJournal, log *logger.Logger, options ...BoardOption) *StatusBoard {
	health := make(map[device.Device]device.Health, len(devices))
	for _, d := range devices {
		health[d] = device.NewHealth(d)
	}
	b := &StatusBoard{devices: devices, publisher: publisher, journal: journal, log: log, health: health, observer: noObserver{}}
	for _, o := range options {
		o(b)
	}
	return b
}

// Observer sees every Poll and dropped batch (the metrics). Device status is
// a publication: it goes to the StatusPublisher.
type Observer interface {
	ObservePoll(d device.Device, failure device.ErrorCode, took time.Duration)
	MeasurementsDropped()
}

// BoardOption configures a StatusBoard (a functional option: for the
// optional parts only).
type BoardOption func(*StatusBoard)

// WithObserver reports every Poll, status change and dropped batch to o.
func WithObserver(o Observer) BoardOption {
	return func(b *StatusBoard) { b.observer = o }
}

// noObserver observes nothing (a board without metrics).
type noObserver struct{}

func (noObserver) ObservePoll(device.Device, device.ErrorCode, time.Duration) {}
func (noObserver) MeasurementsDropped()                                       {}

// batchDropped reports a Poll batch dropped because storage fell behind.
func (b *StatusBoard) batchDropped() {
	b.observer.MeasurementsDropped()
}

// All returns every Device's health, in the order the board was given them.
func (b *StatusBoard) All() []device.Health {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]device.Health, len(b.devices))
	for i, d := range b.devices {
		out[i] = b.health[d]
	}
	return out
}

// Record applies one Poll's outcome to d's health and returns the result.
func (b *StatusBoard) Record(ctx context.Context, d device.Device, o device.PollOutcome) device.Health {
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
func (b *StatusBoard) announce(ctx context.Context, from device.Status, h device.Health) {
	fields := []logger.Field{
		logger.String("device", string(h.Device)),
		logger.String("from", string(from)),
		logger.String("to", string(h.Status)),
		logger.String("last_error", string(h.LastError)),
	}
	if h.Status == device.StatusOnline {
		b.log.Info(ctx, eventDeviceStatusChanged, "device status changed", fields...)
	} else {
		b.log.Warn(ctx, eventDeviceStatusChanged, "device status changed", append(fields, logger.Err(h.LastCause()))...)
	}
	b.publish(ctx, h)
	b.journal.StatusChanged(from, h)
}

// publish hands h to the StatusPublisher; a failure is logged.
func (b *StatusBoard) publish(ctx context.Context, h device.Health) {
	if err := b.publisher.PublishStatus(h); err != nil {
		b.log.Error(ctx, eventStatusPublishFailed, "publishing device status failed", err,
			logger.String("device", string(h.Device)))
	}
}

// IsOnline reports whether d's status is Online now.
func (b *StatusBoard) IsOnline(d device.Device) bool {
	for _, h := range b.All() {
		if h.Device == d {
			return h.Status == device.StatusOnline
		}
	}
	return false
}
