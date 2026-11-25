package main

import (
	"github.com/FeelsCoderMan/plantwatch/backend/internal/api"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/realtime"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/store"
)

// handlerGroups lists every endpoint group the server mounts. Adding a group
// is one line here plus its constructor in internal/api.
func handlerGroups(db *store.DB, hub *realtime.Hub, board *device.StatusBoard) []api.HandlerGroup {
	return []api.HandlerGroup{
		api.NewHealth(db),
		api.NewMeasurements(store.NewMeasurements(db)),
		api.NewDevices(board),
		api.NewLive(hub),
	}
}
