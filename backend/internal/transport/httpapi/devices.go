package httpapi

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/access"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/device"
)

// DeviceReader reads every Device's current health.
type DeviceReader interface {
	All() []device.Health
}

type devices struct {
	board  DeviceReader
	access Access
}

// NewDevices returns the Device health endpoint, reading from board.
func NewDevices(board DeviceReader, access Access) HandlerGroup {
	return devices{board: board, access: access}
}

// RegisterHandler mounts GET /api/devices (read:device_status).
func (d devices) RegisterHandler(r gin.IRouter) {
	r.Group("/api/devices").GET("", d.access.Require(access.ReadDeviceStatus), d.list)
}

// list answers with every Device's health.
func (d devices) list(c *gin.Context) {
	all := d.board.All()
	out := make([]deviceResponse, len(all))
	for i, h := range all {
		out[i] = toDeviceResponse(h)
	}
	respond(c, http.StatusOK, out, nil)
}

// deviceResponse is one Device's health as the API shows it; what isn't
// known yet is null.
type deviceResponse struct {
	Device      string     `json:"device"`
	Status      string     `json:"status"`
	LastSeen    *time.Time `json:"last_seen"`
	LastError   *string    `json:"last_error"`
	LastErrorAt *time.Time `json:"last_error_at"`
}

func toDeviceResponse(h device.Health) deviceResponse {
	return deviceResponse{
		Device:      string(h.Device),
		Status:      string(h.Status),
		LastSeen:    timeOrNull(h.LastSeen),
		LastError:   textOrNull(string(h.LastError)),
		LastErrorAt: timeOrNull(h.LastErrorAt),
	}
}

// timeOrNull is nil for the zero time ("never").
func timeOrNull(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// textOrNull is nil for "" ("none").
func textOrNull(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
