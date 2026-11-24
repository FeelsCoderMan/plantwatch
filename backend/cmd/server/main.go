// Command server is the device-facing backend's HTTP server. It serves until
// SIGINT/SIGTERM. It does not migrate the database; cmd/migrate does.
package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/api"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/bootstrap"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/config"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/server"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/store"
)

func main() {
	os.Exit(run())
}

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, log, ok := bootstrap.Load(ctx, config.LoadServer)
	if !ok {
		return bootstrap.ExitFailure
	}

	db, closeDB, err := bootstrap.OpenDB(ctx, cfg.Postgres, log)
	if err != nil {
		log.Error(ctx, bootstrap.EventStartupFailed, "startup failed", err)
		return bootstrap.ExitFailure
	}
	defer closeDB()

	stopIngest := startIngest(ctx, cfg.Modbus, db, log)
	defer stopIngest() // runs before closeDB, so the recorder's last writes still reach the database

	if err := serve(ctx, cfg.HTTP, db, log); err != nil {
		log.Error(ctx, eventServerFailed, "server stopped with error", err)
		return bootstrap.ExitFailure
	}
	return bootstrap.ExitOK
}

// serve runs the HTTP API until ctx is cancelled.
func serve(ctx context.Context, httpCfg config.HTTP, db *store.DB, log *logger.Logger) error {
	srv := &http.Server{
		Addr:              httpCfg.ListenAddr(),
		Handler:           api.NewRouter(log, handlerGroups(db)...), //nolint:contextcheck // handlers use each request's own context
		ReadHeaderTimeout: readHeaderTimeout,
	}
	log.Info(ctx, eventServerStarted, "http server listening", logger.Int("port", httpCfg.Port))
	if err := server.Run(ctx, srv, httpCfg.ShutdownTimeout); err != nil {
		return err
	}
	log.Info(ctx, eventServerStopped, "shut down cleanly")
	return nil
}
