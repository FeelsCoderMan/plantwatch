package server

import (
	"errors"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/audit"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/measurement"
)

// publicationTarget is anyone who hears every publication: each Poll batch,
// relay-state change, Event and Device status (the consoles, the metrics).
type publicationTarget interface {
	Publish(batch []measurement.Measurement) error
	PublishRelayStates(states []bool) error
	PublishEvent(e audit.Event) error
	PublishStatus(h device.Health) error
}

// fanOut is the composite publisher: it hands each publication to every
// target in order, and reports every target's failure together, so one
// failing target never stops the rest. Who hears what is this list, built
// once in assemble; another listener is one more entry.
type fanOut []publicationTarget

func (f fanOut) Publish(batch []measurement.Measurement) error {
	return f.each(func(t publicationTarget) error { return t.Publish(batch) })
}

func (f fanOut) PublishRelayStates(states []bool) error {
	return f.each(func(t publicationTarget) error { return t.PublishRelayStates(states) })
}

func (f fanOut) PublishEvent(e audit.Event) error {
	return f.each(func(t publicationTarget) error { return t.PublishEvent(e) })
}

func (f fanOut) PublishStatus(h device.Health) error {
	return f.each(func(t publicationTarget) error { return t.PublishStatus(h) })
}

// each publishes to every target and joins their failures.
func (f fanOut) each(publish func(publicationTarget) error) error {
	errs := make([]error, len(f))
	for i, t := range f {
		errs[i] = publish(t)
	}
	return errors.Join(errs...)
}
