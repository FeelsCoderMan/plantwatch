package main

import (
	"context"
	"sync"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/config"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/ingest"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/store"
)

// startIngest starts one poller per Device and the recorder, connected by a
// bounded channel (ADR 0007). Pollers report each Poll's outcome to board.
// The recorder publishes each batch to live connections before storing it. The returned stop waits for the pollers to stop
// (they stop when ctx is cancelled), closes the channel, and waits for the
// recorder to drain it, in that order.
func startIngest(ctx context.Context, modbus config.Modbus, db *store.DB, board *device.StatusBoard, live ingest.Publisher, log *logger.Logger) (stop func()) {
	batches := make(chan []measurement.Measurement, measurementBuffer)

	var pollers sync.WaitGroup
	pollers.Go(func() {
		device.NewSensorPoller(sensorEndpoint(modbus), pollTiming(modbus), batches, board, log).Run(ctx)
	})

	var recorder sync.WaitGroup
	recorder.Go(func() {
		ingest.NewRecorder(store.NewMeasurements(db), live, log).Run(ctx, batches)
	})

	return func() {
		pollers.Wait()
		close(batches)
		recorder.Wait()
	}
}

func sensorEndpoint(m config.Modbus) device.Endpoint {
	return device.Endpoint{Host: m.SimHost, Port: m.Sensor.Port, UnitID: m.Sensor.UnitID}
}

func pollTiming(m config.Modbus) device.PollTiming {
	return device.PollTiming{Interval: m.PollInterval, Timeout: m.RequestTimeout}
}
