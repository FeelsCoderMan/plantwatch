package server

import (
	"context"
	"sync"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/adapter/modbusclient"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/config"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infrastructure/postgres"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/ingest"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/polling"
)

// startIngest starts the pollers (the Sensor's, and the relay card's), the
// Measurement recorder they feed through a bounded channel (ADR 0007), Fan
// control (fed each Sensor temperature), and the journal that writes status
// Events. Pollers report each Poll's outcome to the board. The returned stop
// waits for the pollers and Fan control to stop (they stop when ctx is
// cancelled), then closes the channel and waits for the recorder and the
// journal to drain what is left.
func startIngest(ctx context.Context, modbus config.Modbus, p serverParts, log *logger.Logger) (stop func()) {
	batches := make(chan []measurement.Measurement, measurementBuffer)

	var pollers sync.WaitGroup
	pollers.Go(func() {
		polling.NewSensor(polling.SensorDeps{
			Client:       modbusclient.NewSensor(endpoint(modbus, modbus.Sensor)),
			Interval:     modbus.PollInterval,
			Out:          batches,
			Temperatures: p.fanFeed,
			Board:        p.board,
			Log:          log,
		}).Run(ctx)
	})
	pollers.Go(func() { p.relayCard.Run(ctx) })
	pollers.Go(func() { p.fanFeed.Run(ctx, p.fanControl) })

	var writers sync.WaitGroup
	writers.Go(func() {
		ingest.NewRecorder(postgres.NewMeasurements(p.db), p.published, log).Run(ctx, batches)
	})
	writers.Go(func() { p.journal.Run(ctx) }) // drains its queue once ctx is cancelled

	return func() {
		pollers.Wait()
		close(batches)
		writers.Wait()
	}
}

// endpoint is where the Simulator serves d, with the Modbus request timeout.
func endpoint(m config.Modbus, d config.ModbusDevice) modbusclient.Endpoint {
	return modbusclient.Endpoint{Host: m.SimHost, Port: d.Port, UnitID: d.UnitID, Timeout: m.RequestTimeout}
}
