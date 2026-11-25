package sim_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/sim"
)

func TestAdminFaults(t *testing.T) {
	tests := map[string]struct {
		start      sim.Fault // the Sensor's Fault before the request
		method     string
		path       string
		body       string
		wantStatus int
		wantBody   string    // "" = no body
		wantFault  sim.Fault // the Sensor's Fault after the request
	}{
		"reads the current Fault": {
			start:  sim.Fault{Mode: sim.FaultDelay, Delay: 300 * time.Millisecond},
			method: http.MethodGet, path: "/devices/sensor/fault",
			wantStatus: http.StatusOK, wantBody: `{"mode":"delay","delay_ms":300}`,
			wantFault: sim.Fault{Mode: sim.FaultDelay, Delay: 300 * time.Millisecond},
		},
		"sets a delay, 2 s unless told otherwise": {
			start:  sim.Fault{Mode: sim.FaultNone},
			method: http.MethodPut, path: "/devices/sensor/fault", body: `{"mode":"delay"}`,
			wantStatus: http.StatusOK, wantBody: `{"mode":"delay","delay_ms":2000}`,
			wantFault: sim.Fault{Mode: sim.FaultDelay, Delay: 2 * time.Second},
		},
		"sets a delay of a given length": {
			start:  sim.Fault{Mode: sim.FaultNone},
			method: http.MethodPut, path: "/devices/sensor/fault", body: `{"mode":"delay","delay_ms":300}`,
			wantStatus: http.StatusOK, wantBody: `{"mode":"delay","delay_ms":300}`,
			wantFault: sim.Fault{Mode: sim.FaultDelay, Delay: 300 * time.Millisecond},
		},
		"clears a Fault": {
			start:  sim.Fault{Mode: sim.FaultDrop},
			method: http.MethodPut, path: "/devices/sensor/fault", body: `{"mode":"none"}`,
			wantStatus: http.StatusOK, wantBody: `{"mode":"none"}`,
			wantFault: sim.Fault{Mode: sim.FaultNone},
		},
		"a missing mode": {
			start:  sim.Fault{Mode: sim.FaultDrop},
			method: http.MethodPut, path: "/devices/sensor/fault", body: `{}`,
			wantStatus: http.StatusBadRequest, wantBody: `{"field":"mode","error_code":"required"}`,
			wantFault: sim.Fault{Mode: sim.FaultDrop},
		},
		"an unknown mode": {
			start:  sim.Fault{Mode: sim.FaultNone},
			method: http.MethodPut, path: "/devices/sensor/fault", body: `{"mode":"explode"}`,
			wantStatus: http.StatusBadRequest, wantBody: `{"field":"mode","error_code":"invalid_mode"}`,
			wantFault: sim.Fault{Mode: sim.FaultNone},
		},
		"a delay too short to mean anything": {
			start:  sim.Fault{Mode: sim.FaultNone},
			method: http.MethodPut, path: "/devices/sensor/fault", body: `{"mode":"delay","delay_ms":0}`,
			wantStatus: http.StatusBadRequest, wantBody: `{"field":"delay_ms","error_code":"invalid_delay"}`,
			wantFault: sim.Fault{Mode: sim.FaultNone},
		},
		"a delay longer than a minute": {
			start:  sim.Fault{Mode: sim.FaultNone},
			method: http.MethodPut, path: "/devices/sensor/fault", body: `{"mode":"delay","delay_ms":60001}`,
			wantStatus: http.StatusBadRequest, wantBody: `{"field":"delay_ms","error_code":"invalid_delay"}`,
			wantFault: sim.Fault{Mode: sim.FaultNone},
		},
		"a delay given for a mode that doesn't delay": {
			start:  sim.Fault{Mode: sim.FaultNone},
			method: http.MethodPut, path: "/devices/sensor/fault", body: `{"mode":"drop","delay_ms":500}`,
			wantStatus: http.StatusBadRequest, wantBody: `{"field":"delay_ms","error_code":"invalid_delay"}`,
			wantFault: sim.Fault{Mode: sim.FaultNone},
		},
		"several problems are listed together": {
			start:  sim.Fault{Mode: sim.FaultNone},
			method: http.MethodPut, path: "/devices/sensor/fault", body: `{"mode":"explode","delay_ms":-1}`,
			wantStatus: http.StatusBadRequest,
			wantBody:   `[{"field":"mode","error_code":"invalid_mode"},{"field":"delay_ms","error_code":"invalid_delay"}]`,
			wantFault:  sim.Fault{Mode: sim.FaultNone},
		},
		"a body that isn't JSON": {
			start:  sim.Fault{Mode: sim.FaultNone},
			method: http.MethodPut, path: "/devices/sensor/fault", body: `drop`,
			wantStatus: http.StatusBadRequest, wantBody: `{"error_code":"invalid_json"}`,
			wantFault: sim.Fault{Mode: sim.FaultNone},
		},
		"an unknown Device": {
			start:  sim.Fault{Mode: sim.FaultNone},
			method: http.MethodGet, path: "/devices/relay/fault",
			wantStatus: http.StatusNotFound,
			wantFault:  sim.Fault{Mode: sim.FaultNone},
		},
		"another method": {
			start:  sim.Fault{Mode: sim.FaultNone},
			method: http.MethodPost, path: "/devices/sensor/fault", body: `{"mode":"drop"}`,
			wantStatus: http.StatusMethodNotAllowed,
			wantFault:  sim.Fault{Mode: sim.FaultNone},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			proxy := sim.NewFaultProxy("", "")
			proxy.SetFault(tc.start)
			admin := sim.NewAdmin(map[string]sim.FaultSwitch{"sensor": proxy}, sim.NewSensor(sim.SensorState{}), logger.Discard())
			rec := httptest.NewRecorder()

			admin.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, strings.NewReader(tc.body)))

			if diff := cmp.Diff(tc.wantStatus, rec.Code); diff != "" {
				t.Fatalf("status mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(decodeBody(t, tc.wantBody), decodeBody(t, rec.Body.String())); diff != "" {
				t.Fatalf("body mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.wantFault, proxy.Fault()); diff != "" {
				t.Fatalf("Fault mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

// decodeBody parses a JSON body so two compare by content; "" stays nil.
func decodeBody(t *testing.T, s string) any {
	t.Helper()
	if s == "" {
		return nil
	}
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("invalid JSON %q: %v", s, err)
	}
	return v
}
