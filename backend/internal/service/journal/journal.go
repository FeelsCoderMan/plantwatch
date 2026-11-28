// Package journal is the service that writes the Event log: operator actions
// at once, Device status changes through a bounded queue that never makes a
// Poll wait, each Event pushed live once stored.
package journal

import (
	"context"
	"fmt"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// Appender stores an Event and returns it with its ID.
type Appender interface {
	Append(ctx context.Context, e audit.Event) (audit.Event, error)
}

// EventPublisher hands a stored Event to live subscribers. It must not wait
// for them.
type EventPublisher interface {
	PublishEvent(e audit.Event) error
}

// Journal writes Events and pushes each one live once stored. Operator
// actions are written by Record, within the request; Device status changes
// go through a bounded queue (StatusChanged), so a slow database never delays
// a Poll: a full queue drops the Event with a warning (as ADR 0007 does for
// Measurements).
type Journal struct {
	store Appender
	live  EventPublisher
	queue chan audit.Event
	log   *logger.Logger
	drops DropObserver
}

// New returns a Journal writing to store and pushing to live, with
// room for queueSize status Events; call Run to write the queued ones.
func New(store Appender, live EventPublisher, queueSize int, log *logger.Logger, options ...Option) *Journal {
	j := &Journal{store: store, live: live, queue: make(chan audit.Event, queueSize), log: log, drops: noDrops{}}
	for _, o := range options {
		o(j)
	}
	return j
}

// DropObserver is told of each status Event dropped (the metrics).
type DropObserver interface {
	StatusEventDropped()
}

// Option configures a Journal (a functional option: for the optional parts
// only).
type Option func(*Journal)

// WithDropObserver reports each dropped status Event to o.
func WithDropObserver(o DropObserver) Option {
	return func(j *Journal) { j.drops = o }
}

// noDrops observes nothing (a journal without metrics).
type noDrops struct{}

func (noDrops) StatusEventDropped() {}

// Record stores e now, logs it (a Device status change is logged by polling
// already) and pushes it live.
func (j *Journal) Record(ctx context.Context, e audit.Event) (audit.Event, error) {
	stored, err := j.store.Append(ctx, e)
	if err != nil {
		return audit.Event{}, fmt.Errorf("record %s event: %w", e.Type, err)
	}
	if !isStatusChange(stored) {
		j.log.Info(ctx, eventRecorded, "event recorded",
			logger.Any("event_id", stored.ID),
			logger.String("type", string(stored.Type)),
			logger.String("actor", string(stored.Actor)),
			logger.String("device", string(stored.Device)),
			logger.Any("details", stored.Details))
	}
	if err := j.live.PublishEvent(stored); err != nil {
		j.log.Error(ctx, eventPublishFailed, "publishing an event failed", err, logger.String("type", string(e.Type)))
	}
	return stored, nil
}

// StatusChanged queues a device_status_changed Event by the system, without
// waiting. It satisfies polling.StatusJournal.
func (j *Journal) StatusChanged(from device.Status, h device.Health) {
	e := audit.DeviceStatusChanged(time.Now().UTC(), from, h)
	select {
	case j.queue <- e:
	default:
		j.drops.StatusEventDropped()
		j.log.Warn(context.Background(), eventStatusEventDropped, "event queue full; status event dropped",
			logger.String("device", string(h.Device)), logger.String("to", string(h.Status)))
	}
}

// Run writes queued status Events until ctx is cancelled, then writes what
// is still queued, each under a fresh deadline, so a clean shutdown keeps them.
func (j *Journal) Run(ctx context.Context) {
	for {
		select {
		case e := <-j.queue:
			j.write(ctx, e)
		case <-ctx.Done():
			j.drain(context.WithoutCancel(ctx))
			return
		}
	}
}

// drain writes whatever is queued, without waiting for more.
func (j *Journal) drain(ctx context.Context) {
	for {
		select {
		case e := <-j.queue:
			writeCtx, cancel := context.WithTimeout(ctx, drainTimeout)
			j.write(writeCtx, e)
			cancel()
		default:
			return
		}
	}
}

// write records one queued Event; a failure is logged and the next tried.
func (j *Journal) write(ctx context.Context, e audit.Event) {
	if _, err := j.Record(ctx, e); err != nil {
		j.log.Error(ctx, eventRecordFailed, "recording an event failed", err, logger.String("type", string(e.Type)))
	}
}

// isStatusChange reports whether e is a Device status change, which has its
// own log line already: polling logs it as it happens, with its cause.
func isStatusChange(e audit.Event) bool {
	return e.Type == audit.TypeDeviceStatusChanged
}
