package simulator_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/simulator"
)

func TestAdminFaults(t *testing.T) {
	tests := map[string]struct {
		start      simulator.Fault // the Sensor's Fault before the request
		method     string
		path       string
		body       string
		wantStatus int
		wantBody   string          // "" = no body
		wantFault  simulator.Fault // the Sensor's Fault after the request
	}{
		"reads the current Fault": {
			start:  simulator.Fault{Mode: simulator.FaultDelay, Delay: 300 * time.Millisecond},
			method: http.MethodGet, path: "/devices/sensor/fault",
			wantStatus: http.StatusOK, wantBody: `{"mode":"delay","delay_ms":300}`,
			wantFault: simulator.Fault{Mode: simulator.FaultDelay, Delay: 300 * time.Millisecond},
		},
		"sets a delay, 2 s unless told otherwise": {
			start:  simulator.Fault{Mode: simulator.FaultNone},
			method: http.MethodPut, path: "/devices/sensor/fault", body: `{"mode":"delay"}`,
			wantStatus: http.StatusOK, wantBody: `{"mode":"delay","delay_ms":2000}`,
			wantFault: simulator.Fault{Mode: simulator.FaultDelay, Delay: 2 * time.Second},
		},
		"sets a delay of a given length": {
			start:  simulator.Fault{Mode: simulator.FaultNone},
			method: http.MethodPut, path: "/devices/sensor/fault", body: `{"mode":"delay","delay_ms":300}`,
			wantStatus: http.StatusOK, wantBody: `{"mode":"delay","delay_ms":300}`,
			wantFault: simulator.Fault{Mode: simulator.FaultDelay, Delay: 300 * time.Millisecond},
		},
		"clears a Fault": {
			start:  simulator.Fault{Mode: simulator.FaultDrop},
			method: http.MethodPut, path: "/devices/sensor/fault", body: `{"mode":"none"}`,
			wantStatus: http.StatusOK, wantBody: `{"mode":"none"}`,
			wantFault: simulator.Fault{Mode: simulator.FaultNone},
		},
		"a missing mode": {
			start:  simulator.Fault{Mode: simulator.FaultDrop},
			method: http.MethodPut, path: "/devices/sensor/fault", body: `{}`,
			wantStatus: http.StatusBadRequest, wantBody: `{"field":"mode","error_code":"required"}`,
			wantFault: simulator.Fault{Mode: simulator.FaultDrop},
		},
		"an unknown mode": {
			start:  simulator.Fault{Mode: simulator.FaultNone},
			method: http.MethodPut, path: "/devices/sensor/fault", body: `{"mode":"explode"}`,
			wantStatus: http.StatusBadRequest, wantBody: `{"field":"mode","error_code":"invalid_mode"}`,
			wantFault: simulator.Fault{Mode: simulator.FaultNone},
		},
		"a delay too short to mean anything": {
			start:  simulator.Fault{Mode: simulator.FaultNone},
			method: http.MethodPut, path: "/devices/sensor/fault", body: `{"mode":"delay","delay_ms":0}`,
			wantStatus: http.StatusBadRequest, wantBody: `{"field":"delay_ms","error_code":"invalid_delay"}`,
			wantFault: simulator.Fault{Mode: simulator.FaultNone},
		},
		"a delay longer than a minute": {
			start:  simulator.Fault{Mode: simulator.FaultNone},
			method: http.MethodPut, path: "/devices/sensor/fault", body: `{"mode":"delay","delay_ms":60001}`,
			wantStatus: http.StatusBadRequest, wantBody: `{"field":"delay_ms","error_code":"invalid_delay"}`,
			wantFault: simulator.Fault{Mode: simulator.FaultNone},
		},
		"a delay given for a mode that doesn't delay": {
			start:  simulator.Fault{Mode: simulator.FaultNone},
			method: http.MethodPut, path: "/devices/sensor/fault", body: `{"mode":"drop","delay_ms":500}`,
			wantStatus: http.StatusBadRequest, wantBody: `{"field":"delay_ms","error_code":"invalid_delay"}`,
			wantFault: simulator.Fault{Mode: simulator.FaultNone},
		},
		"several problems are listed together": {
			start:  simulator.Fault{Mode: simulator.FaultNone},
			method: http.MethodPut, path: "/devices/sensor/fault", body: `{"mode":"explode","delay_ms":-1}`,
			wantStatus: http.StatusBadRequest,
			wantBody:   `[{"field":"mode","error_code":"invalid_mode"},{"field":"delay_ms","error_code":"invalid_delay"}]`,
			wantFault:  simulator.Fault{Mode: simulator.FaultNone},
		},
		"a body that isn't JSON": {
			start:  simulator.Fault{Mode: simulator.FaultNone},
			method: http.MethodPut, path: "/devices/sensor/fault", body: `drop`,
			wantStatus: http.StatusBadRequest, wantBody: `{"error_code":"invalid_json"}`,
			wantFault: simulator.Fault{Mode: simulator.FaultNone},
		},
		"an unknown Device": {
			start:  simulator.Fault{Mode: simulator.FaultNone},
			method: http.MethodGet, path: "/devices/relay/fault",
			wantStatus: http.StatusNotFound,
			wantFault:  simulator.Fault{Mode: simulator.FaultNone},
		},
		"another method": {
			start:  simulator.Fault{Mode: simulator.FaultNone},
			method: http.MethodPost, path: "/devices/sensor/fault", body: `{"mode":"drop"}`,
			wantStatus: http.StatusMethodNotAllowed,
			wantFault:  simulator.Fault{Mode: simulator.FaultNone},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			proxy := simulator.NewFaultProxy("", "")
			proxy.SetFault(tc.start)
			admin := simulator.NewAdmin(map[string]simulator.FaultSwitch{"sensor": proxy}, simulator.NewSensor(simulator.SensorState{}), logger.Discard())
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
