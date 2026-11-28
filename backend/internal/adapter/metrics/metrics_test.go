package metrics_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/adapter/metrics"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/control"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/measurement"
)

var labels = []string{"Fan 1", "Heater", "Lighting", "Aux Power", "Pump", "Alarm", "Spare 7", "Spare 8"}

func TestExposition(t *testing.T) {
	tests := map[string]struct {
		act      func(m *metrics.Metrics)
		want     []string // lines (or line prefixes) the scrape must show
		wantNone []string // and must not
	}{
		"a successful Poll counts as ok, with its duration": {
			act: func(m *metrics.Metrics) {
				m.ObservePoll(device.Sensor, "", 120*time.Millisecond)
			},
			want: []string{
				`plantwatch_polls_total{device="sensor",outcome="ok"} 1`,
				`plantwatch_poll_duration_seconds_count{device="sensor"} 1`,
			},
		},
		"a failed Poll counts under its error code": {
			act: func(m *metrics.Metrics) {
				m.ObservePoll(device.RelayCard, device.ErrorTimeout, 500*time.Millisecond)
			},
			want: []string{`plantwatch_polls_total{device="relay_card",outcome="timeout"} 1`},
		},
		"a Device's status is 1 for the current one, 0 for the others": {
			act: func(m *metrics.Metrics) {
				_ = m.PublishStatus(device.Health{Device: device.Sensor, Status: device.StatusDegraded})
			},
			want: []string{
				`plantwatch_device_status{device="sensor",status="degraded"} 1`,
				`plantwatch_device_status{device="sensor",status="online"} 0`,
				`plantwatch_device_status{device="sensor",status="offline"} 0`,
				`plantwatch_device_status{device="sensor",status="unknown"} 0`,
			},
		},
		"the latest value of each Quantity": {
			act: func(m *metrics.Metrics) {
				_ = m.Publish([]measurement.Measurement{
					{Device: device.Sensor, Quantity: measurement.QuantityTemperature, Value: 26.5, MeasuredAt: time.Now()},
					{Device: device.Sensor, Quantity: measurement.QuantityHumidity, Value: 41.2, MeasuredAt: time.Now()},
				})
			},
			want: []string{
				`plantwatch_measurement_value{device="sensor",quantity="humidity"} 41.2`,
				`plantwatch_measurement_value{device="sensor",quantity="temperature"} 26.5`,
			},
		},
		"relay states, absent while unknown": {
			act: func(m *metrics.Metrics) {
				_ = m.PublishRelayStates([]bool{true, false, false, false, false, false, false, false})
				_ = m.PublishRelayStates(nil) // the card stopped answering
				_ = m.PublishRelayStates([]bool{false, true, false, false, false, false, false, false})
			},
			want: []string{
				`plantwatch_relay_on{channel="1",label="Fan 1"} 0`,
				`plantwatch_relay_on{channel="2",label="Heater"} 1`,
			},
		},
		"while the relay card isn't answering its states are absent": {
			act: func(m *metrics.Metrics) {
				_ = m.PublishRelayStates([]bool{true, false, false, false, false, false, false, false})
				_ = m.PublishRelayStates(nil)
			},
			wantNone: []string{`plantwatch_relay_on{`},
		},
		"Fan control's switches are counted by rule and direction; other Events aren't": {
			act: func(m *metrics.Metrics) {
				_ = m.PublishEvent(fanSwitched("fan-1", true))
				_ = m.PublishEvent(fanSwitched("fan-1", false))
				_ = m.PublishEvent(fanSwitched("fan-1", true))
				_ = m.PublishEvent(fanSwitched("booster", true))
				_ = m.PublishEvent(audit.Event{Type: audit.TypeRelaySwitched, Details: json.RawMessage(`{"channel":2,"label":"Heater","on":true}`)})
			},
			want: []string{
				`plantwatch_fan_auto_switches_total{on="false",rule="booster"} 0`,
				`plantwatch_fan_auto_switches_total{on="false",rule="fan-1"} 1`,
				`plantwatch_fan_auto_switches_total{on="true",rule="booster"} 1`,
				`plantwatch_fan_auto_switches_total{on="true",rule="fan-1"} 2`,
			},
		},
		"before any switch, every rule's switches read 0 each way (not absent)": {
			act: func(*metrics.Metrics) {},
			want: []string{
				`plantwatch_fan_auto_switches_total{on="false",rule="booster"} 0`,
				`plantwatch_fan_auto_switches_total{on="false",rule="fan-1"} 0`,
				`plantwatch_fan_auto_switches_total{on="true",rule="booster"} 0`,
				`plantwatch_fan_auto_switches_total{on="true",rule="fan-1"} 0`,
			},
		},
		"HTTP requests by method, route template and status, with their duration": {
			act: func(m *metrics.Metrics) {
				m.ObserveRequest(http.MethodPost, "/api/relays/:channel", http.StatusOK, 30*time.Millisecond)
				m.ObserveRequest(http.MethodPost, "/api/relays/:channel", http.StatusOK, 40*time.Millisecond)
			},
			want: []string{
				`plantwatch_http_requests_total{method="POST",route="/api/relays/:channel",status="200"} 2`,
				`plantwatch_http_request_duration_seconds_count{method="POST",route="/api/relays/:channel"} 2`,
			},
		},
		"dropped batches and status Events": {
			act: func(m *metrics.Metrics) {
				m.MeasurementsDropped()
				m.StatusEventDropped()
				m.StatusEventDropped()
			},
			want: []string{
				`plantwatch_measurements_dropped_total 1`,
				`plantwatch_status_events_dropped_total 2`,
			},
		},
		"live connections as the hub counts them, and the Go process": {
			act:  func(*metrics.Metrics) {},
			want: []string{`plantwatch_live_connections 3`, `go_goroutines `, `process_`},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			m := metrics.New(nil, labels, []string{"fan-1", "booster"}, func() int { return 3 })

			tc.act(m)

			body := scrape(t, m)
			for _, line := range tc.want {
				if !hasLine(body, line) {
					t.Errorf("missing %q in:\n%s", line, onlyPlantwatch(body))
				}
			}
			for _, line := range tc.wantNone {
				if hasLine(body, line) {
					t.Errorf("unexpected %q in:\n%s", line, onlyPlantwatch(body))
				}
			}
		})
	}
}

// fanSwitched is rule's fan_auto_switched Event switching Fan 1 on or off.
func fanSwitched(rule string, on bool) audit.Event {
	return audit.FanAutoSwitched(time.Now().UTC(), rule, control.Fan{Channel: 1, Label: "Fan 1"}, on, 30.5, 30)
}

// scrape reads the exposition as Prometheus would.
func scrape(t *testing.T, m *metrics.Metrics) string {
	t.Helper()
	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("scrape status %d", rec.Code)
	}
	b, _ := io.ReadAll(rec.Body)
	return string(b)
}

// hasLine reports whether a line of body starts with prefix.
func hasLine(body, prefix string) bool {
	for _, l := range strings.Split(body, "\n") {
		if strings.HasPrefix(l, prefix) {
			return true
		}
	}
	return false
}

// onlyPlantwatch is body's plantwatch_ lines, for readable failures.
func onlyPlantwatch(body string) string {
	var out []string
	for _, l := range strings.Split(body, "\n") {
		if strings.HasPrefix(l, "plantwatch_") {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}
