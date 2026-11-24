// Package bootstrap holds the startup steps shared by every backend binary.
package bootstrap

import (
	"context"
	"errors"
	"os"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/config"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/env"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/store"
)

// settings is a binary's configuration: anything that carries a log section.
type settings interface {
	LogSettings() config.Log
}

// Load reads a binary's configuration with load (e.g. config.LoadServer) and
// builds the logger. On failure it logs every configuration problem as JSON on
// stderr and returns ok=false. JSON is used because LOG_FORMAT may itself be
// the invalid value.
func Load[T settings](ctx context.Context, load func(func(string) (string, bool)) (T, error)) (cfg T, log *logger.Logger, ok bool) {
	cfg, err := load(os.LookupEnv)
	if err != nil {
		logConfigError(ctx, err)
		var zero T
		return zero, nil, false
	}
	logCfg := cfg.LogSettings()
	return cfg, logger.New(os.Stdout, logCfg.Level, logCfg.Format), true
}

// OpenDB connects to the device database. The returned close function logs
// (rather than returns) its error, so callers can simply defer it.
func OpenDB(ctx context.Context, pg config.Postgres, log *logger.Logger) (*store.DB, func(), error) {
	db, err := store.Connect(ctx, pg, log)
	if err != nil {
		return nil, nil, err
	}
	closeDB := func() {
		if err := db.Close(); err != nil {
			log.Error(ctx, eventDatabaseCloseFailed, "closing database", err)
		}
	}
	return db, closeDB, nil
}

// logConfigError logs every configuration problem as one structured record.
func logConfigError(ctx context.Context, err error) {
	var envErr *env.Error
	if errors.As(err, &envErr) {
		startupLogger().Error(ctx, eventConfigInvalid, "invalid configuration", nil, logger.Any("problems", envErr.Problems))
		return
	}
	startupLogger().Error(ctx, eventConfigInvalid, "invalid configuration", err)
}

// startupLogger logs before configuration is known: JSON on stderr.
func startupLogger() *logger.Logger {
	return logger.New(os.Stderr, logger.LevelInfo, logger.FormatJSON)
}
