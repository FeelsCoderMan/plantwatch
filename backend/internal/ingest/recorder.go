// Package ingest moves Measurements from the pollers to where they are kept.
// It sits between Devices and storage, and knows neither Modbus nor SQL.
package ingest

import (
	"context"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// Store keeps batches of Measurements.
type Store interface {
	Record(ctx context.Context, batch []measurement.Measurement) error
}

// Recorder writes every batch it receives to a Store.
type Recorder struct {
	store Store
	log   *logger.Logger
}

// NewRecorder returns a Recorder writing to store.
func NewRecorder(store Store, log *logger.Logger) *Recorder {
	return &Recorder{store: store, log: log}
}

// Run writes each batch from in until in is closed. Batches still queued when
// ctx is cancelled are written anyway, each under a fresh deadline, so a clean
// shutdown doesn't lose the last Polls (ADR 0007). A failed write is logged
// and the next batch is tried.
func (r *Recorder) Run(ctx context.Context, in <-chan []measurement.Measurement) {
	for batch := range in {
		r.write(ctx, batch)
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
