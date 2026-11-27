package polling_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/simonvetter/modbus"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/adapter/modbusclient"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/polling"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/simulator"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/testutil"
)

// Switching a Channel writes its coil and reads it back; only a confirmed
// state is reported, and each way it can fail is told apart.
func TestSwitchingAChannel(t *testing.T) {
	tests := map[string]struct {
		card    func(t *testing.T) (addr string, unitID uint8)
		channel int
		on      bool
		wantOn  bool
		wantErr error
	}{
		"switching on is confirmed by reading it back": {
			card:    plainCard,
			channel: 4, on: true,
			wantOn: true,
		},
		"switching off is confirmed too": {
			card:    plainCard,
			channel: 8, on: false,
			wantOn: false,
		},
		"a card that doesn't answer": {
			card:    faultyCard(simulator.Fault{Mode: simulator.FaultDrop}),
			channel: 1, on: true,
			wantErr: device.ErrRelayUnreachable,
		},
		"a card too slow to answer": {
			card:    faultyCard(simulator.Fault{Mode: simulator.FaultDelay, Delay: longDelay}),
			channel: 1, on: true,
			wantErr: device.ErrRelayUnreachable,
		},
		"a card that refuses the write": {
			card: func(t *testing.T) (string, uint8) {
				return testutil.StartRelayCardSimulator(t, relayUnitID), relayUnitID + 1 // addressed as another unit
			},
			channel: 1, on: true,
			wantErr: device.ErrRelayRejected,
		},
		"a card that ignores the write": {
			card:    ignoringCard,
			channel: 2, on: true,
			wantErr: device.ErrReadbackMismatch,
		},
		"a Channel the card doesn't have": {
			card:    plainCard,
			channel: 9, on: true,
			wantErr: device.ErrNoSuchChannel,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			addr, unitID := tc.card(t)
			poller := runRelayCardAt(t, modbusclient.Endpoint{Host: "127.0.0.1", Port: testutil.SplitPort(t, addr), UnitID: unitID, Timeout: requestTimeout})

			on, err := poller.Switch(t.Context(), tc.channel, tc.on)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error: want %v, got %v", tc.wantErr, err)
			}
			if diff := cmp.Diff(tc.wantOn, on); diff != "" {
				t.Fatalf("confirmed state mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// plainCard is the Simulator's relay card.
func plainCard(t *testing.T) (string, uint8) {
	t.Helper()
	return testutil.StartRelayCardSimulator(t, relayUnitID), relayUnitID
}

// faultyCard is the Simulator's relay card behind a fault proxy set to f.
func faultyCard(f simulator.Fault) func(t *testing.T) (string, uint8) {
	return func(t *testing.T) (string, uint8) {
		t.Helper()
		addr, proxy := testutil.StartFaultyRelayCardSimulator(t, relayUnitID)
		proxy.SetFault(f)
		return addr, relayUnitID
	}
}

// ignoringCard is a relay card that accepts every write and changes nothing:
// a stuck relay.
func ignoringCard(t *testing.T) (string, uint8) {
	t.Helper()
	addr := testutil.FreeAddr(t)
	srv, err := modbus.NewServer(&modbus.ServerConfiguration{URL: "tcp://" + addr, MaxClients: 2}, stuckRelays{})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	if err := srv.Start(); err != nil {
		t.Fatalf("start server: %v", err)
	}
	t.Cleanup(func() { _ = srv.Stop() })
	return addr, relayUnitID
}

// stuckRelays answers like a relay card whose coils never move.
type stuckRelays struct{}

func (stuckRelays) HandleCoils(req *modbus.CoilsRequest) ([]bool, error) {
	if req.IsWrite {
		return nil, nil
	}
	return make([]bool, req.Quantity), nil
}

func (stuckRelays) HandleDiscreteInputs(*modbus.DiscreteInputsRequest) ([]bool, error) {
	return nil, modbus.ErrIllegalFunction
}

func (stuckRelays) HandleHoldingRegisters(*modbus.HoldingRegistersRequest) ([]uint16, error) {
	return nil, modbus.ErrIllegalFunction
}

func (stuckRelays) HandleInputRegisters(*modbus.InputRegistersRequest) ([]uint16, error) {
	return nil, modbus.ErrIllegalFunction
}

// runRelayCardAt runs a relay card over a real Modbus client at ep until the test ends.
func runRelayCardAt(t *testing.T, ep modbusclient.Endpoint) *polling.RelayCard {
	t.Helper()
	board := polling.NewStatusBoard([]device.Device{device.RelayCard}, nopStatusPublisher{}, nopJournal{}, logger.Discard())
	poller := polling.NewRelayCard(polling.RelayCardDeps{Client: modbusclient.NewRelayCard(ep), Interval: pollInterval, Board: board, Publisher: nopRelayPublisher{}, Log: logger.Discard()})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { poller.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	return poller
}

// nopRelayPublisher accepts every change of states and does nothing with it.
type nopRelayPublisher struct{}

func (nopRelayPublisher) PublishRelayStates([]bool) error { return nil }

// A card that stops answering makes its Channel states unknown: the poller
// pushes "unknown" (nil) as soon as it isn't Online, never leaving the last
// read states on screen as if confirmed, and pushes the real states again
// once it answers.
func TestRelayStatesBecomeUnknownWhileTheCardIsDown(t *testing.T) {
	addr, proxy := testutil.StartFaultyRelayCardSimulator(t, relayUnitID)
	published := &recordingRelayPublisher{}
	board := polling.NewStatusBoard([]device.Device{device.RelayCard}, nopStatusPublisher{}, nopJournal{}, logger.Discard())
	poller := polling.NewRelayCard(polling.RelayCardDeps{Client: modbusclient.NewRelayCard(modbusclient.Endpoint{Host: "127.0.0.1", Port: testutil.SplitPort(t, addr), UnitID: relayUnitID, Timeout: requestTimeout}), Interval: pollInterval, Board: board, Publisher: published, Log: logger.Discard()})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { poller.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })

	waitUntil(t, "the card's states are pushed", func() bool { return published.count() >= 1 })
	proxy.SetFault(simulator.Fault{Mode: simulator.FaultDrop})
	waitUntil(t, "unknown states are pushed", func() bool { return published.count() >= 2 })
	proxy.SetFault(simulator.Fault{Mode: simulator.FaultNone})
	waitUntil(t, "the states are pushed again", func() bool { return published.count() >= 3 })

	off8 := []bool{false, false, false, false, false, false, false, false}
	if diff := cmp.Diff([][]bool{off8, nil, off8}, published.all()); diff != "" {
		t.Fatalf("pushed states mismatch (-want +got):\n%s", diff)
	}
	if _, known := poller.States(); !known {
		t.Fatal("States() says unknown after the card came back")
	}
}

// recordingRelayPublisher keeps every pushed set of states, in order.
type recordingRelayPublisher struct {
	mu   sync.Mutex
	seen [][]bool
}

func (r *recordingRelayPublisher) PublishRelayStates(states []bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seen = append(r.seen, states)
	return nil
}

func (r *recordingRelayPublisher) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.seen)
}

func (r *recordingRelayPublisher) all() [][]bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([][]bool(nil), r.seen...)
}

// Once a switch is handed to the card it is seen through: a caller that
// gives up waiting still gets what the card did, never a guess that it failed.
func TestASwitchHandedOverIsSeenThrough(t *testing.T) {
	addr, proxy := testutil.StartFaultyRelayCardSimulator(t, relayUnitID)
	poller := runRelayCardAt(t, modbusclient.Endpoint{Host: "127.0.0.1", Port: testutil.SplitPort(t, addr), UnitID: relayUnitID, Timeout: requestTimeout})
	waitUntil(t, "the card is read", func() bool { _, known := poller.States(); return known })
	proxy.SetFault(simulator.Fault{Mode: simulator.FaultDelay, Delay: slowAnswer}) // write + read-back take ~2 × slowAnswer

	ctx, cancel := context.WithTimeout(t.Context(), slowAnswer/2) // gives up while the card is still working
	defer cancel()
	on, err := poller.Switch(ctx, 5, true)

	if err != nil {
		t.Fatalf("Switch: want the card's confirmed answer, got %v", err)
	}
	if !on {
		t.Fatal("Switch: want on confirmed")
	}
}
