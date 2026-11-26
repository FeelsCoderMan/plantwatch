package audit

import "github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"

// The details of each Event type, as stored and served (part of the API
// contract; see the README's Event types).

// SwitchFailedDetails is a relay_switch_failed Event's details.
type SwitchFailedDetails struct {
	Channel   int    `json:"channel"`
	Label     string `json:"label"`
	Wanted    bool   `json:"wanted"`
	ErrorCode string `json:"error_code"` // a device.ErrorCode, or an API refusal such as auto_control_active
}

// FanAutoSwitchedDetails is a fan_auto_switched Event's details: what Fan
// control switched, and the temperature that crossed which threshold.
type FanAutoSwitchedDetails struct {
	Channel     int     `json:"channel"`
	Label       string  `json:"label"`
	On          bool    `json:"on"`
	Temperature float64 `json:"temperature"`
	Threshold   float64 `json:"threshold"`
}

// StatusChangedDetails is a device_status_changed Event's details.
type StatusChangedDetails struct {
	From      device.Status     `json:"from"`
	To        device.Status     `json:"to"`
	LastError *device.ErrorCode `json:"last_error"`
}
