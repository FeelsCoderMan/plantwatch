package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/transport/httpapi"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/transport/livehub"
)

var switchedFan = audit.Event{
	ID: 7, At: time.Date(2026, 11, 25, 10, 42, 7, 0, time.UTC), Type: audit.TypeRelaySwitched,
	Actor: "operator", Device: device.RelayCard,
	Details: json.RawMessage(`{"channel":1,"label":"Fan 1","on":true}`),
}

const switchedFanJSON = `{"id":7,"at":"2026-11-25T10:42:07Z","type":"relay_switched","actor":"operator",
	"device":"relay_card","details":{"channel":1,"label":"Fan 1","on":true}}`

func TestEventsEndpoint(t *testing.T) {
	tests := map[string]struct {
		query      string
		wantLimit  int // what the store is asked for; 0 = not asked
		wantStatus int
		wantBody   string
	}{
		"the newest 50 by default": {
			query: "", wantLimit: 50,
			wantStatus: http.StatusOK, wantBody: "[" + switchedFanJSON + "]",
		},
		"as many as asked for": {
			query: "?limit=200", wantLimit: 200,
			wantStatus: http.StatusOK, wantBody: "[" + switchedFanJSON + "]",
		},
		"none asked for": {
			query:      "?limit=0",
			wantStatus: http.StatusBadRequest, wantBody: `{"field":"limit","error_code":"invalid_limit"}`,
		},
		"more than allowed": {
			query:      "?limit=201",
			wantStatus: http.StatusBadRequest, wantBody: `{"field":"limit","error_code":"invalid_limit"}`,
		},
		"not a number": {
			query:      "?limit=all",
			wantStatus: http.StatusBadRequest, wantBody: `{"field":"limit","error_code":"invalid_limit"}`,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			reader := &fakeEventLog{events: []audit.Event{switchedFan}}
			router := httpapi.NewRouter(logger.Discard(), httpapi.NewEvents(reader, testAccess()))
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, asOperator(t, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/events"+tc.query, nil)))

			if diff := cmp.Diff(tc.wantStatus, rec.Code); diff != "" {
				t.Fatalf("status mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(decodeJSON(t, tc.wantBody), decodeJSON(t, rec.Body.String())); diff != "" {
				t.Fatalf("body mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.wantLimit, reader.askedFor); diff != "" {
				t.Fatalf("limit asked of the store mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestEventsAndRelayStatesArePushed(t *testing.T) {
	tests := map[string]struct {
		publish func(p *httpapi.LivePublisher) error
		want    string
	}{
		"a new Event": {
			publish: func(p *httpapi.LivePublisher) error { return p.PublishEvent(switchedFan) },
			want:    `{"type":"event","data":` + switchedFanJSON + `}`,
		},
		"a card whose states became unknown": {
			publish: func(p *httpapi.LivePublisher) error { return p.PublishRelayStates(nil) },
			want:    `{"type":"relay_states","data":` + allUnknown() + `}`,
		},
		"changed relay states, shaped like GET /api/relays": {
			publish: func(p *httpapi.LivePublisher) error {
				return p.PublishRelayStates([]bool{true, false, false, false, false, false, false, true})
			},
			want: `{"type":"relay_states","data":[{"channel":1,"label":"Fan 1","on":true},{"channel":2,"label":"Heater","on":false},
				{"channel":3,"label":"Lighting","on":false},{"channel":4,"label":"Aux Power","on":false},
				{"channel":5,"label":"Pump","on":false},{"channel":6,"label":"Alarm","on":false},
				{"channel":7,"label":"Spare 7","on":false},{"channel":8,"label":"Spare 8","on":true}]}`,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			hub := livehub.NewHub(liveQueueSize)
			srv := startLiveServer(t, hub, logger.Discard())
			conn := dialLive(t, srv)
			waitForSubscribers(t, hub, 1)

			if err := tc.publish(httpapi.NewLivePublisher(hub, testLabels)); err != nil {
				t.Fatalf("publish: %v", err)
			}

			if diff := cmp.Diff(decodeJSON(t, tc.want), decodeJSON(t, readFrame(t, conn))); diff != "" {
				t.Fatalf("message mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// fakeEventLog serves events and remembers the limit it was asked for.
type fakeEventLog struct {
	events   []audit.Event
	askedFor int
}

func (f *fakeEventLog) Recent(_ context.Context, limit int) ([]audit.Event, error) {
	f.askedFor = limit
	return f.events, nil
}
