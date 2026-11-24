package testutil

import (
	"context"
	"testing"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/sim"
)

// StartSensorSimulator serves a Sensor that never ticks, so it always reports
// the start state (26.5 °C, 55 % RH), on a free local port with unitID, until
// the test ends. It returns the address.
func StartSensorSimulator(t *testing.T, unitID uint8) string {
	t.Helper()
	addr := FreeAddr(t)
	sensor := sim.NewSensor(sim.SensorState{Temperature: sim.SensorStartTemperature, Humidity: sim.SensorStartHumidity})
	srv := sim.NewSensorServer(sim.ServerConfig{Host: "127.0.0.1", Port: SplitPort(t, addr), UnitID: unitID}, sensor, logger.Discard())

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("simulator stopped with error: %v", err)
		}
	})
	WaitUntilListening(t, addr)
	return addr
}
