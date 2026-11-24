package sim_test

import (
	"context"
	"errors"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/simonvetter/modbus"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/sim"
)

func TestSensorServer_OverTheWire(t *testing.T) {
	// Start values 26.5 °C / 55 % RH encode to 265 / 550 (tenths, per the Register map).
	tests := map[string]struct {
		unitID  uint8
		read    func(c *modbus.ModbusClient) ([]uint16, error)
		want    []uint16
		wantErr error
	}{
		"temperature at input register 0": {
			unitID: sensorUnitID,
			read:   readInput(0, 1),
			want:   []uint16{265},
		},
		"humidity at input register 1": {
			unitID: sensorUnitID,
			read:   readInput(1, 1),
			want:   []uint16{550},
		},
		"both registers in one read": {
			unitID: sensorUnitID,
			read:   readInput(0, 2),
			want:   []uint16{265, 550},
		},
		"address outside the map": {
			unitID:  sensorUnitID,
			read:    readInput(2, 1),
			wantErr: modbus.ErrIllegalDataAddress,
		},
		"read running past the map": {
			unitID:  sensorUnitID,
			read:    readInput(1, 2),
			wantErr: modbus.ErrIllegalDataAddress,
		},
		"holding registers are not a Sensor object": {
			unitID: sensorUnitID,
			read: func(c *modbus.ModbusClient) ([]uint16, error) {
				return c.ReadRegisters(0, 1, modbus.HOLDING_REGISTER)
			},
			wantErr: modbus.ErrIllegalFunction,
		},
		"coils are not a Sensor object": {
			unitID: sensorUnitID,
			read: func(c *modbus.ModbusClient) ([]uint16, error) {
				_, err := c.ReadCoils(0, 1)
				return nil, err
			},
			wantErr: modbus.ErrIllegalFunction,
		},
		"another unit ID": {
			unitID:  sensorUnitID + 1,
			read:    readInput(0, 1),
			wantErr: modbus.ErrGWTargetFailedToRespond,
		},
	}

	addr := startSensorServer(t)
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			client := dial(t, addr, tc.unitID)

			got, err := tc.read(client)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error: want %v, got %v", tc.wantErr, err)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Fatalf("registers mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// startSensorServer runs a Sensor server that never ticks (so its values stay
// at the start state) on a free local port, until the test ends.
func startSensorServer(t *testing.T) string {
	t.Helper()
	addr := freeAddr(t)
	_, port, _ := net.SplitHostPort(addr)
	sensor := sim.NewSensor(sim.SensorState{Temperature: sim.SensorStartTemperature, Humidity: sim.SensorStartHumidity})
	srv := sim.NewSensorServer(sim.ServerConfig{Host: "127.0.0.1", Port: mustAtoi(t, port), UnitID: sensorUnitID}, sensor, logger.Discard())

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- srv.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("server stopped with error: %v", err)
		}
	})
	waitUntilListening(t, addr)
	return addr
}

func readInput(addr, quantity uint16) func(c *modbus.ModbusClient) ([]uint16, error) {
	return func(c *modbus.ModbusClient) ([]uint16, error) {
		return c.ReadRegisters(addr, quantity, modbus.INPUT_REGISTER)
	}
}

// dial opens a real Modbus TCP client to addr, addressing unitID.
func dial(t *testing.T, addr string, unitID uint8) *modbus.ModbusClient {
	t.Helper()
	c, err := modbus.NewClient(&modbus.ClientConfiguration{URL: "tcp://" + addr, Timeout: clientTimeout})
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	if err := c.Open(); err != nil {
		t.Fatalf("open client: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	if err := c.SetUnitId(unitID); err != nil {
		t.Fatalf("set unit id: %v", err)
	}
	return c
}

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("find free port: %v", err)
	}
	addr := ln.Addr().String()
	if err := ln.Close(); err != nil {
		t.Fatalf("release free port: %v", err)
	}
	return addr
}

func waitUntilListening(t *testing.T, addr string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		conn, err := (&net.Dialer{Timeout: 50 * time.Millisecond}).DialContext(t.Context(), "tcp", addr)
		if err == nil {
			_ = conn.Close()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("server never listened on %s", addr)
}

func mustAtoi(t *testing.T, s string) int {
	t.Helper()
	n, err := strconv.Atoi(s)
	if err != nil {
		t.Fatalf("atoi %q: %v", s, err)
	}
	return n
}
