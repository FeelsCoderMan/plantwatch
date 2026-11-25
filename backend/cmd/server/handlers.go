package main

import (
	"github.com/FeelsCoderMan/plantwatch/backend/internal/api"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/auth"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/realtime"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/store"
)

// sessions is what sign-in and the route guards need: the token signer and
// verifier, and the session cookie's settings.
type sessions struct {
	tokens  *auth.Tokens
	cookies api.CookieSettings
}

// handlerGroups lists every endpoint group the server mounts. Adding a group
// is one line here plus its constructor in internal/api, and one line in the
// route-table test (routes_test.go) saying what it demands.
func handlerGroups(db *store.DB, hub *realtime.Hub, board *device.StatusBoard, s sessions) []api.HandlerGroup {
	access := api.NewAccess(s.tokens)
	return []api.HandlerGroup{
		api.NewHealth(db),
		api.NewAuth(store.NewUsers(db), s.tokens, s.cookies, access),
		api.NewMeasurements(store.NewMeasurements(db), access),
		api.NewDevices(board, access),
		api.NewLive(hub, access),
	}
}
