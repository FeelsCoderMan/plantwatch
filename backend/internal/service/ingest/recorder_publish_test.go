package ingest_test

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/ingest"
)

func TestRecorderPublishesBeforeStoring(t *testing.T) {
	tests := map[string]struct {
		batches      [][]measurement.Measurement
		publishFails bool
		storeFails   bool
		wantJournal  []string
	}{
		"each batch is published, then stored": {
			batches:     [][]measurement.Measurement{batchA, batchB},
			wantJournal: []string{"publish 21", "store 21", "publish 22", "store 22"},
		},
		"a failed publish still stores the batch": {
			batches:      [][]measurement.Measurement{batchA},
			publishFails: true,
			wantJournal:  []string{"publish 21", "store 21"},
		},
		"a failed store does not undo the publish": {
			batches:     [][]measurement.Measurement{batchA, batchB},
			storeFails:  true,
			wantJournal: []string{"publish 21", "store 21", "publish 22", "store 22"},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			j := &journal{}
			in := make(chan []measurement.Measurement, len(tc.batches))
			for _, b := range tc.batches {
				in <- b
			}
			close(in)

			rec := ingest.NewRecorder(
				journalStore{j: j, fail: tc.storeFails},
				journalPublisher{j: j, fail: tc.publishFails},
				logger.Discard(),
			)
			rec.Run(t.Context(), in)

			if diff := cmp.Diff(tc.wantJournal, j.entries); diff != "" {
				t.Fatalf("publish/store order mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// journal records, in order, what the recorder asked of its publisher and store.
type journal struct {
	mu      sync.Mutex
	entries []string
}

func (j *journal) note(action string, batch []measurement.Measurement) {
	j.mu.Lock()
	defer j.mu.Unlock()
	for _, m := range batch {
		j.entries = append(j.entries, action+" "+strconv.FormatFloat(m.Value, 'f', -1, 64))
	}
}

type journalStore struct {
	j    *journal
	fail bool
}

func (s journalStore) Record(_ context.Context, batch []measurement.Measurement) error {
	s.j.note("store", batch)
	if s.fail {
		return errors.New("database unavailable")
	}
	return nil
}

type journalPublisher struct {
	j    *journal
	fail bool
}

func (p journalPublisher) Publish(batch []measurement.Measurement) error {
	p.j.note("publish", batch)
	if p.fail {
		return errors.New("encode failed")
	}
	return nil
}
