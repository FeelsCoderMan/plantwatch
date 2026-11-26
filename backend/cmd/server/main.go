// Command server is the device-facing backend's HTTP server. It serves until
// SIGINT/SIGTERM. It does not migrate the database; cmd/migrate does.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/app/server"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/config"
)

func main() {
	os.Exit(run())
}

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg, log, ok := config.Load(ctx, config.LoadServer)
	if !ok {
		return config.ExitFailure
	}
	return server.Run(ctx, cfg, log)
}
