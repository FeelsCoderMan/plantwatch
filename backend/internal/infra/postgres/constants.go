package postgres

import (
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

const (
	// slowQueryThreshold is the duration above which a query is logged as slow.
	slowQueryThreshold = 200 * time.Millisecond
	// connectRetryStart is the first wait between connection attempts; it doubles each time.
	connectRetryStart = 500 * time.Millisecond
	// connectRetryMax caps the wait between connection attempts.
	connectRetryMax = 5 * time.Second
	// pgxDriverName is the database/sql driver registered by pgx's stdlib package.
	pgxDriverName = "pgx"
	// measurementsTable holds one row per Measurement.
	measurementsTable = "measurements"
	// usersTable holds the Users who can sign in.
	usersTable = "users"
	// eventsTable holds the Event log.
	eventsTable = "events"
	// fanControlsTable holds Fan control's saved settings, one row per rule.
	fanControlsTable = "fan_controls"
)

// Column names of eventsTable, for GORM's query builder.
const (
	columnID = "id" // the Event's row ID, a tiebreak for equal times
	columnAt = "at" // when the Event happened
)

// Column names of usersTable, for GORM's query builder.
const (
	columnUsername     = "username"
	columnPasswordHash = "password_hash"
	columnRole         = "role"
)

// Column names of measurementsTable, for GORM's query builder.
const (
	columnDevice     = "device"
	columnQuantity   = "quantity"
	columnMeasuredAt = "measured_at"
)

// Log events.
const (
	eventDatabaseConnected    logger.Event = "database_connected"     // a connection attempt succeeded
	eventDatabaseConnectRetry logger.Event = "database_connect_retry" // an attempt failed; retrying
	eventDatabaseQueryFailed  logger.Event = "database_query_failed"  // a query returned an error
	eventDatabaseQuerySlow    logger.Event = "database_query_slow"    // a query exceeded slowQueryThreshold
	eventDatabaseDriver       logger.Event = "database_driver"        // GORM's own diagnostic messages
	eventDatabaseCloseFailed  logger.Event = "database_close_failed"  // closing the pool on exit failed
)
