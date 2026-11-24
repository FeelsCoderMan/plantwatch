package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/api"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

func TestLatestMeasurements(t *testing.T) {
	at := time.Date(2026, 11, 25, 10, 0, 1, 0, time.UTC)

	tests := map[string]struct {
		stored     []measurement.Measurement
		storeErr   error
		wantStatus int
		wantBody   string // "" = don't check the body
	}{
		"newest Measurement per Quantity": {
			stored: []measurement.Measurement{
				{Device: measurement.DeviceSensor, Quantity: measurement.QuantityTemperature, Value: 26.4, MeasuredAt: at},
				{Device: measurement.DeviceSensor, Quantity: measurement.QuantityHumidity, Value: 55.1, MeasuredAt: at},
			},
			wantStatus: http.StatusOK,
			wantBody: `[
				{"device":"sensor","quantity":"temperature","value":26.4,"unit":"°C","measured_at":"2026-11-25T10:00:01Z"},
				{"device":"sensor","quantity":"humidity","value":55.1,"unit":"%","measured_at":"2026-11-25T10:00:01Z"}
			]`,
		},
		"nothing stored yet is an empty list, not null": {
			wantStatus: http.StatusOK,
			wantBody:   `[]`,
		},
		"store failure is a server error": {
			storeErr:   errors.New("database unavailable"),
			wantStatus: http.StatusInternalServerError,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			router := api.NewRouter(logger.Discard(), api.NewMeasurements(fakeLatest{stored: tc.stored, err: tc.storeErr}))
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/measurements/latest", nil))

			if diff := cmp.Diff(tc.wantStatus, rec.Code); diff != "" {
				t.Fatalf("status mismatch (-want +got):\n%s", diff)
			}
			if tc.wantBody == "" {
				return
			}
			if diff := cmp.Diff(decodeJSON(t, tc.wantBody), decodeJSON(t, rec.Body.String())); diff != "" {
				t.Fatalf("body mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

type fakeLatest struct {
	stored []measurement.Measurement
	err    error
}

func (f fakeLatest) Latest(context.Context) ([]measurement.Measurement, error) {
	return f.stored, f.err
}

// decodeJSON parses s so two documents compare by content, not formatting.
func decodeJSON(t *testing.T, s string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("invalid JSON %q: %v", s, err)
	}
	return v
}
