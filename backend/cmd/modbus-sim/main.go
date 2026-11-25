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

	if err := serveDevices(ctx, cfg, log); err != nil {
		log.Error(ctx, eventSimulatorFailed, "simulator stopped with error", err)
		return bootstrap.ExitFailure
	}
	log.Info(ctx, eventSimulatorStopped, "simulator stopped")
	return bootstrap.ExitOK
}

// serveDevices serves every Device until ctx is cancelled: each one's
// Modbus server on an internal port behind a fault proxy on its public port
// (ADR 0008), the Sensor's random walk, and the admin API that switches the
// proxies' Faults. It waits for all of them to stop.
func serveDevices(ctx context.Context, cfg config.Simulator, log *logger.Logger) error {
	sensor := sim.NewSensor(sim.SensorState{Temperature: sim.SensorStartTemperature, Humidity: sim.SensorStartHumidity})
	sensorProxy, sensorServer := faultable(cfg.Sensor, func(sc sim.ServerConfig) *sim.DeviceServer {
		return sim.NewSensorServer(sc, sensor, log)
	})
	relayProxy, relayServer := faultable(cfg.RelayCard, func(sc sim.ServerConfig) *sim.DeviceServer {
		return sim.NewRelayCardServer(sc, sim.NewRelayCard(), log)
	})
	admin := &http.Server{
		Addr: listenAddr("", cfg.AdminPort),
		Handler: sim.NewAdmin(map[string]sim.FaultSwitch{ //nolint:contextcheck // handlers use each request's own context
			sensorDeviceName: sensorProxy,
			relayDeviceName:  relayProxy,
		}, sensor, log),
		ReadHeaderTimeout: readHeaderTimeout,
	}

	log.Info(ctx, eventSimulatorStarted, "simulator started",
		logger.Any("devices", []deviceInfo{
			{Name: sensorDeviceName, Port: cfg.Sensor.Port, UnitID: cfg.Sensor.UnitID},
			{Name: relayDeviceName, Port: cfg.RelayCard.Port, UnitID: cfg.RelayCard.UnitID},
		}),
		logger.Int("admin_port", cfg.AdminPort))
	return runAll(ctx,
		func(ctx context.Context) error { sensor.Run(ctx, unseededRand(), cfg.SensorTick); return nil },
		sensorServer.Run, sensorProxy.Run,
		relayServer.Run, relayProxy.Run,
		func(ctx context.Context) error { return server.Run(ctx, admin, adminShutdownTimeout) },
	)
}

// faultable builds a Device's Modbus server on loopback at its public port +
// internalPortOffset, and the fault proxy that owns its public port.
func faultable(d config.ModbusDevice, newServer func(sim.ServerConfig) *sim.DeviceServer) (*sim.FaultProxy, *sim.DeviceServer) {
	internalPort := d.Port + internalPortOffset
	proxy := sim.NewFaultProxy(listenAddr("", d.Port), listenAddr(loopback, internalPort))
	return proxy, newServer(sim.ServerConfig{Host: loopback, Port: internalPort, UnitID: d.UnitID})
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
