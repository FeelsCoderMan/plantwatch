package device

// SensorReading is one Poll's values from the Sensor.
type SensorReading struct {
	Temperature float64 // °C
	Humidity    float64 // % RH
}

// InSpecifiedRange reports whether every value lies within the Sensor's
// specified measuring range, edges included. A value outside it can't be a
// real measurement, so the Poll counts as failed (out_of_range).
func (r SensorReading) InSpecifiedRange() bool {
	return within(r.Temperature, sensorMinTemperature, sensorMaxTemperature) &&
		within(r.Humidity, sensorMinHumidity, sensorMaxHumidity)
}

// within reports whether lo ≤ x ≤ hi.
func within(x, lo, hi float64) bool {
	return x >= lo && x <= hi
}
