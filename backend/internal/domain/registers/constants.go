package registers

// tenths is the scale factor for every quantity: registers hold tenths of a unit.
const tenths = 10

// Sensor input registers.
const (
	SensorTemperature uint16 = 0 // °C ×10, signed
	SensorHumidity    uint16 = 1 // % RH ×10, unsigned

	SensorRegisterCount = 2 // input registers in the Sensor's block
)

// RelayFirstCoil is Channel 1's coil; Channel n is at RelayFirstCoil + n-1.
const RelayFirstCoil uint16 = 0
