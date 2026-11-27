// Package migrate is the app that applies or rolls back the device
// database's migrations: it reads the command line, then the database
// settings, and runs one command. cmd/migrate only calls Run.
package migrate

import (
	"context"
	"io"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/config"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infrastructure/postgres"
)

// Run resolves args (without the program name) to a command and runs it
// against the device database; help and usage errors go to stdout and
// stderr. It returns the process exit code. The command line is read before
// the environment, so --help works without any settings.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	cmd, exitCode, proceed := parseCLI(args, stdout, stderr)
	if !proceed {
		return exitCode
	}
	return run(ctx, cmd)
}

// run executes cmd against the device database.
func run(ctx context.Context, cmd command) int {
	cfg, log, ok := config.Load(ctx, config.LoadMigrate)
	if !ok {
		return config.ExitFailure
	}

	db, closeDB, err := postgres.Open(ctx, postgres.Options(cfg.Postgres), log)
	if err != nil {
		return config.StartupFailed(ctx, log, err)
	}
	defer closeDB()

	if err := cmd.run(ctx, db, log); err != nil {
		log.Error(ctx, eventMigrationFailed, "migration failed", err)
		return config.ExitFailure
	}
	return config.ExitOK
}
