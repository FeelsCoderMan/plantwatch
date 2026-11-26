// Package modbussim is the app that assembles the Simulator: each simulated
// Device's Modbus server behind its fault proxy (ADR 0008), the Sensor's
// random walk, and the admin API. cmd/modbus-sim only calls Run.
package modbussim

import (
	"context"
	"math/rand/v2"
	"net"
	"net/http"
	"strconv"
	"sync"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/config"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/httpserver"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/simulator"
)

// Run serves every simulated Device from cfg until ctx is cancelled and
// returns the process exit code. A failure is logged here, once.
func Run(ctx context.Context, cfg config.Simulator, log *logger.Logger) int {
	if err := serveDevices(ctx, cfg, log); err != nil {
		log.Error(ctx, eventSimulatorFailed, "simulator stopped with error", err)
		return config.ExitFailure
	}
	log.Info(ctx, eventSimulatorStopped, "simulator stopped")
	return config.ExitOK
}

// serveDevices serves every Device until ctx is cancelled: each one's
// Modbus server on an internal port behind a fault proxy on its public port
// (ADR 0008), the Sensor's random walk, and the admin API that switches the
// proxies' Faults. It waits for all of them to stop.
func serveDevices(ctx context.Context, cfg config.Simulator, log *logger.Logger) error {
	sensor := simulator.NewSensor(simulator.SensorState{Temperature: simulator.SensorStartTemperature, Humidity: simulator.SensorStartHumidity})
	sensorProxy, sensorServer := faultable(cfg.Sensor, func(sc simulator.ServerConfig) *simulator.DeviceServer {
		return simulator.NewSensorServer(sc, sensor, log)
	})
	relayProxy, relayServer := faultable(cfg.RelayCard, func(sc simulator.ServerConfig) *simulator.DeviceServer {
		return simulator.NewRelayCardServer(sc, simulator.NewRelayCard(), log)
	})
	admin := &http.Server{
		Addr: listenAddr("", cfg.AdminPort),
		Handler: simulator.NewAdmin(map[string]simulator.FaultSwitch{ //nolint:contextcheck // handlers use each request's own context
			string(device.Sensor):    sensorProxy,
			string(device.RelayCard): relayProxy,
		}, sensor, log),
		ReadHeaderTimeout: readHeaderTimeout,
	}

	log.Info(ctx, eventSimulatorStarted, "simulator started",
		logger.Any("devices", []deviceInfo{
			{Name: string(device.Sensor), Port: cfg.Sensor.Port, UnitID: cfg.Sensor.UnitID},
			{Name: string(device.RelayCard), Port: cfg.RelayCard.Port, UnitID: cfg.RelayCard.UnitID},
		}),
		logger.Int("admin_port", cfg.AdminPort))
	return runAll(ctx,
		func(ctx context.Context) error { sensor.Run(ctx, unseededRand(), cfg.SensorTick); return nil },
		sensorServer.Run, sensorProxy.Run,
		relayServer.Run, relayProxy.Run,
		func(ctx context.Context) error { return httpserver.Run(ctx, admin, adminShutdownTimeout) },
	)
}

// faultable builds a Device's Modbus server on loopback at its public port +
// internalPortOffset, and the fault proxy that owns its public port.
func faultable(d config.ModbusDevice, newServer func(simulator.ServerConfig) *simulator.DeviceServer) (*simulator.FaultProxy, *simulator.DeviceServer) {
	internalPort := d.Port + internalPortOffset
	proxy := simulator.NewFaultProxy(listenAddr("", d.Port), listenAddr(loopback, internalPort))
	return proxy, newServer(simulator.ServerConfig{Host: loopback, Port: internalPort, UnitID: d.UnitID})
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
