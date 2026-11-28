package control

// DefaultSettings apply to every Fan control rule until it is first saved:
// Auto, on above 30.0 °C, off below 27.0 °C.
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
