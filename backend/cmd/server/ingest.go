package main

import (
	"context"
	"sync"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/config"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/fancontrol"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/ingest"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/store"
)

// ingestParts are the long-lived pieces polling feeds.
type ingestParts struct {
	board      *device.StatusBoard
	relayCard  *device.RelayPoller
	journal    *audit.Journal
	live       ingest.Publisher
	fanFeed    *fancontrol.Feed
	fanControl *fancontrol.Controller
}

// startIngest starts the pollers (the Sensor's, and the relay card's), the
// Measurement recorder they feed through a bounded channel (ADR 0007), Fan
// control (fed each Sensor temperature), and the journal that writes status
// Events. Pollers report each Poll's outcome to the board. The returned stop
// waits for the pollers and Fan control to stop (they stop when ctx is
// cancelled), then closes the channel and waits for the recorder and the
// journal to drain what is left.
func startIngest(ctx context.Context, modbus config.Modbus, db *store.DB, p ingestParts, log *logger.Logger) (stop func()) {
	batches := make(chan []measurement.Measurement, measurementBuffer)

	var pollers sync.WaitGroup
	pollers.Go(func() {
		device.NewSensorPoller(sensorEndpoint(modbus), pollTiming(modbus), batches, p.fanFeed, p.board, log).Run(ctx)
	})
	pollers.Go(func() { p.relayCard.Run(ctx) })
	pollers.Go(func() { p.fanFeed.Run(ctx, p.fanControl) })

	var writers sync.WaitGroup
	writers.Go(func() {
		ingest.NewRecorder(store.NewMeasurements(db), p.live, log).Run(ctx, batches)
	})
	writers.Go(func() { p.journal.Run(ctx) }) // drains its queue once ctx is cancelled

	return func() {
		pollers.Wait()
		close(batches)
		writers.Wait()
	}
}

func relayCardEndpoint(m config.Modbus) device.Endpoint {
	return device.Endpoint{Host: m.SimHost, Port: m.RelayCard.Port, UnitID: m.RelayCard.UnitID}
}

func sensorEndpoint(m config.Modbus) device.Endpoint {
	return device.Endpoint{Host: m.SimHost, Port: m.Sensor.Port, UnitID: m.Sensor.UnitID}
}

func pollTiming(m config.Modbus) device.PollTiming {
	return device.PollTiming{Interval: m.PollInterval, Timeout: m.RequestTimeout}
}
