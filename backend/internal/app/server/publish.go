package server

import (
	"errors"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/infra/metrics"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/transport/httpapi"
)

// consolesAndMetrics hands each Poll batch, relay-state change and Event both
// to the consoles (live pushes) and to the metrics. Device status reaches the
// metrics through the status board's observer instead.
type consolesAndMetrics struct {
	consoles *httpapi.LivePublisher
	metrics  *metrics.Metrics
}

func (o consolesAndMetrics) Publish(batch []measurement.Measurement) error {
	return errors.Join(o.consoles.Publish(batch), o.metrics.Publish(batch))
}

func (o consolesAndMetrics) PublishRelayStates(states []bool) error {
	return errors.Join(o.consoles.PublishRelayStates(states), o.metrics.PublishRelayStates(states))
}

func (o consolesAndMetrics) PublishEvent(e audit.Event) error {
	return errors.Join(o.consoles.PublishEvent(e), o.metrics.PublishEvent(e))
}
