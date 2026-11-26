// Package simulator is the stand-in hardware, a separate application from
// the backend: the simulated Devices' behaviour models, the Modbus servers
// that answer for them, the fault proxy, and the admin API.
package simulator

import "math/rand/v2"

// SensorState is the Sensor's current temperature (°C) and relative humidity (%).
type SensorState struct {
	Temperature float64
	Humidity    float64
}

// SensorModel produces the Sensor's values as a bounded random walk, so that
// consecutive Measurements look like a real room: they drift, never jump.
//
// Each Step moves temperature by a uniformly random amount in ±0.2 °C and
// humidity by ±0.5 % RH. A move that would cross a bound (18–35 °C, 30–80 %
// RH) is reflected back inside by the overshoot, so the walk never sticks to
// an edge and never moves further than one step.
type SensorModel struct {
	rng   *rand.Rand
	state SensorState
}

// NewSensorModel starts a walk at start, drawing randomness from rng (inject a
// seeded source for reproducible runs).
func NewSensorModel(rng *rand.Rand, start SensorState) *SensorModel {
	return &SensorModel{rng: rng, state: start}
}

// Step advances the walk by one tick and returns the new state.
func (m *SensorModel) Step() SensorState {
	m.state = SensorState{
		Temperature: m.walk(m.state.Temperature, maxTemperatureStep, minTemperature, maxTemperature),
		Humidity:    m.walk(m.state.Humidity, maxHumidityStep, minHumidity, maxHumidity),
	}
	return m.state
}

// walk moves v by a random amount in ±maxStep, reflected into [lo, hi].
func (m *SensorModel) walk(v, maxStep, lo, hi float64) float64 {
	return reflect(v+(m.rng.Float64()*2-1)*maxStep, lo, hi)
}

// reflect folds a value that overshot [lo, hi] back inside by the overshoot.
func reflect(v, lo, hi float64) float64 {
	switch {
	case v > hi:
		return hi - (v - hi)
	case v < lo:
		return lo + (lo - v)
	}
	return v
}
