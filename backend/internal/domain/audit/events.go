package audit

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/control"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
)

// One factory per Event type: each pairs its Type with its details, its
// Actor and its Device, so a call site reads as what happened and can't
// pair a Type with the wrong details. The Event has no ID until stored.

// RelaySwitched is actor switching channel, and the card confirming on.
func RelaySwitched(at time.Time, actor Actor, channel int, label string, on bool) Event {
	return newEvent(at, TypeRelaySwitched, actor, device.RelayCard,
		RelaySwitchedDetails{Channel: channel, Label: label, On: on})
}

// RelaySwitchFailed is actor's switch of channel to wanted failing, with why
// (a device.ErrorCode, or an API refusal such as auto_control_active).
func RelaySwitchFailed(at time.Time, actor Actor, channel int, label string, wanted bool, errorCode string) Event {
	return newEvent(at, TypeRelaySwitchFailed, actor, device.RelayCard,
		RelaySwitchFailedDetails{Channel: channel, Label: label, Wanted: wanted, ErrorCode: errorCode})
}

// DeviceStatusChanged is a Device leaving from for its health h, by the system.
func DeviceStatusChanged(at time.Time, from device.Status, h device.Health) Event {
	return newEvent(at, TypeDeviceStatusChanged, ActorSystem, h.Device,
		DeviceStatusChangedDetails{From: from, To: h.Status, LastError: lastErrorOrNull(h.LastError)})
}

// FanAutoSwitched is Fan control's rule switching fan on or off because
// temperature crossed the rule's threshold, by the system.
func FanAutoSwitched(at time.Time, rule string, fan control.Fan, on bool, temperature, threshold float64) Event {
	return newEvent(at, TypeFanAutoSwitched, ActorSystem, device.RelayCard, FanAutoSwitchedDetails{
		Rule: rule, Channel: fan.Channel, Label: fan.Label, On: on, Temperature: temperature, Threshold: threshold,
	})
}

// FanControlChanged is actor changing a Fan control rule's settings from → to.
func FanControlChanged(at time.Time, actor Actor, rule string, from, to control.Settings) Event {
	return newEvent(at, TypeFanControlChanged, actor, device.RelayCard, FanControlChangedDetails{
		Rule: rule, From: settingsDetails(from), To: settingsDetails(to),
	})
}

// newEvent encodes details into an Event. The details are plain structs of
// numbers, strings and bools, which always encode; a failure is a
// programming error (TestEventConstructors covers every type).
func newEvent(at time.Time, typ Type, actor Actor, d device.Device, details any) Event {
	body, err := json.Marshal(details)
	if err != nil {
		panic(fmt.Sprintf("encode %s details: %v", typ, err))
	}
	return Event{At: at, Type: typ, Actor: actor, Device: d, Details: body}
}

// lastErrorOrNull is nil ("null") when the Device has never failed.
func lastErrorOrNull(code device.ErrorCode) *device.ErrorCode {
	if code == "" {
		return nil
	}
	return &code
}

func settingsDetails(s control.Settings) SettingsDetails {
	return SettingsDetails{Mode: s.Mode, Lower: s.Band.Lower, Upper: s.Band.Upper}
}
