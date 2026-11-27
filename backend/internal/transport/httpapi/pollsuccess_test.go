package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/adapter/promquery"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/access"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/transport/httpapi"
)

func TestPollSuccessFromPrometheus(t *testing.T) {
	tests := map[string]struct {
		prometheus http.HandlerFunc // nil = Prometheus isn't there at all
		slash      bool             // PROMETHEUS_URL given with a trailing slash
		caps       []access.Capability
		wantStatus int
		wantBody   string
	}{
		"each Device's share of answered Polls, in the board's order": {
			prometheus: answer(`{"status":"success","data":{"resultType":"vector","result":[
				{"metric":{"device":"relay_card"},"value":[1764150000.0,"1"]},
				{"metric":{"device":"sensor"},"value":[1764150000.0,"0.997"]}]}}`),
			caps:       []access.Capability{access.ReadDeviceStatus},
			wantStatus: http.StatusOK,
			wantBody:   `[{"device":"sensor","ratio":0.997},{"device":"relay_card","ratio":1}]`,
		},
		"an address given with a trailing slash still reaches Prometheus": {
			prometheus: answer(`{"status":"success","data":{"resultType":"vector","result":[
				{"metric":{"device":"sensor"},"value":[1764150000.0,"0.5"]}]}}`),
			slash:      true,
			caps:       []access.Capability{access.ReadDeviceStatus},
			wantStatus: http.StatusOK,
			wantBody:   `[{"device":"sensor","ratio":0.5},{"device":"relay_card","ratio":null}]`,
		},
		"no data yet (just started): null for each Device": {
			prometheus: answer(`{"status":"success","data":{"resultType":"vector","result":[]}}`),
			caps:       []access.Capability{access.ReadDeviceStatus},
			wantStatus: http.StatusOK,
			wantBody:   `[{"device":"sensor","ratio":null},{"device":"relay_card","ratio":null}]`,
		},
		"a Device with no Polls in the window (NaN) is null, not a number": {
			prometheus: answer(`{"status":"success","data":{"resultType":"vector","result":[
				{"metric":{"device":"sensor"},"value":[1764150000.0,"NaN"]}]}}`),
			caps:       []access.Capability{access.ReadDeviceStatus},
			wantStatus: http.StatusOK,
			wantBody:   `[{"device":"sensor","ratio":null},{"device":"relay_card","ratio":null}]`,
		},
		"Prometheus unreachable": {
			caps:       []access.Capability{access.ReadDeviceStatus},
			wantStatus: http.StatusServiceUnavailable,
		},
		"Prometheus slower than the time limit": {
			prometheus: func(w http.ResponseWriter, r *http.Request) {
				time.Sleep(3 * promTimeout)
				answer(`{"status":"success","data":{"resultType":"vector","result":[]}}`)(w, r)
			},
			caps:       []access.Capability{access.ReadDeviceStatus},
			wantStatus: http.StatusServiceUnavailable,
		},
		"Prometheus refusing the query": {
			prometheus: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"status":"error","errorType":"bad_data","error":"parse error"}`))
			},
			caps:       []access.Capability{access.ReadDeviceStatus},
			wantStatus: http.StatusServiceUnavailable,
		},
		"reading needs read:device_status": {
			prometheus: answer(`{"status":"success","data":{"resultType":"vector","result":[]}}`),
			caps:       []access.Capability{access.ReadSensor},
			wantStatus: http.StatusForbidden,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			url, asked := fakePrometheus(t, tc.prometheus)
			if tc.slash {
				url += "/"
			}
			client := promquery.NewClient(url, promTimeout)
			router := httpapi.NewRouter(logger.Discard(), httpapi.NewPollSuccess(client,
				[]device.Device{device.Sensor, device.RelayCard}, testAccess()))
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/metrics/poll-success", nil)
			withSession(req, issueWith(t, tc.caps...))
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if diff := cmp.Diff(tc.wantStatus, rec.Code); diff != "" {
				t.Fatalf("status mismatch (-want +got):\n%s", diff)
			}
			assertJSONBody(t, tc.wantBody, rec.Body.String())
			for _, q := range asked() {
				if diff := cmp.Diff(pollSuccessQuery, q); diff != "" {
					t.Fatalf("query sent mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
}

func answer(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}
}

// fakePrometheus serves Prometheus's instant-query API with handle (nil: an
// address nothing listens on) and returns every query it was asked.
func fakePrometheus(t *testing.T, handle http.HandlerFunc) (string, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var queries []string
	asked := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), queries...)
	}
	if handle == nil {
		srv := httptest.NewServer(http.NotFoundHandler())
		srv.Close() // nothing listens there now
		return srv.URL, asked
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/query" {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		queries = append(queries, r.FormValue("query"))
		mu.Unlock()
		handle(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, asked
}
