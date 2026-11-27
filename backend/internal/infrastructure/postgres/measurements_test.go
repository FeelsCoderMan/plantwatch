package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/go-gormigrate/gormigrate/v2"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"gorm.io/gorm"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/control"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infrastructure/postgres"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infrastructure/postgres/migrations"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/testutil"
)

// Up applies the whole chain, ending with the users table dropped (Users live
// in the identity service now); Down rolls back only the newest migration,
// bringing users back empty and leaving everything older in place; Up again
// drops it once more.
func TestMigrations_UpDownUp(t *testing.T) {
	ctx := context.Background()
	db := connect(t)
	measurements := postgres.NewMeasurements(db)
	events := postgres.NewEvents(db)
	fanControl := postgres.NewFanControl(db)
	defaults := control.Settings{Mode: control.ModeAuto, Band: control.Band{Lower: 27, Upper: 30}}
	batch := []measurement.Measurement{temp(21.5, t0)}

	mustMigrate(t, migrations.Up, db)
	if hasUsersTable(db) {
		t.Fatal("after up: the users table should be gone")
	}

	mustMigrate(t, migrations.Down, db)
	if !hasUsersTable(db) {
		t.Fatal("after down: the users table should be back")
	}
	if _, err := fanControl.Load(ctx, control.RuleFan1, defaults); err != nil {
		t.Fatalf("after down: load fan control: %v (older migrations must stay)", err)
	}
	if _, err := events.Recent(ctx, 1); err != nil {
		t.Fatalf("after down: recent events: %v (older migrations must stay)", err)
	}
	if err := measurements.Record(ctx, batch); err != nil {
		t.Fatalf("after down: record: %v (older migrations must stay)", err)
	}

	mustMigrate(t, migrations.Up, db)
	if hasUsersTable(db) {
		t.Fatal("after up again: the users table should be gone")
	}
	got, err := measurements.Latest(ctx)
	if err != nil {
		t.Fatalf("after up again: latest: %v", err)
	}
	if diff := cmp.Diff(batch, got, equalTimes); diff != "" {
		t.Fatalf("live model round-trip mismatch (-want +got):\n%s", diff)
	}
}

// hasUsersTable reports whether the old users table exists.
func hasUsersTable(db *postgres.DB) bool {
	return db.Gorm().Migrator().HasTable("users")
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
			repo := postgres.NewMeasurements(db)
			emptyDatabase(t, db)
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
func connect(t *testing.T) *postgres.DB {
	t.Helper()
	db, err := postgres.Connect(context.Background(), testutil.StartPostgres(t), logger.Discard())
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func mustMigrate(t *testing.T, step func(context.Context, *gorm.DB, *logger.Logger) error, db *postgres.DB) {
	t.Helper()
	if err := step(context.Background(), db.Gorm(), logger.Discard()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
}

// emptyDatabase gives a case empty tables: every migration applied, rolled
// back one by one until none is left, then applied again, all through GORM's
// migrator, never SQL. It works however long the chain grows.
func emptyDatabase(t *testing.T, db *postgres.DB) {
	t.Helper()
	mustMigrate(t, migrations.Up, db)
	for {
		err := migrations.Down(context.Background(), db.Gorm(), logger.Discard())
		if errors.Is(err, gormigrate.ErrNoRunMigration) {
			break
		}
		if err != nil {
			t.Fatalf("migrate down: %v", err)
		}
	}
	mustMigrate(t, migrations.Up, db)
}

func temp(v float64, at time.Time) measurement.Measurement {
	return measurement.Measurement{Device: device.Sensor, Quantity: measurement.QuantityTemperature, Value: v, MeasuredAt: at}
}

func hum(v float64, at time.Time) measurement.Measurement {
	return measurement.Measurement{Device: device.Sensor, Quantity: measurement.QuantityHumidity, Value: v, MeasuredAt: at}
}

var (
	// equalTimes compares instants, not time zone representation (Postgres returns local time zone).
	equalTimes = cmp.Comparer(func(a, b time.Time) bool { return a.Equal(b) })
	// byQuantity makes the comparison independent of row order.
	byQuantity = cmpopts.SortSlices(func(a, b measurement.Measurement) bool { return a.Quantity < b.Quantity })
)
