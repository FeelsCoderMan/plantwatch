// Package server is the app that assembles the device-facing backend: it
// connects the infrastructure, builds the adapters and repositories, hands
// them to the services and the HTTP API, and runs them until shutdown. It is
// the only package that knows every layer; cmd/server only calls Run.
package server

import (
	"context"
	"errors"
	"net/http"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/adapter/metrics"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/adapter/modbusclient"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/adapter/promquery"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/config"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infrastructure/postgres"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/httpserver"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/repository"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/fancontrol"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/journal"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/polling"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/transport/httpapi"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/transport/livehub"
)

// Run builds the server from cfg (the database, Polling, the Event log, Fan
// control, live updates, metrics and the HTTP API) and serves until ctx is
// cancelled; it returns the process exit code. A failure is logged here, once.
func Run(ctx context.Context, cfg config.Server, log *logger.Logger) int {
	db, closeDB, err := postgres.Open(ctx, postgres.Options(cfg.Postgres), log)
	if err != nil {
		return config.StartupFailed(ctx, log, err)
	}
	defer closeDB()

	verifier, err := newVerifier(cfg.Auth)
	if err != nil {
		return config.StartupFailed(ctx, log, err)
	}
	parts, err := assemble(ctx, cfg, db, log)
	if conflict, ok := asRulesConflict(err); ok {
		return config.StartupRefused(ctx, eventRulesConflict, "fan control rules conflict", logger.Any("conflicts", conflict.Conflicts))
	}
	if err != nil {
		return config.StartupFailed(ctx, log, err)
	}
	stopIngest := startIngest(ctx, cfg.Modbus, parts, log)
	defer stopIngest() // runs before closeDB, so the last writes still reach the database

	if err := serve(ctx, cfg.HTTP, handlerGroups(parts, verifier), parts.hub.Shutdown, log); err != nil {
		log.Error(ctx, eventServerFailed, "server stopped with error", err)
		return config.ExitFailure
	}
	return config.ExitOK
}

// asRulesConflict returns err as Fan control's rules conflicting, if it is.
func asRulesConflict(err error) (*rulesConflictError, bool) {
	var conflict *rulesConflictError
	ok := errors.As(err, &conflict)
	return conflict, ok
}

// assemble builds the server's long-lived parts and wires them together:
// live pushes and metrics, the Event log, the status board, the relay card,
// and Fan control.
func assemble(ctx context.Context, cfg config.Server, db *postgres.DB, log *logger.Logger) (serverParts, error) {
	hub := livehub.NewHub(liveQueueSize)
	live := httpapi.NewLivePublisher(hub, cfg.RelayLabels)
	rules := rulesOf(cfg)
	observed := metrics.New(polledDevices, cfg.RelayLabels, ruleIDs(rules), hub.Subscribers)
	published := fanOut{live, observed} // who hears every publication
	eventLog := journal.New(repository.NewEvents(db), published, eventQueueSize, log, journal.WithDropObserver(observed))
	board := polling.NewStatusBoard(polledDevices, published, eventLog, log, polling.WithObserver(observed))
	relayCard := polling.NewRelayCard(polling.RelayCardDeps{
		Client:    modbusclient.NewRelayCard(endpoint(cfg.Modbus, cfg.Modbus.RelayCard)),
		Interval:  cfg.Modbus.PollInterval,
		Board:     board,
		Publisher: published,
		Log:       log,
	})
	fanControl, fanSettings, err := startFanControl(ctx, db, rules, relayCard, board, eventLog, live, log)
	if err != nil {
		return serverParts{}, err
	}
	return serverParts{
		db: db, hub: hub, published: published, board: board, relayCard: relayCard, relayLabels: cfg.RelayLabels,
		journal: eventLog, fanFeed: fancontrol.NewFeed(), fanControl: fanControl, fanSettings: fanSettings,
		metrics: observed, prometheus: promquery.NewClient(cfg.PrometheusURL, prometheusTimeout),
	}, nil
}

// serve runs the HTTP API until ctx is cancelled, then closes the live
// connections with closeLive: http.Server.Shutdown neither closes nor waits
// for WebSockets, so they are told to close and waited for, within the same
// shutdown time limit.
func serve(ctx context.Context, httpCfg config.HTTP, groups []httpapi.HandlerGroup, closeLive func(context.Context) error, log *logger.Logger) error {
	srv := &http.Server{
		Addr:              httpCfg.ListenAddr(),
		Handler:           httpapi.NewRouter(log, groups...), //nolint:contextcheck // handlers use each request's own context
		ReadHeaderTimeout: readHeaderTimeout,
	}
	log.Info(ctx, eventServerStarted, "http server listening", logger.Int("port", httpCfg.Port))
	runErr := httpserver.Run(ctx, srv, httpCfg.ShutdownTimeout)
	liveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), httpCfg.ShutdownTimeout)
	defer cancel()
	if err := errors.Join(runErr, closeLive(liveCtx)); err != nil {
		return err
	}
	log.Info(ctx, eventServerStopped, "shut down cleanly")
	return nil
}
