package api

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/apperror"
)

// MeasurementReader reads stored Measurements.
type MeasurementReader interface {
	Latest(ctx context.Context) ([]measurement.Measurement, error)
	History(ctx context.Context, q measurement.HistoryQuery) ([]measurement.Measurement, error)
}

type measurements struct {
	store MeasurementReader
}

// NewMeasurements returns the Measurement endpoints, reading from store.
func NewMeasurements(store MeasurementReader) HandlerGroup {
	return measurements{store: store}
}

// RegisterHandler mounts the Measurement endpoints under /api/measurements.
func (m measurements) RegisterHandler(r gin.IRouter) {
	g := r.Group("/api/measurements")
	g.GET("", m.history)
	g.GET("/latest", m.latest)
}

// history answers with the Measurements in a window, oldest first.
func (m measurements) history(c *gin.Context) {
	q, err := parseHistoryQuery(c)
	if err != nil {
		respondErr(c, err)
		return
	}
	found, err := m.store.History(c.Request.Context(), q)
	if err != nil {
		respondErr(c, apperror.Internal(fmt.Errorf("measurement history: %w", err)))
		return
	}
	respond(c, http.StatusOK, toMeasurementResponses(found), nil)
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
