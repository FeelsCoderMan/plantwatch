package fancontrol_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/control"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/fancontrol"
)

var (
	fan  = control.Fan{Channel: 1, Label: "Fan 1"}
	auto = control.Settings{Mode: control.ModeAuto, Band: defaultBand}
	t0   = time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
)

// A step is one thing that happens to the controller, in order.
type step struct {
	fresh    *float64          // a fresh Sensor reading at this temperature
	stale    bool              // a failed Sensor Poll
	settings *control.Settings // a Mode or Band change
	wait     time.Duration     // time passing
	card     *bool             // the relay card going Online (true) or not answering (false)
	degraded *bool             // the relay card's status not Online while its states are still known
}

func reading(t float64) step          { return step{fresh: &t} }
func apply(s control.Settings) step   { return step{settings: &s} }
func cardOnline(online bool) step     { return step{card: &online} }
func cardDegraded(degraded bool) step { return step{degraded: &degraded} }

// wantEvent is the part of a recorded Event a case checks.
type wantEvent struct {
	Type    audit.Type
	Details string // JSON
}

func TestController(t *testing.T) {
	tests := map[string]struct {
		settings   control.Settings
		fanOn      bool
		failSwitch error // every switch fails with this
		steps      []step
		wantFanOn  bool
		wantEvents []wantEvent
	}{
		"a sweep up and down switches on once and off once, each with its trigger value": {
			settings: auto,
			steps: []step{
				reading(28), reading(29.9), reading(30), reading(30.4), reading(31), reading(32),
				reading(31), reading(29), reading(27), reading(26.9), reading(26),
			},
			wantFanOn: false,
			wantEvents: []wantEvent{
				{audit.TypeFanAutoSwitched, `{"channel":1,"label":"Fan 1","on":true,"temperature":30.4,"threshold":30}`},
				{audit.TypeFanAutoSwitched, `{"channel":1,"label":"Fan 1","on":false,"temperature":26.9,"threshold":27}`},
			},
		},
		"a fan already in the wanted state is left alone, and nothing is recorded": {
			settings:  auto,
			fanOn:     true,
			steps:     []step{reading(31)},
			wantFanOn: true,
		},
		"without a fresh temperature the controller holds": {
			settings:  auto,
			steps:     []step{reading(31), {stale: true}, apply(control.Settings{Mode: control.ModeAuto, Band: control.Band{Lower: 20, Upper: 25}})},
			wantFanOn: true, // switched on by the fresh 31; the stale value afterwards changed nothing
			wantEvents: []wantEvent{
				{audit.TypeFanAutoSwitched, `{"channel":1,"label":"Fan 1","on":true,"temperature":31,"threshold":30}`},
			},
		},
		"a stale reading after a failed Poll is not acted on, even far outside the Band": {
			settings:  auto,
			fanOn:     true,
			steps:     []step{{stale: true}, reading(26), {stale: true}},
			wantFanOn: false,
			wantEvents: []wantEvent{
				{audit.TypeFanAutoSwitched, `{"channel":1,"label":"Fan 1","on":false,"temperature":26,"threshold":27}`},
			},
		},
		"in Manual nothing is switched": {
			settings:  control.Settings{Mode: control.ModeManual, Band: defaultBand},
			steps:     []step{reading(32), reading(25), reading(32)},
			wantFanOn: false,
		},
		"turning Auto on decides at once from the latest fresh temperature": {
			settings:  control.Settings{Mode: control.ModeManual, Band: defaultBand},
			steps:     []step{reading(31), apply(auto)},
			wantFanOn: true,
			wantEvents: []wantEvent{
				{audit.TypeFanAutoSwitched, `{"channel":1,"label":"Fan 1","on":true,"temperature":31,"threshold":30}`},
			},
		},
		"turning Auto off leaves the fan as it is": {
			settings:  auto,
			steps:     []step{reading(31), apply(control.Settings{Mode: control.ModeManual, Band: defaultBand}), reading(20)},
			wantFanOn: true,
			wantEvents: []wantEvent{
				{audit.TypeFanAutoSwitched, `{"channel":1,"label":"Fan 1","on":true,"temperature":31,"threshold":30}`},
			},
		},
		"a new Band in Auto decides at once": {
			settings:  auto,
			steps:     []step{reading(28.5), apply(control.Settings{Mode: control.ModeAuto, Band: control.Band{Lower: 25, Upper: 28}})},
			wantFanOn: true,
			wantEvents: []wantEvent{
				{audit.TypeFanAutoSwitched, `{"channel":1,"label":"Fan 1","on":true,"temperature":28.5,"threshold":28}`},
			},
		},
		"while the relay card isn't answering the controller holds, then acts once it is back": {
			settings:  auto,
			steps:     []step{cardOnline(false), reading(31), reading(32), cardOnline(true), reading(31.5)},
			wantFanOn: true,
			wantEvents: []wantEvent{
				{audit.TypeFanAutoSwitched, `{"channel":1,"label":"Fan 1","on":true,"temperature":31.5,"threshold":30}`},
			},
		},
		"while the relay card isn't Online the controller holds, even with its states known": {
			settings:  auto,
			steps:     []step{cardDegraded(true), reading(31), reading(32), cardDegraded(false), reading(31.5)},
			wantFanOn: true,
			wantEvents: []wantEvent{
				{audit.TypeFanAutoSwitched, `{"channel":1,"label":"Fan 1","on":true,"temperature":31.5,"threshold":30}`},
			},
		},
		"a failed switch is recorded, and not tried again for 10 s": {
			settings:   auto,
			failSwitch: device.ErrReadbackMismatch,
			steps:      []step{reading(31), reading(31.2), {wait: 9 * time.Second}, reading(31.3), {wait: time.Second}, reading(31.4)},
			wantFanOn:  false,
			wantEvents: []wantEvent{
				{audit.TypeRelaySwitchFailed, `{"channel":1,"label":"Fan 1","wanted":true,"error_code":"readback_mismatch"}`},
				{audit.TypeRelaySwitchFailed, `{"channel":1,"label":"Fan 1","wanted":true,"error_code":"readback_mismatch"}`},
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			card := &fakeCard{states: make([]bool, 8), online: true, fail: tc.failSwitch}
			card.states[0] = tc.fanOn
			events := &fakeEvents{}
			clock := t0
			c := fancontrol.NewController(fancontrol.ControllerDeps{Fan: fan, Card: card, Status: card, Events: events, Settings: tc.settings, Now: func() time.Time { return clock }, Log: logger.Discard()})

			for _, s := range tc.steps {
				run(t.Context(), c, card, &clock, s)
			}

			if diff := cmp.Diff(tc.wantFanOn, card.states[0]); diff != "" {
				t.Errorf("fan state mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(normalised(t, tc.wantEvents), events.recorded(t)); diff != "" {
				t.Errorf("events mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// Fan control acts for the plant, not for whoever happened to trigger the
// decision: a caller that has given up (a cancelled request, shutdown
// beginning) doesn't stop a switch from being carried out and recorded.
func TestASwitchOutlivesItsCaller(t *testing.T) {
	card := &fakeCard{states: make([]bool, 8), online: true}
	events := &fakeEvents{}
	c := fancontrol.NewController(fancontrol.ControllerDeps{Fan: fan, Card: card, Status: card, Events: events, Settings: auto, Now: func() time.Time { return t0 }, Log: logger.Discard()})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	c.Observe(ctx, control.Reading{Temperature: 31, Fresh: true})

	if diff := cmp.Diff(true, card.states[0]); diff != "" {
		t.Fatalf("fan state mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(normalised(t, []wantEvent{{audit.TypeFanAutoSwitched, `{"channel":1,"label":"Fan 1","on":true,"temperature":31,"threshold":30}`}}), events.recorded(t)); diff != "" {
		t.Fatalf("events mismatch (-want +got):\n%s", diff)
	}
}

// Every Event the controller records is the system's, about the relay card.
func TestControllerEventsAreTheSystems(t *testing.T) {
	card := &fakeCard{states: make([]bool, 8), online: true}
	events := &fakeEvents{}
	c := fancontrol.NewController(fancontrol.ControllerDeps{Fan: fan, Card: card, Status: card, Events: events, Settings: auto, Now: func() time.Time { return t0 }, Log: logger.Discard()})

	c.Observe(t.Context(), control.Reading{Temperature: 31, Fresh: true})

	got := events.all[0]
	if diff := cmp.Diff([]any{audit.ActorSystem, "relay_card", t0}, []any{got.Actor, string(got.Device), got.At}); diff != "" {
		t.Fatalf("actor/device/time mismatch (-want +got):\n%s", diff)
	}
}

func run(ctx context.Context, c *fancontrol.Controller, card *fakeCard, clock *time.Time, s step) {
	switch {
	case s.fresh != nil:
		c.Observe(ctx, control.Reading{Temperature: *s.fresh, Fresh: true})
	case s.stale:
		c.Observe(ctx, control.Reading{Fresh: false})
	case s.settings != nil:
		c.Apply(ctx, *s.settings)
	case s.card != nil:
		card.online = *s.card
	case s.degraded != nil:
		card.degraded = *s.degraded
	default:
		*clock = clock.Add(s.wait)
	}
}

// fakeCard is the relay card: confirmed states while it answers, and
// switches that either work or fail with fail.
type fakeCard struct {
	states   []bool
	online   bool
	degraded bool // answers, with states known, but its status isn't Online
	fail     error
}

// IsOnline is the card's Device status: Online while it answers.
func (f *fakeCard) IsOnline() bool { return f.online && !f.degraded }

func (f *fakeCard) States() ([]bool, bool) {
	if !f.online {
		return nil, false
	}
	return append([]bool(nil), f.states...), true
}

func (f *fakeCard) Switch(ctx context.Context, channel int, on bool) (bool, error) {
	if ctx.Err() != nil {
		return false, ctx.Err() // as the poller refuses a command its caller has given up on
	}
	if f.fail != nil {
		return false, f.fail
	}
	if !f.online {
		return false, errors.New("relay card unreachable")
	}
	f.states[channel-1] = on
	return on, nil
}

// fakeEvents keeps every Event recorded.
type fakeEvents struct{ all []audit.Event }

func (f *fakeEvents) Record(ctx context.Context, e audit.Event) (audit.Event, error) {
	if ctx.Err() != nil {
		return audit.Event{}, ctx.Err() // as a database refuses a cancelled write
	}
	f.all = append(f.all, e)
	return e, nil
}

func (f *fakeEvents) recorded(t *testing.T) []wantEvent {
	t.Helper()
	var out []wantEvent
	for _, e := range f.all {
		out = append(out, wantEvent{Type: e.Type, Details: compact(t, e.Details)})
	}
	return out
}

// normalised writes each wanted Event's details the way recorded does.
func normalised(t *testing.T, want []wantEvent) []wantEvent {
	t.Helper()
	var out []wantEvent
	for _, w := range want {
		out = append(out, wantEvent{Type: w.Type, Details: compact(t, json.RawMessage(w.Details))})
	}
	return out
}

// compact re-encodes JSON with sorted keys, so two encodings compare equal.
func compact(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("details aren't JSON: %v", err)
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("re-encode: %v", err)
	}
	return string(b)
}
