// Package api is the backend's HTTP surface: routing, middleware, handlers.
package api

import (
	"github.com/gin-gonic/gin"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/pkg/logger"
)

func init() {
	// Release mode: no debug route dump on stdout; requestLogger logs requests.
	gin.SetMode(gin.ReleaseMode)
}

// HandlerGroup is a set of related endpoints that mounts its own routes.
// Build groups with this package's constructors (e.g. NewHealth) and pass
// them to NewRouter.
type HandlerGroup interface {
	RegisterHandler(r gin.IRouter)
}

// NewRouter builds the backend's HTTP handler: shared middleware, the
// not-found handler, and every group passed in. It returns the engine itself
// so callers (and the route-table test) can list its routes.
func NewRouter(log *logger.Logger, groups ...HandlerGroup) *gin.Engine {
	r := gin.New()
	r.Use(requestID(), requestLogger(log), recoverPanic(), sameOriginWrites()) // ID first; logger outside recovery, so it sees panics
	r.NoRoute(notFound)

	for _, g := range groups {
		g.RegisterHandler(r)
	}
	return r
}
