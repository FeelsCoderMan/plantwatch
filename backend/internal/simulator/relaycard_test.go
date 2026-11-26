package simulator_test

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/simonvetter/modbus"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/simulator"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/testutil"
)

func TestRelayCard_OverTheWire(t *testing.T) {
	off8 := []bool{false, false, false, false, false, false, false, false}

	tests := map[string]struct {
		unitID  uint8
		act     func(c *modbus.ModbusClient) ([]bool, error) // writes, then reads back
		want    []bool
		wantErr error
	}{
		"every Channel starts off": {
			unitID: relayUnitID,
			act:    readCoils(0, 8),
			want:   off8,
		},
		"a switched coil reads back on": {
			unitID: relayUnitID,
			act:    then(writeCoil(3, true), readCoils(0, 8)),
			want:   []bool{false, false, false, true, false, false, false, false},
		},
		"switching it off again": {
			unitID: relayUnitID,
			act:    then(writeCoil(3, true), then(writeCoil(3, false), readCoils(0, 8))),
			want:   off8,
		},
		"the first and last Channels": {
			unitID: relayUnitID,
			act:    then(writeCoil(0, true), then(writeCoil(7, true), readCoils(0, 8))),
			want:   []bool{true, false, false, false, false, false, false, true},
		},
		"reading past the eighth coil": {
			unitID:  relayUnitID,
			act:     readCoils(7, 2),
			wantErr: modbus.ErrIllegalDataAddress,
		},
		"writing past the eighth coil": {
			unitID:  relayUnitID,
			act:     writeCoil(8, true),
			wantErr: modbus.ErrIllegalDataAddress,
		},
		"input registers are not a relay card object": {
			unitID: relayUnitID,
			act: func(c *modbus.ModbusClient) ([]bool, error) {
				_, err := c.ReadRegisters(0, 1, modbus.INPUT_REGISTER)
				return nil, err
			},
			wantErr: modbus.ErrIllegalFunction,
		},
		"another unit ID": {
			unitID:  relayUnitID + 1,
			act:     readCoils(0, 8),
			wantErr: modbus.ErrGWTargetFailedToRespond,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			client := dial(t, testutil.StartRelayCardSimulator(t, relayUnitID), tc.unitID)

			got, err := tc.act(client)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error: want %v, got %v", tc.wantErr, err)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Fatalf("coils mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// The relay card has its own fault proxy: a dropped connection fails a read.
func TestRelayCard_BehindItsFaultProxy(t *testing.T) {
	addr, proxy := testutil.StartFaultyRelayCardSimulator(t, relayUnitID)
	proxy.SetFault(simulator.Fault{Mode: simulator.FaultDrop})

	if _, err := readCoils(0, 8)(dial(t, addr, relayUnitID)); err == nil {
		t.Fatal("a read through a dropping proxy succeeded")
	}
}

func readCoils(addr, quantity uint16) func(c *modbus.ModbusClient) ([]bool, error) {
	return func(c *modbus.ModbusClient) ([]bool, error) {
		return c.ReadCoils(addr, quantity)
	}
}

func writeCoil(addr uint16, on bool) func(c *modbus.ModbusClient) ([]bool, error) {
	return func(c *modbus.ModbusClient) ([]bool, error) {
		return nil, c.WriteCoil(addr, on)
	}
}

// then runs first and, if it succeeded, next.
func then(first, next func(c *modbus.ModbusClient) ([]bool, error)) func(c *modbus.ModbusClient) ([]bool, error) {
	return func(c *modbus.ModbusClient) ([]bool, error) {
		if _, err := first(c); err != nil {
			return nil, err
		}
		return next(c)
	}
}
