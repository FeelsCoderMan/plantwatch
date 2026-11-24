// Command migrate applies or rolls back the device database's migrations.
// Run "migrate --help" for usage.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/bootstrap"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/config"
)

func main() {
	cmd, exitCode, ok := commandFromArgs()
	if !ok {
		os.Exit(exitCode)
	}
	os.Exit(run(cmd))
}

// run executes cmd against the device database.
func run(cmd command) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, log, ok := bootstrap.Load(ctx, config.LoadMigrate)
	if !ok {
		return bootstrap.ExitFailure
	}

	db, closeDB, err := bootstrap.OpenDB(ctx, cfg.Postgres, log)
	if err != nil {
		log.Error(ctx, bootstrap.EventStartupFailed, "startup failed", err)
		return bootstrap.ExitFailure
	}
	defer closeDB()

	if err := cmd.run(ctx, db.Gorm(), log); err != nil {
		log.Error(ctx, eventMigrationFailed, "migration failed", err)
		return bootstrap.ExitFailure
	}
	return bootstrap.ExitOK
}
