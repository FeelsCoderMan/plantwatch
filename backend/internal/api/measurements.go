package api

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
)

// LatestMeasurements reads the newest Measurement per Device and Quantity.
type LatestMeasurements interface {
	Latest(ctx context.Context) ([]measurement.Measurement, error)
}

type measurements struct {
	store LatestMeasurements
}

// NewMeasurements returns the Measurement endpoints, reading from store.
func NewMeasurements(store LatestMeasurements) HandlerGroup {
	return measurements{store: store}
}

// RegisterHandler mounts the Measurement endpoints under /api/measurements.
func (m measurements) RegisterHandler(r gin.IRouter) {
	g := r.Group("/api/measurements")
	g.GET("/latest", m.latest)
}

// latest answers with the newest Measurement per Device and Quantity.
func (m measurements) latest(c *gin.Context) {
	found, err := m.store.Latest(c.Request.Context())
	if err != nil {
		respond(c, http.StatusInternalServerError, nil, fmt.Errorf("latest measurements: %w", err))
		return
	}
	respond(c, http.StatusOK, toMeasurementResponses(found), nil)
}

// measurementResponse is one Measurement as the API shows it.
type measurementResponse struct {
	Device     string    `json:"device"`
	Quantity   string    `json:"quantity"`
	Value      float64   `json:"value"`
	Unit       string    `json:"unit"`
	MeasuredAt time.Time `json:"measured_at"`
}

// toMeasurementResponses converts for the API; never nil, so "none" is [] not null.
func toMeasurementResponses(found []measurement.Measurement) []measurementResponse {
	out := make([]measurementResponse, len(found))
	for i, m := range found {
		out[i] = measurementResponse{
			Device:     string(m.Device),
			Quantity:   string(m.Quantity),
			Value:      m.Value,
			Unit:       m.Quantity.Unit(),
			MeasuredAt: m.MeasuredAt,
		}
	}
	return out
}
