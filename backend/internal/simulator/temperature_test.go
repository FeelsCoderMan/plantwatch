package simulator_test

import (
	"context"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/simulator"
)

// testTick is the Sensor's tick in these tests: fast, so a ramp finishes quickly.
const testTick = 10 * time.Millisecond

func TestAdminTemperature(t *testing.T) {
	tests := map[string]struct {
		method     string
		body       string
		wantStatus int
		wantBody   string
		wantNow    *float64 // the temperature the Sensor reports right after; nil = not checked
	}{
		"hold sets the temperature at once": {
			method: http.MethodPut, body: `{"mode":"hold","value":31}`,
			wantStatus: http.StatusOK, wantBody: `{"mode":"hold","value":31}`,
			wantNow: ptr(31.0),
		},
		"reads the drive and the temperature": {
			method:     http.MethodGet,
			wantStatus: http.StatusOK, wantBody: `{"mode":"walk","temperature":25}`,
		},
		"a ramp needs a target and a rate": {
			method: http.MethodPut, body: `{"mode":"ramp"}`,
			wantStatus: http.StatusBadRequest,
			wantBody:   `[{"field":"to","error_code":"required"},{"field":"per_second","error_code":"required"}]`,
		},
		"a hold needs a value": {
			method: http.MethodPut, body: `{"mode":"hold"}`,
			wantStatus: http.StatusBadRequest, wantBody: `{"field":"value","error_code":"required"}`,
		},
		"a temperature outside the Sensor's range": {
			method: http.MethodPut, body: `{"mode":"hold","value":40}`,
			wantStatus: http.StatusBadRequest, wantBody: `{"field":"value","error_code":"out_of_range"}`,
		},
		"a rate that isn't positive, or is too fast to follow": {
			method: http.MethodPut, body: `{"mode":"ramp","to":30,"per_second":0}`,
			wantStatus: http.StatusBadRequest, wantBody: `{"field":"per_second","error_code":"invalid_rate"}`,
		},
		"an unknown mode": {
			method: http.MethodPut, body: `{"mode":"boil"}`,
			wantStatus: http.StatusBadRequest, wantBody: `{"field":"mode","error_code":"invalid_mode"}`,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			sensor := simulator.NewSensor(simulator.SensorState{Temperature: 25, Humidity: 50})
			admin := simulator.NewAdmin(map[string]simulator.FaultSwitch{}, sensor, logger.Discard())
			rec := httptest.NewRecorder()

			admin.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), tc.method, "/devices/sensor/temperature", strings.NewReader(tc.body)))

			if diff := cmp.Diff(tc.wantStatus, rec.Code); diff != "" {
				t.Fatalf("status mismatch (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(decodeBody(t, tc.wantBody), decodeBody(t, rec.Body.String())); diff != "" {
				t.Fatalf("body mismatch (-want +got):\n%s", diff)
			}
			if tc.wantNow != nil {
				if diff := cmp.Diff(*tc.wantNow, sensor.State().Temperature); diff != "" {
					t.Fatalf("temperature mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
}

// Driven while running: a hold keeps the temperature, a ramp moves it steadily
// to the target and holds it there, and walk lets it drift again.
func TestDrivingTheTemperature(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	sensor := simulator.NewSensor(simulator.SensorState{Temperature: 25, Humidity: 50})
	go sensor.Run(ctx, rand.New(rand.NewPCG(1, 2)), testTick) //nolint:gosec // seeded on purpose: a reproducible walk

	sensor.SetDrive(simulator.Drive{Mode: simulator.DriveHold, Value: 25})
	time.Sleep(5 * testTick)
	if got := sensor.State().Temperature; got != 25 {
		t.Fatalf("held temperature drifted to %v", got)
	}

	sensor.SetDrive(simulator.Drive{Mode: simulator.DriveRamp, To: 26, PerSecond: 5}) // 0.05 °C a tick: 20 ticks
	seen := watchUntil(t, sensor, func(v float64) bool { return v == 26 })
	assertSteady(t, seen, 25, 26, 5*testTick.Seconds())
	time.Sleep(5 * testTick)
	if got := sensor.State().Temperature; got != 26 {
		t.Fatalf("after the ramp the temperature moved on to %v", got)
	}
	if diff := cmp.Diff(simulator.Drive{Mode: simulator.DriveHold, Value: 26}, sensor.Drive()); diff != "" {
		t.Fatalf("drive after the ramp mismatch (-want +got):\n%s", diff)
	}

	sensor.SetDrive(simulator.Drive{Mode: simulator.DriveWalk})
	watchUntil(t, sensor, func(v float64) bool { return v != 26 })
}

// watchUntil samples the Sensor's temperature until done holds (5 s at most)
// and returns every value seen.
func watchUntil(t *testing.T, s *simulator.Sensor, done func(float64) bool) []float64 {
	t.Helper()
	var seen []float64
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		v := s.State().Temperature
		seen = append(seen, v)
		if done(v) {
			return seen
		}
		time.Sleep(testTick / 4)
	}
	t.Fatalf("condition not reached; last value %v", seen[len(seen)-1])
	return nil
}

// assertSteady checks every value lies between from and to, never goes back,
// and never jumps by more than maxStep (plus float slack).
func assertSteady(t *testing.T, seen []float64, from, to, maxStep float64) {
	t.Helper()
	prev := from
	for _, v := range seen {
		if v < from-1e-9 || v > to+1e-9 || v < prev-1e-9 || v-prev > maxStep+1e-9 {
			t.Fatalf("ramp not steady: %v", seen)
		}
		prev = v
	}
}

func ptr[T any](v T) *T { return &v }
