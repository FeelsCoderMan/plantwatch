package main

import (
	"github.com/FeelsCoderMan/plantwatch/backend/internal/api"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/auth"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/fancontrol"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/metrics"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/promquery"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/realtime"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/store"
)

// sessions is what sign-in and the route guards need: the token signer and
// verifier, and the session cookie's settings.
type sessions struct {
	tokens  *auth.Tokens
	cookies api.CookieSettings
}

// serverParts are the long-lived pieces the endpoint groups serve from.
type serverParts struct {
	db          *store.DB
	hub         *realtime.Hub
	board       *device.StatusBoard
	relayCard   *device.RelayPoller
	relayLabels []string
	journal     *audit.Journal
	fanControl  *fancontrol.Controller
	fanSettings *fancontrol.Service
	metrics     *metrics.Metrics
	prometheus  *promquery.Client
}

// handlerGroups lists every endpoint group the server mounts. Adding a group
// is one line here plus its constructor in internal/api, and one line in the
// route-table test (routes_test.go) saying what it demands.
func handlerGroups(p serverParts, s sessions) []api.HandlerGroup {
	access := api.NewAccess(s.tokens)
	return []api.HandlerGroup{
		api.NewHealth(p.db),
		api.NewMetrics(p.metrics),
		api.NewAuth(store.NewUsers(p.db), s.tokens, s.cookies, access),
		api.NewMeasurements(store.NewMeasurements(p.db), access),
		api.NewDevices(p.board, access),
		api.NewRelays(p.relayCard, p.board, p.relayLabels, p.journal, p.fanControl, access),
		api.NewFanControl(p.fanSettings, access),
		api.NewPollSuccess(p.prometheus, polledDevices, access),
		api.NewEvents(store.NewEvents(p.db), access),
		api.NewLive(p.hub, access),
	}
}
