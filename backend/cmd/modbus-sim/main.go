// Command modbus-sim is the Simulator: it hosts the simulated Devices and
// answers for them over Modbus TCP, one port per Device, until SIGINT/SIGTERM.
package main

import (
	"context"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/bootstrap"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/config"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/server"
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

// serveSensor walks the Sensor's values and serves them until ctx is
// cancelled: the Modbus server on an internal port, the fault proxy on the
// Sensor's public port in front of it (ADR 0008), and the admin API that
// switches the proxy's Fault. It waits for all of them to stop.
func serveSensor(ctx context.Context, cfg config.Simulator, log *logger.Logger) error {
	sensor := sim.NewSensor(sim.SensorState{Temperature: sim.SensorStartTemperature, Humidity: sim.SensorStartHumidity})
	internalPort := cfg.Sensor.Port + internalPortOffset
	proxy := sim.NewFaultProxy(listenAddr("", cfg.Sensor.Port), listenAddr(loopback, internalPort))
	modbusServer := sim.NewSensorServer(sim.ServerConfig{Host: loopback, Port: internalPort, UnitID: cfg.Sensor.UnitID}, sensor, log)
	admin := &http.Server{
		Addr:              listenAddr("", cfg.AdminPort),
		Handler:           sim.NewAdmin(map[string]sim.FaultSwitch{sensorDeviceName: proxy}, log), //nolint:contextcheck // handlers use each request's own context
		ReadHeaderTimeout: readHeaderTimeout,
	}

	log.Info(ctx, eventSimulatorStarted, "simulator started",
		logger.Any("devices", []deviceInfo{{Name: sensorDeviceName, Port: cfg.Sensor.Port, UnitID: cfg.Sensor.UnitID}}),
		logger.Int("admin_port", cfg.AdminPort))
	return runAll(ctx,
		func(ctx context.Context) error { sensor.Run(ctx, unseededRand(), cfg.SensorTick); return nil },
		modbusServer.Run,
		proxy.Run,
		func(ctx context.Context) error { return server.Run(ctx, admin, adminShutdownTimeout) },
	)
}

// runAll runs every part until ctx is cancelled or one fails; a failure stops
// the others. It waits for all of them and returns the first error.
func runAll(ctx context.Context, parts ...func(context.Context) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	errs := make(chan error, len(parts))
	var running sync.WaitGroup
	for _, run := range parts {
		running.Go(func() {
			err := run(ctx)
			if err != nil {
				cancel()
			}
			errs <- err
		})
	}
	running.Wait()
	close(errs)
	var first error
	for err := range errs {
		if first == nil {
			first = err
		}
	}
	return first
}

// listenAddr joins host and port; an empty host means every interface.
func listenAddr(host string, port int) string {
	return net.JoinHostPort(host, strconv.Itoa(port))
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
