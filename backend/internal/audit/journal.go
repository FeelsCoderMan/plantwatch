package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// Appender stores an Event and returns it with its ID.
type Appender interface {
	Append(ctx context.Context, e Event) (Event, error)
}

// EventPublisher hands a stored Event to live subscribers. It must not wait
// for them.
type EventPublisher interface {
	PublishEvent(e Event) error
}

// Journal writes Events and pushes each one live once stored. Operator
// actions are written by Record, within the request; Device status changes
// go through a bounded queue (StatusChanged), so a slow database never delays
// a Poll: a full queue drops the Event with a warning (as ADR 0007 does for
// Measurements).
type Journal struct {
	store Appender
	live  EventPublisher
	queue chan Event
	log   *logger.Logger
	drops DropObserver
}

// NewJournal returns a Journal writing to store and pushing to live, with
// room for queueSize status Events; call Run to write the queued ones.
func NewJournal(store Appender, live EventPublisher, queueSize int, log *logger.Logger, options ...JournalOption) *Journal {
	j := &Journal{store: store, live: live, queue: make(chan Event, queueSize), log: log, drops: noDrops{}}
	for _, o := range options {
		o(j)
	}
	return j
}

// DropObserver is told of each status Event dropped (the metrics).
type DropObserver interface {
	StatusEventDropped()
}

// JournalOption configures a Journal.
type JournalOption func(*Journal)

// WithDropObserver reports each dropped status Event to o.
func WithDropObserver(o DropObserver) JournalOption {
	return func(j *Journal) { j.drops = o }
}

// noDrops observes nothing (a journal without metrics).
type noDrops struct{}

func (noDrops) StatusEventDropped() {}

// Record stores e now and pushes it live.
func (j *Journal) Record(ctx context.Context, e Event) (Event, error) {
	stored, err := j.store.Append(ctx, e)
	if err != nil {
		return Event{}, fmt.Errorf("record %s event: %w", e.Type, err)
	}
	if err := j.live.PublishEvent(stored); err != nil {
		j.log.Error(ctx, eventPublishFailed, "publishing an event failed", err, logger.String("type", string(e.Type)))
	}
	return stored, nil
}

// StatusChanged queues a device_status_changed Event by the system, without
// waiting. It satisfies device.StatusJournal.
func (j *Journal) StatusChanged(from device.Status, h device.Health) {
	details, err := json.Marshal(statusDetails{From: from, To: h.Status, LastError: lastErrorOrNull(h.LastError)})
	if err != nil {
		j.log.Error(context.Background(), eventRecordFailed, "encoding a status event failed", err,
			logger.String("device", string(h.Device)))
		return
	}
	e := Event{At: time.Now().UTC(), Type: DeviceStatusChanged, Actor: ActorSystem, Device: h.Device, Details: details}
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
func (j *Journal) write(ctx context.Context, e Event) {
	if _, err := j.Record(ctx, e); err != nil {
		j.log.Error(ctx, eventRecordFailed, "recording an event failed", err, logger.String("type", string(e.Type)))
	}
}

// statusDetails is a device_status_changed Event's details.
type statusDetails struct {
	From      device.Status     `json:"from"`
	To        device.Status     `json:"to"`
	LastError *device.ErrorCode `json:"last_error"`
}

// lastErrorOrNull is nil ("null") when the Device has never failed.
func lastErrorOrNull(code device.ErrorCode) *device.ErrorCode {
	if code == "" {
		return nil
	}
	return &code
}
