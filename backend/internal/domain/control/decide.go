// Package control is the domain model of Fan control: its rules, each with
// a Mode and Band, the hysteresis that decides from a temperature whether to
// switch a fan, how rules sharing a fan combine or conflict, and their saved
// Settings. Rules for later control (variable fan speed,
// remote reset) belong here too. It does no I/O.
package control

// Band is Fan control's two thresholds, in °C: the fan turns on above Upper
// and off below Lower.
type Band struct {
	Lower float64
	Upper float64
}

// Reading is the temperature Fan control decides on, and whether it is fresh
// (from a Poll that just succeeded); a stale value is never acted on.
type Reading struct {
	Temperature float64
	Fresh       bool
}

// Action is what Fan control wants done to the fan.
type Action int

// Decide is Fan control's rule: above the Band → on, below it → off; on a
// threshold, inside the Band, or without a fresh temperature → leave it.
func Decide(band Band, r Reading) Action {
	switch {
	case !r.Fresh:
		return Leave
	case band.risenAbove(r.Temperature):
		return TurnOn
	case band.fallenBelow(r.Temperature):
		return TurnOff
	default:
		return Leave
	}
}

// risenAbove reports whether t has risen above the Band (above Upper).
func (b Band) risenAbove(t float64) bool {
	return t > b.Upper
}

// fallenBelow reports whether t has fallen below the Band (below Lower).
func (b Band) fallenBelow(t float64) bool {
	return t < b.Lower
}

// Crossed is the threshold a switch to on (Upper) or off (Lower) crossed.
func (b Band) Crossed(on bool) float64 {
	if on {
		return b.Upper
	}
	return b.Lower
}
