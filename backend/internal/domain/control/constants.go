package control

// DefaultSettings apply until Fan control is first saved: Auto, on above
// 30.0 °C, off below 27.0 °C.
var DefaultSettings = Settings{Mode: ModeAuto, Band: Band{Lower: 27, Upper: 30}}

// The Modes (part of the API contract).
const (
	ModeAuto   Mode = "auto"   // Fan control drives the fan Channel
	ModeManual Mode = "manual" // only people switch it
)

// The Actions Decide can return.
const (
	Leave   Action = iota // change nothing
	TurnOn                // switch the fan on
	TurnOff               // switch the fan off
)

// RuleFan1 is the id of the one Fan control rule (Sensor temperature → the
// fan Channel). A second zone would be a second rule.
const RuleFan1 = "fan-1"
