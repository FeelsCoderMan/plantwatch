// Package metrics is the adapter around the Prometheus client: what the
// platform exposes to Prometheus (Polls, Device status, the latest values,
// relay states, Fan control's switches, HTTP requests and dropped work). Each
// method is named for what happened; the services call them through the
// observer interfaces they declare.
package metrics

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/measurement"
)

// Metrics holds every metric, on its own registry.
type Metrics struct {
	registry            *prometheus.Registry
	relayLabels         []string // Channel n's label at n-1
	polls               *prometheus.CounterVec
	pollDuration        *prometheus.HistogramVec
	deviceStatus        *prometheus.GaugeVec
	measurementValue    *prometheus.GaugeVec
	relayOn             *prometheus.GaugeVec
	fanSwitches         *prometheus.CounterVec
	httpRequests        *prometheus.CounterVec
	httpDuration        *prometheus.HistogramVec
	measurementsDropped prometheus.Counter
	statusEventsDropped prometheus.Counter
}

// New returns the metrics, with every one of devices Unknown until its first
// status is published, relayLabels naming the relay card's Channels, every
// one of fanRules' switches counted from 0, and liveConnections counting open
// live connections when scraped.
func New(devices []device.Device, relayLabels, fanRules []string, liveConnections func() int) *Metrics {
	m := &Metrics{
		registry:    prometheus.NewRegistry(),
		relayLabels: relayLabels,
		polls: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: namespace, Name: "polls_total", Help: "Polls by Device and outcome (ok, or the error code).",
		}, []string{labelDevice, labelOutcome}),
		pollDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: namespace, Name: "poll_duration_seconds", Help: "How long each Poll took.",
			Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5},
		}, []string{labelDevice}),
		deviceStatus: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: namespace, Name: "device_status", Help: "1 for each Device's current status, 0 for the others.",
		}, []string{labelDevice, labelStatus}),
		measurementValue: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: namespace, Name: "measurement_value", Help: "The latest value of each Quantity.",
		}, []string{labelDevice, labelQuantity}),
		relayOn: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: namespace, Name: "relay_on", Help: "1 if a Channel is on, 0 if off; absent while the relay card's states are unknown.",
		}, []string{labelChannel, labelLabel}),
		fanSwitches: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: namespace, Name: "fan_auto_switches_total", Help: "Fan control's switches, by rule and the state switched to.",
		}, []string{labelRule, labelOn}),
		httpRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: namespace, Name: "http_requests_total", Help: "HTTP requests by method, route template and status.",
		}, []string{labelMethod, labelRoute, labelStatus}),
		httpDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: namespace, Name: "http_request_duration_seconds", Help: "How long each HTTP request took.",
			Buckets: prometheus.DefBuckets,
		}, []string{labelMethod, labelRoute}),
		measurementsDropped: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: namespace, Name: "measurements_dropped_total", Help: "Poll batches dropped because storage fell behind (ADR 0007).",
		}),
		statusEventsDropped: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: namespace, Name: "status_events_dropped_total", Help: "Device status Events dropped because their queue was full.",
		}),
	}
	m.registry.MustRegister(
		m.polls, m.pollDuration, m.deviceStatus, m.measurementValue, m.relayOn, m.fanSwitches,
		m.httpRequests, m.httpDuration, m.measurementsDropped, m.statusEventsDropped,
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{
			Namespace: namespace, Name: "live_connections", Help: "Consoles connected to the live stream.",
		}, func() float64 { return float64(liveConnections()) }),
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	for _, rule := range fanRules { // 0 each way before any switch: a count, not an absence
		for _, on := range []bool{true, false} {
			m.fanSwitches.WithLabelValues(rule, strconv.FormatBool(on))
		}
	}
	for _, d := range devices {
		m.setStatus(d, device.StatusUnknown)
	}
	return m
}

// Handler serves the exposition (GET /metrics).
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

// ObservePoll counts one Poll of d: ok when failure is "", else under its
// error code; and how long it took.
func (m *Metrics) ObservePoll(d device.Device, failure device.ErrorCode, took time.Duration) {
	m.polls.WithLabelValues(string(d), outcomeOf(failure)).Inc()
	m.pollDuration.WithLabelValues(string(d)).Observe(took.Seconds())
}

// PublishStatus sets h's Device's current status (1) and every other status (0).
func (m *Metrics) PublishStatus(h device.Health) error {
	m.setStatus(h.Device, h.Status)
	return nil
}

// setStatus sets d's current status s (1) and every other status (0).
func (m *Metrics) setStatus(d device.Device, s device.Status) {
	for _, each := range device.Statuses() {
		m.deviceStatus.WithLabelValues(string(d), string(each)).Set(boolValue(each == s))
	}
}

// Publish keeps each Measurement's value as its Quantity's latest.
func (m *Metrics) Publish(batch []measurement.Measurement) error {
	for _, ms := range batch {
		m.measurementValue.WithLabelValues(string(ms.Device), string(ms.Quantity)).Set(ms.Value)
	}
	return nil
}

// PublishRelayStates keeps every Channel's state; nil (the card isn't
// answering) removes them, never leaving a stale guess.
func (m *Metrics) PublishRelayStates(states []bool) error {
	m.relayOn.Reset()
	for i, on := range states {
		label, _ := device.ByChannel(m.relayLabels, i+1)
		m.relayOn.WithLabelValues(strconv.Itoa(i+1), label).Set(boolValue(on))
	}
	return nil
}

// PublishEvent counts Fan control's switches; other Events aren't metrics.
func (m *Metrics) PublishEvent(e audit.Event) error {
	if e.Type != audit.TypeFanAutoSwitched {
		return nil
	}
	var d audit.FanAutoSwitchedDetails
	if err := json.Unmarshal(e.Details, &d); err != nil {
		return fmt.Errorf("decode %s details: %w", e.Type, err)
	}
	m.fanSwitches.WithLabelValues(d.Rule, strconv.FormatBool(d.On)).Inc()
	return nil
}

// ObserveRequest counts one HTTP request by its route template (never the
// raw path, so the label stays bounded) and how long it took.
func (m *Metrics) ObserveRequest(method, route string, status int, took time.Duration) {
	m.httpRequests.WithLabelValues(method, route, strconv.Itoa(status)).Inc()
	m.httpDuration.WithLabelValues(method, route).Observe(took.Seconds())
}

// MeasurementsDropped counts a Poll batch dropped because storage fell behind.
func (m *Metrics) MeasurementsDropped() {
	m.measurementsDropped.Inc()
}

// StatusEventDropped counts a status Event dropped because its queue was full.
func (m *Metrics) StatusEventDropped() {
	m.statusEventsDropped.Inc()
}

func outcomeOf(failure device.ErrorCode) string {
	if failure == "" {
		return outcomeOK
	}
	return string(failure)
}

func boolValue(b bool) float64 {
	if b {
		return 1
	}
	return 0
}
