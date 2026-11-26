// Package ingest is the service that moves Measurements from the pollers to
// where they are kept and to live subscribers. It knows neither Modbus nor SQL.
package ingest

import (
	"context"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// Store keeps batches of Measurements.
type Store interface {
	Record(ctx context.Context, batch []measurement.Measurement) error
}

// Publisher hands batches of Measurements to live subscribers. It must not
// wait for them: a slow subscriber can't hold up storage.
type Publisher interface {
	Publish(batch []measurement.Measurement) error
}

// Recorder publishes every batch it receives, then writes it to a Store.
type Recorder struct {
	store     Store
	publisher Publisher
	log       *logger.Logger
}

// NewRecorder returns a Recorder publishing to publisher and writing to store.
func NewRecorder(store Store, publisher Publisher, log *logger.Logger) *Recorder {
	return &Recorder{store: store, publisher: publisher, log: log}
}

// Run publishes, then writes, each batch from in until in is closed.
// Publishing first puts a Poll on screen without waiting for the database.
// Batches still queued when ctx is cancelled are written anyway, each under a
// fresh deadline, so a clean shutdown doesn't lose the last Polls (ADR 0007).
// A failed write is logged and the next batch is tried.
func (r *Recorder) Run(ctx context.Context, in <-chan []measurement.Measurement) {
	for batch := range in {
		r.publish(ctx, batch)
		r.write(ctx, batch)
	}
}

// publish hands one batch to live subscribers; a failure is logged and the
// batch is still stored.
func (r *Recorder) publish(ctx context.Context, batch []measurement.Measurement) {
	if err := r.publisher.Publish(batch); err != nil {
		r.log.Error(ctx, eventPublishFailed, "publishing measurements failed", err,
			logger.Int("measurements", len(batch)))
	}
}

// write records one batch under a context that is still usable.
func (r *Recorder) write(ctx context.Context, batch []measurement.Measurement) {
	writeCtx, cancel := usableContext(ctx)
	defer cancel()
	if err := r.store.Record(writeCtx, batch); err != nil {
		r.log.Error(ctx, eventRecordFailed, "recording measurements failed", err,
			logger.Int("measurements", len(batch)))
	}
}

// usableContext returns ctx itself while it is live; once it is cancelled it
// returns a context that keeps ctx's values but not its cancellation, bounded
// by drainTimeout.
func usableContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx.Err() == nil {
		return ctx, func() {}
	}
	return context.WithTimeout(context.WithoutCancel(ctx), drainTimeout)
}
