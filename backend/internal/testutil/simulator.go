package testutil

import (
	"context"
	"testing"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/simulator"
)

// StartSensorSimulator serves a Sensor that never ticks, so it always reports
// the start state (26.5 °C, 55 % RH), on a free local port with unitID, until
// the test ends. It returns the address.
func StartSensorSimulator(t *testing.T, unitID uint8) string {
	t.Helper()
	return StartSensorSimulatorAt(t, unitID, simulator.SensorState{Temperature: simulator.SensorStartTemperature, Humidity: simulator.SensorStartHumidity})
}

// StartSensorSimulatorAt is StartSensorSimulator reporting reading instead,
// which may be anything a register can hold, even an impossible value.
func StartSensorSimulatorAt(t *testing.T, unitID uint8, reading simulator.SensorState) string {
	t.Helper()
	addr := FreeAddr(t)
	sensor := simulator.NewSensor(reading)
	srv := simulator.NewSensorServer(simulator.ServerConfig{Host: "127.0.0.1", Port: SplitPort(t, addr), UnitID: unitID}, sensor, logger.Discard())
	runUntilCleanup(t, "simulator", srv.Run)
	WaitUntilListening(t, addr)
	return addr
}

// StartFaultySensorSimulator is StartSensorSimulator behind a fault proxy, as
// the real Simulator serves it. It returns the proxy's address, where Polls
// go, and the proxy, to inject Faults.
func StartFaultySensorSimulator(t *testing.T, unitID uint8) (string, *simulator.FaultProxy) {
	t.Helper()
	return behindFaultProxy(t, StartSensorSimulator(t, unitID))
}

// StartRelayCardSimulator serves a Relay card (every Channel off) on a free
// local port with unitID, until the test ends. It returns the address.
func StartRelayCardSimulator(t *testing.T, unitID uint8) string {
	t.Helper()
	addr := FreeAddr(t)
	srv := simulator.NewRelayCardServer(simulator.ServerConfig{Host: "127.0.0.1", Port: SplitPort(t, addr), UnitID: unitID}, simulator.NewRelayCard(), logger.Discard())
	runUntilCleanup(t, "relay card simulator", srv.Run)
	WaitUntilListening(t, addr)
	return addr
}

// StartFaultyRelayCardSimulator is StartRelayCardSimulator behind a fault
// proxy, as the real Simulator serves it.
func StartFaultyRelayCardSimulator(t *testing.T, unitID uint8) (string, *simulator.FaultProxy) {
	t.Helper()
	return behindFaultProxy(t, StartRelayCardSimulator(t, unitID))
}

// behindFaultProxy puts a fault proxy in front of upstream and returns its
// address and the proxy.
func behindFaultProxy(t *testing.T, upstream string) (string, *simulator.FaultProxy) {
	t.Helper()
	addr := FreeAddr(t)
	proxy := simulator.NewFaultProxy(addr, upstream)
	runUntilCleanup(t, "fault proxy", proxy.Run)
	WaitUntilListening(t, addr)
	return addr, proxy
}

// runUntilCleanup runs run in the background until the test ends, then
// cancels it and fails the test if it stopped with an error.
func runUntilCleanup(t *testing.T, what string, run func(context.Context) error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- run(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("%s stopped with error: %v", what, err)
		}
	})
}
