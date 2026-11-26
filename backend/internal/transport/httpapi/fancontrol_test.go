package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/access"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/control"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/service/fancontrol"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/transport/httpapi"
)

var (
	fanDefaults = control.Settings{Mode: control.ModeAuto, Band: control.Band{Lower: 27, Upper: 30}}
	savedAt     = time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)
	changedAt   = time.Date(2026, 11, 26, 10, 42, 7, 0, time.UTC)
)

func TestReadingFanControl(t *testing.T) {
	tests := map[string]struct {
		stored     *control.Saved // nil = never saved
		caps       []access.Capability
		wantStatus int
		wantBody   string
	}{
		"the defaults before anyone saves": {
			caps:       []access.Capability{access.ReadRelay},
			wantStatus: http.StatusOK,
			wantBody:   `{"channel":1,"label":"Fan 1","mode":"auto","lower":27,"upper":30,"version":0,"updated_by":null,"updated_at":null}`,
		},
		"the saved setting, with who saved it and when": {
			stored:     &control.Saved{Settings: control.Settings{Mode: control.ModeManual, Band: control.Band{Lower: 26, Upper: 29.5}}, Version: 3, UpdatedBy: "operator2", UpdatedAt: savedAt},
			caps:       []access.Capability{access.ReadRelay},
			wantStatus: http.StatusOK,
			wantBody:   `{"channel":1,"label":"Fan 1","mode":"manual","lower":26,"upper":29.5,"version":3,"updated_by":"operator2","updated_at":"2026-11-26T09:00:00Z"}`,
		},
		"reading needs read:relay": {
			caps:       []access.Capability{access.ReadSensor},
			wantStatus: http.StatusForbidden,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			h := newFanControlHarness(t, tc.stored)
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/fan-control", nil)
			withSession(req, issueWith(t, tc.caps...))

			rec := h.serve(req)

			if diff := cmp.Diff(tc.wantStatus, rec.Code); diff != "" {
				t.Fatalf("status mismatch (-want +got):\n%s", diff)
			}
			assertJSONBody(t, tc.wantBody, rec.Body.String())
		})
	}
}

func TestChangingFanControl(t *testing.T) {
	version2 := &control.Saved{Settings: fanDefaults, Version: 2, UpdatedBy: "operator2", UpdatedAt: savedAt}

	tests := map[string]struct {
		stored     *control.Saved
		caps       []access.Capability
		body       string
		wantStatus int
		wantBody   string
		wantEvent  string // fan_control_changed details; "" = nothing recorded or pushed
	}{
		"a change saves, and records and pushes who changed what": {
			caps:       []access.Capability{access.WriteThresholds},
			body:       `{"mode":"manual","lower":26,"upper":29,"version":0}`,
			wantStatus: http.StatusOK,
			wantBody:   `{"channel":1,"label":"Fan 1","mode":"manual","lower":26,"upper":29,"version":1,"updated_by":"someone","updated_at":"2026-11-26T10:42:07Z"}`,
			wantEvent:  `{"rule":"fan-1","from":{"mode":"auto","lower":27,"upper":30},"to":{"mode":"manual","lower":26,"upper":29}}`,
		},
		"a save based on the newer version saves": {
			stored:     version2,
			caps:       []access.Capability{access.WriteThresholds},
			body:       `{"mode":"auto","lower":25,"upper":28.5,"version":2}`,
			wantStatus: http.StatusOK,
			wantBody:   `{"channel":1,"label":"Fan 1","mode":"auto","lower":25,"upper":28.5,"version":3,"updated_by":"someone","updated_at":"2026-11-26T10:42:07Z"}`,
			wantEvent:  `{"rule":"fan-1","from":{"mode":"auto","lower":27,"upper":30},"to":{"mode":"auto","lower":25,"upper":28.5}}`,
		},
		"a save based on an older version is refused, and nothing changes": {
			stored:     version2,
			caps:       []access.Capability{access.WriteThresholds},
			body:       `{"mode":"manual","lower":25,"upper":28,"version":1}`,
			wantStatus: http.StatusConflict,
			wantBody:   `{"error_code":"settings_changed"}`,
		},
		"a save that changes nothing records nothing": {
			caps:       []access.Capability{access.WriteThresholds},
			body:       `{"mode":"auto","lower":27,"upper":30,"version":0}`,
			wantStatus: http.StatusOK,
			wantBody:   `{"channel":1,"label":"Fan 1","mode":"auto","lower":27,"upper":30,"version":0,"updated_by":null,"updated_at":null}`,
		},
		"changing needs write:thresholds": {
			caps:       access.RoleViewer.Capabilities(),
			body:       `{"mode":"manual","lower":27,"upper":30,"version":0}`,
			wantStatus: http.StatusForbidden,
		},
		"a Band under 0.5 °C wide is refused (so lower must be below upper)": {
			caps:       []access.Capability{access.WriteThresholds},
			body:       `{"mode":"auto","lower":29.6,"upper":30,"version":0}`,
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"field":"upper","error_code":"band_too_narrow"}`,
		},
		"an upper threshold below the lower one is refused the same way": {
			caps:       []access.Capability{access.WriteThresholds},
			body:       `{"mode":"auto","lower":30,"upper":27,"version":0}`,
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"field":"upper","error_code":"band_too_narrow"}`,
		},
		"thresholds outside the Sensor's range are refused, each named": {
			caps:       []access.Capability{access.WriteThresholds},
			body:       `{"mode":"auto","lower":17.9,"upper":35.1,"version":0}`,
			wantStatus: http.StatusBadRequest,
			wantBody:   `[{"field":"lower","error_code":"out_of_range"},{"field":"upper","error_code":"out_of_range"}]`,
		},
		"more than one decimal is refused": {
			caps:       []access.Capability{access.WriteThresholds},
			body:       `{"mode":"auto","lower":26.55,"upper":30,"version":0}`,
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"field":"lower","error_code":"too_precise"}`,
		},
		"an unknown mode is refused": {
			caps:       []access.Capability{access.WriteThresholds},
			body:       `{"mode":"eco","lower":27,"upper":30,"version":0}`,
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"field":"mode","error_code":"invalid_mode"}`,
		},
		"missing fields are named": {
			caps:       []access.Capability{access.WriteThresholds},
			body:       `{}`,
			wantStatus: http.StatusBadRequest,
			wantBody: `[{"field":"mode","error_code":"required"},{"field":"lower","error_code":"required"},
				{"field":"upper","error_code":"required"},{"field":"version","error_code":"required"}]`,
		},
		"a body that isn't JSON": {
			caps:       []access.Capability{access.WriteThresholds},
			body:       `mode=auto`,
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"error_code":"invalid_json"}`,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			h := newFanControlHarness(t, tc.stored)
			before := h.store.current()
			req := sameOrigin(httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/api/fan-control", strings.NewReader(tc.body)))
			withSession(req, issueWith(t, tc.caps...))

			rec := h.serve(req)

			if diff := cmp.Diff(tc.wantStatus, rec.Code); diff != "" {
				t.Fatalf("status mismatch (-want +got):\n%s", diff)
			}
			assertJSONBody(t, tc.wantBody, rec.Body.String())
			h.assertChange(t, tc.wantEvent)
			if tc.wantEvent == "" {
				if diff := cmp.Diff(before, h.store.current()); diff != "" {
					t.Fatalf("stored settings changed (-before +after):\n%s", diff)
				}
			}
		})
	}
}

// A change applies at once: in Auto, with a fresh temperature above the new
// Band, the fan turns on before the answer is sent.
func TestAChangeAppliesAtOnce(t *testing.T) {
	h := newFanControlHarness(t, nil)
	h.controller.Observe(t.Context(), control.Reading{Temperature: 28.5, Fresh: true})
	req := sameOrigin(httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/api/fan-control",
		strings.NewReader(`{"mode":"auto","lower":25,"upper":28,"version":0}`)))
	withSession(req, issueWith(t, access.WriteThresholds))

	h.serve(req)

	if diff := cmp.Diff(true, h.card.states[0]); diff != "" {
		t.Fatalf("fan state mismatch (-want +got):\n%s", diff)
	}
}

// A caller that gives up after its change is stored still gets it recorded
// and applied: the change happened.
func TestAChangeOutlivesItsCaller(t *testing.T) {
	h := newFanControlHarness(t, nil)
	ctx, cancel := context.WithCancel(t.Context())
	req := sameOrigin(httptest.NewRequestWithContext(ctx, http.MethodPut, "/api/fan-control",
		strings.NewReader(`{"mode":"manual","lower":27,"upper":30,"version":0}`)))
	withSession(req, issueWith(t, access.WriteThresholds))
	h.store.afterSave = cancel // the caller gives up right after the save

	h.serve(req)

	h.assertChange(t, `{"rule":"fan-1","from":{"mode":"auto","lower":27,"upper":30},"to":{"mode":"manual","lower":27,"upper":30}}`)
	if diff := cmp.Diff(false, h.controller.Controls(1)); diff != "" {
		t.Fatalf("Fan control in Auto mismatch (-want +got):\n%s", diff)
	}
}

// fanControlHarness is the Fan control endpoints over the real service and
// controller, with fake storage, relay card, Event log and live push.
type fanControlHarness struct {
	router     http.Handler
	store      *fakeFanStore
	card       *fakeSwitcher
	journal    *recordingJournal
	live       *fakeFanPush
	controller *fancontrol.Controller
}

func newFanControlHarness(t *testing.T, stored *control.Saved) *fanControlHarness {
	t.Helper()
	h := &fanControlHarness{
		store:   &fakeFanStore{saved: stored},
		card:    &fakeSwitcher{on: true, states: make([]bool, len(testLabels))},
		journal: &recordingJournal{},
		live:    &fakeFanPush{},
	}
	now := func() time.Time { return changedAt }
	saved, err := h.store.Load(t.Context(), control.RuleFan1, fanDefaults)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	h.controller = fancontrol.NewController(fancontrol.ControllerDeps{Fan: control.Fan{Channel: 1, Label: "Fan 1"}, Card: h.card, Status: onlineCard{}, Events: h.journal, Settings: saved.Settings, Now: now, Log: logger.Discard()})
	service := fancontrol.NewService(fancontrol.ServiceDeps{Store: h.store, Controller: h.controller, Events: h.journal, Live: h.live, Defaults: fanDefaults, Now: now, Log: logger.Discard()})
	h.router = httpapi.NewRouter(logger.Discard(), httpapi.NewFanControl(service, testAccess()))
	return h
}

func (h *fanControlHarness) serve(req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)
	return rec
}

// assertChange checks the one fan_control_changed Event recorded (Actor:
// the signed-in User) and the one push, or that there were none.
func (h *fanControlHarness) assertChange(t *testing.T, details string) {
	t.Helper()
	var want []audit.Event
	wantPushes := 0
	if details != "" {
		want = []audit.Event{{At: changedAt, Type: audit.TypeFanControlChanged, Actor: "someone", Device: device.RelayCard, Details: json.RawMessage(details)}}
		wantPushes = 1
	}
	if diff := cmp.Diff(want, h.journal.recorded(), sameJSON, cmpopts.EquateEmpty()); diff != "" {
		t.Fatalf("events mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(wantPushes, h.live.count()); diff != "" {
		t.Fatalf("pushes mismatch (-want +got):\n%s", diff)
	}
}

// assertJSONBody compares JSON bodies by content ("" = no body).
func assertJSONBody(t *testing.T, want, got string) {
	t.Helper()
	if want == "" {
		if got != "" {
			t.Fatalf("want no body, got %s", got)
		}
		return
	}
	if diff := cmp.Diff(decodeJSON(t, want), decodeJSON(t, got)); diff != "" {
		t.Fatalf("body mismatch (-want +got):\n%s", diff)
	}
}

// fakeFanStore keeps one rule's settings with versions, as the store does.
type fakeFanStore struct {
	mu        sync.Mutex
	saved     *control.Saved
	afterSave func() // runs after each successful save, if set
}

func (f *fakeFanStore) Load(_ context.Context, _ string, defaults control.Settings) (control.Saved, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.saved == nil {
		return control.Saved{Settings: defaults}, nil
	}
	return *f.saved, nil
}

func (f *fakeFanStore) Save(_ context.Context, _ string, s control.Settings, basedOn int, actor string, at time.Time) (control.Saved, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	version := 0
	if f.saved != nil {
		version = f.saved.Version
	}
	if version != basedOn {
		return control.Saved{}, control.ErrSettingsChanged
	}
	f.saved = &control.Saved{Settings: s, Version: basedOn + 1, UpdatedBy: actor, UpdatedAt: at}
	if f.afterSave != nil {
		f.afterSave()
	}
	return *f.saved, nil
}

func (f *fakeFanStore) current() *control.Saved {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.saved == nil {
		return nil
	}
	c := *f.saved
	return &c
}

// fakeFanPush counts the Fan control pushes.
type fakeFanPush struct {
	mu     sync.Mutex
	pushes int
}

func (f *fakeFanPush) PublishFanControl(control.Fan, control.Saved) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pushes++
	return nil
}

func (f *fakeFanPush) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pushes
}

// Two saves close together: A (Manual) is stored first but held up before it
// is applied; B (Auto, based on A) then runs. However they interleave, Fan
// control must end up on the newest stored settings: B's.
func TestConcurrentChangesApplyInTheOrderTheyWereStored(t *testing.T) {
	h := newFanControlHarness(t, nil)
	gate := &gatedJournal{inner: h.journal, release: make(chan struct{}), holding: make(chan struct{})}
	controller := fancontrol.NewController(fancontrol.ControllerDeps{Fan: control.Fan{Channel: 1, Label: "Fan 1"}, Card: h.card, Status: onlineCard{}, Events: gate, Settings: fanDefaults, Now: func() time.Time { return changedAt }, Log: logger.Discard()})
	service := fancontrol.NewService(fancontrol.ServiceDeps{Store: h.store, Controller: controller, Events: gate, Live: h.live, Defaults: fanDefaults, Now: func() time.Time { return changedAt }, Log: logger.Discard()})
	router := httpapi.NewRouter(logger.Discard(), httpapi.NewFanControl(service, testAccess()))
	put := func(body string) *httptest.ResponseRecorder {
		req := sameOrigin(httptest.NewRequestWithContext(context.Background(), http.MethodPut, "/api/fan-control", strings.NewReader(body)))
		withSession(req, issueWith(t, access.WriteThresholds))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	a := make(chan int, 1)
	go func() { a <- put(`{"mode":"manual","lower":27,"upper":30,"version":0}`).Code }()
	<-gate.holding // A is stored, and held before it is applied
	b := make(chan int, 1)
	go func() { b <- put(`{"mode":"auto","lower":27,"upper":30,"version":1}`).Code }()
	time.Sleep(100 * time.Millisecond) // let B run as far as it can
	close(gate.release)

	if diff := cmp.Diff([]int{http.StatusOK, http.StatusOK}, []int{<-a, <-b}); diff != "" {
		t.Fatalf("statuses mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(true, controller.Controls(1)); diff != "" {
		t.Fatalf("Fan control in Auto (B, the newest) mismatch (-want +got):\n%s", diff)
	}
}

// gatedJournal holds the first Event recorded until release is closed, and
// says (once) when it starts holding.
type gatedJournal struct {
	inner   *recordingJournal
	release chan struct{}
	once    sync.Once
	holding chan struct{}
}

func (g *gatedJournal) Record(ctx context.Context, e audit.Event) (audit.Event, error) {
	first := false
	g.once.Do(func() { first = true })
	if first {
		close(g.holding)
		<-g.release
	}
	return g.inner.Record(ctx, e)
}

// onlineCard says the relay card is Online.
type onlineCard struct{}

func (onlineCard) IsOnline() bool { return true }
