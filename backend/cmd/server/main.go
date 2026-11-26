// Command server is the device-facing backend's HTTP server. It serves until
// SIGINT/SIGTERM. It does not migrate the database; cmd/migrate does.
package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/api"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/bootstrap"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/config"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/fancontrol"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/metrics"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/promquery"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/realtime"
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

	if err := seedDemoUsers(ctx, db, cfg.Auth); err != nil {
		log.Error(ctx, bootstrap.EventStartupFailed, "startup failed", err)
		return bootstrap.ExitFailure
	}

	hub := realtime.NewHub(liveQueueSize)
	live := api.NewLivePublisher(hub, cfg.RelayLabels)
	observed := metrics.New(cfg.RelayLabels, hub.Subscribers)
	out := consolesAndMetrics{consoles: live, metrics: observed}
	journal := audit.NewJournal(store.NewEvents(db), out, eventQueueSize, log, audit.WithDropObserver(observed))
	board := device.NewStatusBoard(polledDevices, live, journal, log, device.WithObserver(observed))
	relayCard := device.NewRelayPoller(relayCardEndpoint(cfg.Modbus), pollTiming(cfg.Modbus), board, out, log)
	fanControl, fanSettings, err := startFanControl(ctx, db, fanOf(cfg), relayCard, board, journal, live, log)
	if err != nil {
		log.Error(ctx, bootstrap.EventStartupFailed, "startup failed", err)
		return bootstrap.ExitFailure
	}
	fanFeed := fancontrol.NewFeed()
	stopIngest := startIngest(ctx, cfg.Modbus, db, ingestParts{
		board: board, relayCard: relayCard, journal: journal, live: out, fanFeed: fanFeed, fanControl: fanControl,
	}, log)
	defer stopIngest() // runs before closeDB, so the last writes still reach the database

	parts := serverParts{
		db: db, hub: hub, board: board, relayCard: relayCard, relayLabels: cfg.RelayLabels, journal: journal,
		fanControl: fanControl, fanSettings: fanSettings,
		metrics: observed, prometheus: promquery.NewClient(cfg.PrometheusURL, prometheusTimeout),
	}
	if err := serve(ctx, cfg.HTTP, handlerGroups(parts, newSessions(cfg.Auth)), hub.Shutdown, log); err != nil {
		log.Error(ctx, eventServerFailed, "server stopped with error", err)
		return bootstrap.ExitFailure
	}
	return bootstrap.ExitOK
}

// serve runs the HTTP API until ctx is cancelled, then closes the live
// connections with closeLive: http.Server.Shutdown neither closes nor waits
// for WebSockets, so they are told to close and waited for, within the same
// shutdown time limit.
func serve(ctx context.Context, httpCfg config.HTTP, groups []api.HandlerGroup, closeLive func(context.Context) error, log *logger.Logger) error {
	srv := &http.Server{
		Addr:              httpCfg.ListenAddr(),
		Handler:           api.NewRouter(log, groups...), //nolint:contextcheck // handlers use each request's own context
		ReadHeaderTimeout: readHeaderTimeout,
	}
	log.Info(ctx, eventServerStarted, "http server listening", logger.Int("port", httpCfg.Port))
	runErr := server.Run(ctx, srv, httpCfg.ShutdownTimeout)
	liveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), httpCfg.ShutdownTimeout)
	defer cancel()
	if err := errors.Join(runErr, closeLive(liveCtx)); err != nil {
		return err
	}
	log.Info(ctx, eventServerStopped, "shut down cleanly")
	return nil
}
