package registers

// tenths is the scale factor for every quantity: registers hold tenths of a unit.
const tenths = 10

// Sensor input registers.
const (
	SensorTemperature uint16 = 0 // °C ×10, signed
	SensorHumidity    uint16 = 1 // % RH ×10, unsigned

	SensorRegisterCount = 2 // input registers in the Sensor's block
)

// The Sensor's specified measuring range. A value outside it can't be a real
// measurement, so the backend treats it as a failed Poll.
const (
	sensorMinTemperature = -40.0 // °C
	sensorMaxTemperature = 125.0 // °C
	sensorMinHumidity    = 0.0   // % RH
	sensorMaxHumidity    = 100.0 // % RH
)
