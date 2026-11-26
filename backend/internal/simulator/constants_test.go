package simulator_test

import "time"

const (
	sensorUnitID  uint8 = 1               // unit ID the test Sensor is configured with
	relayUnitID   uint8 = 2               // unit ID the test relay card is configured with
	clientTimeout       = 2 * time.Second // per-request timeout for the test Modbus client
)

// Sensor band and step limits, written out as literals
// rather than taken from the package, so the model test can disagree with the code.
const (
	minTemp        = 18.0   // °C
	maxTemp        = 35.0   // °C
	minHum         = 30.0   // % RH
	maxHum         = 80.0   // % RH
	maxTempStep    = 0.2    // °C per tick
	maxHumStep     = 0.5    // % RH per tick
	steps          = 10_000 // ticks walked per case
	floatTolerance = 1e-9   // slack for floating-point rounding in step sizes
)
