package simulator_test

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/simonvetter/modbus"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/testutil"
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

	addr := testutil.StartSensorSimulator(t, sensorUnitID)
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
