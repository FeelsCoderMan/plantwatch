package simulator

import (
	"github.com/simonvetter/modbus"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/registers"
)

// sensorHandler answers Modbus requests for one Sensor: only its input
// registers exist; any other object, address or unit ID is refused the way a
// real device would refuse it.
type sensorHandler struct {
	unitID uint8
	sensor *Sensor
}

// HandleInputRegisters returns the encoded temperature and humidity.
func (h sensorHandler) HandleInputRegisters(req *modbus.InputRegistersRequest) ([]uint16, error) {
	if !h.isOwnUnit(req.UnitId) {
		return nil, modbus.ErrGWTargetFailedToRespond
	}
	if !inSensorMap(req.Addr, req.Quantity) {
		return nil, modbus.ErrIllegalDataAddress
	}
	state := h.sensor.State()
	all := map[uint16]uint16{
		registers.SensorTemperature: registers.EncodeTemperature(state.Temperature),
		registers.SensorHumidity:    registers.EncodeHumidity(state.Humidity),
	}
	out := make([]uint16, req.Quantity)
	for i := range out {
		out[i] = all[req.Addr+uint16(i)]
	}
	return out, nil
}

// HandleCoils refuses: the Sensor has no coils.
func (h sensorHandler) HandleCoils(req *modbus.CoilsRequest) ([]bool, error) {
	return nil, h.refuse(req.UnitId)
}

// HandleDiscreteInputs refuses: the Sensor has no discrete inputs.
func (h sensorHandler) HandleDiscreteInputs(req *modbus.DiscreteInputsRequest) ([]bool, error) {
	return nil, h.refuse(req.UnitId)
}

// HandleHoldingRegisters refuses: the Sensor has no holding registers.
func (h sensorHandler) HandleHoldingRegisters(req *modbus.HoldingRegistersRequest) ([]uint16, error) {
	return nil, h.refuse(req.UnitId)
}

// refuse is the answer for an object type the Sensor doesn't have.
func (h sensorHandler) refuse(unitID uint8) error {
	if !h.isOwnUnit(unitID) {
		return modbus.ErrGWTargetFailedToRespond
	}
	return modbus.ErrIllegalFunction
}

// isOwnUnit reports whether a request is addressed to this Device.
func (h sensorHandler) isOwnUnit(unitID uint8) bool {
	return unitID == h.unitID
}

// inSensorMap reports whether [addr, addr+quantity) lies within the Sensor's registers.
func inSensorMap(addr, quantity uint16) bool {
	return int(addr)+int(quantity) <= registers.SensorRegisterCount
}
