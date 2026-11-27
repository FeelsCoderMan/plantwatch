// Package polling is the service that Polls every Device: one Loop per
// Device on a shared schedule, the status board holding every Device's
// health, and the Sensor's and relay card's Poll steps. It reaches the
// hardware only through the field-client interfaces below (adapter/modbusclient).
package polling

import (
	"context"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

// SensorClient reads the Sensor; Close ends its connection.
type SensorClient interface {
	ReadSensor(ctx context.Context) (device.SensorReading, error)
	Close()
}

// TemperatureSink takes each Sensor Poll's temperature: fresh after a
// successful Poll, not fresh after a failed one. It must not block.
type TemperatureSink interface {
	ObserveTemperature(celsius float64, fresh bool)
}

// DiscardTemperatures is a TemperatureSink for Sensors whose temperatures
// nobody acts on.
var DiscardTemperatures TemperatureSink = discardTemperatures{}

type discardTemperatures struct{}

func (discardTemperatures) ObserveTemperature(float64, bool) {}

// Sensor Polls the Sensor, sends each Poll's batch to out, and hands its
// temperature to temperatures. It never blocks on out: a full channel drops
// the batch (ADR 0007).
type Sensor struct {
	client       SensorClient
	interval     time.Duration
	out          chan<- []measurement.Measurement
	temperatures TemperatureSink
	board        *StatusBoard
	log          *logger.Logger
}

// SensorDeps is what a Sensor is built from (a parameter object: every field
// is required).
type SensorDeps struct {
	Client       SensorClient                     // reads the Sensor
	Interval     time.Duration                    // how often to Poll while healthy
	Out          chan<- []measurement.Measurement // where each Poll's batch goes, never waited on
	Temperatures TemperatureSink                  // who acts on each temperature
	Board        *StatusBoard                     // where each Poll's outcome is recorded
	Log          *logger.Logger
}

// NewSensor returns the Sensor's poller; call Run.
func NewSensor(d SensorDeps) *Sensor {
	return &Sensor{client: d.Client, interval: d.Interval, out: d.Out, temperatures: d.Temperatures, board: d.Board, log: d.Log}
}

// Run Polls the Sensor on the shared Loop until ctx is cancelled; then it
// closes the connection.
func (s *Sensor) Run(ctx context.Context) {
	defer s.client.Close()
	Loop{Device: device.Sensor, Poll: s.poll, Interval: s.interval, Board: s.board, Log: s.log}.Run(ctx)
}

// poll reads the Sensor once and hands the batch and temperature on. A Poll
// cut short by shutdown hands nothing on.
func (s *Sensor) poll(ctx context.Context) error {
	values, err := s.client.ReadSensor(ctx)
	at := time.Now().UTC()
	if isShuttingDown(ctx) {
		return err
	}
	if err == nil {
		s.handOn(ctx, sensorBatch(values, at))
	}
	s.temperatures.ObserveTemperature(values.Temperature, err == nil)
	return err
}

// handOn sends batch without blocking; a full channel drops it (ADR 0007).
func (s *Sensor) handOn(ctx context.Context, batch []measurement.Measurement) {
	select {
	case s.out <- batch:
	default:
		s.board.batchDropped()
		s.log.Warn(ctx, eventMeasurementsDropped, "measurement channel full; batch dropped",
			logger.String("device", string(device.Sensor)))
	}
}

// sensorBatch turns one Poll's values into Measurements sharing at.
func sensorBatch(v device.SensorReading, at time.Time) []measurement.Measurement {
	return []measurement.Measurement{
		{Device: device.Sensor, Quantity: measurement.QuantityTemperature, Value: v.Temperature, MeasuredAt: at},
		{Device: device.Sensor, Quantity: measurement.QuantityHumidity, Value: v.Humidity, MeasuredAt: at},
	}
}
