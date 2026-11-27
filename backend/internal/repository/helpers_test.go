package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/go-gormigrate/gormigrate/v2"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"gorm.io/gorm"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infrastructure/postgres"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infrastructure/postgres/migrations"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/testutil"
)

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
