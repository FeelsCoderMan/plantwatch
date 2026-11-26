package audit

// Event types (part of the API contract: never rename or reuse one).
const (
	TypeRelaySwitched       Type = "relay_switched"        // a Channel was switched and the card confirmed it
	TypeRelaySwitchFailed   Type = "relay_switch_failed"   // switching a Channel failed
	TypeDeviceStatusChanged Type = "device_status_changed" // a Device's status changed
	TypeFanAutoSwitched     Type = "fan_auto_switched"     // Fan control switched the fan, and the card confirmed it
	TypeFanControlChanged   Type = "fan_control_changed"   // someone changed Fan control's Mode or Band
)

// ActorSystem is the Actor of Events the platform causes itself.
const ActorSystem Actor = "system"
