package api

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/auth"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/measurement"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/apperror"
)

// PollSuccessSource is Prometheus's answer to "how many Polls answered".
type PollSuccessSource interface {
	PollSuccess(ctx context.Context) (map[measurement.Device]float64, error)
}

type pollSuccess struct {
	source  PollSuccessSource
	devices []measurement.Device
	access  Access
}

// NewPollSuccess returns GET /api/metrics/poll-success: each of devices'
// share of Polls answered over the last 5 minutes, as Prometheus computes it.
func NewPollSuccess(source PollSuccessSource, devices []measurement.Device, access Access) HandlerGroup {
	return pollSuccess{source: source, devices: devices, access: access}
}

// RegisterHandler mounts GET /api/metrics/poll-success (read:device_status).
func (p pollSuccess) RegisterHandler(router gin.IRouter) {
	router.GET("/api/metrics/poll-success", p.access.Require(auth.ReadDeviceStatus), p.read)
}

// read answers every Device, in order, with null while Prometheus has no
// number for it; 503 when Prometheus can't answer.
func (p pollSuccess) read(c *gin.Context) {
	ratios, err := p.source.PollSuccess(c.Request.Context())
	if err != nil {
		respondErr(c, apperror.Unavailable(err))
		return
	}
	out := make([]pollSuccessResponse, len(p.devices))
	for i, d := range p.devices {
		out[i] = pollSuccessResponse{Device: d, Ratio: ratioOf(ratios, d)}
	}
	respond(c, http.StatusOK, out, nil)
}

// pollSuccessResponse is one Device's share; null while unknown.
type pollSuccessResponse struct {
	Device measurement.Device `json:"device"`
	Ratio  *float64           `json:"ratio"`
}

func ratioOf(ratios map[measurement.Device]float64, d measurement.Device) *float64 {
	if v, ok := ratios[d]; ok {
		return &v
	}
	return nil
}
