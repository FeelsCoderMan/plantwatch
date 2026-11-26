package httpapi_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/transport/httpapi"
)

func TestMeasurementHistory(t *testing.T) {
	at := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	stored := []measurement.Measurement{
		{Device: device.Sensor, Quantity: measurement.QuantityTemperature, Value: 21.5, MeasuredAt: at},
	}

	tests := map[string]struct {
		query      string
		storeErr   error
		wantStatus int
		wantBody   string // "" = empty body
		wantQuery  *measurement.HistoryQuery
	}{
		"valid window returns the series": {
			query:      "from=2026-11-25T10:00:00Z&to=2026-11-25T10:10:00Z",
			wantStatus: http.StatusOK,
			wantBody:   `[{"device":"sensor","quantity":"temperature","value":21.5,"unit":"°C","measured_at":"2026-11-25T10:00:00Z"}]`,
		},
		"filters and window reach the store": {
			query:      "from=2026-11-25T10:00:00Z&to=2026-11-25T10:10:00Z&device=sensor&quantity=humidity",
			wantStatus: http.StatusOK,
			wantBody:   `[{"device":"sensor","quantity":"temperature","value":21.5,"unit":"°C","measured_at":"2026-11-25T10:00:00Z"}]`,
			wantQuery: &measurement.HistoryQuery{
				Device: device.Sensor, Quantity: measurement.QuantityHumidity,
				From: at, To: at.Add(10 * time.Minute),
			},
		},
		"exactly the maximum span is allowed": {
			query:      "from=2026-11-25T10:00:00Z&to=2026-11-25T11:00:00Z",
			wantStatus: http.StatusOK,
			wantBody:   `[{"device":"sensor","quantity":"temperature","value":21.5,"unit":"°C","measured_at":"2026-11-25T10:00:00Z"}]`,
		},
		"missing from": {
			query:      "to=2026-11-25T10:10:00Z",
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"field":"from","error_code":"required"}`,
		},
		"malformed to": {
			query:      "from=2026-11-25T10:00:00Z&to=yesterday",
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"field":"to","error_code":"invalid_timestamp"}`,
		},
		"both problems at once": {
			query:      "from=soon",
			wantStatus: http.StatusBadRequest,
			wantBody:   `[{"field":"from","error_code":"invalid_timestamp"},{"field":"to","error_code":"required"}]`,
		},
		"from not before to": {
			query:      "from=2026-11-25T10:00:00Z&to=2026-11-25T10:00:00Z",
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"error_code":"window_not_increasing"}`,
		},
		"span over the maximum": {
			query:      "from=2026-11-25T10:00:00Z&to=2026-11-25T11:00:01Z",
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"error_code":"window_too_long"}`,
		},
		"store failure is a bare server error": {
			query:      "from=2026-11-25T10:00:00Z&to=2026-11-25T10:10:00Z",
			storeErr:   errors.New("database unavailable"),
			wantStatus: http.StatusInternalServerError,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			store := &fakeMeasurements{history: stored, err: tc.storeErr}
			router := httpapi.NewRouter(logger.Discard(), httpapi.NewMeasurements(store, testAccess()))
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, asOperator(t, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/measurements?"+tc.query, nil)))

			if diff := cmp.Diff(tc.wantStatus, rec.Code); diff != "" {
				t.Fatalf("status mismatch (-want +got):\n%s", diff)
			}
			assertBody(t, tc.wantBody, rec.Body.String())
			if tc.wantQuery != nil {
				if diff := cmp.Diff(*tc.wantQuery, store.asked); diff != "" {
					t.Fatalf("query sent to the store (-want +got):\n%s", diff)
				}
			}
		})
	}
}

// fakeMeasurements stands in for the database, recording the history query it was asked.
type fakeMeasurements struct {
	latest  []measurement.Measurement
	history []measurement.Measurement
	err     error
	asked   measurement.HistoryQuery
}

func (f *fakeMeasurements) Latest(context.Context) ([]measurement.Measurement, error) {
	return f.latest, f.err
}

func (f *fakeMeasurements) History(_ context.Context, q measurement.HistoryQuery) ([]measurement.Measurement, error) {
	f.asked = q
	return f.history, f.err
}

// assertBody compares JSON by content; an empty want means the body must be empty.
func assertBody(t *testing.T, want, got string) {
	t.Helper()
	if want == "" {
		if diff := cmp.Diff("", got); diff != "" {
			t.Fatalf("want an empty body (-want +got):\n%s", diff)
		}
		return
	}
	if diff := cmp.Diff(decodeJSON(t, want), decodeJSON(t, got)); diff != "" {
		t.Fatalf("body mismatch (-want +got):\n%s", diff)
	}
}
