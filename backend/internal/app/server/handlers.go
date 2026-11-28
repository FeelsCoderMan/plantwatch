package server

import (
	"github.com/FeelsCoderMan/plantwatch/backend/internal/adapter/metrics"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/adapter/promquery"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infrastructure/postgres"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/repository"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/fancontrol"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/journal"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/polling"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/transport/httpapi"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/transport/livehub"
)

// serverParts are the long-lived pieces the server is built from: what the
// endpoint groups serve from, and what polling feeds.
type serverParts struct {
	db          *postgres.DB
	hub         *livehub.Hub
	published   fanOut // every publication, to the consoles and the metrics
	board       *polling.StatusBoard
	relayCard   *polling.RelayCard
	relayLabels []string
	journal     *journal.Journal
	fanFeed     *fancontrol.Feed
	fanControl  *fancontrol.Controllers
	fanSettings *fancontrol.Service
	metrics     *metrics.Metrics
	prometheus  *promquery.Client
}

// handlerGroups lists every endpoint group the server mounts. Adding a group
// is one line here plus its constructor in internal/transport/httpapi, and
// one line in the route-table test (routes_test.go) saying what it demands.
func handlerGroups(p serverParts, verifier httpapi.SessionVerifier) []httpapi.HandlerGroup {
	access := httpapi.NewAccess(verifier)
	return []httpapi.HandlerGroup{
		httpapi.NewHealth(p.db),
		httpapi.NewMetrics(p.metrics),
		httpapi.NewMeasurements(repository.NewMeasurements(p.db), access),
		httpapi.NewDevices(p.board, access),
		httpapi.NewRelays(httpapi.RelaysDeps{
			Switcher: p.relayCard,
			Devices:  p.board,
			Labels:   p.relayLabels,
			Events:   p.journal,
			Auto:     p.fanControl,
			Access:   access,
		}),
		httpapi.NewFanControl(p.fanSettings, access),
		httpapi.NewPollSuccess(p.prometheus, polledDevices, access),
		httpapi.NewEvents(repository.NewEvents(p.db), access),
		httpapi.NewLive(p.hub, access),
	}
}
