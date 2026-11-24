package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// gormLogger routes GORM's logging through the project logger: failed queries
// are errors, slow queries are warnings, everything else is debug.
type gormLogger struct {
	log *logger.Logger
}

func newGormLogger(log *logger.Logger) gormlogger.Interface {
	return gormLogger{log: log}
}

func (g gormLogger) LogMode(gormlogger.LogLevel) gormlogger.Interface { return g }

func (g gormLogger) Info(ctx context.Context, msg string, args ...any) {
	g.log.Debug(ctx, eventDatabaseDriver, fmt.Sprintf(msg, args...))
}

func (g gormLogger) Warn(ctx context.Context, msg string, args ...any) {
	g.log.Warn(ctx, eventDatabaseDriver, fmt.Sprintf(msg, args...))
}

// Error is debug-level on purpose: GORM calls it for errors it also returns
// (e.g. a failed connect), and the caller logs the returned error. Logging both
// would record every failure twice. Query failures arrive through Trace.
func (g gormLogger) Error(ctx context.Context, msg string, args ...any) {
	g.log.Debug(ctx, eventDatabaseDriver, fmt.Sprintf(msg, args...))
}

func (g gormLogger) Trace(ctx context.Context, begin time.Time, query func() (string, int64), err error) {
	elapsed := time.Since(begin)
	switch {
	case isLoggableQueryError(err):
		g.log.Error(ctx, eventDatabaseQueryFailed, "query failed", err, queryFields(query, elapsed)...)
	case elapsed > slowQueryThreshold:
		g.log.Warn(ctx, eventDatabaseQuerySlow, "slow query", queryFields(query, elapsed)...)
	}
}

// isLoggableQueryError reports whether err is a real query failure; "record
// not found" is an expected outcome the caller handles, not a failure.
func isLoggableQueryError(err error) bool {
	return err != nil && !errors.Is(err, gorm.ErrRecordNotFound)
}

// queryFields describes a traced query for a log record.
func queryFields(query func() (string, int64), elapsed time.Duration) []logger.Field {
	sql, rows := query()
	return []logger.Field{logger.String("sql", sql), logger.Int("rows", int(rows)), logger.Duration("elapsed", elapsed)}
}
