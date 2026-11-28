package audit_test

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/control"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
)

// Each Event type has one constructor that pairs its Type with its details,
// its Actor and its Device. The details JSON is part of the API contract: the
// literals below are what the platform stored before the constructors.
func TestEventConstructors(t *testing.T) {
	at := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	fan := control.Fan{Channel: 1, Label: "Fan 1"}
	tests := map[string]struct {
		got         audit.Event
		wantType    audit.Type
		wantActor   audit.Actor
		wantDevice  device.Device
		wantDetails string
	}{
		"a person switched a Channel": {
			got:      audit.RelaySwitched(at, audit.User("operator"), 2, "Heater", true),
			wantType: audit.TypeRelaySwitched, wantActor: "operator", wantDevice: device.RelayCard,
			wantDetails: `{"channel":2,"label":"Heater","on":true}`,
		},
		"a switch that failed, with why": {
			got:      audit.RelaySwitchFailed(at, audit.User("operator"), 3, "Lighting", false, "relay_unreachable"),
			wantType: audit.TypeRelaySwitchFailed, wantActor: "operator", wantDevice: device.RelayCard,
			wantDetails: `{"channel":3,"label":"Lighting","wanted":false,"error_code":"relay_unreachable"}`,
		},
		"a Device going Degraded, with its last error": {
			got: audit.DeviceStatusChanged(at, device.StatusOnline,
				device.Health{Device: device.Sensor, Status: device.StatusDegraded, LastError: device.ErrorTimeout}),
			wantType: audit.TypeDeviceStatusChanged, wantActor: audit.ActorSystem, wantDevice: device.Sensor,
			wantDetails: `{"from":"online","to":"degraded","last_error":"timeout"}`,
		},
		"a Device that has never failed has no last error": {
			got: audit.DeviceStatusChanged(at, device.StatusUnknown,
				device.Health{Device: device.RelayCard, Status: device.StatusOnline}),
			wantType: audit.TypeDeviceStatusChanged, wantActor: audit.ActorSystem, wantDevice: device.RelayCard,
			wantDetails: `{"from":"unknown","to":"online","last_error":null}`,
		},
		"Fan control switched the fan on above the Band": {
			got:      audit.FanAutoSwitched(at, "booster", fan, true, 30.5, 30),
			wantType: audit.TypeFanAutoSwitched, wantActor: audit.ActorSystem, wantDevice: device.RelayCard,
			wantDetails: `{"rule":"booster","channel":1,"label":"Fan 1","on":true,"temperature":30.5,"threshold":30}`,
		},
		"someone changed Fan control's Mode and Band": {
			got: audit.FanControlChanged(at, audit.User("operator"), "booster",
				control.Settings{Mode: control.ModeAuto, Band: control.Band{Lower: 27, Upper: 30}},
				control.Settings{Mode: control.ModeManual, Band: control.Band{Lower: 26.5, Upper: 31}}),
			wantType: audit.TypeFanControlChanged, wantActor: "operator", wantDevice: device.RelayCard,
			wantDetails: `{"rule":"booster","from":{"mode":"auto","lower":27,"upper":30},"to":{"mode":"manual","lower":26.5,"upper":31}}`,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			want := eventView{At: at, Type: tc.wantType, Actor: tc.wantActor, Device: tc.wantDevice, Details: tc.wantDetails}
			got := eventView{At: tc.got.At, Type: tc.got.Type, Actor: tc.got.Actor, Device: tc.got.Device, Details: string(tc.got.Details)}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Fatalf("event mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// eventView is an Event without its ID, its details as text, so a mismatch
// shows the JSON itself.
type eventView struct {
	At      time.Time
	Type    audit.Type
	Actor   audit.Actor
	Device  device.Device
	Details string
}
