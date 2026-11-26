package httpapi

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// Exposition serves the metrics and is told of every request.
type Exposition interface {
	Handler() http.Handler
	ObserveRequest(method, route string, status int, took time.Duration)
}

type metricsEndpoint struct {
	exposition Exposition
}

// NewMetrics returns GET /metrics, unauthenticated, for
// Prometheus on the compose network; nginx doesn't forward it. Mounted, it
// also counts every request the router answers.
func NewMetrics(exposition Exposition) HandlerGroup {
	return metricsEndpoint{exposition: exposition}
}

// RegisterHandler mounts GET /metrics.
func (m metricsEndpoint) RegisterHandler(router gin.IRouter) {
	router.GET("/metrics", gin.WrapH(m.exposition.Handler()))
}

// ObserveRequest counts a request answered by the router.
func (m metricsEndpoint) ObserveRequest(method, route string, status int, took time.Duration) {
	m.exposition.ObserveRequest(method, route, status, took)
}
