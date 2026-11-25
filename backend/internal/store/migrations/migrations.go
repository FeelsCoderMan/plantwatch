// Package migrations holds the device database's migration chain and its
// runner. It is used only by cmd/migrate, never by the server.
//
// Rules: append-only; IDs are timestamped (YYYYMMDDHHMM_description); each
// migration uses explicit Migrator() operations on struct copies frozen inside
// the migration, never AutoMigrate, and has a matching Rollback.
package migrations

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// Up applies every pending migration.
func Up(ctx context.Context, db *gorm.DB, log *logger.Logger) error {
	return runStep(ctx, log, runner(db.WithContext(ctx)).Migrate,
		eventMigrationsApplied, "migrations applied")
}

// Down rolls back the most recently applied migration only.
func Down(ctx context.Context, db *gorm.DB, log *logger.Logger) error {
	return runStep(ctx, log, runner(db.WithContext(ctx)).RollbackLast,
		eventMigrationRolledBack, "last migration rolled back")
}

// runStep runs one migration step and writes its single log record: an empty
// chain is a no-op, not a failure; errors are returned for the caller to log.
func runStep(ctx context.Context, log *logger.Logger, step func() error, doneEvent logger.Event, doneMsg string) error {
	err := step()
	switch {
	case errors.Is(err, gormigrate.ErrNoMigrationDefined):
		log.Info(ctx, eventMigrationsUpToDate, "no migrations defined; nothing to do")
		return nil
	case err != nil:
		return fmt.Errorf("%s: %w", doneEvent, err)
	}
	log.Info(ctx, doneEvent, doneMsg)
	return nil
}

// all returns the migration chain in the order it must be applied.
func all() []*gormigrate.Migration {
	return []*gormigrate.Migration{
		createMeasurements(),
		createUsers(),
		createEvents(),
		createFanControls(),
	}
}

// runner builds the migrator: transactional, refusing unknown applied IDs.
func runner(db *gorm.DB) *gormigrate.Gormigrate {
	opts := *gormigrate.DefaultOptions
	opts.UseTransaction = true
	opts.ValidateUnknownMigrations = true
	return gormigrate.New(db, &opts, all())
}
