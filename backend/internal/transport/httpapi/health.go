package httpapi

import (
	"context"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
)

// Pinger reports whether a dependency is reachable.
type Pinger interface {
	Ping(ctx context.Context) error
}

type health struct {
	db Pinger
}

// NewHealth returns the liveness and readiness probes. db is checked by readiness.
func NewHealth(db Pinger) HandlerGroup {
	return health{db: db}
}

// RegisterHandler mounts the liveness and readiness probes at the root.
func (h health) RegisterHandler(r gin.IRouter) {
	r.GET("/healthz", h.live)
	r.GET("/readyz", h.ready)
}

// live reports that the process is up. It never checks dependencies, so a
// database outage marks the backend not-ready rather than dead.
func (h health) live(c *gin.Context) {
	respond(c, http.StatusOK, nil, nil)
}

// ready reports whether the backend can serve traffic: the database must answer.
func (h health) ready(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), readinessPingTimeout)
	defer cancel()
	if err := h.db.Ping(ctx); err != nil {
		respond(c, http.StatusServiceUnavailable, nil, fmt.Errorf("readiness: ping database: %w", err))
		return
	}
	respond(c, http.StatusOK, nil, nil)
}
