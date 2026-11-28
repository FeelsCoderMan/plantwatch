package config

import (
	"context"
	"errors"
	"os"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/env"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// settings is a binary's configuration: anything that carries a log section.
type settings interface {
	LogSettings() Log
}

// Load reads a binary's configuration with load (e.g. LoadServer) and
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

// StartupFailed logs why a binary could not start, once, and returns the
// exit code to stop with.
func StartupFailed(ctx context.Context, log *logger.Logger, err error) int {
	log.Error(ctx, EventStartupFailed, "startup failed", err)
	return ExitFailure
}

// StartupRefused logs, as one JSON record on stderr like an invalid
// configuration, why a binary won't start with its configuration as it
// stands (a problem found only after loading, e.g. conflicting saved
// settings), and returns the exit code to stop with.
func StartupRefused(ctx context.Context, event logger.Event, msg string, fields ...logger.Field) int {
	startupLogger().Error(ctx, event, msg, nil, fields...)
	return ExitFailure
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
