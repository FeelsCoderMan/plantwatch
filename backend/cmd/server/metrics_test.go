package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/api"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/metrics"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/realtime"
)

// The server's parts, wired as run wires them, report to the metrics, and a
// scrape of GET /metrics through the router shows it.
func TestTheServersPartsReportToMetrics(t *testing.T) {
	tests := map[string]struct {
		act  func(t *testing.T, w wired)
		want []string // line prefixes the scrape must show
	}{
		"a request no route matches is counted as unmatched, and an odd method as other": {
			act: func(t *testing.T, w wired) {
				w.request(t, "FOOBAR", "/no/such/path")
				w.request(t, http.MethodGet, "/no/such/path")
			},
			want: []string{
				`plantwatch_http_requests_total{method="GET",route="unmatched",status="404"} 1`,
				`plantwatch_http_requests_total{method="other",route="unmatched",`,
			},
		},
		"the status board reports every Device's initial Unknown, each Poll and each status change": {
			act: func(t *testing.T, w wired) {
				w.board.Record(t.Context(), measurement.DeviceSensor, device.PollOutcome{At: time.Now(), Took: 20 * time.Millisecond})
				w.board.Record(t.Context(), measurement.DeviceRelayCard, device.PollOutcome{At: time.Now(), Took: time.Second, Err: device.ErrorTimeout})
			},
			want: []string{
				`plantwatch_polls_total{device="sensor",outcome="ok"} 1`,
				`plantwatch_polls_total{device="relay_card",outcome="timeout"} 1`,
				`plantwatch_poll_duration_seconds_count{device="relay_card"} 1`,
				`plantwatch_device_status{device="sensor",status="online"} 1`,
				`plantwatch_device_status{device="relay_card",status="degraded"} 1`,
				`plantwatch_device_status{device="relay_card",status="unknown"} 0`,
			},
		},
		"a status Event the journal has no room for is counted as dropped": {
			act: func(_ *testing.T, w wired) {
				w.journal.StatusChanged(device.StatusOnline, device.Health{Device: measurement.DeviceSensor, Status: device.StatusDegraded})
			},
			want: []string{`plantwatch_status_events_dropped_total 1`},
		},
		"batches, relay states and Events reach the metrics through the shared publisher": {
			act: func(_ *testing.T, w wired) {
				_ = w.out.Publish([]measurement.Measurement{{Device: measurement.DeviceSensor, Quantity: measurement.QuantityTemperature, Value: 30.4}})
				_ = w.out.PublishRelayStates([]bool{true, false, false, false, false, false, false, false})
				details, _ := json.Marshal(audit.FanAutoSwitchedDetails{Channel: 1, Label: "Fan 1", On: true, Temperature: 30.4, Threshold: 30})
				_ = w.out.PublishEvent(audit.Event{Type: audit.FanAutoSwitched, Actor: audit.ActorSystem, Details: details})
			},
			want: []string{
				`plantwatch_measurement_value{device="sensor",quantity="temperature"} 30.4`,
				`plantwatch_relay_on{channel="1",label="Fan 1"} 1`,
				`plantwatch_fan_auto_switches_total{on="true"} 1`,
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			w := wire(t)

			tc.act(t, w)

			body := w.scrape(t)
			for _, want := range tc.want {
				if !strings.Contains("\n"+body, "\n"+want) {
					t.Errorf("missing %q", want)
				}
			}
		})
	}
}

// wired is the parts run builds, with the metrics in place.
type wired struct {
	router  http.Handler
	board   *device.StatusBoard
	journal *audit.Journal
	out     consolesAndMetrics
}

func wire(t *testing.T) wired {
	t.Helper()
	labels := []string{"Fan 1", "Heater", "Lighting", "Aux Power", "Pump", "Alarm", "Spare 7", "Spare 8"}
	hub := realtime.NewHub(1)
	live := api.NewLivePublisher(hub, labels)
	observed := metrics.New(labels, hub.Subscribers)
	out := consolesAndMetrics{consoles: live, metrics: observed}
	journal := audit.NewJournal(discardEvents{}, out, 0, logger.Discard(), audit.WithDropObserver(observed)) // no room: every status Event drops
	board := device.NewStatusBoard(polledDevices, live, journal, logger.Discard(), device.WithObserver(observed))
	return wired{
		router:  api.NewRouter(logger.Discard(), api.NewMetrics(observed)),
		board:   board,
		journal: journal,
		out:     out,
	}
}

func (w wired) request(t *testing.T, method, path string) {
	t.Helper()
	w.router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), method, path, nil))
}

func (w wired) scrape(t *testing.T) string {
	t.Helper()
	rec := httptest.NewRecorder()
	w.router.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/metrics", nil))
	b, _ := io.ReadAll(rec.Body)
	return string(b)
}

// discardEvents stores nothing.
type discardEvents struct{}

func (discardEvents) Append(_ context.Context, e audit.Event) (audit.Event, error) { return e, nil }
