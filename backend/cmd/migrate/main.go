// Command migrate applies or rolls back the device database's migrations.
// Run "migrate --help" for usage.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/app/migrate"
)

func main() {
	os.Exit(run())
}

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return migrate.Run(ctx, os.Args[1:], os.Stdout, os.Stderr)
}
