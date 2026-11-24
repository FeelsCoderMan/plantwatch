// Command modbus-sim is the Simulator: it hosts the simulated Devices and
// answers for them over Modbus TCP, one port per Device, until SIGINT/SIGTERM.
package main

import (
	"context"
	"math/rand/v2"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/bootstrap"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/config"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/sim"
)

func main() {
	os.Exit(run())
}

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, log, ok := bootstrap.Load(ctx, config.LoadSimulator)
	if !ok {
		return bootstrap.ExitFailure
	}

	if err := serveSensor(ctx, cfg, log); err != nil {
		log.Error(ctx, eventSimulatorFailed, "simulator stopped with error", err)
		return bootstrap.ExitFailure
	}
	log.Info(ctx, eventSimulatorStopped, "simulator stopped")
	return bootstrap.ExitOK
}

// serveSensor walks the Sensor's values and serves them until ctx is cancelled,
// then waits for the walk to stop.
func serveSensor(ctx context.Context, cfg config.Simulator, log *logger.Logger) error {
	sensor := sim.NewSensor(sim.SensorState{Temperature: sim.SensorStartTemperature, Humidity: sim.SensorStartHumidity})

	var walk sync.WaitGroup
	walk.Go(func() { sensor.Run(ctx, unseededRand(), cfg.SensorTick) })
	defer walk.Wait()

	log.Info(ctx, eventSimulatorStarted, "simulator started",
		logger.Any("devices", []deviceInfo{{Name: sensorDeviceName, Port: cfg.Sensor.Port, UnitID: cfg.Sensor.UnitID}}))
	srv := sim.NewSensorServer(sim.ServerConfig{Port: cfg.Sensor.Port, UnitID: cfg.Sensor.UnitID}, sensor, log)
	return srv.Run(ctx)
}

// deviceInfo describes one served Device in the start-up record.
type deviceInfo struct {
	Name   string `json:"name"`
	Port   int    `json:"port"`
	UnitID uint8  `json:"unit_id"`
}

// unseededRand returns a random source that differs on every run.
func unseededRand() *rand.Rand {
	return rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())) //nolint:gosec // simulation noise, not security
}
