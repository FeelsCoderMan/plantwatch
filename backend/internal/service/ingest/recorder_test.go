package ingest_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/ingest"
)

func TestRecorder(t *testing.T) {
	tests := map[string]struct {
		batches      [][]measurement.Measurement
		cancelFirst  bool // cancel the context before the channel closes
		failFirst    bool // the store rejects the first write
		wantRecorded [][]measurement.Measurement
	}{
		"batches reach the store in order": {
			batches:      [][]measurement.Measurement{batchA, batchB},
			wantRecorded: [][]measurement.Measurement{batchA, batchB},
		},
		"drains what is left after the context is cancelled": {
			batches:      [][]measurement.Measurement{batchA, batchB, batchC},
			cancelFirst:  true,
			wantRecorded: [][]measurement.Measurement{batchA, batchB, batchC},
		},
		"a failed write does not stop the recorder": {
			batches:      [][]measurement.Measurement{batchA, batchB},
			failFirst:    true,
			wantRecorded: [][]measurement.Measurement{batchB},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			store := &fakeStore{failFirst: tc.failFirst}
			in := make(chan []measurement.Measurement, len(tc.batches))
			for _, b := range tc.batches {
				in <- b
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.cancelFirst {
				cancel()
			}
			close(in)

			returned := make(chan struct{})
			go func() { ingest.NewRecorder(store, nopPublisher{}, logger.Discard()).Run(ctx, in); close(returned) }()
			select {
			case <-returned:
			case <-time.After(runDeadline):
				t.Fatal("Run did not return after the channel closed")
			}

			if diff := cmp.Diff(tc.wantRecorded, store.recorded); diff != "" {
				t.Fatalf("recorded batches mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(0, store.writesWithDeadContext); diff != "" {
				t.Fatalf("writes attempted with a cancelled context (-want +got):\n%s", diff)
			}
		})
	}
}

// fakeStore records what it's asked to write, and notices writes made with a
// context that is already cancelled (those would fail against a real database).
type fakeStore struct {
	mu                    sync.Mutex
	failFirst             bool
	calls                 int
	recorded              [][]measurement.Measurement
	writesWithDeadContext int
}

func (f *fakeStore) Record(ctx context.Context, batch []measurement.Measurement) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if ctx.Err() != nil {
		f.writesWithDeadContext++
		return ctx.Err()
	}
	if f.failFirst && f.calls == 1 {
		return errors.New("database unavailable")
	}
	f.recorded = append(f.recorded, batch)
	return nil
}

// nopPublisher accepts every batch and does nothing with it.
type nopPublisher struct{}

func (nopPublisher) Publish([]measurement.Measurement) error { return nil }
