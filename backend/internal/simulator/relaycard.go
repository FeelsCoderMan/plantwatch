package simulator

import (
	"sync"

	"github.com/simonvetter/modbus"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
)

// RelayCard is the simulated Relay card: one on/off coil per Channel, all
// off at start and kept in memory, so a restart turns them all off, like a
// real card losing power. Safe for concurrent use.
type RelayCard struct {
	mu    sync.Mutex
	coils [device.RelayChannels]bool
}

// NewRelayCard returns a Relay card with every Channel off.
func NewRelayCard() *RelayCard {
	return &RelayCard{}
}

// read returns quantity coils from addr; the caller checked the range.
func (r *RelayCard) read(addr, quantity uint16) []bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]bool, quantity)
	copy(out, r.coils[addr:addr+quantity])
	return out
}

// write sets coils from addr; the caller checked the range.
func (r *RelayCard) write(addr uint16, values []bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	copy(r.coils[addr:], values)
}

// relayCardHandler answers Modbus requests for one Relay card: only its
// coils exist; anything else is refused the way a real card would refuse it.
type relayCardHandler struct {
	unitID uint8
	card   *RelayCard
}

// HandleCoils reads or writes the card's coils.
func (h relayCardHandler) HandleCoils(req *modbus.CoilsRequest) ([]bool, error) {
	if req.UnitId != h.unitID {
		return nil, modbus.ErrGWTargetFailedToRespond
	}
	if !inRelayMap(req.Addr, req.Quantity) {
		return nil, modbus.ErrIllegalDataAddress
	}
	if req.IsWrite {
		h.card.write(req.Addr, req.Args)
		return nil, nil
	}
	return h.card.read(req.Addr, req.Quantity), nil
}

// HandleDiscreteInputs refuses: the card has no discrete inputs.
func (h relayCardHandler) HandleDiscreteInputs(req *modbus.DiscreteInputsRequest) ([]bool, error) {
	return nil, h.refuse(req.UnitId)
}

// HandleHoldingRegisters refuses: the card has no holding registers.
func (h relayCardHandler) HandleHoldingRegisters(req *modbus.HoldingRegistersRequest) ([]uint16, error) {
	return nil, h.refuse(req.UnitId)
}

// HandleInputRegisters refuses: the card has no input registers.
func (h relayCardHandler) HandleInputRegisters(req *modbus.InputRegistersRequest) ([]uint16, error) {
	return nil, h.refuse(req.UnitId)
}

// refuse is the answer for an object type the card doesn't have.
func (h relayCardHandler) refuse(unitID uint8) error {
	if unitID != h.unitID {
		return modbus.ErrGWTargetFailedToRespond
	}
	return modbus.ErrIllegalFunction
}

// inRelayMap reports whether [addr, addr+quantity) lies within the card's coils.
func inRelayMap(addr, quantity uint16) bool {
	return int(addr)+int(quantity) <= device.RelayChannels
}
