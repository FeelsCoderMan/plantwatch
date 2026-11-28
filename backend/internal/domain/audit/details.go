package audit

import (
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/control"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
)

// The details of each Event type, as stored and served (part of the API
// contract; see the README's Event types). The constructors in events.go are
// the only place they are filled.

// RelaySwitchedDetails is a relay_switched Event's details: the Channel and
// the state the card confirmed.
type RelaySwitchedDetails struct {
	Channel int    `json:"channel"`
	Label   string `json:"label"`
	On      bool   `json:"on"`
}

// RelaySwitchFailedDetails is a relay_switch_failed Event's details.
type RelaySwitchFailedDetails struct {
	Channel   int    `json:"channel"`
	Label     string `json:"label"`
	Wanted    bool   `json:"wanted"`
	ErrorCode string `json:"error_code"` // a device.ErrorCode, or an API refusal such as auto_control_active
}

// DeviceStatusChangedDetails is a device_status_changed Event's details.
type DeviceStatusChangedDetails struct {
	From      device.Status     `json:"from"`
	To        device.Status     `json:"to"`
	LastError *device.ErrorCode `json:"last_error"` // null until the Device has failed once
}

// FanAutoSwitchedDetails is a fan_auto_switched Event's details: which rule
// switched which Channel, and the temperature that crossed which threshold.
// Rule is absent from Events recorded before rules had ids.
type FanAutoSwitchedDetails struct {
	Rule        string  `json:"rule,omitempty"`
	Channel     int     `json:"channel"`
	Label       string  `json:"label"`
	On          bool    `json:"on"`
	Temperature float64 `json:"temperature"`
	Threshold   float64 `json:"threshold"`
}

// FanControlChangedDetails is a fan_control_changed Event's details: which
// rule, and its settings before and after.
type FanControlChangedDetails struct {
	Rule string          `json:"rule"`
	From SettingsDetails `json:"from"`
	To   SettingsDetails `json:"to"`
}

// SettingsDetails is Fan control's Mode and Band as an Event shows them.
type SettingsDetails struct {
	Mode  control.Mode `json:"mode"`
	Lower float64      `json:"lower"`
	Upper float64      `json:"upper"`
}
