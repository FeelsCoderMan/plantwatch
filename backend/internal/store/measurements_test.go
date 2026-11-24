package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"gorm.io/gorm"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/store"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/store/migrations"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/testutil"
)

func TestMigrations_UpDownUp(t *testing.T) {
	ctx := context.Background()
	db := connect(t)
	repo := store.NewMeasurements(db)
	batch := []measurement.Measurement{temp(21.5, t0)}

	mustMigrate(t, migrations.Up, db)
	if err := repo.Record(ctx, batch); err != nil {
		t.Fatalf("after up: record: %v", err)
	}

	mustMigrate(t, migrations.Down, db)
	if err := repo.Record(ctx, batch); err == nil {
		t.Fatal("after down: record succeeded, but the table should be gone")
	}

	mustMigrate(t, migrations.Up, db)
	if err := repo.Record(ctx, batch); err != nil {
		t.Fatalf("after up again: record: %v", err)
	}
	got, err := repo.Latest(ctx)
	if err != nil {
		t.Fatalf("after up again: latest: %v", err)
	}
	if diff := cmp.Diff(batch, got, equalTimes); diff != "" {
		t.Fatalf("live model round-trip mismatch (-want +got):\n%s", diff)
	}
}

func TestMeasurements_Latest(t *testing.T) {
	tests := map[string]struct {
		batches [][]measurement.Measurement
		want    []measurement.Measurement
	}{
		"nothing recorded": {
			want: []measurement.Measurement{},
		},
		"newest value per Quantity wins": {
			batches: [][]measurement.Measurement{
				{temp(20.0, t0), hum(40.0, t0)},
				{temp(21.0, t0.Add(time.Second)), hum(41.0, t0.Add(time.Second))},
				{temp(22.0, t0.Add(2*time.Second)), hum(42.0, t0.Add(2*time.Second))},
			},
			want: []measurement.Measurement{hum(42.0, t0.Add(2*time.Second)), temp(22.0, t0.Add(2*time.Second))},
		},
		"batches recorded out of time order": {
			batches: [][]measurement.Measurement{
				{temp(25.0, t0.Add(5*time.Second))},
				{temp(19.0, t0)},
			},
			want: []measurement.Measurement{temp(25.0, t0.Add(5*time.Second))},
		},
	}

	db := connect(t)
	mustMigrate(t, migrations.Up, db)
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			repo := store.NewMeasurements(db)
			emptyMeasurements(t, db)
			for _, b := range tc.batches {
				if err := repo.Record(ctx, b); err != nil {
					t.Fatalf("record: %v", err)
				}
			}

			got, err := repo.Latest(ctx)
			if err != nil {
				t.Fatalf("latest: %v", err)
			}
			if diff := cmp.Diff(tc.want, got, equalTimes, byQuantity); diff != "" {
				t.Fatalf("latest mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// connect starts a throwaway Postgres and connects to it.
func connect(t *testing.T) *store.DB {
	t.Helper()
	db, err := store.Connect(context.Background(), testutil.StartPostgres(t), logger.Discard())
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func mustMigrate(t *testing.T, step func(context.Context, *gorm.DB, *logger.Logger) error, db *store.DB) {
	t.Helper()
	if err := step(context.Background(), db.Gorm(), logger.Discard()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
}

// emptyMeasurements gives each case an empty table by rolling the migration
// back and applying it again, through GORM's migrator, not SQL.
func emptyMeasurements(t *testing.T, db *store.DB) {
	t.Helper()
	mustMigrate(t, migrations.Down, db)
	mustMigrate(t, migrations.Up, db)
}

func temp(v float64, at time.Time) measurement.Measurement {
	return measurement.Measurement{Device: measurement.DeviceSensor, Quantity: measurement.QuantityTemperature, Value: v, MeasuredAt: at}
}

func hum(v float64, at time.Time) measurement.Measurement {
	return measurement.Measurement{Device: measurement.DeviceSensor, Quantity: measurement.QuantityHumidity, Value: v, MeasuredAt: at}
}

var (
	// equalTimes compares instants, not time zone representation (Postgres returns local time zone).
	equalTimes = cmp.Comparer(func(a, b time.Time) bool { return a.Equal(b) })
	// byQuantity makes the comparison independent of row order.
	byQuantity = cmpopts.SortSlices(func(a, b measurement.Measurement) bool { return a.Quantity < b.Quantity })
)
