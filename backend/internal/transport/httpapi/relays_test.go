package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/control"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/fancontrol"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/transport/httpapi"
)

var testLabels = []string{"Fan 1", "Heater", "Lighting", "Aux Power", "Pump", "Alarm", "Spare 7", "Spare 8"}

func TestReadingRelays(t *testing.T) {
	someOn := []bool{true, false, false, true, false, false, false, false}

	tests := map[string]struct {
		cardStatus device.Status
		states     []bool // nil = never read
		want       string
	}{
		"the last polled state of every Channel, with its label": {
			cardStatus: device.StatusOnline,
			states:     someOn,
			want: `[{"channel":1,"label":"Fan 1","on":true},{"channel":2,"label":"Heater","on":false},
				{"channel":3,"label":"Lighting","on":false},{"channel":4,"label":"Aux Power","on":true},
				{"channel":5,"label":"Pump","on":false},{"channel":6,"label":"Alarm","on":false},
				{"channel":7,"label":"Spare 7","on":false},{"channel":8,"label":"Spare 8","on":false}]`,
		},
		"unknown while the card isn't Online, never a stale guess": {
			cardStatus: device.StatusOffline,
			states:     someOn,
			want:       allUnknown(),
		},
		"unknown before the card was ever read": {
			cardStatus: device.StatusUnknown,
			want:       allUnknown(),
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			router := relaysRouter(&fakeSwitcher{states: tc.states}, tc.cardStatus, &recordingJournal{})
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, asOperator(t, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/relays", nil)))

			if diff := cmp.Diff(http.StatusOK, rec.Code); diff != "" {
				t.Fatalf("status mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(decodeJSON(t, tc.want), decodeJSON(t, rec.Body.String())); diff != "" {
				t.Fatalf("body mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestSwitchingRelays(t *testing.T) {
	tests := map[string]struct {
		path       string
		body       string
		cancelled  bool  // the caller gave up before the answer
		switchOn   bool  // what the card confirms
		switchErr  error // or why it couldn't
		wantStatus int
		wantBody   string     // "" = no body
		wantEvent  *eventWant // nil = no Event recorded
	}{
		"a confirmed switch answers the confirmed state and records who did it": {
			path: "/api/relays/1", body: `{"on":true}`, switchOn: true,
			wantStatus: http.StatusOK,
			wantBody:   `{"channel":1,"label":"Fan 1","on":true}`,
			wantEvent:  &eventWant{audit.TypeRelaySwitched, `{"channel":1,"label":"Fan 1","on":true}`},
		},
		"a caller that gives up still gets its switch recorded": {
			path: "/api/relays/1", body: `{"on":true}`, switchOn: true, cancelled: true,
			wantStatus: http.StatusOK,
			wantBody:   `{"channel":1,"label":"Fan 1","on":true}`,
			wantEvent:  &eventWant{audit.TypeRelaySwitched, `{"channel":1,"label":"Fan 1","on":true}`},
		},
		"switching off": {
			path: "/api/relays/8", body: `{"on":false}`, switchOn: false,
			wantStatus: http.StatusOK,
			wantBody:   `{"channel":8,"label":"Spare 8","on":false}`,
			wantEvent:  &eventWant{audit.TypeRelaySwitched, `{"channel":8,"label":"Spare 8","on":false}`},
		},
		"a card that doesn't answer": {
			path: "/api/relays/2", body: `{"on":true}`, switchErr: device.ErrRelayUnreachable,
			wantStatus: http.StatusBadGateway,
			wantBody:   `{"error_code":"relay_unreachable"}`,
			wantEvent:  &eventWant{audit.TypeRelaySwitchFailed, `{"channel":2,"label":"Heater","wanted":true,"error_code":"relay_unreachable"}`},
		},
		"a card that refuses": {
			path: "/api/relays/2", body: `{"on":false}`, switchErr: device.ErrRelayRejected,
			wantStatus: http.StatusBadGateway,
			wantBody:   `{"error_code":"relay_rejected"}`,
			wantEvent:  &eventWant{audit.TypeRelaySwitchFailed, `{"channel":2,"label":"Heater","wanted":false,"error_code":"relay_rejected"}`},
		},
		"a card that didn't take the new state": {
			path: "/api/relays/3", body: `{"on":true}`, switchErr: device.ErrReadbackMismatch,
			wantStatus: http.StatusBadGateway,
			wantBody:   `{"error_code":"readback_mismatch"}`,
			wantEvent:  &eventWant{audit.TypeRelaySwitchFailed, `{"channel":3,"label":"Lighting","wanted":true,"error_code":"readback_mismatch"}`},
		},
		"a Channel the card doesn't have": {
			path: "/api/relays/9", body: `{"on":true}`,
			wantStatus: http.StatusNotFound,
		},
		"a Channel that isn't a number": {
			path: "/api/relays/fan", body: `{"on":true}`,
			wantStatus: http.StatusNotFound,
		},
		"a body without the wanted state": {
			path: "/api/relays/1", body: `{}`,
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"field":"on","error_code":"required"}`,
		},
		"a body that isn't JSON": {
			path: "/api/relays/1", body: `on`,
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"error_code":"invalid_json"}`,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			journal := &recordingJournal{}
			router := relaysRouter(&fakeSwitcher{on: tc.switchOn, err: tc.switchErr}, device.StatusOnline, journal)
			reqCtx, cancel := context.WithCancel(t.Context())
			if tc.cancelled {
				cancel()
			}
			defer cancel()
			req := sameOrigin(httptest.NewRequestWithContext(reqCtx, http.MethodPost, tc.path, strings.NewReader(tc.body)))
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, asOperator(t, req))

			if diff := cmp.Diff(tc.wantStatus, rec.Code); diff != "" {
				t.Fatalf("status mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(decodeBody(t, tc.wantBody), decodeBody(t, rec.Body.String())); diff != "" {
				t.Fatalf("body mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.wantEvent.events(), journal.recorded(), cmpopts.IgnoreFields(audit.Event{}, "ID", "At"), sameJSON); diff != "" {
				t.Fatalf("recorded Events mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// relaysRouter serves the relay endpoints over switcher, with the relay
// card's status and a journal.
func relaysRouter(switcher *fakeSwitcher, cardStatus device.Status, journal *recordingJournal) http.Handler {
	devices := fakeDevices{{Device: device.RelayCard, Status: cardStatus}}
	return httpapi.NewRouter(logger.Discard(), httpapi.NewRelays(httpapi.RelaysDeps{Switcher: switcher, Devices: devices, Labels: testLabels, Events: journal, Auto: noFanControl{}, Access: testAccess()}))
}

// allUnknown is GET /api/relays with every state unknown.
func allUnknown() string {
	parts := make([]string, len(testLabels))
	for i, l := range testLabels {
		parts[i] = `{"channel":` + itoaJSON(i+1) + `,"label":"` + l + `","on":null}`
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func itoaJSON(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// eventWant is the one Event a request should record.
type eventWant struct {
	typ     audit.Type
	details string
}

func (w *eventWant) events() []audit.Event {
	if w == nil {
		return nil
	}
	return []audit.Event{{Type: w.typ, Actor: "operator", Device: device.RelayCard, Details: json.RawMessage(w.details)}}
}

// fakeSwitcher confirms on or fails with err; it reports states.
type fakeSwitcher struct {
	on     bool
	err    error
	states []bool
}

func (f *fakeSwitcher) Switch(_ context.Context, channel int, _ bool) (bool, error) {
	if f.err != nil {
		return false, fmtWrap(f.err)
	}
	if _, ok := device.ByChannel(f.states, channel); ok {
		f.states[channel-1] = f.on // the card now reports what it confirmed
	}
	return f.on, nil
}

func (f *fakeSwitcher) States() ([]bool, bool) { return f.states, f.states != nil }

// noFanControl holds no Channel: every Channel switches by hand.
type noFanControl struct{}

func (noFanControl) Controls(int) bool { return false }

// fmtWrap wraps err as the device package does, so the API must use errors.Is.
func fmtWrap(err error) error { return errors.Join(err, errors.New("detail for the log")) }

// recordingJournal keeps every Event recorded within a request.
type recordingJournal struct {
	mu   sync.Mutex
	seen []audit.Event
}

func (r *recordingJournal) Record(ctx context.Context, e audit.Event) (audit.Event, error) {
	if ctx.Err() != nil {
		return audit.Event{}, ctx.Err() // as a database would refuse a cancelled write
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seen = append(r.seen, e)
	return e, nil
}

func (r *recordingJournal) recorded() []audit.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]audit.Event(nil), r.seen...)
}

// sameJSON compares JSON documents by content.
var sameJSON = cmp.Comparer(func(a, b json.RawMessage) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && cmp.Equal(x, y)
})

// In Auto the fan Channel is Fan control's: a manual switch of it is refused
// and recorded; every other Channel, and the fan in Manual, switch as usual.
func TestTheFanChannelBelongsToFanControlInAuto(t *testing.T) {
	tests := map[string]struct {
		mode       control.Mode
		path       string
		wantStatus int
		wantBody   string
		wantEvent  *eventWant
	}{
		"the fan Channel in Auto is refused, and the attempt recorded": {
			mode:       control.ModeAuto,
			path:       "/api/relays/1",
			wantStatus: http.StatusConflict,
			wantBody:   `{"error_code":"auto_control_active"}`,
			wantEvent:  &eventWant{typ: audit.TypeRelaySwitchFailed, details: `{"channel":1,"label":"Fan 1","wanted":true,"error_code":"auto_control_active"}`},
		},
		"another Channel in Auto switches as usual": {
			mode:       control.ModeAuto,
			path:       "/api/relays/2",
			wantStatus: http.StatusOK,
			wantBody:   `{"channel":2,"label":"Heater","on":true}`,
			wantEvent:  &eventWant{typ: audit.TypeRelaySwitched, details: `{"channel":2,"label":"Heater","on":true}`},
		},
		"the fan Channel in Manual switches as usual": {
			mode:       control.ModeManual,
			path:       "/api/relays/1",
			wantStatus: http.StatusOK,
			wantBody:   `{"channel":1,"label":"Fan 1","on":true}`,
			wantEvent:  &eventWant{typ: audit.TypeRelaySwitched, details: `{"channel":1,"label":"Fan 1","on":true}`},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			switcher := &fakeSwitcher{on: true, states: make([]bool, len(testLabels))}
			journal := &recordingJournal{}
			fan1 := control.Applied{Rule: control.Rule{ID: "fan-1", Fans: []control.Fan{{Channel: 1, Label: "Fan 1"}}}, Settings: control.Settings{Mode: tc.mode, Band: control.Band{Lower: 27, Upper: 30}}}
			control := fancontrol.NewControllers(fancontrol.ControllersDeps{Rules: []control.Applied{fan1}, Card: switcher, Status: onlineCard{}, Events: journal, Now: time.Now, Log: logger.Discard()})
			devices := fakeDevices{{Device: device.RelayCard, Status: device.StatusOnline}}
			router := httpapi.NewRouter(logger.Discard(), httpapi.NewRelays(httpapi.RelaysDeps{Switcher: switcher, Devices: devices, Labels: testLabels, Events: journal, Auto: control, Access: testAccess()}))
			req := asOperator(t, sameOrigin(httptest.NewRequestWithContext(t.Context(), http.MethodPost, tc.path, strings.NewReader(`{"on":true}`))))
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if diff := cmp.Diff(tc.wantStatus, rec.Code); diff != "" {
				t.Fatalf("status mismatch (-want +got):\n%s", diff)
			}
			assertJSONBody(t, tc.wantBody, rec.Body.String())
			if diff := cmp.Diff(tc.wantEvent.events(), journal.recorded(), sameJSON, cmpopts.IgnoreFields(audit.Event{}, "At")); diff != "" {
				t.Fatalf("events mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// decodeBody parses a JSON body; an empty body is nil (a bare status).
func decodeBody(t *testing.T, s string) any {
	t.Helper()
	if s == "" {
		return nil
	}
	return decodeJSON(t, s)
}
