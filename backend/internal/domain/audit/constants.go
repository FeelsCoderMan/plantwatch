package audit

// Event types (part of the API contract: never rename or reuse one).
const (
	RelaySwitched       Type = "relay_switched"        // a Channel was switched and the card confirmed it
	RelaySwitchFailed   Type = "relay_switch_failed"   // switching a Channel failed
	DeviceStatusChanged Type = "device_status_changed" // a Device's status changed
	FanAutoSwitched     Type = "fan_auto_switched"     // Fan control switched the fan, and the card confirmed it
	FanControlChanged   Type = "fan_control_changed"   // someone changed Fan control's Mode or Band
)

// ActorSystem is the Actor of Events the platform causes itself.
const ActorSystem = "system"
