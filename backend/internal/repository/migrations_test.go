package repository_test

import (
	"context"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/control"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infrastructure/postgres"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infrastructure/postgres/migrations"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/repository"
)

// Up applies the whole chain, ending with the users table dropped (Users live
// in the identity service now); Down rolls back only the newest migration,
// bringing users back empty and leaving everything older in place; Up again
// drops it once more.
func TestMigrations_UpDownUp(t *testing.T) {
	ctx := context.Background()
	db := connect(t)
	measurements := repository.NewMeasurements(db)
	events := repository.NewEvents(db)
	fanControl := repository.NewFanControl(db)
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
