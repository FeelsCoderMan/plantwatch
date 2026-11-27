package migrations

import (
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// Log events.
const (
	eventMigrationsApplied   logger.Event = "migrations_applied"    // up finished
	eventMigrationsUpToDate  logger.Event = "migrations_up_to_date" // nothing to apply or roll back
	eventMigrationRolledBack logger.Event = "migration_rolled_back" // down finished
)
