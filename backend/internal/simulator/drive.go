package simulator

import "math"

// DriveMode is how the Sensor's temperature is driven.
type DriveMode string

// The drive modes (part of the admin API).
const (
	DriveWalk DriveMode = "walk" // the random walk (the default)
	DriveHold DriveMode = "hold" // stay at Value
	DriveRamp DriveMode = "ramp" // move to To at PerSecond °C/s, then hold there
)

// Drive is how the Sensor's temperature moves: the random walk, held at a
// value, or ramped to a target. Humidity always walks.
type Drive struct {
	Mode      DriveMode
	Value     float64 // hold: the temperature, °C
	To        float64 // ramp: the target, °C
	PerSecond float64 // ramp: the rate, °C per second
}

// next is the temperature one tick of tickSeconds after current, given the
// walk's own next value; and the drive to use from then on (a ramp that
// arrives becomes a hold).
func (d Drive) next(current, walked, tickSeconds float64) (float64, Drive) {
	switch d.Mode {
	case DriveHold:
		return d.Value, d
	case DriveRamp:
		step := d.PerSecond * tickSeconds
		if math.Abs(d.To-current) <= step {
			return d.To, Drive{Mode: DriveHold, Value: d.To}
		}
		return current + math.Copysign(step, d.To-current), d
	default:
		return walked, d
	}
}
